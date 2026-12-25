package labs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"cybercompass/internal/labs/apigen"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/labs/store"
	"cybercompass/internal/platform/httpx"
)

// The preview (ARCHITECTURE §7.2, D79): an admin plays the working copy with the learner API's
// shapes. It runs the same Provider.Step and writes nothing to the database and raises no event.
// Its state lives in this process's memory per admin and lab, for two hours.
//
// shortcut: the state is per process, so with several API tasks a request that lands on another one
// starts the preview over; use one task or sticky routing for the admin, or move it to a shared
// cache when the admin grows past one person.
const (
	previewTTL  = 2 * time.Hour
	previewKept = 100
)

type previewEntry struct {
	hash      string
	state     engine.Obj
	version   uint32
	passed    []string
	completed time.Time // zero until every checkpoint has passed
	debrief   engine.Obj
	used      time.Time
}

type previews struct {
	mu sync.Mutex
	m  map[string]*previewEntry
}

func newPreviews() *previews { return &previews{m: map[string]*previewEntry{}} }

func (p *previews) get(key string, now time.Time) *previewEntry {
	e := p.m[key]
	if e != nil && now.Sub(e.used) > previewTTL {
		delete(p.m, key)
		return nil
	}
	return e
}

func (p *previews) put(key string, e *previewEntry, now time.Time) {
	e.used = now
	p.m[key] = e
	for len(p.m) > previewKept { // the oldest goes first
		oldest := ""
		for k, v := range p.m {
			if oldest == "" || v.used.Before(p.m[oldest].used) {
				oldest = k
			}
		}
		delete(p.m, oldest)
	}
}

// transient is the working copy as an unsaved lab the presenter and the provider can run.
func (a *Admin) transient(ctx context.Context, id uint64) (lab, engine.Obj, error) {
	r, err := a.load(ctx, a.q, id, false)
	if err != nil {
		return lab{}, nil, err
	}
	def, _, _, err := a.working(ctx, a.q, r)
	if err != nil {
		return lab{}, nil, err
	}
	if _, ok := a.svc.provider.Engine(engine.Str(def, "engine")); !ok {
		return lab{}, nil, httpx.Validation(httpx.Issue{Path: "engine", Code: "unknown_engine", Message: "This lab uses an engine that is not available."})
	}
	domains, err := a.q.AdminDomains(ctx)
	if err != nil {
		return lab{}, nil, err
	}
	l := lab{OfferedLabsRowOf(r.Slug, def), engine.Map(def, "scenario")}
	for _, d := range domains {
		if d.Slug == engine.Str(def, "domain") {
			l.DomainSlug, l.DomainName = d.Slug, d.Name
		}
	}
	return l, def, nil
}

// OfferedLabsRowOf is the learner-shaped row of a definition (no lesson: a preview links nothing).
func OfferedLabsRowOf(slug string, def engine.Obj) store.OfferedLabsRow {
	return store.OfferedLabsRow{
		Slug: slug, Title: engine.Str(def, "title"), Summary: engine.Str(def, "summary"), Briefing: engine.Str(def, "briefing"), Engine: engine.Str(def, "engine"),
		Difficulty: uint8(engine.Int(def, "difficulty")), EstimatedMinutes: uint16(engine.Int(def, "estimated_minutes")), ScenarioVersion: 1, //nolint:gosec // validated by the schema
	}
}

func previewKey(admin, id uint64) string { return fmt.Sprintf("%d:%d", admin, id) }

func hashOf(def engine.Obj) string { return Fingerprint(def) }

// entry is the stored preview when the working copy has not changed, else a fresh one. restarted
// says that an earlier preview was thrown away because the working copy changed (or its state is gone).
func (a *Admin) entry(admin, id uint64, l lab, def engine.Obj, fresh bool) (e *previewEntry, restarted bool) {
	now := a.now()
	key, hash := previewKey(admin, id), hashOf(def)
	if stored := a.previews.get(key, now); stored != nil && !fresh && stored.hash == hash {
		stored.used = now
		return stored, false
	}
	prev := a.previews.get(key, now)
	state := a.svc.provider.Start(l.run())
	passed, _ := a.svc.provider.Progress(l.run(), state)
	e = &previewEntry{hash: hash, state: state, version: 1, passed: passed}
	if prev != nil {
		e.version = prev.version + 1
	}
	a.previews.put(key, e, now)
	return e, !fresh && prev != nil
}

func (a *Admin) asAttempt(e *previewEntry, restarted bool) attempt {
	at := attempt{ID: 0, State: e.state, Version: e.version, Passed: e.passed, Debrief: e.debrief, hasDebrief: e.debrief != nil}
	if !e.completed.IsZero() {
		at.CompletedAt = sql.NullTime{Time: e.completed, Valid: true}
	}
	if restarted {
		at.RestartedAt = sql.NullTime{Time: a.now().UTC(), Valid: true}
	}
	return at
}

// PreviewOpen opens (or continues) the preview of the working copy: what GET /labs/{slug} returns.
func (a *Admin) PreviewOpen(ctx context.Context, admin, id uint64, fresh bool) (apigen.LabDetail, error) {
	l, def, err := a.transient(ctx, id)
	if err != nil {
		return apigen.LabDetail{}, err
	}
	a.previews.mu.Lock()
	defer a.previews.mu.Unlock()
	e, restarted := a.entry(admin, id, l, def, fresh)
	at := a.asAttempt(e, restarted)
	return a.svc.detail(l, &at), nil
}

// PreviewAct runs one action; version is the preview state's, so a stale tab or a changed working copy is a 409.
func (a *Admin) PreviewAct(ctx context.Context, admin, id uint64, version uint32, action engine.Obj) (apigen.ActionResult, error) {
	if engine.Size(action) > maxActionBytes {
		return apigen.ActionResult{}, rejected("An action holds at most 8 KB.")
	}
	l, def, err := a.transient(ctx, id)
	if err != nil {
		return apigen.ActionResult{}, err
	}
	a.previews.mu.Lock()
	defer a.previews.mu.Unlock()
	e, restarted := a.entry(admin, id, l, def, false)
	if restarted || e.version != version {
		return apigen.ActionResult{}, stale()
	}
	step, err := a.svc.provider.Step(l.run(), e.state, action)
	var rej *engine.Rejected
	if errors.As(err, &rej) {
		return apigen.ActionResult{}, rejected(rej.Message)
	}
	if err != nil {
		return apigen.ActionResult{}, err
	}
	holding := a.svc.holding(l)
	var newly []string
	for _, p := range step.Passed {
		if !contains(e.passed, p) && !contains(holding, p) {
			newly = append(newly, p)
		}
	}
	e.state, e.passed, e.version = step.State, step.Passed, e.version+1
	if e.debrief == nil && step.Complete {
		e.debrief = a.svc.provider.Debrief(l.run(), step.State)
	} else if e.debrief != nil {
		a.svc.provider.refreshReview(l.run(), step.State, e.debrief)
	}
	if e.completed.IsZero() && step.Complete {
		e.completed = a.now().UTC()
	}
	a.previews.put(previewKey(admin, id), e, a.now())
	at := a.asAttempt(e, false)
	return apigen.ActionResult{Output: step.Output, NewlyPassed: orEmpty(newly), Checkpoints: a.svc.checkpoints(l, &at), Attempt: a.svc.attemptView(l, at)}, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
