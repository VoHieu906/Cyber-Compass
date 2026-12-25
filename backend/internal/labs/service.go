package labs

import (
	"context"
	"crypto/md5" //nolint:gosec // the order of options, not a secret
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/oapi-codegen/nullable"

	"cybercompass/internal/labs/apigen"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/labs/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
	"cybercompass/internal/shared/events"
)

// maxActionBytes is the largest action the endpoint accepts.
const maxActionBytes = 8 * 1024

// Publisher raises domain events after a commit (platform/events.Bus).
type Publisher interface {
	Publish(ctx context.Context, event any)
}

// Service is the learner side of labs (ARCHITECTURE §7): offering them, my attempt at each, and the
// actions I take in it. Every change locks the attempt row and checks the version the browser last
// saw, so two tabs cannot overwrite each other (409). The stored state is capped; completing every
// checkpoint stamps `completed_at` once and raises LabCompleted after the commit. The engine step
// itself is Provider.Step (D79). An attempt is pinned to the lab's `scenario_version` (D75): when a
// publish changed what its state was built from, it starts over, keeps `completed_at` and leaves a
// notice.
type Service struct {
	db       *sql.DB
	q        *store.Queries
	provider *Provider
	events   Publisher
	now      func() time.Time
}

// New builds the service.
func New(db *sql.DB, provider *Provider, events Publisher) *Service {
	return &Service{db: db, q: store.New(db), provider: provider, events: events, now: time.Now}
}

// labsPerPage is the page size of the list when the request names none.
const labsPerPage = 12

// lab is an offered lab with its scenario decoded.
type lab struct {
	store.OfferedLabsRow
	scenario engine.Obj
}

func (l lab) run() Lab { return Lab{Engine: l.Engine, Scenario: l.scenario} }

func decode(raw json.RawMessage) engine.Obj {
	var o engine.Obj
	_ = json.Unmarshal(raw, &o)
	if o == nil {
		o = engine.Obj{}
	}
	return o
}

// offered is one page of the labs on offer, and how many there are.
func (s *Service) offered(ctx context.Context, page, size int) ([]lab, int, error) {
	engines := s.provider.Keys()
	total, err := s.q.CountOfferedLabs(ctx, engines)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.OfferedLabs(ctx, store.OfferedLabsParams{Engines: engines, Limit: int32(size), Offset: int32((page - 1) * size)}) //nolint:gosec // bounded by the spec
	if err != nil {
		return nil, 0, err
	}
	out := make([]lab, 0, len(rows))
	for _, r := range rows {
		if l, err := s.wrap(r); err == nil {
			out = append(out, l)
		}
	}
	return out, int(total), nil
}

func (s *Service) wrap(row store.OfferedLabsRow) (lab, error) {
	if _, ok := s.provider.Engine(row.Engine); !ok { // a lab on a removed engine cannot be played, so it is not offered
		return lab{}, httpx.ErrNotFound
	}
	return lab{row, decode(row.Scenario)}, nil
}

// bySlug loads one offered lab; 404 when there is none.
func (s *Service) bySlug(ctx context.Context, slug string) (lab, error) {
	r, err := s.q.OfferedLabBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return lab{}, httpx.ErrNotFound
	}
	if err != nil {
		return lab{}, err
	}
	return s.wrap(store.OfferedLabsRow(r))
}

// byID loads one offered lab; 404 when there is none.
func (s *Service) byID(ctx context.Context, id uint64) (lab, error) {
	r, err := s.q.OfferedLabByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return lab{}, httpx.ErrNotFound
	}
	if err != nil {
		return lab{}, err
	}
	return s.wrap(store.OfferedLabsRow(r))
}

// attempt is a stored attempt with its state decoded.
type attempt struct {
	ID, LabID       uint64
	UserID          uint64
	State           engine.Obj
	Version         uint32
	ScenarioVersion uint32
	ActionCount     uint32
	Passed          []string
	CompletedAt     sql.NullTime
	RestartedAt     sql.NullTime
	Debrief         engine.Obj
	hasDebrief      bool
}

