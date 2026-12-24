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

// CourseInput is a course's metadata, checked and typed.
type CourseInput struct {
	Slug          string
	Title         string
	Summary       string
	Description   string
	Domain        string // slug
	Difficulty    int
	Objectives    []string
	Skills        []string // slugs
	Prerequisites []string // course slugs
}

// CoursePlan is a checked course: its typed metadata with the references resolved, and for an
// existing course what changes (field -> [before, after]; empty means nothing).
type CoursePlan struct {
	In            CourseInput
	DomainID      uint64
	SkillIDs      []uint64
	Prerequisites []uint64
	Changes       Obj
}

// CourseFieldNames are the metadata fields a course body or package may hold besides `slug`.
var CourseFieldNames = []string{"title", "summary", "description", "domain", "difficulty", "objectives", "skills", "prerequisites"}

func joinPath(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ".")
}

func strOf(v any) string { s, _ := v.(string); return s }

func strsOf(v any) []string {
	list, _ := v.([]any)
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = strOf(x)
	}
	return out
}

// PlanCourse checks a course's metadata and writes nothing. fields is what the caller sent (a map
// decoded from JSON, so a wrong type is reported by the schema); cur is the course as it is now (nil
// for a new one) and fields the caller leaves out keep its values. A new course needs `slug`, `title`,
// `summary`, `description`, `domain` and `difficulty`; its lists default to empty. Limits are
// the content file schema's, field by field; the domain, skills and prerequisites must exist, and
// the prerequisites must not form a cycle through selfID (0 for a new course). Issue paths sit under prefix.
func (s *Service) PlanCourse(ctx context.Context, q *store.Queries, fields map[string]any, cur Obj, selfID uint64, prefix string) (*CoursePlan, []httpx.Issue, error) {
	var issues []httpx.Issue
	merged := map[string]any{}
	for _, name := range CourseFieldNames {
		switch v, ok := fields[name]; {
		case ok:
			merged[name] = v
		case cur != nil:
			merged[name] = normalizeValue(cur[name])
		case slices.Contains([]string{"objectives", "skills", "prerequisites"}, name):
			merged[name] = []any{}
		default:
			issues = append(issues, issueAt(joinPath(prefix, name), "required", "This field is required.", nil))
		}
	}
	slug := ""
	if cur != nil {
		slug = strOf(cur["slug"])
		if v, ok := fields["slug"]; ok && v != slug {
			issues = append(issues, issueAt(joinPath(prefix, "slug"), "immutable", "A course keeps its slug.", map[string]any{"expected": slug}))
		}
	} else if v, ok := fields["slug"]; ok {
		merged["slug"] = v
	} else {
		issues = append(issues, issueAt(joinPath(prefix, "slug"), "required", "This field is required.", nil))
	}
	for _, name := range []string{"title", "summary", "description"} {
		if v, ok := merged[name].(string); ok {
			merged[name] = documents.Trim(v)
		}
	}
	if list, ok := merged["objectives"].([]any); ok {
		for i, o := range list {
			if v, ok := o.(string); ok {
				list[i] = documents.Trim(v)
			}
		}
	}
	for _, name := range append([]string{"slug"}, CourseFieldNames...) {
		v, ok := merged[name]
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
	if cur == nil {
		slug = strOf(merged["slug"])
	}
	diff, _ := merged["difficulty"].(float64)
	plan := &CoursePlan{In: CourseInput{Slug: slug, Title: strOf(merged["title"]), Summary: strOf(merged["summary"]), Description: strOf(merged["description"]),
		Domain: strOf(merged["domain"]), Difficulty: int(diff), Objectives: strsOf(merged["objectives"]), Skills: strsOf(merged["skills"]), Prerequisites: strsOf(merged["prerequisites"])}}
	in := plan.In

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
	for i, name := range in.Skills {
		if j := slices.IndexFunc(skills, func(r store.SkillIDsRow) bool { return r.Slug == name }); j >= 0 {
			plan.SkillIDs = appendOnce(plan.SkillIDs, skills[j].ID)
		} else {
			issues = append(issues, issueAt(fmt.Sprintf("%s.%d", joinPath(prefix, "skills"), i), "unknown_skill", "Unknown skill "+name+".", map[string]any{"found": name}))
		}
	}
	courses, err := q.CourseIDs(ctx)
	if err != nil {
		return nil, nil, err
	}
	edges, err := q.AllCoursePrerequisites(ctx)
	if err != nil {
		return nil, nil, err
	}
	requires := map[uint64][]uint64{} // course -> its prerequisites, without the edges this plan replaces
	for _, e := range edges {
		if e.CourseID != selfID {
			requires[e.CourseID] = append(requires[e.CourseID], e.PrerequisiteCourseID)
		}
	}
	slugOf := map[uint64]string{selfID: slug}
	for _, c := range courses {
		slugOf[c.ID] = c.Slug
	}
	for i, name := range in.Prerequisites {
		at := fmt.Sprintf("%s.%d", joinPath(prefix, "prerequisites"), i)
		j := slices.IndexFunc(courses, func(r store.CourseIDsRow) bool { return r.Slug == name })
		switch {
		case name == slug:
			issues = append(issues, issueAt(at, "self_prerequisite", "A course cannot require itself.", nil))
		case j < 0:
			issues = append(issues, issueAt(at, "unknown_course", "Unknown course "+name+".", map[string]any{"found": name}))
		default:
			if selfID != 0 {
				if path := requirementPath(requires, courses[j].ID, selfID); path != nil {
					names := []string{slug}
					for _, id := range path {
						names = append(names, slugOf[id])
					}
					issues = append(issues, issueAt(at, "prerequisite_cycle", "Requiring "+name+" makes a cycle: "+strings.Join(names, " requires ")+".", map[string]any{"cycle": names}))
					continue
				}
			}
			plan.Prerequisites = appendOnce(plan.Prerequisites, courses[j].ID)
		}
	}
	if cur != nil && len(issues) == 0 {
		after := Obj{"title": in.Title, "summary": in.Summary, "description": in.Description, "domain": in.Domain, "difficulty": in.Difficulty,
			"objectives": nonNil(in.Objectives), "skills": sortedUnique(in.Skills), "prerequisites": sortedUnique(in.Prerequisites)}
		plan.Changes = Obj{}
		for k, v := range after {
			if !reflect.DeepEqual(normalizeValue(cur[k]), normalizeValue(v)) {
				plan.Changes[k] = []any{cur[k], v}
			}
		}
	}
	return plan, issues, nil
}

// requirementPath is the chain of courses from `from` down to `target` through the prerequisite
// edges (each course's own prerequisites), or nil when `from` does not lead to it.
func requirementPath(requires map[uint64][]uint64, from, target uint64) []uint64 {
	seen := map[uint64]bool{}
	var walk func(id uint64) []uint64
	walk = func(id uint64) []uint64 {
		if id == target {
			return []uint64{id}
		}
		if seen[id] {
			return nil
		}
		seen[id] = true
		for _, next := range requires[id] {
			if rest := walk(next); rest != nil {
				return append([]uint64{id}, rest...)
			}
		}
		return nil
	}
	return walk(from)
}

func appendOnce(list []uint64, id uint64) []uint64 {
	if slices.Contains(list, id) {
		return list
	}
	return append(list, id)
}

// CourseView is one course's metadata, as the admin edits it.
func (s *Service) CourseView(ctx context.Context, id uint64) (Obj, error) {
	return s.CourseViewIn(ctx, store.New(s.db), id)
}

// CourseViewIn is CourseView over the caller's queries (a package plans against it).
func (s *Service) CourseViewIn(ctx context.Context, q *store.Queries, id uint64) (Obj, error) {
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
func (s *Service) CreateCourse(ctx context.Context, actor uint64, fields map[string]any) (uint64, error) {
	var id uint64
	err := InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) (err error) {
		id, err = s.CreateCourseIn(ctx, q, tx, actor, fields, "")
		return err
	})
	return id, err
}

