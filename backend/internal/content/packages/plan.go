package packages

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// DocPlan is one document a package changes, planned: the editor-shaped input that produces its
// new working copy, and what the import writes and audits.
type DocPlan struct {
	Type, Slug string
	ID         uint64 // 0 for a new document until it is created
	IsNew      bool
	ChapterID  uint64
	Title      string
	Lock       uint32 // the working copy's lock version now (0: no draft)
	Input      map[string]any
	Unchanged  bool
	After      string // fingerprint of the new working copy

	ChapterTitle             string // a lesson's chapter, by title: the chapter a course package creates has no id until the import
	Added, Replaced, Removed int
	Lab                      map[string]any // the planned definition of a lab
}

// job is one document of a package: the same whatever the kind that carries it (a course package
// of 11c plans one job per lesson).
type job struct {
	typ        string
	slug       any
	slugAt     string
	doc        map[string]any
	docAt      string
	ops        []any
	opsAt      string
	course     any
	courseAt   string
	chapter    any
	chapterAt  string
	baseFinger any
}

func (s *Service) planDocumentKind(ctx context.Context, run *Run, typ string) error {
	env := run.Env
	j := job{typ: typ, courseAt: "target.course", chapterAt: "target.chapter", baseFinger: env.Base[typ+"_fingerprint"]}
	j.course, j.chapter = env.Target["course"], env.Target["chapter"]
	if env.Document != nil {
		j.doc, j.docAt, j.slugAt, j.slug = env.Document, "document", "document.slug", env.Document["slug"]
	} else {
		j.ops, j.opsAt, j.slugAt, j.slug = env.Operations, "operations", "target."+typ, env.Target[typ]
	}
	return s.planJob(ctx, run, j)
}

// entry is one section of the document being built.
type entry struct {
	uuid     string
	key      string
	section  map[string]any
	origin   string // the package path it came from; "" for a section the package leaves alone
	explicit bool   // the package gave its key
}

