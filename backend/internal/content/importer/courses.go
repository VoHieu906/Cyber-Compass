package importer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/google/uuid"

	"cybercompass/internal/content/coursemap"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/yamlx"
)

type preparedLesson struct {
	file         lessonFile
	sections     []preparedSection
	architecture map[string]any
}

type preparedCourse struct {
	file     courseFile
	graph    map[string]any
	chapters [][]preparedLesson
}

func lessonSlugsOf(course courseFile) []string {
	var out []string
	for _, ch := range course.Chapters {
		for _, l := range ch.Lessons {
			out = append(out, l.Slug)
		}
	}
	return out
}

// prepareCourses validates every course before anything is written (ContentImporter::prepare).
func (im *Importer) prepareCourses(ctx context.Context, q *store.Queries, c *content, media *fileMedia) ([]preparedCourse, error) {
	domains, skills, courseSlugs, err := catalogKeys(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, course := range c.courses {
		courseSlugs[course.Slug] = true
	}
	var problems yamlx.Problems
	seenLessons := map[string]bool{}
	uuids := map[string]string{}    // section UUID -> lesson slug, across the import
	where := map[string][2]string{} // lesson slug -> its file and sections path, for problems
	out := make([]preparedCourse, len(c.courses))
	for ci, course := range c.courses {
		file := c.courseFiles[ci]
		var issues []httpx.Issue
		if !domains[course.Domain] {
			issues = append(issues, httpx.Issue{Path: "domain", Code: "unknown_domain", Message: "Unknown domain " + course.Domain + "."})
		}
		for i, s := range course.Skills {
			if !skills[s] {
				issues = append(issues, httpx.Issue{Path: at("skills.%d", i), Code: "unknown_skill", Message: "Unknown skill " + s + "."})
			}
		}
		for i, p := range course.Prerequisites {
			if !courseSlugs[p] {
				issues = append(issues, httpx.Issue{Path: at("prerequisites.%d", i), Code: "unknown_course", Message: "Unknown course " + p + "."})
			}
		}
		courseLessons := lessonSlugsOf(course)
		if len(courseLessons) == 0 { // an import publishes its courses (D54: never an empty one)
			issues = append(issues, httpx.Issue{Path: "chapters", Code: "no_published_lessons", Message: "A published course needs at least one lesson."})
		}
		prepared := preparedCourse{file: course}
		if course.Graph != nil {
			graph, found, err := im.maps.CourseGraph(course.Graph, courseLessons, "graph")
			if err != nil {
				return nil, err
			}
			issues, prepared.graph = append(issues, found...), graph
		}
		for chi, ch := range course.Chapters {
			var lessons []preparedLesson
			for li, l := range ch.Lessons {
				base := at("chapters.%d.lessons.%d", chi, li)
				if seenLessons[l.Slug] {
					issues = append(issues, httpx.Issue{Path: base + ".slug", Code: "duplicate_slug", Message: "Duplicate lesson slug."})
				}
				seenLessons[l.Slug] = true
				where[l.Slug] = [2]string{file.Name, base + ".sections"}
				sections, err := prepareSections(im.blocks, media, l.Slug, l.Sections, base+".sections", documents.LessonSectionUUID, uuids, &issues)
				if err != nil {
					return nil, err
				}
				if sections == nil {
					continue
				}
				arch, found, err := im.prepareArchitecture(l, sections, courseLessons, base+".architecture")
				if err != nil {
					return nil, err
				}
				issues = append(issues, found...)
				lessons = append(lessons, preparedLesson{file: l, sections: sections, architecture: arch})
			}
			prepared.chapters = append(prepared.chapters, lessons)
		}
		out[ci] = prepared
		problems = append(problems, file.Locate(issues)...)
	}
	// A pinned UUID that already names a section of another lesson.
	if len(uuids) > 0 {
		owners, err := q.LessonSectionOwners(ctx, keys(uuids))
		if err != nil {
			return nil, err
		}
		for _, o := range owners {
			if o.Slug != uuids[o.Uuid] {
				w := where[uuids[o.Uuid]]
				problems = append(problems, yamlx.Problem{File: w[0], Path: w[1], Code: "uuid_taken",
					Message: fmt.Sprintf("Section UUID %s belongs to lesson %s.", o.Uuid, o.Slug)})
			}
		}
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return out, nil
}

// prepareArchitecture: sub-nodes name sections by key or UUID, and may link only to other lessons
// of the same course file.
func (im *Importer) prepareArchitecture(l lessonFile, sections []preparedSection, courseLessons []string, base string) (map[string]any, []httpx.Issue, error) {
	raw, ok := l.Architecture.(map[string]any)
	if l.Architecture == nil {
		return nil, nil, nil
	}
	var issues []httpx.Issue
	if ok {
		nodes, _ := raw["nodes"].([]any)
		for i, n := range nodes {
			node, ok := n.(map[string]any)
			if !ok {
				continue
			}
			if s, ok := node["section"].(string); ok {
				if _, err := uuid.Parse(s); err != nil {
					node["section"] = documents.LessonSectionUUID(l.Slug, s)
				}
			}
			if link, ok := node["lesson"].(string); ok && (link == l.Slug || !slices.Contains(courseLessons, link)) {
				issues = append(issues, httpx.Issue{Path: at("%s.nodes.%d.lesson", base, i), Code: "link_outside",
					Message: "Link to another lesson of this course, not " + link + "."})
			}
		}
	}
	ids := make([]string, len(sections))
	for i, s := range sections {
		ids[i] = s.UUID
	}
	clean, found, err := im.maps.Architecture(l.Architecture, ids, base)
	return clean, append(issues, found...), err
}

// mapWarnings lists unplaced, unconnected and problem-less lessons of courses with a map.
func mapWarnings(courses []preparedCourse) []string {
	var out []string
	for _, c := range courses {
		if c.graph == nil {
			continue
		}
		archs := map[string]map[string]any{}
		for _, ch := range c.chapters {
			for _, l := range ch {
				archs[l.file.Slug] = l.architecture
			}
		}
		for _, i := range coursemap.FindIssues(c.graph, lessonSlugsOf(c.file), archs) {
			out = append(out, fmt.Sprintf("%s: %s %s", c.file.Slug, i.Type, i.Lesson))
		}
	}
	return out
}

func (im *Importer) writeCourses(ctx context.Context, q *store.Queries, courses []preparedCourse, force bool, report *Report) error {
	report.Courses = len(courses)
	for _, c := range courses {
		if err := im.writeCourse(ctx, q, c, force, report); err != nil {
			return fmt.Errorf("course %s: %w", c.file.Slug, err)
		}
	}
	// Prerequisites once every course exists (a course may require one later in the import).
	ids, err := idsBySlug(q.CourseIDs(ctx))
	if err != nil {
		return err
	}
	for _, c := range courses {
		if slices.Contains(report.CoursesSkipped, c.file.Slug) {
			continue
		}
		id := ids[c.file.Slug]
		if err := q.DeleteCoursePrerequisites(ctx, id); err != nil {
			return err
		}
		for _, p := range uniq(c.file.Prerequisites) {
			if err := q.InsertCoursePrerequisite(ctx, store.InsertCoursePrerequisiteParams{CourseID: id, PrerequisiteCourseID: ids[p]}); err != nil {
				return err
			}
		}
	}
	return nil
}

// upsertCourse writes a course's row and its skills from the file.
func (im *Importer) upsertCourse(ctx context.Context, q *store.Queries, f courseFile, domains map[string]uint64, objectives []byte, published sql.NullTime) error {
	if err := q.UpsertCourse(ctx, store.UpsertCourseParams{
		DomainID: domains[f.Domain], Slug: f.Slug, Title: f.Title, Summary: f.Summary, Description: f.Description,
		Difficulty: uint8(f.Difficulty), Objectives: objectives, PublishedAt: published, //nolint:gosec // 1 to 3 (schema)
	}); err != nil {
		return err
	}
	courseID, err := q.CourseIDBySlug(ctx, f.Slug)
	if err != nil {
		return err
	}
	skills, err := idsBySlug(q.SkillIDs(ctx))
	if err != nil {
		return err
	}
	if err := q.DeleteCourseSkills(ctx, courseID); err != nil {
		return err
	}
	for _, s := range uniq(f.Skills) {
		if err := q.InsertCourseSkill(ctx, store.InsertCourseSkillParams{CourseID: courseID, SkillID: skills[s]}); err != nil {
			return err
		}
	}
	return nil
}

func (im *Importer) writeCourse(ctx context.Context, q *store.Queries, c preparedCourse, force bool, report *Report) error {
	f := c.file
	domains, err := idsBySlug(q.DomainIDs(ctx))
	if err != nil {
		return err
	}
	objectives, err := jsonOf(f.Objectives)
	if err != nil {
		return err
	}
	published, err := date(f.PublishedAt)
	if err != nil {
		return err
	}
	// A course written in the admin is the database's (D19): its metadata, skills and prerequisites stay.
	owner, err := q.CourseOwner(ctx, f.Slug)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if owned := err == nil && owner.Valid && !force; owned {
		report.CoursesSkipped = append(report.CoursesSkipped, f.Slug)
	} else if err := im.upsertCourse(ctx, q, f, domains, objectives, published); err != nil {
		return err
	}
	courseID, err := q.CourseIDBySlug(ctx, f.Slug)
	if err != nil {
		return err
	}
	for i, ch := range f.Chapters {
		if err := q.UpsertChapter(ctx, store.UpsertChapterParams{CourseID: courseID, Title: ch.Title, Position: uint16(i + 1)}); err != nil { //nolint:gosec // few chapters
			return err
		}
	}
	chapterRows, err := q.ChaptersOfCourse(ctx, courseID)
	if err != nil {
		return err
	}
	chapterIDs := make([]uint64, len(chapterRows))
	chapterAt := map[uint16]uint64{}
	for i, r := range chapterRows {
		chapterIDs[i], chapterAt[r.Position] = r.ID, r.ID
	}

	fileSlugs := lessonSlugsOf(f)
	existingRows, err := q.LessonsBySlugs(ctx, fileSlugs)
	if err != nil {
		return err
	}
	existing := map[string]store.LessonsBySlugsRow{}
	for _, r := range existingRows {
		existing[r.Slug] = r
	}
	locked := func(r store.LessonsBySlugsRow, ok bool) bool {
		return ok && !force && (r.UpdatedBy.Valid || r.HasDraft)
	}
	// Pass 1: park every lesson this import writes, so pass 2 renumbers freely.
	var park []uint64
	for _, r := range existingRows {
		if !locked(r, true) {
			park = append(park, r.ID)
		}
	}
	if len(park) > 0 {
		if err := q.ParkLessons(ctx, park); err != nil {
			return err
		}
	}
	// Pass 2: lessons in file order.
	for ci, lessons := range c.chapters {
		chapterID := chapterAt[uint16(ci+1)] //nolint:gosec // few chapters
		for li, l := range lessons {
			current, ok := existing[l.file.Slug]
			if locked(current, ok) {
				report.Skipped = append(report.Skipped, l.file.Slug)
				continue
			}
			if err := writeLesson(ctx, q, chapterID, li+1, l, current, ok, f.PublishedAt); err != nil {
				return fmt.Errorf("lesson %s: %w", l.file.Slug, err)
			}
			if ok && current.HasDraft { // only reached with --force: the admin's open working copy is stale now
				if err := q.BumpLessonDraft(ctx, current.ID); err != nil {
					return err
				}
			}
			report.LessonsWritten++
		}
	}
	// Lessons that left the file: archive seed-owned ones (progress and roadmaps point at them).
	removed, err := q.RemovedLessons(ctx, store.RemovedLessonsParams{Chapters: chapterIDs, Slugs: nonEmpty(fileSlugs)})
	if err != nil {
		return err
	}
	for _, r := range removed {
		if err := q.ArchiveLesson(ctx, r.ID); err != nil {
			return err
		}
		report.Archived = append(report.Archived, r.Slug)
	}
	return writeGraph(ctx, q, courseID, f.Slug, c.graph, force, report)
}

func writeLesson(ctx context.Context, q *store.Queries, chapterID uint64, wanted int, l preparedLesson, current store.LessonsBySlugsRow, exists bool, coursePublished string) error {
	var selfID uint64
	if exists {
		selfID = current.ID
	}
	position, err := freePosition(ctx, q, chapterID, wanted, selfID)
	if err != nil {
		return err
	}
	published := current.PublishedAt
	if !exists || !published.Valid {
		if published, err = date(coursePublished); err != nil {
			return err
		}
	}
	objectives, err := jsonOf(l.file.Objectives)
	if err != nil {
		return err
	}
	takeaways, err := jsonOf(l.file.Takeaways)
	if err != nil {
		return err
	}
	resources := l.file.Resources
	if resources == nil {
		resources = []resource{}
	}
	resourcesJSON, err := jsonOf(resources)
	if err != nil {
		return err
	}
	var lessonID uint64
	if exists {
		lessonID = current.ID
		err = q.UpdateLesson(ctx, store.UpdateLessonParams{
			CourseChapterID: chapterID, Title: l.file.Title, Summary: l.file.Summary, Objectives: objectives, KeyTakeaways: takeaways,
			Resources: resourcesJSON, EstimatedMinutes: uint16(l.file.Minutes), Position: uint16(position), PublishedAt: published, ID: lessonID, //nolint:gosec // bounded by the schema
		})
	} else {
		var id int64
		id, err = q.InsertLesson(ctx, store.InsertLessonParams{
			CourseChapterID: chapterID, Slug: l.file.Slug, Title: l.file.Title, Summary: l.file.Summary, Objectives: objectives, KeyTakeaways: takeaways,
			Resources: resourcesJSON, EstimatedMinutes: uint16(l.file.Minutes), Position: uint16(position), PublishedAt: published, //nolint:gosec // bounded by the schema
		})
		lessonID = uint64(id) //nolint:gosec // auto-increment ids are positive
	}
	if err != nil {
		return err
	}
	rows := make([]documents.SectionRow, len(l.sections))
	for i, s := range l.sections {
		rows[i] = documents.SectionRow{UUID: s.UUID, Type: s.Type, Heading: s.Heading, HeadingLevel: s.HeadingLevel, Payload: s.Payload, Sources: s.Sources}
	}
	if err := documents.WriteLessonSections(ctx, q, lessonID, rows, !exists); err != nil {
		return err
	}
	if l.architecture == nil {
		return q.DeleteArchitecture(ctx, lessonID)
	}
	arch, err := jsonOf(l.architecture)
	if err != nil {
		return err
	}
	return q.UpsertArchitecture(ctx, store.UpsertArchitectureParams{LessonID: lessonID, Architecture: arch})
}

// freePosition is the wanted position, unless a lesson this import does not own holds it; then
// the end of the chapter.
func freePosition(ctx context.Context, q *store.Queries, chapterID uint64, wanted int, selfID uint64) (int, error) {
	taken, err := q.LessonPositionTaken(ctx, store.LessonPositionTakenParams{CourseChapterID: chapterID, Position: uint16(wanted), ID: selfID}) //nolint:gosec // few lessons
	if err != nil || !taken {
		return wanted, err
	}
	maxPos, err := q.MaxLessonPosition(ctx, chapterID)
	return int(maxPos) + 1, err
}

// writeGraph writes the file's map, unless an admin saved this course's map since (D58).
func writeGraph(ctx context.Context, q *store.Queries, courseID uint64, slug string, graph map[string]any, force bool, report *Report) error {
	current, err := q.CourseGraph(ctx, courseID)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if exists && current.UpdatedBy.Valid && !force {
		report.GraphsSkipped = append(report.GraphsSkipped, slug)
		return nil
	}
	if graph == nil {
		if exists {
			return q.DeleteCourseGraph(ctx, courseID)
		}
		return nil
	}
	data, err := jsonOf(graph)
	if err != nil {
		return err
	}
	if exists && sameJSON(current.Graph, data) {
		return nil
	}
	lock := uint32(1)
	if exists {
		lock = current.LockVersion + 1
	}
	return q.UpsertCourseGraph(ctx, store.UpsertCourseGraphParams{CourseID: courseID, Graph: data, LockVersion: lock})
}

// sameJSON compares two JSON documents by value (MySQL reorders object keys).
func sameJSON(a, b []byte) bool {
	var x, y any
	da, db := json.NewDecoder(bytes.NewReader(a)), json.NewDecoder(bytes.NewReader(b))
	da.UseNumber()
	db.UseNumber()
	if da.Decode(&x) != nil || db.Decode(&y) != nil {
		return false
	}
	return reflect.DeepEqual(normalizeNumbers(x), normalizeNumbers(y))
}

func normalizeNumbers(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			x[k] = normalizeNumbers(val)
		}
	case []any:
		for i, val := range x {
			x[i] = normalizeNumbers(val)
		}
	case json.Number:
		f, _ := x.Float64()
		return f
	}
	return v
}

// catalogKeys are the domains, skills and courses already in the database.
func catalogKeys(ctx context.Context, q *store.Queries) (domains, skills, courses map[string]bool, err error) {
	d, err := idsBySlug(q.DomainIDs(ctx))
	if err != nil {
		return nil, nil, nil, err
	}
	s, err := idsBySlug(q.SkillIDs(ctx))
	if err != nil {
		return nil, nil, nil, err
	}
	c, err := idsBySlug(q.CourseIDs(ctx))
	if err != nil {
		return nil, nil, nil, err
	}
	set := func(m map[string]uint64) map[string]bool {
		out := map[string]bool{}
		for k := range m {
			out[k] = true
		}
		return out
	}
	return set(d), set(s), set(c), nil
}

// idsBySlug turns the rows of an "id, slug" query into a map.
func idsBySlug[T interface {
	~struct {
		ID   uint64
		Slug string
	}
}](rows []T, err error) (map[string]uint64, error) {
	if err != nil {
		return nil, err
	}
	out := make(map[string]uint64, len(rows))
	for _, r := range rows {
		row := struct {
			ID   uint64
			Slug string
		}(r)
		out[row.Slug] = row.ID
	}
	return out, nil
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func uniq(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
