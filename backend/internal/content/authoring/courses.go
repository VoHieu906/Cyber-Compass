package authoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// courseSchema holds every limit of a course's metadata: the content file's own schema. The admin
// forms and the packages check each field against its property here, so a limit lives once.
const courseSchema = "content/course.schema.json"

// CourseInput is a course's metadata as the admin API and a content package carry it.
type CourseInput struct {
	Slug          string // create only: a course keeps its slug
	Title         string
	Summary       string
	Description   string
	Domain        string // slug
	Difficulty    int
	Objectives    []string
	Skills        []string // slugs
	Prerequisites []string // course slugs
}

// CoursePlan is a validated CourseInput with its references resolved.
type CoursePlan struct {
	In            CourseInput
	DomainID      uint64
	SkillIDs      []uint64
	Prerequisites []uint64
}

func joinPath(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ".")
}

// PlanCourse checks a course's metadata against the content schema and the catalog (domain, skills
// and prerequisite courses must exist) and returns issues keyed by path under prefix. A prerequisite
// may not name in.Slug. It writes nothing.
func (s *Service) PlanCourse(ctx context.Context, q *store.Queries, in CourseInput, requireSlug bool, prefix string) (*CoursePlan, []httpx.Issue, error) {
	in.Title, in.Summary, in.Description = documents.Trim(in.Title), documents.Trim(in.Summary), documents.Trim(in.Description)
	for i, o := range in.Objectives {
		in.Objectives[i] = documents.Trim(o)
	}
	fields := map[string]any{"title": in.Title, "summary": in.Summary, "description": in.Description, "domain": in.Domain, "difficulty": in.Difficulty,
		"objectives": toAny(in.Objectives), "skills": toAny(in.Skills), "prerequisites": toAny(in.Prerequisites)}
	if requireSlug {
		fields["slug"] = in.Slug
	}
	var issues []httpx.Issue
	for _, name := range []string{"slug", "domain", "title", "summary", "description", "difficulty", "objectives", "skills", "prerequisites"} {
		v, ok := fields[name]
		if !ok {
			continue
		}
		found, err := s.reg.Schemas().Validate(courseSchema+"#/properties/"+name, v)
		if err != nil {
			return nil, nil, err
		}
		for _, is := range found {
			is.Path = joinPath(prefix, name, is.Path)
			issues = append(issues, is)
		}
	}
	if len(issues) > 0 { // references are checked once the shape is right
		return nil, issues, nil
	}

	plan := &CoursePlan{In: in}
	domains, err := q.DomainIDs(ctx)
	if err != nil {
		return nil, nil, err
	}
	if i := slices.IndexFunc(domains, func(d store.DomainIDsRow) bool { return d.Slug == in.Domain }); i >= 0 {
		plan.DomainID = domains[i].ID
	} else {
		issues = append(issues, issueAt(joinPath(prefix, "domain"), "unknown_domain", "Unknown domain "+in.Domain+".", map[string]any{"found": in.Domain}))
	}
	skills, err := q.SkillIDs(ctx)
	if err != nil {
		return nil, nil, err
	}
	for i, slug := range in.Skills {
		if j := slices.IndexFunc(skills, func(r store.SkillIDsRow) bool { return r.Slug == slug }); j >= 0 {
			plan.SkillIDs = appendOnce(plan.SkillIDs, skills[j].ID)
		} else {
			issues = append(issues, issueAt(fmt.Sprintf("%s.%d", joinPath(prefix, "skills"), i), "unknown_skill", "Unknown skill "+slug+".", map[string]any{"found": slug}))
		}
	}
	courses, err := q.CourseIDs(ctx)
	if err != nil {
		return nil, nil, err
	}
	for i, slug := range in.Prerequisites {
		at := fmt.Sprintf("%s.%d", joinPath(prefix, "prerequisites"), i)
		j := slices.IndexFunc(courses, func(r store.CourseIDsRow) bool { return r.Slug == slug })
		switch {
		case slug == in.Slug && in.Slug != "":
			issues = append(issues, issueAt(at, "self_prerequisite", "A course cannot require itself.", nil))
		case j < 0:
			issues = append(issues, issueAt(at, "unknown_course", "Unknown course "+slug+".", map[string]any{"found": slug}))
		default:
			plan.Prerequisites = appendOnce(plan.Prerequisites, courses[j].ID)
		}
	}
	return plan, issues, nil
}

func appendOnce(list []uint64, id uint64) []uint64 {
	if slices.Contains(list, id) {
		return list
	}
	return append(list, id)
}

func toAny(in []string) []any {
	out := make([]any, len(in))
	for i, v := range in {
		out[i] = v
	}
	return out
}

