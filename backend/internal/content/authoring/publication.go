package authoring

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"

	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// Publishing a course with all its lessons (F30, D116; ARCHITECTURE §6.7 "Publishing a whole course").

// ConfirmedLesson is the working copy the admin was shown and agreed to publish.
type ConfirmedLesson struct {
	Lock uint32
	Hash string
}

type pendingLesson struct {
	row    store.CourseLessonsToPublishRow
	shown  ConfirmedLesson
	broken int
	err    error // why it cannot be published; nil when it is ready
}

type publicationPlan struct {
	pending            []pendingLesson
	upToDate, archived int
	// What the course holds once the ready lessons are published.
	live, toAnnounce int
}

// add counts a lesson that will be published in this course.
func (p *publicationPlan) add(row store.CourseLessonsToPublishRow) {
	p.live++
	if !row.Announced {
		p.toAnnounce++
	}
}

func contentHash(snap Snapshot) (string, error) {
	raw, err := json.Marshal(snap) // object keys are sorted
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func brokenSections(snap Snapshot) int {
	count := 0
	for _, section := range SnapshotSections(snap) {
		if len(section.Issues) > 0 {
			count++
		}
	}
	return count
}

// publishPending publishes a lesson that still has something to publish and says whether it had. see
// gets the locked working copy first and may refuse it.
func (s *Service) publishPending(ctx context.Context, actor, id uint64, dryRun bool, see func(ConfirmedLesson, Snapshot) error) (bool, error) {
	var pending bool
	err := inPublishTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		pending = false
		doc, err := s.lessons.Repo.Lock(ctx, q, id)
		if err != nil {
			return err
		}
		draft, err := s.lessons.Repo.Draft(ctx, q, id)
		if err != nil {
			return err
		}
		neverPublished := doc.Status == string(store.LessonsStatusDraft)
		if !neverPublished && (doc.Status != string(store.LessonsStatusPublished) || draft == nil) {
			return nil
		}
		pending = true
		current, err := s.lessons.current(ctx, q, doc, draft)
		if err != nil {
			return err
		}
		hash, err := contentHash(current)
		if err != nil {
			return err
		}
		if err := see(ConfirmedLesson{Lock: lockOf(draft), Hash: hash}, current); err != nil {
			return err
		}
		if err := s.lessons.publishIn(ctx, q, tx, actor, doc, draft != nil, current, nil); err != nil {
			return err
		}
		if dryRun {
			return errDryRun
		}
		return nil
	})
	if errors.Is(err, errDryRun) {
		err = nil
	}
	return pending, err
}

// planPublication tries every pending lesson of a course and rolls each one back.
func (s *Service) planPublication(ctx context.Context, actor, course uint64) (publicationPlan, error) {
	var plan publicationPlan
	q := store.New(s.db)
	rows, err := q.CourseLessonsToPublish(ctx, course)
	if err != nil {
		return plan, err
	}
	addresses := map[string]bool{}
	for _, row := range rows {
		if row.Status == store.LessonsStatusArchived {
			plan.archived++
			continue
		}
		if row.Status == store.LessonsStatusPublished && !row.HasDraft {
			plan.upToDate++
			plan.add(row)
			continue
		}
		var target uint64
		var address string
		lesson := pendingLesson{row: row}
		pending, err := s.publishPending(ctx, actor, row.ID, true, func(shown ConfirmedLesson, snap Snapshot) error {
			lesson.shown, lesson.broken = shown, brokenSections(snap)
			target = uint64(snap["chapter_id"].(float64)) //nolint:forcetypeassert // built by Validate
			address, _ = snap["slug"].(string)
			return nil
		})
		var refusal *httpx.Problem
		if err != nil && !errors.As(err, &refusal) {
			return plan, err
		}
		if !pending { // published, archived or deleted since the list was read
			continue
		}
		if err == nil && addresses[address] {
			err = httpx.Validation(slugTaken("lesson"))
		}
		addresses[address] = true
		lesson.err = err
		plan.pending = append(plan.pending, lesson)
		stays := err != nil // a draft may move its lesson to another course
		if err == nil {
			home, err := q.ChapterCourse(ctx, target)
			if err != nil {
				return plan, err
			}
			stays = home == course
		}
		if stays && (err == nil || row.Status == store.LessonsStatusPublished) {
			plan.add(row)
		}
	}
	return plan, nil
}