// CreateCourseIn is CreateCourse inside the caller's transaction (a content package creates the
// course it carries). prefix is where the metadata sits in the caller's input, for issue paths.
func (s *Service) CreateCourseIn(ctx context.Context, q *store.Queries, tx *sql.Tx, actor uint64, fields map[string]any, prefix string) (uint64, error) {
	plan, issues, err := s.PlanCourse(ctx, q, fields, nil, 0, prefix)
	if err != nil {
		return 0, err
	}
	if plan != nil {
		if _, err := q.CourseIDBySlug(ctx, plan.In.Slug); err == nil {
			issues = append(issues, issueAt(joinPath(prefix, "slug"), "taken", "Another course uses this slug.", nil))
		} else if !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
	}
	if len(issues) > 0 {
		return 0, httpx.Validation(issues...)
	}
	in := plan.In
	objectives, err := json.Marshal(nonNil(in.Objectives))
	if err != nil {
		return 0, err
	}
	by := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
	last, err := q.InsertAdminCourse(ctx, store.InsertAdminCourseParams{DomainID: plan.DomainID, Slug: in.Slug, Title: in.Title, Summary: in.Summary,
		Description: in.Description, Difficulty: uint8(in.Difficulty), Objectives: objectives, UpdatedBy: by}) //nolint:gosec // 1 to 3 (schema)
	if err != nil {
		return 0, err
	}
	id := uint64(last) //nolint:gosec // an auto-increment id
	if err := s.writeCourseLinks(ctx, q, id, plan); err != nil {
		return 0, err
	}
	return id, record(ctx, s.audit, tx, actor, "course.created", "course", id, Obj{"slug": in.Slug, "title": in.Title, "domain": in.Domain})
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
func (s *Service) UpdateCourse(ctx context.Context, actor, id uint64, fields map[string]any) error {
	return InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		return s.UpdateCourseIn(ctx, q, tx, actor, id, fields, "")
	})
}