func decodeAttempt(id, userID, labID uint64, state json.RawMessage, version, scenarioVersion, actions uint32, passed json.RawMessage, completed, restarted sql.NullTime, debrief json.RawMessage) attempt {
	a := attempt{ID: id, UserID: userID, LabID: labID, State: decode(state), Version: version, ScenarioVersion: scenarioVersion, ActionCount: actions, CompletedAt: completed, RestartedAt: restarted}
	_ = json.Unmarshal(passed, &a.Passed)
	var d engine.Obj
	if json.Unmarshal(debrief, &d) == nil && d != nil {
		a.Debrief, a.hasDebrief = d, true
	}
	return a
}

// List is the labs on offer with the learner's progress in each.
func (s *Service) List(ctx context.Context, userID uint64, p apigen.ListLabsParams) ([]apigen.LabSummary, apicommon.PageMeta, error) {
	page, size := 1, labsPerPage
	if p.Page != nil {
		page = max(1, *p.Page)
	}
	if p.PerPage != nil {
		size = *p.PerPage
	}
	labs, total, err := s.offered(ctx, page, size)
	if err != nil {
		return nil, apicommon.PageMeta{}, err
	}
	rows, err := s.q.AttemptSummariesOfLearner(ctx, userID)
	if err != nil {
		return nil, apicommon.PageMeta{}, err
	}
	attempts := map[uint64]attempt{}
	for _, r := range rows {
		attempts[r.LabID] = decodeAttempt(r.ID, userID, r.LabID, nil, r.StateVersion, r.ScenarioVersion, 0, r.CheckpointsPassed, r.CompletedAt, r.RestartedAt, nil)
	}
	out := make([]apigen.LabSummary, len(labs))
	for i, l := range labs {
		var a *attempt
		if at, ok := attempts[l.ID]; ok {
			a = &at
		}
		if a != nil && a.ScenarioVersion != l.ScenarioVersion {
			a.Passed = nil // the lab changed: this attempt starts over on its next visit, so no progress counts yet
		}
		out[i] = s.summary(l, a)
	}
	return out, apicommon.PageMeta{Page: page, PerPage: size, Total: total, LastPage: max(1, (total+size-1)/size)}, nil
}

