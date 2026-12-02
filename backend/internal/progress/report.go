package progress

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/oapi-codegen/nullable"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"cybercompass/internal/platform/httpx/apicommon"
	"cybercompass/internal/progress/apigen"
	"cybercompass/internal/progress/store"
)

// The learner's figures (ARCHITECTURE §6.5): activity from learning_activities, the roadmap and
// the enrolled courses through the interfaces in deps.go.

const recentLimit = 15

func date(day string) openapi_types.Date {
	t, _ := time.Parse(time.DateOnly, day)
	return openapi_types.Date{Time: t}
}

func (s *Service) zone(ctx context.Context, userID uint64) (string, error) {
	z, err := s.q.ProfileZone(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return z, err
}

// zoneName is the zone in use: UTC when none is known.
func zoneName(z string) string { return Zone(z).String() }

// midnight is 00:00 of a local date as a moment.
func midnight(day, zone string) time.Time {
	t, _ := time.ParseInLocation(time.DateOnly, day, Zone(zone))
	return t.UTC()
}

// StreakFor is the learner's streak today (the reminder reads it through the composition root).
func (s *Service) StreakFor(ctx context.Context, userID uint64) (Streak, error) {
	zone, err := s.zone(ctx, userID)
	if err != nil {
		return Streak{}, err
	}
	return s.streak(ctx, userID, zone)
}

func (s *Service) streak(ctx context.Context, userID uint64, zone string) (Streak, error) {
	// shortcut: every activity moment of one learner is read, fine to some thousands; fold by day in SQL past that.
	moments, err := s.q.ActivityMoments(ctx, userID)
	if err != nil {
		return Streak{}, err
	}
	days := make([]string, len(moments))
	for i, m := range moments {
		days[i] = LocalDate(m, zone)
	}
	return StreakOf(days, LocalDate(s.now(), zone)), nil
}

// Summary is GET /progress/summary.
func (s *Service) Summary(ctx context.Context, userID uint64) (apigen.ProgressSummary, error) {
	zone, err := s.zone(ctx, userID)
	if err != nil {
		return apigen.ProgressSummary{}, err
	}
	weekStart := WeekStart(s.now(), zone)
	courses, err := s.courses.Enrolled(ctx, userID)
	if err != nil {
		return apigen.ProgressSummary{}, err
	}
	out := apigen.ProgressSummary{EnrolledCourses: len(courses), Timezone: zoneName(zone)}
	for _, c := range courses {
		if c.CompletedAt != nil {
			out.CompletedCourses++
		}
	}
	if out.CompletedLessons, err = s.courses.CompletedLessons(ctx, userID); err != nil {
		return out, err
	}
	total, err := s.q.TotalSeconds(ctx, userID)
	if err != nil {
		return out, err
	}
	week, err := s.q.SecondsSince(ctx, store.SecondsSinceParams{UserID: userID, OccurredAt: midnight(weekStart, zone)})
	if err != nil {
		return out, err
	}
	out.TotalMinutes = int(total / 60)
	out.Week.StartsOn, out.Week.Minutes = date(weekStart), int(week/60)
	out.Week.GoalMinutes.SetNull()
	goal, err := s.q.WeeklyGoal(ctx, userID)
	switch {
	case err == nil && goal.Valid:
		out.Week.GoalMinutes = nullable.NewNullableWithValue(int(goal.Int16))
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return out, err
	}
	st, err := s.streak(ctx, userID, zone)
	if err != nil {
		return out, err
	}
	out.Streak = apigen.Streak{Current: st.Current, Longest: st.Longest, ActiveToday: st.ActiveToday}
	out.Streak.LastActiveOn.SetNull()
	if st.LastActiveOn != "" {
		out.Streak.LastActiveOn = nullable.NewNullableWithValue(date(st.LastActiveOn))
	}
	out.Roadmap.SetNull()
	r, err := s.roadmap.Summary(ctx, userID, 0)
	if err != nil {
		return out, err
	}
	if r != nil {
		out.Roadmap = nullable.NewNullableWithValue(apigen.RoadmapProgress{Career: r.Career, CompletionPercent: r.CompletionPercent})
	}
	return out, nil
}

// Weekly is GET /progress/activity for the last weeks local weeks.
func (s *Service) Weekly(ctx context.Context, userID uint64, weeks int) (apigen.WeeklyActivity, error) {
	zone, err := s.zone(ctx, userID)
	if err != nil {
		return apigen.WeeklyActivity{}, err
	}
	first := midnight(WeekStart(s.now(), zone), zone).In(Zone(zone)).AddDate(0, 0, -7*(weeks-1))
	out := apigen.WeeklyActivity{Timezone: zoneName(zone), Weeks: make([]apigen.WeekActivity, weeks)}
	index := map[string]int{}
	for i := range out.Weeks {
		day := first.AddDate(0, 0, 7*i).Format(time.DateOnly)
		out.Weeks[i].StartsOn = date(day)
		index[day] = i
	}
	seconds := make([]int, weeks)
	rows, err := s.q.ActivitiesSince(ctx, store.ActivitiesSinceParams{UserID: userID, OccurredAt: first.UTC()})
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		i, ok := index[WeekStart(r.OccurredAt, zone)]
		if !ok {
			continue
		}
		seconds[i] += int(r.DurationSeconds)
		if r.Type == store.LearningActivitiesTypeLessonCompleted {
			out.Weeks[i].LessonsCompleted++
		}
	}
	for i := range out.Weeks {
		out.Weeks[i].Minutes = seconds[i] / 60
	}
	before, err := s.q.CompletionsBefore(ctx, store.CompletionsBeforeParams{UserID: userID, OccurredAt: first.UTC()})
	out.LessonsCompletedBefore = int(before)
	return out, err
}

