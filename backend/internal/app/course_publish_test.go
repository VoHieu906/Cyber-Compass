package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"cybercompass/internal/content"
	"cybercompass/internal/content/authoring"
)

// "Publish course and lessons" (F30, D116). The rules are ARCHITECTURE §6.7 "Publishing a whole
// course" and §6.5 "New lessons in a course".

type publication struct {
	Published bool `json:"is_published"`
	UpToDate  int  `json:"up_to_date"`
	Archived  int  `json:"archived"`
	Waiting   int  `json:"waiting"`
	Announces int  `json:"to_announce"`
	Lessons   []struct {
		ID          uint64 `json:"id"`
		Title       string `json:"title"`
		Chapter     string `json:"chapter"`
		State       string `json:"state"`
		LockVersion uint32 `json:"lock_version"`
		ContentHash string `json:"content_hash"`
		BrokenCount int    `json:"broken_count"`
		Error       *struct {
			Status int    `json:"status"`
			Code   string `json:"code"`
			Issues []obj  `json:"issues"`
		} `json:"error"`
	} `json:"lessons"`
}

type publicationRun struct {
	Results []struct {
		ID    uint64 `json:"id"`
		OK    bool   `json:"ok"`
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	} `json:"results"`
	Published    int  `json:"published"`
	Failed       int  `json:"failed"`
	NotAttempted int  `json:"not_attempted"`
	Finished     bool `json:"finished"`
	IsPublished  bool `json:"is_published"`
	Announced    int  `json:"announced"`
	Waiting      int  `json:"waiting"`
}

func previewCourse(t *testing.T, admin *client, course uint64) publication {
	t.Helper()
	rec := admin.do("GET", courseURL(course, "/publication"), nil)
	if rec.Code != 200 {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}
	return decode[struct{ Data publication }](t, rec).Data
}

// confirmation is the body the dialog sends: every pending lesson exactly as it was shown.
func confirmation(shown publication, onlyReady bool) obj {
	lessons := []obj{}
	for _, lesson := range shown.Lessons {
		lessons = append(lessons, obj{"id": lesson.ID, "lock_version": lesson.LockVersion, "content_hash": lesson.ContentHash})
	}
	return obj{"lessons": lessons, "only_ready": onlyReady}
}