// UpdateCourseIn is UpdateCourse inside the caller's transaction.
func (s *Service) UpdateCourseIn(ctx context.Context, q *store.Queries, tx *sql.Tx, actor, id uint64, fields map[string]any, prefix string) error {
	if _, err := q.LockCourseRow(ctx, id); err != nil {
		return notFoundOr(err)
	}
	cur, err := s.CourseViewIn(ctx, q, id)
	if err != nil {
		return err
	}
	plan, issues, err := s.PlanCourse(ctx, q, fields, cur, id, prefix)
	if err != nil {
		return err
	}
	if len(issues) > 0 {
		return httpx.Validation(issues...)
	}
	if len(plan.Changes) == 0 {
		return nil
	}
	in := plan.In
	objectives, err := json.Marshal(nonNil(in.Objectives))
	if err != nil {
		return err
	}
	by := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
	if err := q.UpdateAdminCourse(ctx, store.UpdateAdminCourseParams{DomainID: plan.DomainID, Title: in.Title, Summary: in.Summary,
		Description: in.Description, Difficulty: uint8(in.Difficulty), Objectives: objectives, UpdatedBy: by, ID: id}); err != nil { //nolint:gosec // 1 to 3 (schema)
		return err
	}
	if err := s.writeCourseLinks(ctx, q, id, plan); err != nil {
		return err
	}
	return record(ctx, s.audit, tx, actor, "course.updated", "course", id, plan.Changes)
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

// SetCoursePublished publishes or unpublishes a course, and publishing announces its new lessons. A
// course is published only with at least one published lesson (422 `no_published_lessons`). The same
// state does nothing and writes no audit entry.
func (s *Service) SetCoursePublished(ctx context.Context, actor, id uint64, published bool) error {
	return InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		course, err := q.LockCourseRow(ctx, id)
		if err != nil {
			return notFoundOr(err)
		}
		if course.IsPublished == published {
			return nil
		}
		if err := s.setPublishedIn(ctx, q, tx, actor, course, published); err != nil {
			return err
		}
		_, err = s.announceIn(ctx, q, tx, id)
		return err
	})
}

// setPublishedIn changes the state of a locked course row.
func (s *Service) setPublishedIn(ctx context.Context, q *store.Queries, tx *sql.Tx, actor uint64, course store.LockCourseRowRow, published bool) error {
	publishedAt := course.PublishedAt
	action := "course.unpublished"
	if published {
		action = "course.published"
		lessons, err := q.CoursePublishedLessons(ctx, course.ID)
		if err != nil {
			return err
		}
		if lessons == 0 {
			return errNoPublishedLessons()
		}
		if !publishedAt.Valid {
			publishedAt = sql.NullTime{Time: time.Now().UTC().Truncate(24 * time.Hour), Valid: true}
		}
	}
	by := sql.NullInt64{Int64: int64(actor), Valid: true} //nolint:gosec // an auto-increment id
	if err := q.SetCoursePublished(ctx, store.SetCoursePublishedParams{IsPublished: published, PublishedAt: publishedAt, UpdatedBy: by, ID: course.ID}); err != nil {
		return err
	}
	return record(ctx, s.audit, tx, actor, action, "course", course.ID, Obj{"slug": mustSlug(ctx, q, course.ID)})
}

func errNoPublishedLessons() error {
	return httpx.Validation(issueAt("published", "no_published_lessons", "Publish at least one lesson of this course first.", nil))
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