// CourseView is one course's metadata, as the admin edits it.
func (s *Service) CourseView(ctx context.Context, id uint64) (Obj, error) {
	return s.courseView(ctx, store.New(s.db), id)
}

func (s *Service) courseView(ctx context.Context, q *store.Queries, id uint64) (Obj, error) {
	c, err := q.AdminCourse(ctx, id)
	if err != nil {
		return nil, notFoundOr(err)
	}
	skills, err := q.CourseSkillSlugs(ctx, id)
	if err != nil {
		return nil, err
	}
	prereqs, err := q.CoursePrerequisiteSlugs(ctx, id)
	if err != nil {
		return nil, err
	}
	var objectives []string
	if err := json.Unmarshal(c.Objectives, &objectives); err != nil {
		return nil, err
	}
	lessons, err := q.CoursePublishedLessons(ctx, id)
	if err != nil {
		return nil, err
	}
	return Obj{
		"id": c.ID, "slug": c.Slug, "title": c.Title, "summary": c.Summary, "description": c.Description, "domain": c.DomainSlug,
		"difficulty": int(c.Difficulty), "objectives": nonNil(objectives), "skills": nonNil(skills), "prerequisites": nonNil(prereqs),
		"is_published": c.IsPublished, "published_at": nullTime(c.PublishedAt), "owned_by_admin": c.UpdatedBy.Valid, "published_lessons": lessons,
	}, nil
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// CreateCourse adds an unpublished course, owned by the database from its first moment.
func (s *Service) CreateCourse(ctx context.Context, actor uint64, in CourseInput) (uint64, error) {
	var id uint64
	err := InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) (err error) {
		id, err = s.CreateCourseIn(ctx, q, tx, actor, in, "")
		return err
	})
	return id, err
}

// CreateCourseIn is CreateCourse inside the caller's transaction (a content package creates the
// course it carries). prefix is where the metadata sits in the caller's input, for issue paths.
func (s *Service) CreateCourseIn(ctx context.Context, q *store.Queries, tx *sql.Tx, actor uint64, in CourseInput, prefix string) (uint64, error) {
	plan, issues, err := s.PlanCourse(ctx, q, in, true, prefix)
	if err != nil {
		return 0, err
	}
	if _, err := q.CourseIDBySlug(ctx, in.Slug); err == nil {
		issues = append(issues, issueAt(joinPath(prefix, "slug"), "taken", "Another course uses this slug.", nil))
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if len(issues) > 0 {
		return 0, httpx.Validation(issues...)
	}
	objectives, err := json.Marshal(plan.In.Objectives)
	if err != nil {
		return 0, err
	}
	by := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
	last, err := q.InsertAdminCourse(ctx, store.InsertAdminCourseParams{DomainID: plan.DomainID, Slug: in.Slug, Title: plan.In.Title, Summary: plan.In.Summary,
		Description: plan.In.Description, Difficulty: uint8(in.Difficulty), Objectives: objectives, UpdatedBy: by}) //nolint:gosec // 1 to 3 (schema)
	if err != nil {
		return 0, err
	}
	id := uint64(last) //nolint:gosec // an auto-increment id
	if err := s.writeCourseLinks(ctx, q, id, plan); err != nil {
		return 0, err
	}
	return id, record(ctx, s.audit, tx, actor, "course.created", "course", id, Obj{"slug": in.Slug, "title": plan.In.Title, "domain": in.Domain})
}

func (s *Service) writeCourseLinks(ctx context.Context, q *store.Queries, id uint64, plan *CoursePlan) error {
	if err := q.DeleteCourseSkills(ctx, id); err != nil {
		return err
	}
	for _, sk := range plan.SkillIDs {
		if err := q.InsertCourseSkill(ctx, store.InsertCourseSkillParams{CourseID: id, SkillID: sk}); err != nil {
			return err
		}
	}
	if err := q.DeleteCoursePrerequisites(ctx, id); err != nil {
		return err
	}
	for _, p := range plan.Prerequisites {
		if err := q.InsertCoursePrerequisite(ctx, store.InsertCoursePrerequisiteParams{CourseID: id, PrerequisiteCourseID: p}); err != nil {
			return err
		}
	}
	return nil
}

// UpdateCourse changes a course's metadata (never its slug). Nothing changes, and nothing is audited,
// when the metadata is the same. The course is owned by the database from then on.
func (s *Service) UpdateCourse(ctx context.Context, actor, id uint64, in CourseInput) error {
	return InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		return s.UpdateCourseIn(ctx, q, tx, actor, id, in, "")
	})
}

