package authoring

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"cybercompass/internal/platform/httpx"
)

// MaxBulkItems is the most lessons one bulk request may name (D103).
const MaxBulkItems = 50

// Bulk actions: the single-lesson actions, by the name the request carries.
const (
	BulkPublish      = "publish"
	BulkArchive      = "archive"
	BulkDiscardDraft = "discard_draft"
	BulkDelete       = "delete"
)

// BulkDeadline is how long a whole batch may run (D103). 50 lessons take about a second on the dev stack; 25 s is under
// every timeout in front of the API (the load balancer and the CDN wait 30 s at the least) and only ever ends a stuck batch.
var BulkDeadline = 25 * time.Second

// NotAttempted is the code of an item the deadline cut off.
const NotAttempted = "not_attempted"

func notAttempted(id uint64) Obj {
	return Obj{"id": id, "ok": false, "error": Obj{"status": http.StatusServiceUnavailable, "code": NotAttempted,
		"message": "The batch took too long and this lesson was not attempted."}}
}

// BulkItem is one lesson of a bulk request. Lock is the draft's lock the list row carried; only
// publish reads it.
type BulkItem struct {
	ID   uint64
	Lock *uint32
}

// BulkLessons runs a single-lesson action on each item in order, every one on its own: the same
// service method, the same rules, its own transaction and audit entry (D103). A refusal or a stale
// lock is that item's result and never stops the others. Only a request that cannot be read is an
// error, and then nothing has run.
func (s *Service) BulkLessons(ctx context.Context, actor uint64, action string, items []BulkItem) ([]Obj, error) {
	if len(items) == 0 || len(items) > MaxBulkItems {
		return nil, httpx.Validation(httpx.Issue{Path: "items", Code: "max_items", Message: "Name between 1 and 50 lessons.",
			Params: map[string]any{"max": MaxBulkItems}})
	}
	if !slices.Contains([]string{BulkPublish, BulkArchive, BulkDiscardDraft, BulkDelete}, action) {
		return nil, httpx.Validation(httpx.Issue{Path: "action", Code: "enum", Message: "Use publish, archive, discard_draft or delete."})
	}
	seen := map[uint64]bool{}
	var issues []httpx.Issue
	for i, it := range items {
		if seen[it.ID] {
			issues = append(issues, httpx.Issue{Path: "items." + itoa(i) + ".id", Code: "duplicate", Message: "This lesson is named twice."})
		}
		seen[it.ID] = true
		if action == BulkPublish && it.Lock == nil {
			issues = append(issues, httpx.Issue{Path: "items." + itoa(i) + ".lock_version", Code: "required", Message: "Publishing needs the lock_version of the lesson."})
		}
	}
	if len(issues) > 0 {
		return nil, httpx.Validation(issues...)
	}

	// Each item is atomic and audited; once the batch is accepted it runs on even if the client goes away
	// (no committed lesson is left unreported by an aborted loop), but only until BulkDeadline: a stuck item
	// cannot run forever, and the items not reached are reported as not attempted.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), BulkDeadline)
	defer cancel()
	results := make([]Obj, len(items))
	var published []uint64
	for i, it := range items {
		if ctx.Err() != nil {
			results[i] = notAttempted(it.ID)
			continue
		}
		var err error
		switch action {
		case BulkPublish:
			if err = s.lessons.Publish(ctx, actor, it.ID, *it.Lock, nil); err == nil {
				published = append(published, it.ID)
			}
		case BulkArchive:
			err = s.Archive(ctx, actor, it.ID)
		case BulkDiscardDraft:
			err = s.DiscardDraft(ctx, actor, it.ID)
		case BulkDelete:
			err = s.Delete(ctx, actor, it.ID)
		}
		results[i] = Obj{"id": it.ID, "ok": err == nil}
		if errors.Is(err, context.DeadlineExceeded) { // rolled back with its transaction: nothing of it was applied
			results[i] = notAttempted(it.ID)
		} else if err != nil {
			results[i]["error"] = bulkError(ctx, it.ID, err)
		}
	}
	s.announceCoursesOf(ctx, published)
	return results, nil
}

// bulkError is the problem the single endpoint would have answered; anything that is not a
// problem is a server fault, logged here and reported as one for that lesson only.
func bulkError(ctx context.Context, id uint64, err error) Obj {
	var p *httpx.Problem
	if !errors.As(err, &p) {
		slog.ErrorContext(ctx, "bulk lesson action failed", "lesson", id, "error", err)
		p = httpx.NewProblem(http.StatusInternalServerError)
	}
	out := Obj{"status": p.Status, "code": p.Code, "message": p.Title}
	if len(p.Issues) > 0 {
		out["issues"] = p.Issues
	}
	return out
}

func itoa(i int) string { return strconv.Itoa(i) }