func (s *Service) planJob(ctx context.Context, run *Run, j job) error {
	rep, q := run.Report, run.Q
	wf := s.auth.Lessons()
	fields := lessonFields
	docFields := LessonDocumentFields
	if j.typ == "post" {
		wf, fields, docFields = s.auth.Posts(), postFields, PostDocumentFields
	}

	slug, _ := j.slug.(string)
	if strings.TrimSpace(slug) == "" {
		code, lead, found := "type", "", documents.Describe(j.slug)
		if j.slug == nil {
			code, lead, found = "required", "This field is required.", "no slug"
		}
		rep.add(documents.Mismatch(j.slugAt, code, lead, "the slug of the "+j.typ+" (lowercase letters, digits and single hyphens)", found, "osi-model-in-practice"))
		return nil
	}

	// What exists.
	doc, chapterID, exists, meta, err := s.find(ctx, q, j.typ, slug)
	if err != nil {
		return err
	}
	var cur authoring.Snapshot
	var lock uint32
	var hasDraft bool
	var chapterTitle, courseSlug string
	var courseID uint64
	if exists {
		if run.Lock {
			if doc, err = wf.Repo.Lock(ctx, q, doc.ID); err != nil {
				return err
			}
		}
		if cur, lock, hasDraft, err = wf.Current(ctx, q, doc); err != nil {
			return err
		}
		if j.typ == "lesson" {
			ch, err := q.ChapterWithCourse(ctx, chapterID)
			if err != nil {
				return err
			}
			chapterTitle, courseSlug, courseID = ch.Title, ch.CourseSlug, ch.CourseID
			if c, ok := j.course.(string); ok && c != courseSlug {
				rep.add(documents.Mismatch(j.slugAt, "slug_other_course", "This slug belongs to a lesson of another course.", "a lesson of the course "+c, fmt.Sprintf("the lesson %q of the course %q", slug, courseSlug), nil))
				return nil
			}
			if j.chapter != nil {
				refs, err := s.chapterRefs(ctx, run, courseID)
				if err != nil {
					return err
				}
				if found, ok, _ := chapterOf(refs, j.chapter); ok && found.Title != chapterTitle {
					rep.warn(j.chapterAt, "chapter_ignored", fmt.Sprintf("The lesson already exists in the chapter %q; a package does not move lessons, so the chapter is ignored.", chapterTitle))
				}
			}
		}
	} else {
		if j.ops != nil {
			rep.add(documents.Mismatch(j.slugAt, "unknown_"+j.typ, "No "+j.typ+" has this slug. To add a new one, send a \""+j.typ+"\" package.", "the slug of an existing "+j.typ, documents.Describe(slug), nil))
			return nil
		}
		if j.typ == "lesson" {
			var ok bool
			if chapterID, chapterTitle, courseID, ok, err = s.newLessonHome(ctx, run, j); err != nil || !ok {
				return err
			}
			cur = authoring.Snapshot{"chapter_id": float64(chapterID), "slug": slug, "title": "", "summary": "", "estimated_minutes": float64(10),
				"objectives": []any{}, "key_takeaways": []any{}, "resources": []any{}, "sections": []any{}, "architecture": nil}
		} else {
			cur = authoring.Snapshot{"slug": slug, "title": "", "summary": "", "cover": nil, "tags": []any{}, "estimated_minutes": float64(1), "sections": []any{}}
		}
	}

	currentSections, _ := cur["sections"].([]any)
	before := ""
	if exists {
		before = Fingerprint(currentSections)
	}
	stale := false
	if fp, ok := j.baseFinger.(string); ok && exists && fp != before {
		stale = true
		rep.warn("base", "stale_base", fmt.Sprintf("This content was written against an older version of %q: it changed since the overview or export the package was based on. Check the preview carefully.", slug))
	}

	// The working list of sections.
	known := map[string]bool{}
	if exists {
		var live []string
		if j.typ == "lesson" {
			live, err = q.LessonSectionUUIDs(ctx, doc.ID)
		} else {
			live, err = q.PostSectionUUIDsOf(ctx, doc.ID)
		}
		if err != nil {
			return err
		}
		for _, u := range live {
			known[u] = true
		}
	}
	keyInputs := make([]documents.KeyInput, len(currentSections))
	for i, sec := range currentSections {
		m, _ := sec.(map[string]any)
		h, _ := m["heading"].(string)
		in := documents.KeyInput{Type: stringOf(m["type"])}
		if h != "" {
			in.Heading = &h
		}
		keyInputs[i] = in
	}
	keys := documents.SectionKeys(keyInputs)
	entries := make([]entry, len(currentSections))
	for i, sec := range currentSections {
		m, _ := sec.(map[string]any)
		u := stringOf(m["uuid"])
		known[u] = true
		entries[i] = entry{uuid: u, key: keys[i], section: m}
	}
	issuesBefore := len(rep.all)
	p := &sectionPlan{s: s, rep: rep, typ: j.typ, slug: slug, stale: stale, known: known, removedBy: map[string]string{}}
	if j.doc != nil {
		rep.add(closed(j.doc, j.docAt, docFields, "a "+j.typ+" document")...)
		entries = p.whole(j.doc["sections"], j.docAt+".sections", entries)
	} else {
		for i, op := range j.ops {
			entries = p.operation(op, fmt.Sprintf("%s.%d", j.opsAt, i), entries)
		}
	}

	// A section that failed is left out of `entries`; checking the remains would only add errors that
	// follow from the first ("cannot be removed", missing items), so those checks wait for a clean pass.
	sectionsFailed := len(rep.all) > issuesBefore

	input := authoring.ToInput(cur)
	if j.doc != nil {
		for _, f := range fields {
			if v, ok := j.doc[f[0]]; ok {
				input[f[1]] = v
			}
		}
		if ref, ok := isReference(j.doc["cover"]); ok && j.typ == "post" {
			input["cover"] = run.Media.resolveOr(ref, j.docAt+".cover", rep)
		}
	}
	if j.typ == "lesson" {
		input["chapter_id"] = float64(chapterID) // 0: a chapter this package creates (the import writes its id)
	}
	byKey := map[string]string{}
	for _, e := range entries {
		byKey[e.key] = e.uuid
	}
	if j.typ == "lesson" && j.doc != nil {
		if a, ok := j.doc["architecture"]; ok {
			input["architecture"] = architectureByKey(a, byKey)
		}
	}
	sections := make([]any, len(entries))
	for i, e := range entries {
		sections[i] = map[string]any{"id": e.uuid, "type": e.section["type"], "heading": e.section["heading"], "heading_level": e.section["heading_level"], "payload": run.Media.payload(e, rep), "sources": e.section["sources"]}
	}
	input["sections"] = sections

	if exists && j.typ == "lesson" && !sectionsFailed {
		if err := s.refuseReferenced(ctx, q, rep, doc.ID, currentSections, entries, p.removedBy, j.docAt+".sections"); err != nil {
			return err
		}
	}

	vdoc := doc
	var snapshot map[string]any
	var found []httpx.Issue
	if !sectionsFailed {
		var err error
		vctx := run.Media.context(ctx)
		if j.typ == "lesson" && chapterID == 0 {
			vctx = authoring.WithNewChapter(vctx, courseID)
		}
		snapshot, found, err = wf.Copy.Validate(vctx, q, vdoc, input)
		if err != nil {
			return err
		}
	}
	if len(found) > 0 {
		for _, is := range documents.Enrich(input, found, nil) {
			is.Path = packagePath(is.Path, entries, j, fields)
			rep.add(is)
		}
	}

	title, _ := input["title"].(string)
	if snapshot != nil {
		title, _ = snapshot["title"].(string)
	}
	dr := DocReport{Type: j.typ, Slug: slug, Title: title, IsNew: !exists, LockVersion: lock, Changes: []Change{}}
	if exists {
		id := doc.ID
		dr.ID = &id
		dr.Fingerprint = &before
	}
	if j.typ == "lesson" {
		dr.Chapter = map[string]any{"id": chapterID, "title": chapterTitle}
	}
	dp := &DocPlan{Type: j.typ, Slug: slug, ID: doc.ID, IsNew: !exists, ChapterID: chapterID, ChapterTitle: chapterTitle, Title: title, Lock: lock, Input: input}
	if snapshot != nil {
		dp.After = Fingerprint(snapshot["sections"].([]any))
		dr.Changes = p.changes(currentSections, snapshot, entries, dp)
		if exists {
			c := authoring.Compare(cur, snapshot)
			dp.Unchanged = len(c.Fields) == 0 && c.Sections == (authoring.SectionChanges{})
		}
		s.warnSections(rep, entries, snapshot)
		rep.BrokenBlocks = append(rep.BrokenBlocks, brokenBlocks(j, slug, input, snapshot, entries, fields)...)
	}
	if !exists && j.typ == "lesson" {
		rep.warn(j.slugAt, "new_lesson", "A new lesson joins no roadmap topic (D62): learners reach it from the course page only, until a topic lists it.")
		if _, hasGraph := run.Env.Extra["graph"]; !hasGraph { // a package that brings the map places its lessons itself
			if _, err := q.CourseGraph(ctx, courseID); err == nil {
				rep.warn(j.slugAt, "new_lesson_map", "The course has a course map; place the new lesson on it and connect it after publishing.")
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
	}
	if exists && hasDraft {
		rep.warn(j.slugAt, "has_draft", fmt.Sprintf("The %s has unpublished changes; the package is applied on top of that draft.", j.typ))
	} else if exists && !meta.created.Valid && !meta.updated.Valid {
		rep.warn(j.slugAt, "content_file", fmt.Sprintf("This %s comes from a content file. Once the package is imported the database owns it, and content:import skips it unless forced (D19).", j.typ))
	}
	rep.Documents = append(rep.Documents, dr)
	run.Docs = append(run.Docs, dp)
	return nil
}

type rowMeta struct{ created, updated sql.NullInt64 }

func (s *Service) find(ctx context.Context, q *store.Queries, typ, slug string) (doc authoring.Doc, chapter uint64, exists bool, meta rowMeta, err error) {
	if typ == "lesson" {
		r, err := q.LessonBySlug(ctx, slug)
		if errors.Is(err, sql.ErrNoRows) {
			return doc, 0, false, meta, nil
		}
		return authoring.Doc{ID: r.ID, Slug: r.Slug, Status: string(r.Status), Published: r.PublishedAt.Valid}, r.CourseChapterID, err == nil, rowMeta{r.CreatedBy, r.UpdatedBy}, err
	}
	r, err := q.PostBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return doc, 0, false, meta, nil
	}
	return authoring.Doc{ID: r.ID, Slug: r.Slug, Status: r.Status, Published: r.PublishedAt.Valid}, 0, err == nil, rowMeta{r.CreatedBy, r.UpdatedBy}, err
}

// chapterOf finds a chapter among the course's by exact title or 1-based position. It also returns
// every chapter title, for messages.
func chapterOf(refs []chapterRef, ref any) (found chapterRef, ok bool, titles []string) {
	for i, c := range refs {
		titles = append(titles, fmt.Sprintf("%d = %q", i+1, c.Title))
		match := false
		switch v := ref.(type) {
		case string:
			match = v == c.Title
		case float64:
			match = v == float64(i+1)
		}
		if match && !ok {
			found, ok = c, true
		}
	}
	return found, ok, titles
}

// newLessonHome resolves the course and chapter a new lesson goes into: ok is false after issues. A
// chapter the package creates, or a course it creates, has id 0 until the import.
func (s *Service) newLessonHome(ctx context.Context, run *Run, j job) (chapterID uint64, title string, courseID uint64, ok bool, err error) {
	rep, q := run.Report, run.Q
	course, _ := j.course.(string)
	if course == "" {
		code, lead, found := "type", "", documents.Describe(j.course)
		if j.course == nil {
			code, lead, found = "required", "A new lesson needs the course it belongs to.", "no course"
		}
		rep.add(documents.Mismatch(j.courseAt, code, lead, "the slug of an existing course", found, "networking-fundamentals"))
		return 0, "", 0, false, nil
	}
	courseID, err = q.CourseIDBySlug(ctx, course)
	if errors.Is(err, sql.ErrNoRows) {
		if cp := run.Course; cp != nil && cp.Create && cp.Slug == course {
			err = nil // the course this package creates
		} else {
			rep.add(documents.Mismatch(j.courseAt, "unknown_course", "No course has this slug. A course package creates it when it carries a `course` object.", "the slug of an existing course", documents.Describe(course), nil))
			return 0, "", 0, false, nil
		}
	}
	if err != nil {
		return 0, "", 0, false, err
	}
	refs, err := s.chapterRefs(ctx, run, courseID)
	if err != nil {
		return 0, "", 0, false, err
	}
	found, hit, titles := chapterOf(refs, j.chapter)
	if !hit {
		code, lead, got := "unknown_chapter", "A new lesson needs one of the course's chapters.", documents.Describe(j.chapter)
		if j.chapter == nil {
			code, got = "required", "no chapter"
		}
		rep.add(documents.Mismatch(j.chapterAt, code, lead, "a chapter of "+course+" by exact title or number: "+strings.Join(titles, ", "), got, nil))
		return 0, "", 0, false, nil
	}
	return found.ID, found.Title, courseID, true, nil
}

// ---- sections ----

type sectionPlan struct {
	s         *Service
	rep       *Report
	typ, slug string
	stale     bool
	known     map[string]bool
	removedBy map[string]string // uuid -> the package path that removed it
}

func (p *sectionPlan) sectionExample() any {
	return map[string]any{"key": "devices-by-layer", "type": "prose", "heading": "Devices by layer", "payload": map[string]any{"text": "Some text."}}
}

// shape checks a section object: closed fields, and no uuid inside an operation.
func (p *sectionPlan) shape(v any, path string, inOperation bool) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		p.rep.add(documents.Mismatch(path, "type", "", "a section object {key, type, heading, payload, sources}", documents.Describe(v), p.sectionExample()))
		return nil, false
	}
	allowed := SectionFields
	if inOperation {
		allowed = slices.DeleteFunc(slices.Clone(SectionFields), func(f string) bool { return f == "uuid" })
		if _, has := m["uuid"]; has {
			p.rep.add(documents.Mismatch(path+".uuid", "section_uuid", "A section inside an operation never has a uuid: the operation's own uuid names the section it changes, and a new section gets its uuid from the platform.", "no uuid in the section", documents.Describe(m["uuid"]), nil))
		}
	}
	good := true
	for _, is := range closed(m, path, allowed, "a section") {
		if is.Path == path+".uuid" && inOperation {
			continue
		}
		p.rep.add(is)
		good = false
	}
	return m, good
}