// myAttempt loads the learner's attempt at a lab, or nil.
func (s *Service) myAttempt(ctx context.Context, userID uint64, l lab) (*attempt, error) {
	r, err := s.q.AttemptOfLab(ctx, store.AttemptOfLabParams{UserID: userID, LabID: l.ID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a := decodeAttempt(r.ID, r.UserID, r.LabID, r.State, r.StateVersion, r.ScenarioVersion, r.ActionCount, r.CheckpointsPassed, r.CompletedAt, r.RestartedAt, r.Debrief)
	return &a, nil
}

// Detail is one lab with the learner's attempt (nil before they start).
func (s *Service) Detail(ctx context.Context, userID uint64, slug string) (apigen.LabDetail, error) {
	l, err := s.bySlug(ctx, slug)
	if err != nil {
		return apigen.LabDetail{}, err
	}
	a, err := s.myAttempt(ctx, userID, l)
	if err != nil || a == nil {
		return s.detail(l, nil), err
	}
	synced, err := s.sync(ctx, *a, l)
	if err != nil {
		return apigen.LabDetail{}, err
	}
	return s.detail(l, &synced), nil
}

// Start starts the lab, or returns the learner's existing attempt; created says which.
func (s *Service) Start(ctx context.Context, userID uint64, slug string) (d apigen.LabDetail, created bool, err error) {
	l, err := s.bySlug(ctx, slug)
	if err != nil {
		return d, false, err
	}
	a, err := s.myAttempt(ctx, userID, l)
	if err != nil {
		return d, false, err
	}
	if a != nil {
		synced, err := s.sync(ctx, *a, l)
		if err != nil {
			return d, false, err
		}
		return s.detail(l, &synced), false, nil
	}
	state, _ := json.Marshal(s.provider.Start(l.run()))
	_, err = s.q.InsertAttempt(ctx, store.InsertAttemptParams{UserID: userID, LabID: l.ID, State: state, ScenarioVersion: l.ScenarioVersion})
	var dup *mysql.MySQLError
	switch {
	case err == nil:
		created = true
	case errors.As(err, &dup) && dup.Number == 1062: // two tabs started at once; the other one won
	default:
		return d, false, err
	}
	if a, err = s.myAttempt(ctx, userID, l); err != nil {
		return d, false, err
	}
	return s.detail(l, a), created, nil
}

// owned finds the learner's attempt and the lab it belongs to (404 for someone else's or one on a
// lab that is no longer offered), starting it over first when the lab changed (D75).
func (s *Service) owned(ctx context.Context, q *store.Queries, userID, id uint64) (attempt, lab, error) {
	r, err := q.AttemptByID(ctx, store.AttemptByIDParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return attempt{}, lab{}, httpx.ErrNotFound
	}
	if err != nil {
		return attempt{}, lab{}, err
	}
	l, err := s.byID(ctx, r.LabID)
	if err != nil {
		return attempt{}, lab{}, err
	}
	a := decodeAttempt(r.ID, r.UserID, r.LabID, r.State, r.StateVersion, r.ScenarioVersion, r.ActionCount, r.CheckpointsPassed, r.CompletedAt, r.RestartedAt, r.Debrief)
	a, err = s.sync(ctx, a, l)
	return a, l, err
}

// sync starts an attempt over when the lab's scenario changed since it began (D75). Completion stays.
func (s *Service) sync(ctx context.Context, a attempt, l lab) (attempt, error) {
	if a.ScenarioVersion == l.ScenarioVersion {
		return a, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return a, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	locked, err := q.LockAttempt(ctx, a.ID)
	if err != nil {
		return a, err
	}
	cur := decodeAttempt(locked.ID, locked.UserID, locked.LabID, locked.State, locked.StateVersion, locked.ScenarioVersion, locked.ActionCount, locked.CheckpointsPassed, locked.CompletedAt, locked.RestartedAt, locked.Debrief)
	if cur.ScenarioVersion != l.ScenarioVersion {
		cur.State = s.provider.Start(l.run())
		cur.Version++
		cur.ScenarioVersion = l.ScenarioVersion
		cur.Passed, cur.Debrief, cur.hasDebrief = nil, nil, false
		cur.RestartedAt = sql.NullTime{Time: s.now().UTC(), Valid: true}
		if err := s.save(ctx, q, cur); err != nil {
			return a, err
		}
	}
	return cur, tx.Commit()
}

func (s *Service) save(ctx context.Context, q *store.Queries, a attempt) error {
	state, _ := json.Marshal(a.State)
	passed, _ := json.Marshal(append([]string{}, a.Passed...))
	var debrief json.RawMessage
	if a.hasDebrief {
		debrief, _ = json.Marshal(a.Debrief)
	}
	return q.SaveAttempt(ctx, store.SaveAttemptParams{
		State: state, StateVersion: a.Version, ScenarioVersion: a.ScenarioVersion, ActionCount: a.ActionCount, CheckpointsPassed: passed,
		CompletedAt: a.CompletedAt, RestartedAt: a.RestartedAt, Debrief: debrief, ID: a.ID,
	})
}

func stale() *httpx.Problem {
	return httpx.NewProblem(409, httpx.Issue{Path: "version", Code: "lab_changed", Message: "This lab changed in another tab or window. Reload to continue from there."})
}

// lock locks the attempt row and checks the version the browser last saw.
func (s *Service) lock(ctx context.Context, q *store.Queries, a attempt, version uint32) (attempt, error) {
	r, err := q.LockAttempt(ctx, a.ID)
	if err != nil {
		return a, err
	}
	cur := decodeAttempt(r.ID, r.UserID, r.LabID, r.State, r.StateVersion, r.ScenarioVersion, r.ActionCount, r.CheckpointsPassed, r.CompletedAt, r.RestartedAt, r.Debrief)
	if cur.Version != version || cur.ScenarioVersion != a.ScenarioVersion {
		return a, stale()
	}
	return cur, nil
}

// Act runs one action of the learner's attempt.
func (s *Service) Act(ctx context.Context, userID, id uint64, version uint32, action engine.Obj) (apigen.ActionResult, error) {
	if engine.Size(action) > maxActionBytes {
		return apigen.ActionResult{}, rejected("An action holds at most 8 KB.")
	}
	a, l, err := s.owned(ctx, s.q, userID, id)
	if err != nil {
		return apigen.ActionResult{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return apigen.ActionResult{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	if a, err = s.lock(ctx, q, a, version); err != nil {
		return apigen.ActionResult{}, err
	}
	step, err := s.provider.Step(l.run(), a.State, action)
	var rej *engine.Rejected
	if errors.As(err, &rej) {
		return apigen.ActionResult{}, rejected(rej.Message)
	}
	if err != nil {
		return apigen.ActionResult{}, err
	}
	before := a.Passed
	a.State, a.Passed = step.State, step.Passed
	a.Version++
	a.ActionCount++
	a.RestartedAt = sql.NullTime{}
	if !a.hasDebrief && step.Complete { // written the first time this run completes, then kept (D80)
		if d := s.provider.Debrief(l.run(), step.State); d != nil {
			a.Debrief, a.hasDebrief = d, true
		}
	}
	if a.hasDebrief {
		s.provider.refreshReview(l.run(), step.State, a.Debrief)
	}
	first := step.Complete && !a.CompletedAt.Valid
	if first {
		a.CompletedAt = sql.NullTime{Time: s.now().UTC(), Valid: true}
	}
	if err := s.save(ctx, q, a); err != nil {
		return apigen.ActionResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return apigen.ActionResult{}, err
	}
	if first {
		s.events.Publish(context.WithoutCancel(ctx), events.LabCompleted{UserID: userID, LabID: l.ID, AttemptID: a.ID, At: s.now()})
	}
	var newly []string
	holding := s.holding(l)
	for _, p := range a.Passed {
		if !slices.Contains(before, p) && !slices.Contains(holding, p) {
			newly = append(newly, p)
		}
	}
	return apigen.ActionResult{Output: step.Output, NewlyPassed: orEmpty(newly), Checkpoints: s.checkpoints(l, &a), Attempt: s.attemptView(l, a)}, nil
}

func rejected(msg string) error {
	return httpx.Validation(httpx.Issue{Path: "action", Code: "action_rejected", Params: map[string]any{"message": msg}, Message: msg})
}

// Reset starts the learner's attempt over (same version check as actions). Completion is kept.
func (s *Service) Reset(ctx context.Context, userID, id uint64, version uint32) (apigen.LabDetail, error) {
	a, l, err := s.owned(ctx, s.q, userID, id)
	if err != nil {
		return apigen.LabDetail{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return apigen.LabDetail{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	if a, err = s.lock(ctx, q, a, version); err != nil {
		return apigen.LabDetail{}, err
	}
	a.State, a.Passed, a.Debrief, a.hasDebrief = s.provider.Start(l.run()), nil, nil, false
	a.Version++
	a.RestartedAt = sql.NullTime{}
	if err := s.save(ctx, q, a); err != nil {
		return apigen.LabDetail{}, err
	}
	if err := tx.Commit(); err != nil {
		return apigen.LabDetail{}, err
	}
	return s.detail(l, &a), nil
}

// NoticeSeen records that the learner has read that the lab started over (D75).
func (s *Service) NoticeSeen(ctx context.Context, userID, id uint64) error {
	// No sync here: a restart that happens in this very request must leave its notice for the next read.
	r, err := s.q.AttemptByID(ctx, store.AttemptByIDParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := s.byID(ctx, r.LabID); err != nil {
		return err
	}
	return s.q.ClearRestartNotice(ctx, store.ClearRestartNoticeParams{ID: id, UserID: userID})
}

// LessonLab is a lab that practises a lesson.
type LessonLab struct{ Slug, Title string }

// ForLesson lists the offered labs of a lesson (the lesson reader shows them).
func (s *Service) ForLesson(ctx context.Context, lessonID uint64) ([]LessonLab, error) {
	rows, err := s.q.LabsOfLesson(ctx, sql.NullInt64{Int64: int64(lessonID), Valid: true}) //nolint:gosec // an auto-increment id
	if err != nil {
		return nil, err
	}
	out := make([]LessonLab, len(rows))
	for i, r := range rows {
		out[i] = LessonLab{r.Slug, r.Title}
	}
	return out, nil
}

// ---- the public shapes: never the scenario's answers or hidden test data ----

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// holding are the checkpoints already true before the learner does anything (a firewall lab that
// starts permissive): conditions to keep, not progress earned, so they are flagged and left out of
// the counts.
func (s *Service) holding(l lab) []string {
	passed, _ := s.provider.Progress(l.run(), s.provider.Start(l.run()))
	return passed
}

// countsAsProgress says whether passing a task moves the count: conditions to keep and optional tasks do not.
func countsAsProgress(l lab, holding []string) func(id string) bool {
	counted := map[string]bool{}
	for _, c := range engine.Items(l.scenario, "checkpoints") {
		cp := engine.AsMap(c)
		id := engine.Str(cp, "id")
		counted[id] = !isOptional(cp) && !slices.Contains(holding, id)
	}
	return func(id string) bool { return counted[id] }
}

func (s *Service) summary(l lab, a *attempt) apigen.LabSummary {
	holding := s.holding(l)
	counts := countsAsProgress(l, holding)
	total := 0
	for _, c := range engine.Items(l.scenario, "checkpoints") {
		if counts(engine.Str(engine.AsMap(c), "id")) {
			total++
		}
	}
	out := apigen.LabSummary{
		Slug: l.Slug, Title: l.Title, Summary: l.Summary, Engine: apigen.LabSummaryEngine(l.Engine), Difficulty: apigen.LabSummaryDifficulty(l.Difficulty),
		EstimatedMinutes: int(l.EstimatedMinutes), Domain: apicommon.DomainRef{Slug: l.DomainSlug, Name: l.DomainName},
		Progress: apigen.LabProgress{Total: total, Holds: len(holding)},
	}
	out.Lesson.SetNull()
	if l.LessonSlug != "" {
		out.Lesson = nullable.NewNullableWithValue(apigen.LabLesson{Slug: l.LessonSlug, Title: l.LessonTitle})
	}
	if a != nil {
		out.Progress.Started, out.Progress.Completed = true, a.CompletedAt.Valid
		for _, p := range a.Passed {
			if counts(p) {
				out.Progress.Passed++
			}
		}
	}
	return out
}

func (s *Service) detail(l lab, a *attempt) apigen.LabDetail {
	sum := s.summary(l, a)
	e, _ := s.provider.Engine(l.Engine)
	d := apigen.LabDetail{
		Slug: sum.Slug, Title: sum.Title, Summary: sum.Summary, Engine: apigen.LabDetailEngine(sum.Engine), Difficulty: apigen.LabDetailDifficulty(sum.Difficulty),
		EstimatedMinutes: sum.EstimatedMinutes, Domain: sum.Domain, Lesson: sum.Lesson, Progress: sum.Progress,
		Briefing: l.Briefing, Scenario: e.PublicScenario(l.scenario), Checkpoints: s.checkpoints(l, a),
	}
	if phases := engine.Items(l.scenario, "phases"); len(phases) > 0 {
		list := make([]apigen.LabPhase, len(phases))
		for i, p := range phases {
			phase := engine.AsMap(p)
			list[i] = apigen.LabPhase{Id: engine.Str(phase, "id"), Title: engine.Str(phase, "title")}
		}
		d.Phases = &list
	}
	d.Attempt.SetNull()
	if a != nil {
		d.Attempt = nullable.NewNullableWithValue(s.attemptView(l, *a))
	}
	return d
}

func (s *Service) attemptView(l lab, a attempt) apigen.LabAttempt {
	e, _ := s.provider.Engine(l.Engine)
	out := apigen.LabAttempt{Id: int(a.ID), Version: int(a.Version), State: e.View(l.scenario, engine.Map(a.State, "engine")), Restarted: a.RestartedAt.Valid} //nolint:gosec // an auto-increment id
	out.CompletedAt.SetNull()
	if a.CompletedAt.Valid {
		out.CompletedAt = nullable.NewNullableWithValue(a.CompletedAt.Time)
	}
	out.Debrief.SetNull()
	if a.hasDebrief {
		out.Debrief = nullable.NewNullableWithValue(a.Debrief)
	}
	return out
}

// checkpoints are the lab's tasks with the learner's progress: never their answers, evidence or
// explanations. Before an attempt only the plain fields.
func (s *Service) checkpoints(l lab, a *attempt) []apigen.LabCheckpoint {
	holding := s.holding(l)
	e, _ := s.provider.Engine(l.Engine)
	var passed []string
	if a != nil {
		passed = a.Passed
		if a.ActionCount == 0 && len(a.Passed) == 0 { // nothing done yet (new, reset or restarted): the conditions that hold from the start hold
			passed = holding
		}
	}
	var out []apigen.LabCheckpoint
	for _, c := range engine.Items(l.scenario, "checkpoints") {
		cp := engine.AsMap(c)
		id := engine.Str(cp, "id")
		v := apigen.LabCheckpoint{Id: id, Title: engine.Str(cp, "title"), Kind: engine.Str(cp, "kind"), Passed: slices.Contains(passed, id), StartsTrue: slices.Contains(holding, id)}
		v.Hint.SetNull()
		if h := engine.Str(cp, "hint"); h != "" {
			v.Hint = nullable.NewNullableWithValue(h)
		}
		plan(&v, cp)
		if a != nil && broken(a.State, id, v.StartsTrue, v.Passed) {
			yes := true
			v.Broken = &yes
		}
		if a != nil && v.Kind == "conclusion" {
			question := engine.Str(cp, "question")
			v.Question = &question
			opts := ordered(engine.Items(cp, "options"), a.ID, id)
			v.Options = &opts
			maxCited := MaxCited
			if m, ok := cp["max_cited"]; ok {
				maxCited = engine.AsInt(m)
			}
			v.MaxCited = &maxCited
			citable := []apigen.LabCitable{}
			for _, c := range e.Citable(l.scenario, engine.Map(a.State, "engine")) {
				citable = append(citable, apigen.LabCitable{Id: c.ID, Label: c.Label})
			}
			v.Citable = &citable
		}
		out = append(out, v)
	}
	return orEmpty(out)
}

// plan copies the task map's fields a learner may see (never `why`, D118).
func plan(v *apigen.LabCheckpoint, cp engine.Obj) {
	if phase := engine.Str(cp, "phase"); phase != "" {
		v.Phase = &phase
	}
	if kind := engine.Str(cp, "type"); kind != "" {
		t := apigen.LabCheckpointType(kind)
		v.Type = &t
	}
	if isOptional(cp) {
		yes := true
		v.Optional = &yes
	}
	if after := engine.Strings(cp, "after"); len(after) > 0 {
		v.After = &after
	}
}

// ordered puts a conclusion's options in an order of their own, so the order authors wrote them in
// cannot tell the answer (D80). Engines stay deterministic: the order is a function of the attempt,
// the checkpoint and the option, so it is the same on every reload and after a reset.
func ordered(options engine.List, attemptID uint64, checkpoint string) []apigen.LabOption {
	type keyed struct {
		opt apigen.LabOption
		key string
	}
	list := make([]keyed, 0, len(options))
	for _, o := range options {
		m := engine.AsMap(o)
		id := engine.Str(m, "id")
		sum := md5.Sum([]byte(itoa(attemptID) + "|" + checkpoint + "|" + id)) //nolint:gosec // an order, not a secret
		list = append(list, keyed{apigen.LabOption{Id: id, Text: engine.Str(m, "text")}, hex.EncodeToString(sum[:])})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].key != list[j].key {
			return list[i].key < list[j].key
		}
		return list[i].opt.Id < list[j].opt.Id
	})
	out := make([]apigen.LabOption, len(list))
	for i, k := range list {
		out[i] = k.opt
	}
	return out
}

func itoa(n uint64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
