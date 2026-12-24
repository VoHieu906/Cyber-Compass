package packages

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/inline"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// Overview is what a chatbot reads before it writes for a course (ARCHITECTURE §6.9). It holds no
// answer key: exercise, assessment and lab tables are never read.
type Overview struct {
	Format        string            `json:"format"`
	FormatVersion int               `json:"format_version"`
	ExportedAt    string            `json:"exported_at"`
	Guide         string            `json:"guide"`
	Course        OverviewCourse    `json:"course"`
	Related       []OverviewRelated `json:"related_courses"`
	Map           *OverviewMap      `json:"map"`
	Chapters      []OverviewChapter `json:"chapters"`
	Terms         []OverviewTerm    `json:"terms"`
	BlockTypes    []string          `json:"block_types"`
}

type OverviewCourse struct {
	Slug          string   `json:"slug"`
	Title         string   `json:"title"`
	Domain        string   `json:"domain"`
	Difficulty    int      `json:"difficulty"`
	Summary       string   `json:"summary"`
	Objectives    []string `json:"objectives"`
	Skills        []string `json:"skills"`
	Prerequisites []Ref    `json:"prerequisites"`
}

type Ref struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type OverviewRelated struct {
	Slug    string   `json:"slug"`
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Lessons []string `json:"lessons"`
}

type OverviewMap struct {
	Problem   *string       `json:"problem"`
	Relations []MapRelation `json:"relations"`
}

type MapRelation struct {
	From string `json:"from"`
	Type string `json:"type"`
	To   string `json:"to"`
}

type OverviewChapter struct {
	Position int              `json:"position"`
	Title    string           `json:"title"`
	Lessons  []OverviewLesson `json:"lessons"`
}

type OverviewLesson struct {
	Slug             string            `json:"slug"`
	Title            string            `json:"title"`
	Status           string            `json:"status"`
	UnpublishedDraft bool              `json:"unpublished_draft"`
	Minutes          int               `json:"minutes"`
	Summary          string            `json:"summary"`
	Objectives       []OverviewObject  `json:"objectives"`
	Takeaways        []string          `json:"takeaways"`
	Fingerprint      string            `json:"fingerprint"`
	Sections         []OverviewSection `json:"sections"`
	BlocksUsed       []string          `json:"blocks_used"`
	BlocksUnused     []string          `json:"blocks_unused"`
	Architecture     *OverviewArch     `json:"architecture"`
}

type OverviewObject struct {
	Objective string   `json:"objective"`
	Hint      []string `json:"hint"`
}

type OverviewSection struct {
	Key         string   `json:"key"`
	UUID        string   `json:"uuid"`
	Type        string   `json:"type"`
	Heading     *string  `json:"heading"`
	Level       int      `json:"heading_level,omitempty"` // 0: a callout or a section without a heading has none
	Gist        string   `json:"gist"`
	StatesFacts bool     `json:"states_facts"`
	Sources     []string `json:"sources"`
}

type OverviewArch struct {
	Shape   *string        `json:"shape"`
	Problem *string        `json:"problem"`
	Nodes   []OverviewNode `json:"nodes"`
}

type OverviewNode struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	SectionKey  *string `json:"section_key"`
	SectionUUID *string `json:"section_uuid"`
	Lesson      *string `json:"lesson"`
}

type OverviewTerm struct {
	Term  string   `json:"term"`
	Where []string `json:"where"`
}

// Overview builds the overview of a course and audits `course.overview_exported`.
func (s *Service) Overview(ctx context.Context, actor, courseID uint64) (*Overview, error) {
	var o *Overview
	err := authoring.InTx(ctx, s.db, func(q *store.Queries, tx *sql.Tx) error {
		var err error
		if o, err = s.buildOverview(ctx, q, courseID); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, authoring.Entry{Actor: actor, Action: "course.overview_exported", SubjectType: "course", SubjectID: courseID})
	})
	return o, err
}

func strList(raw json.RawMessage) []string {
	var l []string
	if json.Unmarshal(raw, &l) != nil || l == nil {
		return []string{}
	}
	return l
}