func publishAll(t *testing.T, admin *client, course uint64, body obj) publicationRun {
	t.Helper()
	rec := admin.do("POST", courseURL(course, "/publication"), body)
	if rec.Code != 200 {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	return decode[struct{ Data publicationRun }](t, rec).Data
}

// announcements are the lesson ids of each queued announcement that names one of the lessons.
func announcements(t *testing.T, w *world, lessons ...uint64) (found [][]uint64) {
	t.Helper()
	rows, err := w.db.Query(`SELECT payload FROM jobs WHERE kind = 'notifications.recommend' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var payload struct {
			LessonIDs []uint64 `json:"lesson_ids"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(payload.LessonIDs, func(id uint64) bool { return slices.Contains(lessons, id) }) {
			found = append(found, payload.LessonIDs)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return found
}

func revisionCount(w *world, lesson uint64) int {
	return w.count(`SELECT COUNT(*) FROM lesson_revisions WHERE lesson_id = ?`, lesson)
}

func editLesson(t *testing.T, admin *client, lesson, chapter uint64, text string) {
	t.Helper()
	current := data(t, admin.do("GET", lessonURL(lesson, ""), nil))
	body := copyBody(current["lock_version"], chapter, str(current["slug"]), str(current["working_copy"].(obj)["title"]), prose(text))
	if rec := admin.do("PUT", lessonURL(lesson, "/draft"), body); rec.Code != 200 {
		t.Fatalf("edit: %d %s", rec.Code, rec.Body.String())
	}
}

func hiddenCourse(t *testing.T, admin *client) (course, chapter uint64, slug string) {
	t.Helper()
	slug = newSlug()
	created := admin.do("POST", "/api/v1/admin/content/courses", courseBody(slug))
	if created.Code != 201 {
		t.Fatalf("course: %d %s", created.Code, created.Body.String())
	}
	course = uint64(data(t, created)["id"].(float64))
	rec := admin.do("POST", courseURL(course, "/chapters"), obj{"title": "One"})
	chapters := list(data(t, rec)["chapters"])
	return course, uint64(chapters[0].(obj)["id"].(float64)), slug
}

func TestANewCourseIsPublishedWithItsLessonsInOneAction(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	learner, _ := signedIn(t, w)
	course, chapter, slug := hiddenCourse(t, admin)
	first, firstSlug := readyLesson(t, admin, chapter)
	second, _ := readyLesson(t, admin, chapter)

	shown := previewCourse(t, admin, course)
	if len(shown.Lessons) != 2 || shown.Published || shown.UpToDate != 0 || shown.Lessons[0].State != "new" || shown.Lessons[0].Error != nil || shown.Lessons[0].Chapter != "One" {
		t.Fatalf("%+v", shown)
	}
	if revisionCount(w, first) != 0 || auditCount(t, w, "lesson.published", first) != 0 ||
		w.count(`SELECT COUNT(*) FROM lessons WHERE id = ? AND status = 'draft'`, first) != 1 {
		t.Fatal("a preview writes nothing")
	}

	run := publishAll(t, admin, course, confirmation(shown, false))
	if !run.Finished || !run.IsPublished || run.Published != 2 || run.Failed != 0 || run.Announced != 2 || run.Waiting != 0 {
		t.Fatalf("%+v", run)
	}
	if code, _ := get(t, learner, "/api/v1/courses/"+slug); code != 200 {
		t.Errorf("learners see the course: %d", code)
	}
	if code, _ := get(t, learner, "/api/v1/lessons/"+firstSlug); code != 200 {
		t.Errorf("learners see its lessons: %d", code)
	}
	if auditCount(t, w, "course.published", course) != 1 || auditCount(t, w, "lesson.published", first) != 1 || auditCount(t, w, "lesson.published", second) != 1 {
		t.Error("each lesson and the course are audited once")
	}
	if got := announcements(t, w, first, second); len(got) != 1 || !slices.Equal(got[0], []uint64{first, second}) {
		t.Errorf("one announcement for the whole course: %v", got)
	}

	// The same request again (an answer that got lost) changes nothing.
	again := publishAll(t, admin, course, confirmation(shown, false))
	if !again.Finished || again.Published != 0 || again.Announced != 0 || revisionCount(w, first) != 1 || auditCount(t, w, "course.published", course) != 1 {
		t.Errorf("%+v, %d revisions", again, revisionCount(w, first))
	}
	if len(announcements(t, w, first, second)) != 1 {
		t.Error("nobody is told twice")
	}
}

func TestALiveCoursePublishesOnlyItsPendingChanges(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, _, chapter := newCourse(t, w, admin)
	untouched := publishedLesson(t, admin, chapter)
	changed := publishedLesson(t, admin, chapter)
	archived := publishedLesson(t, admin, chapter)
	editLesson(t, admin, changed, chapter, "Second version")
	editLesson(t, admin, archived, chapter, "Never shown")
	if rec := admin.do("POST", lessonURL(archived, "/archive"), nil); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	before := previewCourse(t, admin, course)
	added, _ := readyLesson(t, admin, chapter)
	shown := previewCourse(t, admin, course)
	if len(before.Lessons) != 1 || before.Lessons[0].State != "changed" || before.Archived != 1 || len(shown.Lessons) != 2 || shown.UpToDate != before.UpToDate {
		t.Fatalf("%+v then %+v", before, shown)
	}

	run := publishAll(t, admin, course, confirmation(shown, false))
	if !run.Finished || run.Published != 2 || run.Announced != 1 {
		t.Fatalf("%+v", run)
	}
	if revisionCount(w, untouched) != 1 || revisionCount(w, changed) != 2 || revisionCount(w, added) != 1 || revisionCount(w, archived) != 1 {
		t.Error("only pending lessons get a revision")
	}
	if w.count(`SELECT COUNT(*) FROM lessons WHERE id = ? AND status = 'archived'`, archived) != 1 || w.count(`SELECT COUNT(*) FROM lesson_drafts WHERE lesson_id = ?`, archived) != 1 {
		t.Error("an archived lesson and its changes are left alone")
	}
	if got := announcements(t, w, added); len(got) != 1 || !slices.Equal(got[0], []uint64{added}) {
		t.Errorf("only the new lesson is announced: %v", got)
	}
	if got := announcements(t, w, changed); len(got) != 1 {
		t.Errorf("a changed lesson was announced once, when it was new: %v", got)
	}
}

func TestALessonThatIsNotReadyStopsTheWholeActionUnlessOnlyReadyIsChosen(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, chapter, _ := hiddenCourse(t, admin)
	unfinished := draftLesson(t, admin, chapter, newSlug())

	shown := previewCourse(t, admin, course)
	if shown.Lessons[0].Error == nil || shown.Lessons[0].Error.Status != 422 || len(shown.Lessons[0].Error.Issues) == 0 {
		t.Fatalf("the preview says why: %+v", shown.Lessons[0])
	}
	rec := admin.do("POST", courseURL(course, "/publication"), confirmation(shown, true))
	if rec.Code != 422 || issueFor(t, decode[obj](t, rec), "published")["code"] != "no_published_lessons" {
		t.Errorf("a course never goes live without a published lesson: %d %s", rec.Code, rec.Body.String())
	}

	ready, _ := readyLesson(t, admin, chapter)
	shown = previewCourse(t, admin, course)
	rec = admin.do("POST", courseURL(course, "/publication"), confirmation(shown, false))
	if rec.Code != 422 || issueFor(t, decode[obj](t, rec), "lessons")["code"] != "lessons_not_ready" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if revisionCount(w, ready) != 0 || w.count(`SELECT COUNT(*) FROM courses WHERE id = ? AND is_published = 0`, course) != 1 {
		t.Fatal("nothing is published by default")
	}

	run := publishAll(t, admin, course, confirmation(shown, true))
	if !run.Finished || run.Published != 1 || !run.IsPublished || revisionCount(w, ready) != 1 || revisionCount(w, unfinished) != 0 {
		t.Errorf("only the ready ones: %+v", run)
	}
}

func TestAConfirmationThatIsOutOfDatePublishesNothing(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, chapter, _ := hiddenCourse(t, admin)
	first, slug := readyLesson(t, admin, chapter)
	second, _ := readyLesson(t, admin, chapter)
	refused := func(name string, body obj) {
		t.Helper()
		rec := admin.do("POST", courseURL(course, "/publication"), body)
		if rec.Code != 409 || decode[problem](t, rec).Code != "course_changed" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
		if revisionCount(w, first)+revisionCount(w, second) != 0 {
			t.Fatalf("%s: something was published", name)
		}
	}

	shown := previewCourse(t, admin, course)
	editLesson(t, admin, first, chapter, "Edited in another tab")
	refused("an edited lesson", confirmation(shown, false))
	refused("an edited lesson, only the ready ones", confirmation(shown, true))

	// A lock version starts again at 1 with each draft, so the same number can name other content.
	shown = previewCourse(t, admin, course)
	forged := confirmation(shown, false)
	mustExec(t, w, `UPDATE lesson_drafts SET snapshot = JSON_SET(snapshot, '$.title', 'Other content') WHERE lesson_id = ?`, first)
	refused("the same lock with other content", forged)

	shown = previewCourse(t, admin, course)
	added, _ := readyLesson(t, admin, chapter)
	refused("a lesson added since", confirmation(shown, false))
	if rec := admin.do("DELETE", lessonURL(added, ""), nil); rec.Code != 204 {
		t.Fatal(rec.Code)
	}
	if run := publishAll(t, admin, course, confirmation(shown, false)); run.Published != 2 {
		t.Errorf("%s: %+v", slug, run)
	}
}

func TestACourseWithMoreThanFiftyLessonsIsPublishedInOneAction(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, chapter, _ := hiddenCourse(t, admin)
	template, _ := readyLesson(t, admin, chapter)
	for number := range 54 {
		slug := newSlug()
		mustExec(t, w, `INSERT INTO lessons (course_chapter_id, slug, title, summary, objectives, key_takeaways, resources, estimated_minutes, position, status, created_at, updated_at)
			SELECT course_chapter_id, ?, title, summary, objectives, key_takeaways, resources, estimated_minutes, ?, 'draft', NOW(), NOW() FROM lessons WHERE id = ?`, slug, number+10, template)
		mustExec(t, w, `INSERT INTO lesson_drafts (lesson_id, snapshot, lock_version, created_at, updated_at)
			SELECT (SELECT id FROM lessons WHERE slug = ?), JSON_SET(snapshot, '$.slug', ?, '$.sections[0].uuid', UUID()), 1, NOW(), NOW() FROM lesson_drafts WHERE lesson_id = ?`, slug, slug, template)
	}
	started := time.Now()
	shown := previewCourse(t, admin, course)
	run := publishAll(t, admin, course, confirmation(shown, false))
	if len(shown.Lessons) != 55 || !run.Finished || run.Published != 55 || run.Announced != 55 {
		t.Errorf("%d shown, %+v", len(shown.Lessons), run)
	}
	t.Logf("55 lessons previewed and published in %s", time.Since(started))
	if got := announcements(t, w, template); len(got) != 1 || len(got[0]) != 55 {
		t.Errorf("one announcement: %d", len(got))
	}
}

// stallingAudit writes entries as usual until the lesson `after` is live, then hangs until the
// deadline: the run is cut off inside the transaction of its second lesson.
type stallingAudit struct {
	content.AuditWriter
	after uint64
	w     *world
}

func (a *stallingAudit) Record(ctx context.Context, tx *sql.Tx, entry content.AuditEntry) error {
	if revisionCount(a.w, a.after) > 0 {
		<-ctx.Done()
		return ctx.Err()
	}
	return a.AuditWriter.Record(ctx, tx, entry)
}

// interruptedRun confirms the course and publishes only its lesson `done`.
func interruptedRun(t *testing.T, w *world, admin *client, actor, course, done uint64) (publication, publicationRun) {
	t.Helper()
	old := authoring.BulkDeadline
	defer func() { authoring.BulkDeadline = old }()
	authoring.BulkDeadline = 2 * time.Second
	return runWithAudit(t, w, admin, actor, course, &stallingAudit{&auditForContent{w.svc.Admin}, done, w})
}

func runWithAudit(t *testing.T, w *world, admin *client, actor, course uint64, audit content.AuditWriter) (publication, publicationRun) {
	t.Helper()
	shown := previewCourse(t, admin, course)
	confirmed := map[uint64]authoring.ConfirmedLesson{}
	for _, lesson := range shown.Lessons {
		confirmed[lesson.ID] = authoring.ConfirmedLesson{Lock: lesson.LockVersion, Hash: lesson.ContentHash}
	}
	service := w.svc.Content.NewAuthoring(audit, w.svc.Notifications)
	view, err := service.PublishWithLessons(context.Background(), actor, course, confirmed, false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	var run publicationRun
	if err := json.Unmarshal(raw, &run); err != nil {
		t.Fatal(err)
	}
	return shown, run
}

func TestAnInterruptedRunIsContinuedAndAnnouncedOnce(t *testing.T) {
	w := authoringWorld(t)
	admin, actor := adminOf(t, w)
	course, _, chapter := newCourse(t, w, admin)
	publishedLesson(t, admin, chapter)
	first, _ := readyLesson(t, admin, chapter)
	second, _ := readyLesson(t, admin, chapter)
	third, _ := readyLesson(t, admin, chapter)

	shown, run := interruptedRun(t, w, admin, actor, course, first)
	if run.Finished || run.Published != 1 || run.NotAttempted != 2 || run.Announced != 0 || run.Waiting != 1 {
		t.Fatalf("%+v", run)
	}
	if revisionCount(w, first) != 1 || revisionCount(w, second) != 0 || len(announcements(t, w, first, second, third)) != 0 {
		t.Fatal("the finished lesson stays published and nobody is told yet")
	}
	if previewCourse(t, admin, course).Waiting != 1 {
		t.Error("the preview says a lesson is waiting to be announced")
	}

	run = publishAll(t, admin, course, confirmation(shown, false)) // Continue sends the confirmed list again
	if !run.Finished || run.Published != 2 || run.Announced != 3 || run.Waiting != 0 || revisionCount(w, first) != 1 {
		t.Errorf("%+v, %d revisions of the first", run, revisionCount(w, first))
	}
	if got := announcements(t, w, first, second, third); len(got) != 1 || len(got[0]) != 3 {
		t.Errorf("one announcement for the whole run: %v", got)
	}
}

func TestAnInterruptedRunIsAnnouncedByTheNextPublishAction(t *testing.T) {
	w := authoringWorld(t)
	admin, actor := adminOf(t, w)
	course, _, chapter := newCourse(t, w, admin)
	other := publishedLesson(t, admin, chapter)
	first, _ := readyLesson(t, admin, chapter)
	readyLesson(t, admin, chapter)
	interruptedRun(t, w, admin, actor, course, first)
	if rec := admin.do("POST", lessonURL(other, "/publish"), obj{"lock_version": 0}); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	if got := announcements(t, w, first); len(got) != 1 || !slices.Equal(got[0], []uint64{first}) {
		t.Errorf("%v", got)
	}
}

func TestAnInterruptedRunOfAHiddenCourseLeavesItHidden(t *testing.T) {
	w := authoringWorld(t)
	admin, actor := adminOf(t, w)
	course, chapter, _ := hiddenCourse(t, admin)
	first, _ := readyLesson(t, admin, chapter)
	readyLesson(t, admin, chapter)
	_, run := interruptedRun(t, w, admin, actor, course, first)
	if run.Finished || run.IsPublished || run.Published != 1 || run.Waiting != 0 || auditCount(t, w, "course.published", course) != 0 {
		t.Errorf("%+v", run)
	}
}

// failingAudit refuses the entry that switches the course on, the last step of a run.
type failingAudit struct{ content.AuditWriter }

func (a *failingAudit) Record(ctx context.Context, tx *sql.Tx, entry content.AuditEntry) error {
	if entry.Action == "course.published" {
		return errors.New("the last step failed")
	}
	return a.AuditWriter.Record(ctx, tx, entry)
}

// A draft can move a lesson to a chapter of another course.
func TestARunWhoseLastStepFailsKeepsItsResultsAndCanBeContinued(t *testing.T) {
	w := authoringWorld(t)
	admin, actor := adminOf(t, w)
	_, _, otherChapter := newCourse(t, w, admin)
	course, chapter, _ := hiddenCourse(t, admin)
	staying, _ := readyLesson(t, admin, chapter)
	moving, _ := readyLesson(t, admin, chapter)
	editLesson(t, admin, moving, otherChapter, "Moves to the live course")

	shown, run := runWithAudit(t, w, admin, actor, course, &failingAudit{&auditForContent{w.svc.Admin}})
	if run.Finished || run.IsPublished || run.Published != 2 || len(run.Results) != 2 || run.Announced != 0 {
		t.Fatalf("the published lessons are still reported: %+v", run)
	}
	run = publishAll(t, admin, course, confirmation(shown, false))
	if !run.Finished || !run.IsPublished || run.Published != 0 || run.Announced != 1 {
		t.Errorf("%+v", run)
	}
	if len(announcements(t, w, staying)) != 1 || len(announcements(t, w, moving)) != 1 {
		t.Error("the lesson that moved is announced in its new course")
	}
}

func TestACourseWhoseOnlyLessonMovesAwayIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	_, _, otherChapter := newCourse(t, w, admin)
	course, chapter, _ := hiddenCourse(t, admin)
	lesson := publishedLesson(t, admin, chapter)
	editLesson(t, admin, lesson, otherChapter, "Moves to the live course")
	rec := admin.do("POST", courseURL(course, "/publication"), confirmation(previewCourse(t, admin, course), false))
	if rec.Code != 422 || issueFor(t, decode[obj](t, rec), "published")["code"] != "no_published_lessons" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if revisionCount(w, lesson) != 1 {
		t.Error("the refusal says that nothing was written")
	}
}

func TestThePreviewCountsEveryLessonThatWillBeAnnounced(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, chapter, _ := hiddenCourse(t, admin)
	publishedLesson(t, admin, chapter) // published while the course is hidden: nobody was told
	edited := publishedLesson(t, admin, chapter)
	editLesson(t, admin, edited, chapter, "Edited before anybody saw it")
	readyLesson(t, admin, chapter)
	draftLesson(t, admin, chapter, newSlug()) // not ready
	shown := previewCourse(t, admin, course)
	run := publishAll(t, admin, course, confirmation(shown, true))
	if shown.Announces != 3 || run.Announced != 3 {
		t.Errorf("shown %d, announced %d", shown.Announces, run.Announced)
	}
	if again := previewCourse(t, admin, course).Announces; again != 0 {
		t.Errorf("announced lessons are not counted again: %d", again)
	}
}

func TestTwoNewLessonsWithTheSameAddressAreFoundInThePreview(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, chapter, _ := hiddenCourse(t, admin)
	slug := newSlug()
	for range 2 {
		lesson, _ := readyLesson(t, admin, chapter)
		if rec := admin.do("PUT", lessonURL(lesson, "/draft"), copyBody(2, chapter, slug, "Same address", prose("Hello"))); rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	}
	shown := previewCourse(t, admin, course)
	if shown.Lessons[0].Error != nil || shown.Lessons[1].Error == nil || shown.Lessons[1].Error.Issues[0]["code"] != "slug_taken" {
		t.Errorf("%+v", shown.Lessons)
	}
}

// §6.5: what each publish action announces.
func TestEachPublishActionAnnouncesUnannouncedVisibleLessonsOnce(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, chapter, _ := hiddenCourse(t, admin)
	first := publishedLesson(t, admin, chapter)
	second := publishedLesson(t, admin, chapter)
	if len(announcements(t, w, first, second)) != 0 {
		t.Fatal("a hidden course announces nothing")
	}
	setPublished := func(published bool) {
		t.Helper()
		if rec := admin.do("PUT", courseURL(course, "/published"), obj{"published": published}); rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	}
	setPublished(true)
	if got := announcements(t, w, first, second); len(got) != 1 || !slices.Equal(got[0], []uint64{first, second}) {
		t.Fatalf("the course-only button: %v", got)
	}
	setPublished(false)
	third := publishedLesson(t, admin, chapter)
	setPublished(true)
	if got := announcements(t, w, first, second, third); len(got) != 2 || !slices.Equal(got[1], []uint64{third}) {
		t.Errorf("published again: only the lesson never announced: %v", got)
	}

	// Archiving and changing an announced lesson is not news.
	if rec := admin.do("POST", lessonURL(first, "/archive"), nil); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	if rec := admin.do("POST", lessonURL(first, "/publish"), obj{"lock_version": 0}); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	if got := announcements(t, w, first); len(got) != 1 {
		t.Errorf("%v", got)
	}

	// A bulk publish is one announcement per course.
	fourth, _ := readyLesson(t, admin, chapter)
	fifth, _ := readyLesson(t, admin, chapter)
	_, _, otherChapter := newCourse(t, w, admin)
	elsewhere, _ := readyLesson(t, admin, otherChapter)
	bulkRun(t, admin, "publish", bulkItem(fourth, 2), bulkItem(elsewhere, 2), bulkItem(fifth, 2))
	got := announcements(t, w, fourth, fifth, elsewhere)
	if len(got) != 2 || !slices.ContainsFunc(got, func(ids []uint64) bool { return slices.Equal(ids, []uint64{fourth, fifth}) }) ||
		!slices.ContainsFunc(got, func(ids []uint64) bool { return slices.Equal(ids, []uint64{elsewhere}) }) {
		t.Errorf("bulk: %v", got)
	}
}

func TestOnlyAdminsPublishACourse(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	learner, _ := signedIn(t, w)
	course, chapter, _ := hiddenCourse(t, admin)
	readyLesson(t, admin, chapter)
	body := confirmation(previewCourse(t, admin, course), false)
	if rec := learner.do("GET", courseURL(course, "/publication"), nil); rec.Code != 403 {
		t.Errorf("preview as a learner: %d", rec.Code)
	}
	if rec := learner.do("POST", courseURL(course, "/publication"), body); rec.Code != 403 {
		t.Errorf("publish as a learner: %d", rec.Code)
	}
	if rec := newClient(t, w.h).do("POST", courseURL(course, "/publication"), body); rec.Code != 401 {
		t.Errorf("signed out: %d", rec.Code)
	}
	for _, method := range []string{"GET", "POST"} {
		if rec := admin.do(method, courseURL(999999999, "/publication"), obj{"lessons": []obj{}}); rec.Code != 404 {
			t.Errorf("%s of an unknown course: %d", method, rec.Code)
		}
	}
}

func addRoadmapTopic(t *testing.T, w *world, user, topic uint64) {
	t.Helper()
	mustExec(t, w, `INSERT INTO learning_paths (user_id, career_id, version, status, generated_at, created_at, updated_at) SELECT ?, id, 1, 'active', NOW(), NOW(), NOW() FROM careers LIMIT 1`, user)
	mustExec(t, w, `INSERT INTO learning_path_nodes (learning_path_id, topic_id, stage, position, recommendation, reason_key, reason_params, created_at, updated_at)
		SELECT id, ?, 1, 1, 'required', 'interest', '{}', NOW(), NOW() FROM learning_paths WHERE user_id = ?`, topic, user)
}

func TestACourseMessageGoesOnceToEnrolledAndRoadmapLearners(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	course, _, chapter := newCourse(t, w, admin)
	_, enrolled := signedIn(t, w)
	_, onRoadmap := signedIn(t, w)
	_, both := signedIn(t, w)
	_, finished := signedIn(t, w)
	_, muted := signedIn(t, w)
	_, stranger := signedIn(t, w)
	first, second := publishedLesson(t, admin, chapter), publishedLesson(t, admin, chapter)
	for _, user := range []uint64{enrolled, both, finished, muted} {
		mustExec(t, w, `INSERT INTO enrollments (user_id, course_id, enrolled_at, created_at, updated_at) VALUES (?, ?, NOW(), NOW(), NOW())`, user, course)
	}
	var topic uint64
	if err := w.db.QueryRow(`SELECT id FROM topics ORDER BY id LIMIT 1`).Scan(&topic); err != nil {
		t.Fatal(err)
	}
	mustExec(t, w, `INSERT INTO topic_lessons (topic_id, lesson_id, position) VALUES (?, ?, 99)`, topic, second)
	for _, user := range []uint64{onRoadmap, both} {
		addRoadmapTopic(t, w, user, topic)
	}
	for _, lesson := range []uint64{first, second} {
		mustExec(t, w, `INSERT INTO lesson_progress (user_id, lesson_id, status, started_at, completed_at, created_at, updated_at) VALUES (?, ?, 'completed', NOW(), NOW(), NOW(), NOW())`, finished, lesson)
	}
	mustExec(t, w, `INSERT INTO notification_preferences (user_id, type, in_app, email, created_at, updated_at) VALUES (?, 'recommendation', 0, 0, NOW(), NOW())`, muted)

	payload := fmt.Appendf(nil, `{"lesson_ids":[%d,%d]}`, first, second)
	for range 2 { // the job runs again after a failure
		if err := w.svc.Notifications.Recommend(context.Background(), payload); err != nil {
			t.Fatal(err)
		}
	}
	var slug string
	_ = w.db.QueryRow(`SELECT slug FROM courses WHERE id = ?`, course).Scan(&slug)
	for name, user := range map[string]uint64{"enrolled": enrolled, "on a roadmap": onRoadmap, "both": both} {
		got := notificationsOf(t, w, user)
		if len(got) != 1 || got[0]["type"] != "recommendation" || got[0]["url"] != "/courses/"+slug {
			t.Errorf("%s: %v", name, got)
		}
	}
	for name, user := range map[string]uint64{"finished them": finished, "muted": muted, "stranger": stranger} {
		if got := notificationsOf(t, w, user); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Two transactions that publish different new lessons wait for each other's gap in lesson_sections,
// and MySQL ends one of them: publishing, and a preview beside it, must not turn that into an error.
func TestPublishingAtTheSameTimeNeverFails(t *testing.T) {
	w := authoringWorld(t)
	admin, actor := adminOf(t, w)
	course, _, chapter := newCourse(t, w, admin)
	readyLesson(t, admin, chapter)
	const publishers = 6
	var lessons []uint64
	for range publishers {
		lesson, _ := readyLesson(t, admin, chapter)
		lessons = append(lessons, lesson)
	}
	failures := make(chan error, publishers+1)
	start := make(chan struct{})
	for _, lesson := range lessons {
		go func() {
			<-start
			failures <- w.svc.Authoring.Publish(context.Background(), actor, lesson, 2, "")
		}()
	}
	go func() {
		<-start
		_, err := w.svc.Authoring.PreviewPublication(context.Background(), actor, course)
		failures <- err
	}()
	close(start)
	for range publishers + 1 {
		if err := <-failures; err != nil {
			t.Error(err)
		}
	}
}