// UpdateCourseIn is UpdateCourse inside the caller's transaction.
func (s *Service) UpdateCourseIn(ctx context.Context, q *store.Queries, tx *sql.Tx, actor, id uint64, in CourseInput, prefix string) error {
	if _, err := q.LockCourseRow(ctx, id); err != nil {
		return notFoundOr(err)
	}
	before, err := s.courseView(ctx, q, id)
	if err != nil {
		return err
	}
	current := before["slug"].(string) //nolint:forcetypeassert // courseView builds it
	if in.Slug != "" && in.Slug != current {
		return httpx.Validation(issueAt(joinPath(prefix, "slug"), "immutable", "A course keeps its slug.", map[string]any{"expected": current}))
	}
	in.Slug = current
	plan, issues, err := s.PlanCourse(ctx, q, in, false, prefix)
	if err != nil {
		return err
	}
	if len(issues) > 0 {
		return httpx.Validation(issues...)
	}
	after := Obj{"title": plan.In.Title, "summary": plan.In.Summary, "description": plan.In.Description, "domain": in.Domain, "difficulty": in.Difficulty,
		"objectives": nonNil(in.Objectives), "skills": sortedUnique(in.Skills), "prerequisites": sortedUnique(in.Prerequisites)}
	changes := Obj{}
	for k, v := range after {
		if !reflect.DeepEqual(normalizeValue(before[k]), normalizeValue(v)) {
			changes[k] = []any{before[k], v}
		}
	}
	if len(changes) == 0 {
		return nil
	}
	objectives, err := json.Marshal(nonNil(in.Objectives))
	if err != nil {
		return err
	}
	by := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
	if err := q.UpdateAdminCourse(ctx, store.UpdateAdminCourseParams{DomainID: plan.DomainID, Title: plan.In.Title, Summary: plan.In.Summary,
		Description: plan.In.Description, Difficulty: uint8(in.Difficulty), Objectives: objectives, UpdatedBy: by, ID: id}); err != nil { //nolint:gosec // 1 to 3 (schema)
		return err
	}
	if err := s.writeCourseLinks(ctx, q, id, plan); err != nil {
		return err
	}
	return record(ctx, s.audit, tx, actor, "course.updated", "course", id, changes)
}

func sortedUnique(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return nonNil(slices.Compact(out))
}

// normalizeValue makes the view's and the input's values comparable (a JSON round trip).
func normalizeValue(v any) any {
	raw, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(raw, &out)
	return out
}

// SetCoursePublished publishes or unpublishes a course. A course is published only with at least one
// published lesson (422 `no_published_lessons`). The same state does nothing and writes no audit entry.
func (s *Service) SetCoursePublished(ctx context.Context, actor, id uint64, published bool) error {
	return InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		row, err := q.LockCourseRow(ctx, id)
		if err != nil {
			return notFoundOr(err)
		}
		if row.IsPublished == published {
			return nil
		}
		at := row.PublishedAt
		if published {
			n, err := q.CoursePublishedLessons(ctx, id)
			if err != nil {
				return err
			}
			if n == 0 {
				return httpx.Validation(issueAt("published", "no_published_lessons", "Publish at least one lesson of this course first.", nil))
			}
			if !at.Valid {
				at = sql.NullTime{Time: time.Now().UTC().Truncate(24 * time.Hour), Valid: true}
			}
		}
		by := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
		if err := q.SetCoursePublished(ctx, store.SetCoursePublishedParams{IsPublished: published, PublishedAt: at, UpdatedBy: by, ID: id}); err != nil {
			return err
		}
		action := "course.unpublished"
		if published {
			action = "course.published"
		}
		return record(ctx, s.audit, tx, actor, action, "course", id, Obj{"slug": mustSlug(ctx, q, id)})
	})
}

func mustSlug(ctx context.Context, q *store.Queries, id uint64) string {
	c, err := q.AdminCourse(ctx, id)
	if err != nil {
		return ""
	}
	return c.Slug
}

// CourseOptions are the domains and skills a course form offers.
func (s *Service) CourseOptions(ctx context.Context) (Obj, error) {
	q := store.New(s.db)
	domains, err := q.DomainOptions(ctx)
	if err != nil {
		return nil, err
	}
	skills, err := q.SkillOptions(ctx)
	if err != nil {
		return nil, err
	}
	ds := make([]Obj, len(domains))
	for i, d := range domains {
		ds[i] = Obj{"slug": d.Slug, "name": d.Name}
	}
	ss := make([]Obj, len(skills))
	for i, k := range skills {
		ss[i] = Obj{"slug": k.Slug, "name": k.Name, "domain": k.DomainSlug}
	}
	return Obj{"domains": ds, "skills": ss}, nil
}
