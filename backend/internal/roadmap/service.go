// Package roadmap is the learner's personal roadmap and the knowledge map (ARCHITECTURE §6.2 and
// §6.3). A roadmap version is a snapshot of nodes built from the career goal and the latest
// assessment; status and progress are computed on read from lesson progress and never stored.
package roadmap

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"

	"github.com/oapi-codegen/nullable"

	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
	"cybercompass/internal/roadmap/apigen"
	"cybercompass/internal/roadmap/store"
)

// DomainScore is a domain's score and band in an assessment attempt.
type DomainScore struct {
	Score int
	Band  string
}

// Latest is the learner's latest submitted assessment attempt and its domain scores.
type Latest struct {
	AttemptID uint64
	Domains   map[string]DomainScore
}

// Scores is what the roadmap needs from the assessment module: the learner's latest submitted
// attempt, or nil before the first one.
type Scores interface {
	LatestScores(ctx context.Context, userID uint64) (*Latest, error)
}

// Service is the roadmap use cases.
type Service struct {
	db     *sql.DB
	q      *store.Queries
	scores Scores
}

// New builds the service.
func New(db *sql.DB, scores Scores) *Service {
	return &Service{db: db, q: store.New(db), scores: scores}
}

func (s *Service) topics(ctx context.Context) ([]Topic, error) {
	rows, err := s.q.AllTopics(ctx)
	if err != nil {
		return nil, err
	}
	pre, err := s.q.AllPrerequisites(ctx)
	if err != nil {
		return nil, err
	}
	prereqs := map[uint64][]uint64{}
	for _, p := range pre {
		prereqs[p.TopicID] = append(prereqs[p.TopicID], p.PrerequisiteTopicID)
	}
	out := make([]Topic, len(rows))
	for i, r := range rows {
		out[i] = Topic{
			ID: r.ID, Slug: r.Slug, Title: r.Title, Summary: r.Summary, Level: int(r.Level), DomainID: r.DomainID,
			DomainSlug: r.DomainSlug, DomainName: r.DomainName, Visible: int(r.VisibleLessons), Prerequisites: prereqs[r.ID],
		}
	}
	return out, nil
}