// whole matches a whole document's sections to the existing ones.
func (p *sectionPlan) whole(raw any, path string, existing []entry) []entry {
	list, ok := raw.([]any)
	if !ok {
		code, lead, found := "type", "", documents.Describe(raw)
		if raw == nil {
			code, lead, found = "required", "This field is required.", "no sections field"
		}
		p.rep.add(documents.Mismatch(path, code, lead, "a list of sections, in order", found, []any{p.sectionExample()}))
		return existing
	}
	var out []entry
	used := map[int]bool{}
	for i, item := range list {
		at := fmt.Sprintf("%s.%d", path, i)
		sec, good := p.shape(item, at, false)
		if sec == nil || !good {
			continue
		}
		idx, ok := p.locate(sec, at, existing, false)
		if !ok {
			continue
		}
		if idx >= 0 && used[idx] {
			p.rep.add(documents.Mismatch(at, "duplicate_section", "Two sections of this package name the same existing section.", "each existing section named at most once", "the section "+existing[idx].key+" named again", nil))
			continue
		}
		replacing := ""
		if idx >= 0 {
			replacing = existing[idx].key
		}
		key, explicit, ok := p.newKey(sec, at, out, replacing)
		if !ok {
			continue
		}
		e := entry{key: key, section: sec, origin: at, explicit: explicit}
		if idx >= 0 {
			used[idx] = true
			e.uuid = existing[idx].uuid
		} else {
			e.uuid = p.freshUUID(key, existing, out, sec["uuid"])
		}
		out = append(out, e)
	}
	for i, e := range existing {
		if !used[i] {
			p.removedBy[e.uuid] = path
		}
	}
	return out
}