// PreviewPublication is what "Publish course and lessons" would do now; it writes nothing.
func (s *Service) PreviewPublication(ctx context.Context, actor, id uint64) (Obj, error) {
	q := store.New(s.db)
	course, err := q.AdminCourse(ctx, id)
	if err != nil {
		return nil, notFoundOr(err)
	}
	plan, err := s.planPublication(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	waiting, err := q.UnannouncedLessons(ctx, id)
	if err != nil {
		return nil, err
	}
	lessons := make([]Obj, len(plan.pending))
	for index, lesson := range plan.pending {
		state := "changed"
		if lesson.row.Status == store.LessonsStatusDraft {
			state = "new"
		}
		lessons[index] = Obj{"id": lesson.row.ID, "title": lesson.row.Title, "chapter": lesson.row.ChapterTitle, "state": state,
			"lock_version": lesson.shown.Lock, "content_hash": lesson.shown.Hash, "broken_count": lesson.broken}
		if lesson.err != nil {
			lessons[index]["error"] = bulkError(ctx, lesson.row.ID, lesson.err)
		}
	}
	return Obj{"is_published": course.IsPublished, "lessons": lessons, "up_to_date": plan.upToDate, "archived": plan.archived,
		"waiting": len(waiting), "to_announce": plan.toAnnounce}, nil
}

// readyToPublish checks the plan against what the admin confirmed and returns the lessons to publish.
func readyToPublish(plan publicationPlan, confirmed map[uint64]ConfirmedLesson, onlyReady bool) ([]uint64, error) {
	var ready []uint64
	for _, lesson := range plan.pending {
		if agreed, ok := confirmed[lesson.row.ID]; !ok || agreed != lesson.shown {
			return nil, httpx.NewProblem(http.StatusConflict).WithCode("course_changed",
				"A lesson of this course changed since you opened the confirmation. Nothing was published.")
		}
		if lesson.err == nil {
			ready = append(ready, lesson.row.ID)
		}
	}
	if len(ready) < len(plan.pending) && !onlyReady {
		return nil, httpx.Validation(issueAt("lessons", "lessons_not_ready", "Some lessons cannot be published yet. Nothing was published.",
			map[string]any{"count": len(plan.pending) - len(ready)}))
	}
	if plan.live == 0 {
		return nil, errNoPublishedLessons()
	}
	return ready, nil
}

// PublishWithLessons publishes the confirmed lessons of a course, each in its own transaction, then
// the course, and announces what is new. A run that leaves a lesson unpublished stops before the
// course; sending the same confirmation again continues it.
func (s *Service) PublishWithLessons(ctx context.Context, actor, id uint64, confirmed map[uint64]ConfirmedLesson, onlyReady bool) (Obj, error) {
	if _, err := store.New(s.db).AdminCourse(ctx, id); err != nil {
		return nil, notFoundOr(err)
	}
	client := context.WithoutCancel(ctx)
	ctx, cancel := context.WithTimeout(client, BulkDeadline)
	defer cancel()
	plan, err := s.planPublication(ctx, actor, id)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, httpx.NewProblem(http.StatusServiceUnavailable).WithCode(NotAttempted, "Checking the lessons took too long. Nothing was published.")
	}
	if err != nil {
		return nil, err
	}
	ready, err := readyToPublish(plan, confirmed, onlyReady)
	if err != nil {
		return nil, err
	}

	results := []Obj{}
	var published []uint64
	failed, missed := 0, 0
	for _, lesson := range ready {
		pending, err := false, ctx.Err()
		if err == nil {
			pending, err = s.publishPending(ctx, actor, lesson, false, func(shown ConfirmedLesson, _ Snapshot) error {
				if shown != confirmed[lesson] {
					return conflict("lesson")
				}
				return nil
			})
		}
		switch {
		case errors.Is(err, context.DeadlineExceeded): // rolled back with its transaction
			missed++
			results = append(results, notAttempted(lesson))
		case err != nil:
			failed++
			results = append(results, Obj{"id": lesson, "ok": false, "error": bulkError(ctx, lesson, err)})
		case pending:
			published = append(published, lesson)
			results = append(results, Obj{"id": lesson, "ok": true})
		}
	}

	finished, announced := false, 0
	if failed+missed == 0 {
		announced, err = s.finishPublication(ctx, actor, id)
		finished = err == nil
		if err != nil { // the lessons are live: the answer still has to say so
			slog.ErrorContext(client, "the last step of publishing a course failed", "course", id, "error", err)
		}
	}
	if finished {
		s.announceCoursesOf(client, slices.Collect(maps.Keys(confirmed))) // some may have moved to another course
	}
	q := store.New(s.db)
	course, err := q.AdminCourse(client, id)
	if err != nil {
		return nil, err
	}
	waiting, err := q.UnannouncedLessons(client, id)
	if err != nil {
		return nil, err
	}
	return Obj{"results": results, "published": len(published), "failed": failed, "not_attempted": missed, "finished": finished,
		"is_published": course.IsPublished, "announced": announced, "waiting": len(waiting)}, nil
}

func (s *Service) finishPublication(ctx context.Context, actor, id uint64) (announced int, err error) {
	err = inPublishTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		course, err := q.LockCourseRow(ctx, id)
		if err != nil {
			return notFoundOr(err)
		}
		if !course.IsPublished {
			if err := s.setPublishedIn(ctx, q, tx, actor, course, true); err != nil {
				return err
			}
		}
		announced, err = s.announceIn(ctx, q, tx, id)
		return err
	})
	if err != nil {
		return 0, err
	}
	return announced, nil
}