// Generate builds a new roadmap version (§6.2, "Generating") and returns it.
func (s *Service) Generate(ctx context.Context, userID uint64) (apigen.Path, error) {
	goal, err := s.q.GoalOf(ctx, userID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return apigen.Path{}, err
	}
	noCareer := httpx.Validation(httpx.Issue{Path: "career", Code: "career_required", Message: "Choose a career goal before building your roadmap."})
	if !goal.CareerID.Valid {
		return apigen.Path{}, noCareer
	}
	career, err := s.q.PublishedCareer(ctx, uint64(goal.CareerID.Int64)) //nolint:gosec // an auto-increment id
	if errors.Is(err, sql.ErrNoRows) {
		return apigen.Path{}, noCareer
	}
	if err != nil {
		return apigen.Path{}, err
	}
	latest, err := s.scores.LatestScores(ctx, userID)
	if err != nil {
		return apigen.Path{}, err
	}
	var scores map[string]int
	var attempt sql.NullInt64
	if latest != nil {
		scores = map[string]int{}
		for slug, d := range latest.Domains {
			scores[slug] = d.Score
		}
		attempt = sql.NullInt64{Int64: int64(latest.AttemptID), Valid: true} //nolint:gosec // an auto-increment id
	}
	topics, err := s.topics(ctx)
	if err != nil {
		return apigen.Path{}, err
	}
	template, err := s.q.CareerTemplate(ctx, career.ID)
	if err != nil {
		return apigen.Path{}, err
	}
	entries := make([]Entry, len(template))
	for i, t := range template {
		entries[i] = Entry{TopicID: t.TopicID, Stage: int(t.Stage)}
	}
	nodes := Plan(career.Title, entries, topics, scores)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return apigen.Path{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	if _, err := q.LockLearner(ctx, userID); err != nil { // serialises concurrent requests of one learner
		return apigen.Path{}, err
	}
	if err := q.ArchiveActivePaths(ctx, userID); err != nil {
		return apigen.Path{}, err
	}
	version, err := q.MaxVersion(ctx, userID)
	if err != nil {
		return apigen.Path{}, err
	}
	id, err := q.InsertPath(ctx, store.InsertPathParams{UserID: userID, CareerID: career.ID, AssessmentAttemptID: attempt, Version: uint16(version + 1)}) //nolint:gosec // a learner has few versions
	if err != nil {
		return apigen.Path{}, err
	}
	for _, n := range nodes {
		params, err := json.Marshal(n.ReasonParams)
		if err != nil {
			return apigen.Path{}, err
		}
		if err := q.InsertNode(ctx, store.InsertNodeParams{
			LearningPathID: uint64(id), TopicID: n.TopicID, Stage: uint8(n.Stage), Position: uint16(n.Position), //nolint:gosec // an auto-increment id; stages and positions are small
			Recommendation: store.LearningPathNodesRecommendation(n.Recommendation), ReasonKey: n.ReasonKey, ReasonParams: params,
		}); err != nil {
			return apigen.Path{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return apigen.Path{}, err
	}
	p, err := s.q.PathByID(ctx, uint64(id)) //nolint:gosec // an auto-increment id
	if err != nil {
		return apigen.Path{}, err
	}
	return s.present(ctx, userID, pathRow(p), latest)
}

// Path is the active roadmap, or nil before the first one.
func (s *Service) Path(ctx context.Context, userID uint64) (*apigen.Path, error) {
	p, err := s.q.ActivePath(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	latest, err := s.scores.LatestScores(ctx, userID)
	if err != nil {
		return nil, err
	}
	out, err := s.present(ctx, userID, pathRow(store.PathByIDRow(p)), latest)
	return &out, err
}

type pathRow store.PathByIDRow

// Versions lists the learner's roadmap versions, newest first.
func (s *Service) Versions(ctx context.Context, userID uint64) ([]apigen.PathVersion, error) {
	rows, err := s.q.PathVersions(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]apigen.PathVersion, len(rows))
	for i, r := range rows {
		v := apigen.PathVersion{
			Id: int(r.ID), Version: int(r.Version), Status: apigen.PathVersionStatus(r.Status), GeneratedAt: r.GeneratedAt, //nolint:gosec // an auto-increment id
			Career: apigen.CareerRef{Slug: r.CareerSlug, Title: r.CareerTitle}, TopicCount: int(r.TopicCount),
		}
		v.AssessmentScore.SetNull()
		if r.AssessmentScore.Valid {
			v.AssessmentScore = nullable.NewNullableWithValue(int(r.AssessmentScore.Int16))
		}
		out[i] = v
	}
	return out, nil
}

// learnerLessons loads the visible lessons of every topic with the learner's state in each.
func (s *Service) learnerLessons(ctx context.Context, userID uint64) (map[uint64][]Lesson, error) {
	rows, err := s.q.VisibleTopicLessons(ctx)
	if err != nil {
		return nil, err
	}
	progress, err := s.q.LessonProgressOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	status := map[uint64]string{}
	for _, p := range progress {
		status[p.LessonID] = string(p.Status)
	}
	exercises, err := s.q.ExerciseStates(ctx, userID)
	if err != nil {
		return nil, err
	}
	passed := map[uint64]bool{}
	hasExercise := map[uint64]bool{}
	for _, e := range exercises {
		hasExercise[e.LessonID] = true
		passed[e.LessonID] = e.Passed
	}
	out := map[uint64][]Lesson{}
	for _, r := range rows {
		st := "not_started"
		if v, ok := status[r.LessonID]; ok {
			st = v
		}
		out[r.TopicID] = append(out[r.TopicID], Lesson{
			ID: r.LessonID, Slug: r.Slug, Title: r.Title, Summary: r.Summary, EstimatedMinutes: int(r.EstimatedMinutes),
			Required: r.IsRequired, Status: st, HasExercise: hasExercise[r.LessonID], ExercisePassed: passed[r.LessonID],
		})
	}
	return out, nil
}

func lessonView(l Lesson) apigen.TopicLesson {
	v := apigen.TopicLesson{
		Slug: l.Slug, Title: l.Title, Summary: l.Summary, EstimatedMinutes: l.EstimatedMinutes, IsRequired: l.Required,
		Status: apigen.TopicLessonStatus(l.Status),
	}
	v.Exercise.SetNull()
	if l.HasExercise {
		v.Exercise = nullable.NewNullableWithValue(apigen.LessonPassed{Passed: l.ExercisePassed})
	}
	return v
}

func lessonViews(ls []Lesson) []apigen.TopicLesson {
	out := make([]apigen.TopicLesson, len(ls))
	for i, l := range ls {
		out[i] = lessonView(l)
	}
	return out
}

// present builds the roadmap with the learner's status (§6.3).
func (s *Service) present(ctx context.Context, userID uint64, p pathRow, latest *Latest) (apigen.Path, error) {
	topics, err := s.topics(ctx)
	if err != nil {
		return apigen.Path{}, err
	}
	byID := map[uint64]Topic{}
	bySlug := map[uint64]string{}
	for _, t := range topics {
		byID[t.ID] = t
		bySlug[t.ID] = t.Slug
	}
	nodes, err := s.q.PathNodes(ctx, p.ID)
	if err != nil {
		return apigen.Path{}, err
	}
	lessons, err := s.learnerLessons(ctx, userID)
	if err != nil {
		return apigen.Path{}, err
	}
	inPath := map[uint64]store.PathNodesRow{}
	progress := map[uint64]Progress{}
	for _, n := range nodes {
		inPath[n.TopicID] = n
		progress[n.TopicID] = TopicProgress(lessons[n.TopicID])
	}

	out := apigen.Path{
		Id: int(p.ID), Version: int(p.Version), Status: apigen.PathStatus(p.Status), GeneratedAt: p.GeneratedAt, //nolint:gosec // an auto-increment id
		Career: apigen.CareerRef{Slug: p.CareerSlug, Title: p.CareerTitle},
		Nodes:  make([]apigen.Node, 0, len(nodes)), Edges: []apigen.Edge{}, Outdated: []apigen.PathOutdated{},
	}
	var requiredLessons, remaining []Lesson
	counted := map[string]bool{}
	type row struct {
		node   apigen.Node
		lesson []Lesson
		rec    string
	}
	var rows []row
	for _, n := range nodes {
		t := byID[n.TopicID]
		var requires []string
		met := true
		for _, pre := range t.Prerequisites {
			if pn, ok := inPath[pre]; ok { // prerequisites outside the path are not part of the plan
				requires = append(requires, bySlug[pre])
				met = met && (progress[pre].Completed || pn.Recommendation == "review")
			}
		}
		sort.Strings(requires)
		var params map[string]any
		_ = json.Unmarshal(n.ReasonParams, &params)
		pr := progress[n.TopicID]
		view := apigen.Node{
			Topic: apigen.TopicRef{Slug: t.Slug, Title: t.Title, Summary: t.Summary, Level: t.Level, Domain: apicommon.DomainRef{Slug: t.DomainSlug, Name: t.DomainName}},
			Stage: int(n.Stage), Position: int(n.Position), Recommendation: apigen.NodeRecommendation(n.Recommendation),
			Status: apigen.TopicStatus(Status(pr, met)), Percent: pr.Percent,
			Reason: apigen.Reason{Key: apigen.ReasonKey(n.ReasonKey), Params: nonNil(params)}, Requires: orEmpty(requires), Lessons: lessonViews(pr.Lessons),
		}
		rows = append(rows, row{view, pr.Lessons, string(n.Recommendation)})
		out.Nodes = append(out.Nodes, view)
		for _, from := range requires {
			out.Edges = append(out.Edges, apigen.Edge{From: from, To: t.Slug})
		}
		if n.Recommendation == "required" {
			for _, l := range pr.Required {
				if counted[l.Slug] { // a lesson shared by two required topics counts once
					continue
				}
				counted[l.Slug] = true
				requiredLessons = append(requiredLessons, l)
				if l.Status != "completed" {
					remaining = append(remaining, l)
				}
			}
		}
	}

	if len(requiredLessons) > 0 {
		out.CompletionPercent = percent(len(requiredLessons)-len(remaining), len(requiredLessons))
	}
	minutes := 0
	for _, l := range remaining {
		minutes += l.EstimatedMinutes
	}
	out.Estimate = apigen.Estimate{RemainingMinutes: minutes}
	out.Estimate.WeeklyMinutes.SetNull()
	out.Estimate.Weeks.SetNull()
	goal, err := s.q.GoalOf(ctx, userID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	if goal.WeeklyMinutes.Valid && goal.WeeklyMinutes.Int16 > 0 {
		weekly := int(goal.WeeklyMinutes.Int16)
		out.Estimate.WeeklyMinutes = nullable.NewNullableWithValue(weekly)
		out.Estimate.Weeks = nullable.NewNullableWithValue((minutes + weekly - 1) / weekly)
	}

	out.Assessment.SetNull()
	if p.AssessmentAttemptID.Valid {
		a, err := s.q.PathAttempt(ctx, uint64(p.AssessmentAttemptID.Int64)) //nolint:gosec // an auto-increment id
		if err == nil {
			out.Assessment = nullable.NewNullableWithValue(apigen.PathAssessment{AttemptId: int(a.ID), Score: int(a.ScorePercent.Int16), SubmittedAt: a.SubmittedAt.Time}) //nolint:gosec // an auto-increment id
		} else if !errors.Is(err, sql.ErrNoRows) {
			return out, err
		}
	}
	if goal.CareerID.Valid && uint64(goal.CareerID.Int64) != p.CareerID { //nolint:gosec // an auto-increment id
		out.Outdated = append(out.Outdated, "career_changed")
	}
	if latest != nil && (!p.AssessmentAttemptID.Valid || uint64(p.AssessmentAttemptID.Int64) != latest.AttemptID) { //nolint:gosec // an auto-increment id
		out.Outdated = append(out.Outdated, "new_assessment")
	}

	out.NextLesson.SetNull()
	for _, rec := range []string{"required", "review"} { // open required topics first, then open review topics
		for _, r := range rows {
			if r.rec != rec || (r.node.Status != "in_progress" && r.node.Status != "available") {
				continue
			}
			for _, l := range r.lesson {
				if l.Status != "completed" {
					out.NextLesson = nullable.NewNullableWithValue(apigen.NextLesson{Slug: l.Slug, Title: l.Title, Topic: r.node.Topic.Title})
					return out, nil
				}
			}
		}
	}
	return out, nil
}

func nonNil(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// OpenLesson is a lesson still to study in the active roadmap.
type OpenLesson struct {
	Slug, Title, Topic string
	EstimatedMinutes   int
}

// Summary is what the dashboard shows of the active roadmap (§6.5).
type Summary struct {
	Career, CareerSlug string
	CompletionPercent  int
	Next               []OpenLesson // up to the limit asked for
}

// Summary returns the active roadmap's career, completion and up to limit lessons to study next
// (open lessons of open topics, required topics before review ones, in node order), or nil
// without a roadmap.
func (s *Service) Summary(ctx context.Context, userID uint64, limit int) (*Summary, error) {
	p, err := s.Path(ctx, userID)
	if p == nil || err != nil {
		return nil, err
	}
	out := &Summary{Career: p.Career.Title, CareerSlug: p.Career.Slug, CompletionPercent: p.CompletionPercent}
	seen := map[string]bool{} // a lesson shared by two topics is listed once
	for _, rec := range []string{"required", "review"} {
		for _, n := range p.Nodes {
			if string(n.Recommendation) != rec || (n.Status != "in_progress" && n.Status != "available") {
				continue
			}
			for _, l := range n.Lessons {
				if l.Status != "completed" && len(out.Next) < limit && !seen[l.Slug] {
					seen[l.Slug] = true
					out.Next = append(out.Next, OpenLesson{Slug: l.Slug, Title: l.Title, Topic: n.Topic.Title, EstimatedMinutes: l.EstimatedMinutes})
				}
			}
		}
	}
	return out, nil
}