// Recent is GET /progress/recent.
func (s *Service) Recent(ctx context.Context, userID uint64) ([]apigen.Activity, error) {
	rows, err := s.q.RecentActivities(ctx, store.RecentActivitiesParams{UserID: userID, Limit: recentLimit})
	if err != nil {
		return nil, err
	}
	ids := map[string][]uint64{}
	for _, r := range rows {
		ids[r.SubjectType] = append(ids[r.SubjectType], r.SubjectID)
	}
	subjects := map[string]apigen.ActivitySubject{}
	key := func(t string, id uint64) string { return t + ":" + strconv.FormatUint(id, 10) }
	if v := ids[SubjectLesson]; len(v) > 0 {
		ls, err := s.q.LessonSubjects(ctx, v)
		if err != nil {
			return nil, err
		}
		for _, l := range ls {
			subjects[key(SubjectLesson, l.ID)] = apigen.ActivitySubject{Kind: "lesson", Slug: &l.Slug, Title: &l.Title}
		}
	}
	if v := ids[SubjectLab]; len(v) > 0 {
		ls, err := s.q.LabSubjects(ctx, v)
		if err != nil {
			return nil, err
		}
		for _, l := range ls {
			subjects[key(SubjectLab, l.ID)] = apigen.ActivitySubject{Kind: "lab", Slug: &l.Slug, Title: &l.Title}
		}
	}
	if v := ids[SubjectExerciseAttempt]; len(v) > 0 {
		es, err := s.q.ExerciseSubjects(ctx, v)
		if err != nil {
			return nil, err
		}
		for _, e := range es {
			sub := apigen.ActivitySubject{Kind: "exercise", Lesson: &apigen.SubjectLesson{Slug: e.Slug, Title: e.Title}, Passed: &e.Passed}
			sub.Score = nullable.NewNullableWithValue(int(e.ScorePercent))
			subjects[key(SubjectExerciseAttempt, e.ID)] = sub
		}
	}
	if v := ids[SubjectAssessmentAttempt]; len(v) > 0 {
		as, err := s.q.AssessmentSubjects(ctx, v)
		if err != nil {
			return nil, err
		}
		for _, a := range as {
			id := int(a.ID) //nolint:gosec // an auto-increment id
			sub := apigen.ActivitySubject{Kind: "assessment", Id: &id, Title: &a.Title}
			sub.Score.SetNull()
			if a.ScorePercent.Valid {
				sub.Score = nullable.NewNullableWithValue(int(a.ScorePercent.Int16))
			}
			subjects[key(SubjectAssessmentAttempt, a.ID)] = sub
		}
	}
	out := make([]apigen.Activity, len(rows))
	for i, r := range rows {
		a := apigen.Activity{Id: int(r.ID), Type: apigen.ActivityType(r.Type), OccurredAt: r.OccurredAt, Minutes: int(r.DurationSeconds / 60)} //nolint:gosec // an auto-increment id
		a.Subject.SetNull()
		if sub, ok := subjects[key(r.SubjectType, r.SubjectID)]; ok {
			a.Subject = nullable.NewNullableWithValue(sub)
		}
		out[i] = a
	}
	return out, nil
}

// Next is GET /progress/next.
func (s *Service) Next(ctx context.Context, userID uint64) (apigen.NextLessons, error) {
	const limit = 3
	out := apigen.NextLessons{Lessons: []apigen.UpNextLesson{}}
	out.Source.SetNull()
	r, err := s.roadmap.Summary(ctx, userID, limit)
	if err != nil {
		return out, err
	}
	if r != nil {
		out.Source = nullable.NewNullableWithValue(apigen.NextLessonsSource("roadmap"))
		for _, l := range r.Next {
			topic := l.Topic
			out.Lessons = append(out.Lessons, apigen.UpNextLesson{Slug: l.Slug, Title: l.Title, EstimatedMinutes: l.EstimatedMinutes, Topic: &topic})
		}
		return out, nil
	}
	courses, err := s.courses.Enrolled(ctx, userID)
	if err != nil {
		return out, err
	}
	for _, c := range courses {
		if c.CompletedAt != nil || c.NextSlug == "" || len(out.Lessons) >= limit {
			continue
		}
		title := c.Title
		out.Lessons = append(out.Lessons, apigen.UpNextLesson{Slug: c.NextSlug, Title: c.NextTitle, EstimatedMinutes: c.NextMinutes, Course: &title})
	}
	if len(out.Lessons) > 0 {
		out.Source = nullable.NewNullableWithValue(apigen.NextLessonsSource("courses"))
	}
	return out, nil
}

// Courses is GET /progress/courses: unfinished first, newest enrolment first.
func (s *Service) Courses(ctx context.Context, userID uint64) ([]apigen.CourseCompletion, error) {
	courses, err := s.courses.Enrolled(ctx, userID) // already newest first
	if err != nil {
		return nil, err
	}
	out := make([]apigen.CourseCompletion, 0, len(courses))
	for _, finished := range []bool{false, true} {
		for _, c := range courses {
			if (c.CompletedAt != nil) != finished {
				continue
			}
			cc := apigen.CourseCompletion{
				Slug: c.Slug, Title: c.Title, Domain: apicommon.DomainRef{Slug: c.DomainSlug, Name: c.DomainName},
				EnrolledAt: c.EnrolledAt, CompletedLessons: c.Completed, TotalLessons: c.Total, Percent: c.Percent,
			}
			cc.CompletedAt.SetNull()
			if c.CompletedAt != nil {
				cc.CompletedAt = nullable.NewNullableWithValue(*c.CompletedAt)
			}
			out = append(out, cc)
		}
	}
	return out, nil
}