func (s *Service) buildOverview(ctx context.Context, q *store.Queries, courseID uint64) (*Overview, error) {
	c, err := q.OverviewCourse(ctx, courseID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	skills, err := q.OverviewSkills(ctx, courseID)
	if err != nil {
		return nil, err
	}
	pre, err := q.OverviewPrerequisites(ctx, courseID)
	if err != nil {
		return nil, err
	}
	o := &Overview{Format: Format, FormatVersion: FormatVersion, ExportedAt: time.Now().UTC().Format("2006-01-02"), Guide: "AI_AUTHORING_GUIDE.md",
		Course:  OverviewCourse{Slug: c.Slug, Title: c.Title, Domain: c.Domain, Difficulty: int(c.Difficulty), Summary: c.Summary, Objectives: strList(c.Objectives), Skills: orEmpty(skills), Prerequisites: []Ref{}},
		Related: []OverviewRelated{}, Chapters: []OverviewChapter{}, Terms: []OverviewTerm{}, BlockTypes: s.reg.Keys()}
	for _, p := range pre {
		o.Course.Prerequisites = append(o.Course.Prerequisites, Ref{p.Slug, p.Title})
	}
	related, err := q.OverviewRelated(ctx, courseID)
	if err != nil {
		return nil, err
	}
	for _, r := range related {
		titles, err := q.OverviewRelatedLessons(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		o.Related = append(o.Related, OverviewRelated{Slug: r.Slug, Title: r.Title, Summary: r.Summary, Lessons: orEmpty(titles)})
	}
	if g, err := q.CourseGraph(ctx, courseID); err == nil {
		var graph map[string]any
		if json.Unmarshal(g.Graph, &graph) == nil {
			m := &OverviewMap{Relations: []MapRelation{}, Problem: strPtr(graph["problem"])}
			edges, _ := graph["edges"].([]any)
			for _, e := range edges {
				em, _ := e.(map[string]any)
				m.Relations = append(m.Relations, MapRelation{stringOf(em["from"]), stringOf(em["type"]), stringOf(em["to"])})
			}
			o.Map = m
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	chapters, err := q.OverviewChapters(ctx, courseID)
	if err != nil {
		return nil, err
	}
	lessons, err := q.OverviewLessons(ctx, courseID)
	if err != nil {
		return nil, err
	}
	terms := map[string]*OverviewTerm{}
	var termOrder []string
	for ci, ch := range chapters {
		oc := OverviewChapter{Position: ci + 1, Title: ch.Title, Lessons: []OverviewLesson{}}
		for _, l := range lessons {
			if l.CourseChapterID != ch.ID {
				continue
			}
			ol, err := s.overviewLesson(ctx, q, l.ID, string(l.Status), terms, &termOrder)
			if err != nil {
				return nil, err
			}
			oc.Lessons = append(oc.Lessons, *ol)
		}
		o.Chapters = append(o.Chapters, oc)
	}
	for _, id := range termOrder {
		t := terms[id]
		o.Terms = append(o.Terms, *t)
	}
	return o, nil
}

func orEmpty(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

func (s *Service) overviewLesson(ctx context.Context, q *store.Queries, id uint64, status string, terms map[string]*OverviewTerm, order *[]string) (*OverviewLesson, error) {
	wf := s.auth.Lessons()
	row, err := q.LessonByID(ctx, id)
	if err != nil {
		return nil, err
	}
	doc := authoring.Doc{ID: id, Slug: row.Slug, Status: status, Published: row.PublishedAt.Valid}
	cur, _, hasDraft, err := wf.Current(ctx, q, doc)
	if err != nil {
		return nil, err
	}
	live, err := wf.Copy.FromLive(ctx, q, doc)
	if err != nil {
		return nil, err
	}
	sections, _ := cur["sections"].([]any)
	keys := sectionKeys(sections)
	ol := &OverviewLesson{Slug: row.Slug, Title: stringOf(cur["title"]), Status: status, Summary: stringOf(cur["summary"]), Fingerprint: Fingerprint(sections),
		Takeaways: toStrings(cur["key_takeaways"]), Sections: []OverviewSection{}, Objectives: []OverviewObject{}}
	if m, ok := cur["estimated_minutes"].(float64); ok {
		ol.Minutes = int(m)
	}
	ol.UnpublishedDraft = status == "draft" || (hasDraft && differs(cur, live))
	keyOf := map[string]string{}
	var used []string
	var teaching []OverviewSection
	for i, sec := range sections {
		m, _ := sec.(map[string]any)
		typ := stringOf(m["type"])
		os := OverviewSection{Key: keys[i], UUID: stringOf(m["uuid"]), Type: typ, Heading: strPtr(m["heading"]), Gist: gist(m["payload"]),
			StatesFacts: s.reg.StatesFacts(typ, m["payload"]), Sources: []string{}}
		if os.Heading != nil && typ != "callout" {
			os.Level = documents.LevelOf(m["heading_level"])
		}
		srcs, _ := m["sources"].([]any)
		for _, x := range srcs {
			xm, _ := x.(map[string]any)
			os.Sources = append(os.Sources, stringOf(xm["label"]))
		}
		keyOf[os.UUID] = os.Key
		ol.Sections = append(ol.Sections, os)
		if os.StatesFacts {
			teaching = append(teaching, os)
		}
		if !contains(used, typ) {
			used = append(used, typ)
		}
		for _, term := range boldTerms(m["payload"]) {
			tid := pluralS.ReplaceAllStringFunc(strings.ToLower(term), func(m string) string { return m[:len(m)-1] })
			if terms[tid] == nil {
				terms[tid] = &OverviewTerm{Term: term}
				*order = append(*order, tid)
			}
			where := row.Slug + "#" + os.Key
			if !contains(terms[tid].Where, where) && len(terms[tid].Where) < 5 {
				terms[tid].Where = append(terms[tid].Where, where)
			}
		}
	}
	for _, o := range toStrings(cur["objectives"]) {
		ol.Objectives = append(ol.Objectives, OverviewObject{Objective: o, Hint: hint(o, ol.Title, teaching)})
	}
	ol.BlocksUsed = orEmpty(used)
	ol.BlocksUnused = []string{}
	for _, k := range s.reg.Keys() {
		if !contains(used, k) {
			ol.BlocksUnused = append(ol.BlocksUnused, k)
		}
	}
	if a, ok := cur["architecture"].(map[string]any); ok {
		oa := &OverviewArch{Shape: strPtr(a["shape"]), Problem: strPtr(a["problem"]), Nodes: []OverviewNode{}}
		nodes, _ := a["nodes"].([]any)
		for _, n := range nodes {
			nm, _ := n.(map[string]any)
			on := OverviewNode{ID: stringOf(nm["id"]), Label: stringOf(nm["label"]), Lesson: strPtr(nm["lesson"])}
			if u := stringOf(nm["section"]); u != "" {
				on.SectionUUID = &u
				if k, ok := keyOf[u]; ok {
					on.SectionKey = &k
				}
			}
			oa.Nodes = append(oa.Nodes, on)
		}
		ol.Architecture = oa
	}
	return ol, nil
}

func toStrings(v any) []string {
	out := []string{}
	l, _ := v.([]any)
	for _, x := range l {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func differs(a, b authoring.Snapshot) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) != string(y)
}

var (
	skipGist = map[string]bool{"id": true, "tone": true, "language": true, "kind": true, "media": true, "url": true, "key": true, "shape": true, "aspect": true, "from": true, "to": true, "parent": true}
	spaces   = regexp.MustCompile(`\s+`)
	pluralS  = regexp.MustCompile(`(?:[a-z]{3})s$`)
	wordRe   = regexp.MustCompile(`[a-z][a-z0-9-]{3,}`)
)

// gist is the payload's own text in order, without Markdown, cut to about 200 characters.
func gist(payload any) string {
	var texts []string
	var walk func(v any, key string)
	walk = func(v any, key string) {
		switch x := v.(type) {
		case string:
			if !skipGist[key] {
				texts = append(texts, inline.Plain(x))
			}
		case map[string]any:
			names := make([]string, 0, len(x))
			for k := range x {
				names = append(names, k)
			}
			sort.Strings(names)
			for _, k := range names {
				walk(x[k], k)
			}
		case []any:
			for _, e := range x {
				walk(e, key)
			}
		}
	}
	walk(payload, "")
	plain := strings.TrimSpace(spaces.ReplaceAllString(strings.Join(texts, " · "), " "))
	if utf8.RuneCountInString(plain) > 200 {
		plain = string([]rune(plain)[:200]) + "…"
	}
	return plain
}

// maxTermLength separates a bold term from a bold sentence.
const maxTermLength = 60

func boldTerms(payload any) []string {
	var found []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			for _, term := range inline.Bold(x) {
				if length := utf8.RuneCountInString(term); length >= 2 && length <= maxTermLength && !contains(found, term) {
					found = append(found, term)
				}
			}
		case map[string]any:
			names := make([]string, 0, len(x))
			for k := range x {
				names = append(names, k)
			}
			sort.Strings(names)
			for _, k := range names {
				walk(x[k])
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(payload)
	return found
}

var stopwords = map[string]bool{}

func init() {
	for _, w := range strings.Fields("about after also from have into more only other over same some such than that their them then there these they this what when where which with your each common right using used between explain describe understand list name tell apart happens works work") {
		stopwords[w] = true
	}
}

func words(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range wordRe.FindAllString(strings.ToLower(text), -1) {
		w = pluralS.ReplaceAllStringFunc(w, func(m string) string { return m[:len(m)-1] })
		if !stopwords[w] && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// hint lists the teaching sections whose heading or opening share the objective's distinctive words.
func hint(objective, title string, teaching []OverviewSection) []string {
	common := map[string]bool{}
	for _, w := range words(title) {
		common[w] = true
	}
	var wanted []string
	for _, w := range words(objective) {
		if !common[w] {
			wanted = append(wanted, w)
		}
	}
	out := []string{}
	if len(wanted) == 0 {
		return out
	}
	need := 1
	if len(wanted) >= 3 {
		need = 2
	}
	for _, s := range teaching {
		head := ""
		if s.Heading != nil {
			head = *s.Heading
		}
		have := words(head + " " + s.Gist)
		n := 0
		for _, w := range wanted {
			if contains(have, w) {
				n++
			}
		}
		if n >= need {
			out = append(out, s.Key)
		}
	}
	return out
}

// Markdown renders the overview for a chatbot to read next to the AI authoring guide.
func (o *Overview) Markdown() string {
	c := o.Course
	var md []string
	add := func(l ...string) { md = append(md, l...) }
	add("# Course overview: "+c.Title, "",
		fmt.Sprintf("> Format `%s`, version %d. Exported %s. Read it with the AI authoring guide (`%s`, \"Download AI guide\" in the admin console).", o.Format, o.FormatVersion, o.ExportedAt, o.Guide),
		"> It describes each lesson as it is being edited (its draft when there is one). Name an existing section by its **uuid**; never invent a uuid for a new one.", "",
		"## The course", "", "- **Slug:** `"+c.Slug+"`", fmt.Sprintf("- **Domain:** %s · **Difficulty:** %d of 3", c.Domain, c.Difficulty), "- **Summary:** "+c.Summary,
		"- **Skills:** "+orNone(c.Skills))
	var pre []string
	for _, p := range c.Prerequisites {
		pre = append(pre, fmt.Sprintf("`%s` (%s)", p.Slug, p.Title))
	}
	add("- **Prerequisites:** "+orNone(pre), "- **Objectives:**")
	for _, ob := range c.Objectives {
		add("  - " + ob)
	}
	add("", "## Related courses", "", "These cover nearby ground. Refer to them by title instead of teaching what they teach again.", "")
	for _, r := range o.Related {
		add(fmt.Sprintf("- `%s` **%s**: %s", r.Slug, r.Title, r.Summary), "  - Lessons: "+orNone(r.Lessons))
	}
	if len(o.Related) == 0 {
		add("- None.")
	}
	if o.Map != nil {
		p := "not written yet"
		if o.Map.Problem != nil {
			p = *o.Map.Problem
		}
		add("", "## Course map", "", "- **The course's problem:** "+p)
		for _, r := range o.Map.Relations {
			add(fmt.Sprintf("- `%s` %s `%s`", r.From, r.Type, r.To))
		}
	}
	add("", "## Lessons")
	for _, ch := range o.Chapters {
		add("", fmt.Sprintf("### Chapter %d: %s", ch.Position, ch.Title))
		for li, l := range ch.Lessons {
			state := l.Status
			if l.UnpublishedDraft {
				state = "**draft, not yet published** (learners have not seen this version)"
			}
			add("", fmt.Sprintf("#### %d. %s (`%s`)", li+1, l.Title, l.Slug), "",
				fmt.Sprintf("- **State:** %s · **Minutes:** %d · **Fingerprint:** `%s` (send it back as `base.lesson_fingerprint`)", state, l.Minutes, l.Fingerprint),
				"- **Summary:** "+l.Summary, "- **Objectives**, with the teaching sections whose heading or opening matches (a hint only; check it):")
			for i, ob := range l.Objectives {
				h := "**no dedicated section found**"
				if len(ob.Hint) > 0 {
					var ks []string
					for _, k := range ob.Hint {
						ks = append(ks, "`"+k+"`")
					}
					h = strings.Join(ks, ", ")
				}
				add(fmt.Sprintf("  %d. %s → %s", i+1, ob.Objective, h))
			}
			if len(l.Takeaways) > 0 {
				add("- **Takeaways:** " + strings.Join(l.Takeaways, " · "))
			}
			add("- **Sections:**", "", "| # | key | uuid | type | heading | level | gist | sources |", "|---|---|---|---|---|---|---|---|")
			for i, s := range l.Sections {
				head, level := "–", "–"
				if s.Heading != nil {
					head = *s.Heading
				}
				if s.Level > 0 {
					level = strconv.Itoa(s.Level)
				}
				src := "none"
				if len(s.Sources) > 0 {
					src = cell(strings.Join(s.Sources, "; "))
				}
				add(fmt.Sprintf("| %d | `%s` | `%s` | %s | %s | %s | %s | %s |", i+1, s.Key, s.UUID, s.Type, cell(head), level, cell(s.Gist), src))
			}
			add("", "- **Block types used:** "+strings.Join(l.BlocksUsed, ", ")+". **Not used:** "+strings.Join(l.BlocksUnused, ", ")+".")
			if a := l.Architecture; a != nil {
				shape, problem := "no shape", ""
				if a.Shape != nil {
					shape = *a.Shape
				}
				if a.Problem != nil {
					problem = *a.Problem
				}
				add(fmt.Sprintf("- **Architecture on the course map** (%s): %s", shape, problem))
				for _, n := range a.Nodes {
					line := fmt.Sprintf("  - `%s` %s", n.ID, n.Label)
					if n.SectionUUID != nil {
						k := ""
						if n.SectionKey != nil {
							k = *n.SectionKey
						}
						line += fmt.Sprintf(" → section `%s` (`%s`)", k, *n.SectionUUID)
					}
					if n.Lesson != nil {
						line += " → lesson `" + *n.Lesson + "`"
					}
					add(line)
				}
			}
		}
	}
	add("", "## Terms already explained", "", "Terms the lessons introduce in bold, and where. Refer to these instead of explaining them again.", "")
	for _, t := range o.Terms {
		var ws []string
		for _, w := range t.Where {
			ws = append(ws, "`"+w+"`")
		}
		add(fmt.Sprintf("- **%s**: %s", t.Term, strings.Join(ws, ", ")))
	}
	add("", "## Block types available", "", strings.Join(o.BlockTypes, ", ")+". Their contracts and examples are in the AI authoring guide.")
	return strings.Join(md, "\n") + "\n"
}

func orNone(l []string) string {
	if len(l) == 0 {
		return "none"
	}
	return strings.Join(l, ", ")
}

func cell(t string) string { return strings.NewReplacer("|", `\|`, "\n", " ").Replace(t) }