func (p *sectionPlan) operation(raw any, at string, entries []entry) []entry {
	op, ok := raw.(map[string]any)
	if !ok {
		p.rep.add(documents.Mismatch(at, "type", "", "an operation object such as {\"op\": \"append\", \"section\": {...}}", documents.Describe(raw), map[string]any{"op": "append", "section": p.sectionExample()}))
		return entries
	}
	name, _ := op["op"].(string)
	if !slices.Contains(Operations, name) {
		code, lead := "enum", ""
		if _, has := op["op"]; !has {
			code, lead = "required", "This field is required."
		}
		found := documents.Describe(op["op"])
		if _, has := op["op"]; !has {
			found = "no op field (this object has: " + strings.Join(sortedKeys(op), ", ") + ")"
		}
		p.rep.add(documents.Mismatch(at+".op", code, lead, "one of: "+strings.Join(Operations, ", "), found, nil))
		return entries
	}
	allowed := []string{"op", "uuid", "key", "section"}
	switch name {
	case "append":
		allowed = []string{"op", "section"}
	case "remove":
		allowed = []string{"op", "uuid", "key"}
	}
	for _, is := range closed(op, at, allowed, "a \""+name+"\" operation") {
		p.rep.add(is)
	}
	idx := -1
	if name != "append" {
		var ok bool
		if idx, ok = p.locate(op, at, entries, true); !ok {
			return entries
		}
	}
	if name == "remove" {
		p.removedBy[entries[idx].uuid] = at
		return slices.Delete(slices.Clone(entries), idx, idx+1)
	}
	if _, has := op["section"]; !has {
		p.rep.add(documents.Mismatch(at+".section", "required", "This field is required.", "the section "+name+" works with: {key, type, heading, payload, sources}", "no section field", p.sectionExample()))
		return entries
	}
	sec, good := p.shape(op["section"], at+".section", true)
	if sec == nil || !good {
		return entries
	}
	if name == "replace" {
		others := slices.Delete(slices.Clone(entries), idx, idx+1)
		key, explicit, ok := p.newKey(sec, at+".section", others, entries[idx].key)
		if !ok {
			return entries
		}
		out := slices.Clone(entries)
		out[idx] = entry{uuid: entries[idx].uuid, key: key, section: sec, origin: at + ".section", explicit: explicit}
		return out
	}
	key, explicit, ok := p.newKey(sec, at+".section", entries, "")
	if !ok {
		return entries
	}
	e := entry{uuid: p.freshUUID(key, entries, nil, nil), key: key, section: sec, origin: at + ".section", explicit: explicit}
	pos := len(entries)
	switch name {
	case "insert_after":
		pos = idx + 1
	case "insert_before":
		pos = idx
	}
	return slices.Insert(slices.Clone(entries), pos, e)
}

// locate finds the existing section an operation or a document section names by key, uuid or both:
// its index, -1 when none is named or (for a document section) it is new, and false after an issue.
func (p *sectionPlan) locate(item map[string]any, at string, entries []entry, required bool) (int, bool) {
	key, hasKey := item["key"].(string)
	rawUUID, hasUUID := item["uuid"]
	byUUID, byKey := -1, -1
	if hasUUID && rawUUID != nil {
		u, isString := rawUUID.(string)
		if _, err := uuid.Parse(u); !isString || err != nil {
			p.rep.add(documents.Mismatch(at+".uuid", "format", "", "a section uuid copied from the overview or an export", documents.Describe(rawUUID), nil))
			return -1, false
		}
		u = strings.ToLower(u)
		for i, e := range entries {
			if e.uuid == u {
				byUUID = i
			}
		}
		if byUUID < 0 && (required || !p.known[u]) {
			p.rep.add(documents.Mismatch(at+".uuid", "unknown_uuid", "No section of this document has this uuid. A package never invents uuids: leave it out for a new section.", "the uuid of a section of this document: "+listEntries(entries), documents.Describe(u), nil))
			return -1, false
		}
	}
	if hasKey {
		for i, e := range entries {
			if e.key == key {
				byKey = i
			}
		}
	}
	switch {
	case byUUID >= 0:
		if byKey >= 0 && byKey != byUUID && required {
			p.rep.add(documents.Mismatch(at, "key_uuid_mismatch", "The key and the uuid name two different sections.", "the key and uuid from the same section of the overview", fmt.Sprintf("key %q (the section with uuid %s) and uuid %s (the section with key %q)", key, entries[byKey].uuid, entries[byUUID].uuid, entries[byUUID].key), nil))
			return -1, false
		}
		return byUUID, true
	case byKey >= 0:
		return byKey, true
	case !required:
		return -1, true
	}
	if !hasKey {
		p.rep.add(documents.Mismatch(at, "required", "This operation must name a section.", `"uuid" (or "key") of an existing section: `+listEntries(entries), "neither a uuid nor a key", nil))
		return -1, false
	}
	lead := "No section has this key."
	if p.stale {
		lead += " The document changed since the overview or export this package is based on, so a heading may have been renamed: name the section by its uuid, or export a new overview."
	} else {
		lead += " Keys are not guessed from headings: use one from the overview or an export exactly."
	}
	p.rep.add(documents.Mismatch(at+".key", "unknown_key", lead, "one of the keys: "+listEntries(entries), documents.Describe(key), nil))
	return -1, false
}

func listEntries(entries []entry) string {
	var parts []string
	for i, e := range entries {
		if i == 20 {
			parts = append(parts, fmt.Sprintf("and %d more", len(entries)-20))
			break
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", e.key, e.uuid))
	}
	if len(parts) == 0 {
		return "none: the document has no sections"
	}
	return strings.Join(parts, ", ")
}

// newKey is a section's key: its own (checked), else the one it replaces, else made from its heading.
func (p *sectionPlan) newKey(sec map[string]any, at string, others []entry, replacing string) (key string, explicit, ok bool) {
	taken := map[string]bool{}
	var names []string
	for _, e := range others {
		taken[e.key] = true
		names = append(names, e.key)
	}
	if raw, has := sec["key"]; has && raw != nil {
		k, isString := raw.(string)
		if !isString || len(k) > MaxKeyLength || !keyPattern(k) {
			p.rep.add(documents.Mismatch(at+".key", "pattern", "A key is the heading as a slug.", fmt.Sprintf("lowercase letters, digits and single hyphens, at most %d characters", MaxKeyLength), documents.Describe(raw), "devices-by-layer"))
			return "", false, false
		}
		if taken[k] && k != replacing {
			p.rep.add(documents.Mismatch(at+".key", "duplicate_key", "This key is already used in the document. Pick a new key, or use \"replace\" to change that section.", "a key not used by another section; used: "+strings.Join(names, ", "), documents.Describe(k), nil))
			return "", false, false
		}
		return k, true, true
	}
	if replacing != "" {
		return replacing, false, true
	}
	base := documents.Slug(stringOf(sec["heading"]))
	if base == "" {
		base = stringOf(sec["type"])
	}
	if base == "" {
		base = "section"
	}
	key = base
	for n := 2; taken[key]; n++ {
		key = fmt.Sprintf("%s-%d", base, n)
	}
	return key, false, true
}

func keyPattern(s string) bool {
	if s == "" || strings.HasPrefix(s, "-") || strings.HasSuffix(s, "-") || strings.Contains(s, "--") {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// freshUUID is the id a new section gets: derived from slug and key, unless taken in the document.
func (p *sectionPlan) freshUUID(key string, a, b []entry, named any) string {
	if n, ok := named.(string); ok && p.known[strings.ToLower(n)] {
		return strings.ToLower(n)
	}
	id := documents.LessonSectionUUID(p.slug, key)
	if p.typ == "post" {
		id = documents.PostSectionUUID(p.slug, key)
	}
	for _, e := range append(slices.Clone(a), b...) {
		if e.uuid == id {
			return uuid.NewString()
		}
	}
	return id
}

// architectureByKey lets architecture nodes name sections by key, as content files do.
func architectureByKey(a any, byKey map[string]string) any {
	m, ok := a.(map[string]any)
	if !ok {
		return a
	}
	nodes, _ := m["nodes"].([]any)
	for _, n := range nodes {
		node, _ := n.(map[string]any)
		if ref, ok := node["section"].(string); ok {
			if _, err := uuid.Parse(ref); err != nil {
				if id, found := byKey[ref]; found {
					node["section"] = id
				}
			}
		}
	}
	return a
}

// refuseReferenced is D30: a section an active exercise question teaches stays.
func (s *Service) refuseReferenced(ctx context.Context, q *store.Queries, rep *Report, lessonID uint64, current []any, entries []entry, removedBy map[string]string, wholeAt string) error {
	kept := map[string]bool{}
	for _, e := range entries {
		kept[e.uuid] = true
	}
	refs, err := q.ReferencedLessonSections(ctx, lessonID)
	if err != nil {
		return err
	}
	reported := map[string]bool{}
	for _, r := range refs {
		if kept[r.Uuid] || reported[r.Uuid] {
			continue
		}
		reported[r.Uuid] = true
		var qs []string
		heading := r.Uuid
		for _, o := range refs {
			if o.Uuid == r.Uuid {
				qs = append(qs, o.Key)
				if o.Heading.Valid {
					heading = o.Heading.String
				}
			}
		}
		at := removedBy[r.Uuid]
		if at == "" {
			at = wholeAt
		}
		rep.add(documents.Mismatch(at, "section_referenced", fmt.Sprintf("The section %q (uuid %s) teaches exercise questions (%s) and cannot be removed.", heading, r.Uuid, strings.Join(qs, ", ")),
			"that section kept, or the exercise changed first", "a package that removes it", nil))
	}
	return nil
}

// packagePath turns a path of the editor's request body into the place in the package.
func packagePath(path string, entries []entry, j job, fields [][2]string) string {
	parts := strings.Split(path, ".")
	prefix := j.docAt
	if prefix == "" {
		prefix = "current_document"
	}
	switch parts[0] {
	case "sections":
		if len(parts) >= 2 {
			var i int
			if _, err := fmt.Sscan(parts[1], &i); err == nil && i < len(entries) {
				rest := strings.Join(parts[2:], ".")
				if rest == "id" {
					rest = "uuid"
				}
				e := entries[i]
				base := e.origin
				if base == "" {
					base = "current_sections." + e.key
				}
				return join(base, rest)
			}
		}
		if j.docAt == "" && len(parts) == 1 {
			return "operations" // the sections a package leaves behind are too many: its operations did it
		}
		return join(prefix, path)
	case "chapter_id":
		return j.chapterAt
	}
	for _, f := range fields {
		if f[1] == parts[0] {
			parts[0] = f[0]
		}
	}
	return join(prefix, strings.Join(parts, "."))
}

// brokenBlocks lists the sections of a planned snapshot that are kept broken (D105), with their
// issues moved to package paths and enriched like any issue.
func brokenBlocks(j job, slug string, input map[string]any, snapshot authoring.Snapshot, entries []entry, fields [][2]string) []BrokenBlock {
	var out []BrokenBlock
	for i, row := range authoring.SnapshotSections(snapshot) {
		if len(row.Issues) == 0 || i >= len(entries) {
			continue
		}
		at := fmt.Sprintf("sections.%d", i)
		found := make([]httpx.Issue, len(row.Issues))
		for k, is := range row.Issues {
			is.Path = join(at, is.Path)
			found[k] = is
		}
		found = documents.Enrich(input, found, nil)
		for k := range found {
			found[k].Path = packagePath(found[k].Path, entries, j, fields)
		}
		out = append(out, BrokenBlock{Document: j.typ + ":" + slug, Index: i, Key: entries[i].key, Path: strings.TrimSuffix(packagePath(at, entries, j, fields), "."), Type: row.Type, Issues: found})
	}
	return out
}

// ---- results ----

// changes lists what happens to each section, and counts it for the audit entry.
func (p *sectionPlan) changes(current []any, snapshot authoring.Snapshot, entries []entry, dp *DocPlan) []Change {
	old := map[string]string{}
	oldKeys := map[string]string{}
	var inputs []documents.KeyInput
	for _, c := range current {
		m, _ := c.(map[string]any)
		h, _ := m["heading"].(string)
		in := documents.KeyInput{Type: stringOf(m["type"])}
		if h != "" {
			in.Heading = &h
		}
		inputs = append(inputs, in)
	}
	for i, c := range current {
		m, _ := c.(map[string]any)
		old[stringOf(m["uuid"])] = Fingerprint([]any{m})
		oldKeys[stringOf(m["uuid"])] = documents.SectionKeys(inputs)[i]
	}
	after, _ := snapshot["sections"].([]any)
	var out []Change
	for i, e := range entries {
		m, _ := after[i].(map[string]any)
		c := Change{Key: e.key, UUID: e.uuid, Type: strPtr(m["type"]), Heading: strPtr(m["heading"])}
		switch fp, existed := old[e.uuid]; {
		case !existed:
			c.Change = "added"
			dp.Added++
		case fp == Fingerprint([]any{m}):
			c.Change = "kept"
		default:
			c.Change = "replaced"
			dp.Replaced++
		}
		delete(old, e.uuid)
		out = append(out, c)
	}
	for _, c := range current {
		m, _ := c.(map[string]any)
		u := stringOf(m["uuid"])
		if _, gone := old[u]; gone {
			out = append(out, Change{Change: "removed", Key: oldKeys[u], UUID: u, Type: strPtr(m["type"]), Heading: strPtr(m["heading"])})
			dp.Removed++
		}
	}
	return out
}

func strPtr(v any) *string {
	if s, ok := v.(string); ok {
		return &s
	}
	return nil
}

// warnSections: facts without sources, plain http sources, keys that will read back differently.
func (s *Service) warnSections(rep *Report, entries []entry, snapshot authoring.Snapshot) {
	after, _ := snapshot["sections"].([]any)
	inputs := make([]documents.KeyInput, len(after))
	for i, a := range after {
		m, _ := a.(map[string]any)
		h, _ := m["heading"].(string)
		in := documents.KeyInput{Type: stringOf(m["type"])}
		if h != "" {
			in.Heading = &h
		}
		inputs[i] = in
	}
	derived := documents.SectionKeys(inputs)
	for i, e := range entries {
		if e.origin == "" {
			continue
		}
		m, _ := after[i].(map[string]any)
		if m["issues"] != nil {
			continue // a broken block is listed in broken_blocks; hints about its payload would only repeat that
		}
		typ := stringOf(m["type"])
		src, _ := m["sources"].([]any)
		if s.reg.StatesFacts(typ, m["payload"]) && len(src) == 0 {
			msg := "This " + typ + " block states facts but lists no sources."
			if note := s.reg.FactualNote(typ, m["payload"]); note != "" {
				msg += " " + note
			}
			rep.warn(e.origin, "no_sources", msg)
		}
		if pl, ok := m["payload"].(map[string]any); ok {
			for _, h := range s.reg.Hints(typ, pl) {
				rep.warn(e.origin+".payload."+h.Path, h.Code, h.Message)
			}
		}
		for j, x := range src {
			if sm, _ := x.(map[string]any); strings.HasPrefix(stringOf(sm["url"]), "http://") {
				rep.warn(fmt.Sprintf("%s.sources.%d.url", e.origin, j), "http_source", "This link is plain http; use https if the site supports it.")
			}
		}
		if e.explicit && e.key != derived[i] {
			rep.warn(e.origin+".key", "key_changes", fmt.Sprintf("Keys come from headings, so the next overview lists this section as %q, not %q. Its uuid stays the same.", derived[i], e.key))
		}
	}
}
