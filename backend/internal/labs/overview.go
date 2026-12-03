package labs

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/oapi-codegen/nullable"

	"cybercompass/internal/labs/apigen"
	"cybercompass/internal/labs/engine"
)

// Overview is what a chatbot needs before it writes a lab (D81): the labs that exist (read from their
// working copy, so a draft's new title shows), the engines with their checkpoint kinds, the domains
// and the lessons a lab may link to. Never an answer: no scenario, solution, decoy or briefing.
func (a *Admin) Overview(ctx context.Context) (apigen.LabAdminOverview, error) {
	out := apigen.LabAdminOverview{}
	rows, err := a.q.OverviewLabs(ctx)
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		title, summary, eng, domain, lesson, difficulty := r.Title, r.Summary, r.Engine, r.DomainSlug, r.LessonSlug, int(r.Difficulty)
		var lessonValue any
		if lesson != "" {
			lessonValue = lesson
		}
		if len(r.Draft) > 0 && string(r.Draft) != "null" {
			d := decode(r.Draft)
			title, summary, eng, domain, difficulty = engine.Str(d, "title"), engine.Str(d, "summary"), engine.Str(d, "engine"), engine.Str(d, "domain"), engine.Int(d, "difficulty")
			lessonValue = d["lesson"]
		}
		status := apigen.LabAdminOverviewLabsStatus(r.Status)
		if r.IsArchived {
			status = "archived"
		}
		l := struct {
			Difficulty int                               `json:"difficulty"`
			Domain     string                            `json:"domain"`
			Engine     string                            `json:"engine"`
			Lesson     nullable.Nullable[string]         `json:"lesson"`
			Slug       string                            `json:"slug"`
			Status     apigen.LabAdminOverviewLabsStatus `json:"status"`
			Summary    string                            `json:"summary"`
			Title      string                            `json:"title"`
		}{Difficulty: difficulty, Domain: domain, Engine: eng, Slug: r.Slug, Status: status, Summary: summary, Title: title}
		l.Lesson.SetNull()
		if s, ok := lessonValue.(string); ok && s != "" {
			l.Lesson = nullable.NewNullableWithValue(s)
		}
		out.Labs = append(out.Labs, l)
	}
	for _, k := range a.svc.provider.Keys() {
		e, _ := a.svc.provider.Engine(k)
		out.Engines = append(out.Engines, struct {
			CheckpointKinds []string `json:"checkpoint_kinds"`
			Description     string   `json:"description"`
			Key             string   `json:"key"`
		}{append([]string{"answer", "conclusion"}, e.CheckpointKinds()...), e.Description(), k})
	}
	if out.Domains, err = a.domains(ctx, a.q); err != nil {
		return out, err
	}
	lessons, err := a.q.OverviewLessons(ctx)
	for _, l := range lessons {
		out.Lessons = append(out.Lessons, struct {
			Course string `json:"course"`
			Slug   string `json:"slug"`
			Title  string `json:"title"`
		}{l.CourseSlug, l.Slug, l.Title})
	}
	return out, err
}

var spaces = regexp.MustCompile(`\s+`)

// OverviewMarkdown renders the overview for a chatbot to read.
func OverviewMarkdown(o apigen.LabAdminOverview) string {
	cell := func(s string) string { return strings.NewReplacer("|", "/", "\n", " ").Replace(s) }
	row := func(cells ...string) string {
		for i := range cells {
			cells[i] = cell(cells[i])
		}
		return "| " + strings.Join(cells, " | ") + " |"
	}
	var b strings.Builder
	w := func(s string) { b.WriteString(s + "\n") }
	w("# CyberCompass labs overview\n")
	w("Start here, then read LAB_AUTHORING_GUIDE.md. This lists what exists so a new lab does not repeat one, and the exact slugs a lab may use. It holds no answers.\n")
	w("## Existing labs\n")
	w("| Slug | Title | Engine | Domain | Lesson | Difficulty | Status | Summary |")
	w("|---|---|---|---|---|---|---|---|")
	for _, l := range o.Labs {
		lesson, _ := l.Lesson.Get()
		if lesson == "" {
			lesson = "-"
		}
		w(row("`"+l.Slug+"`", l.Title, l.Engine, l.Domain, lesson, fmt.Sprint(l.Difficulty), string(l.Status), l.Summary))
	}
	w("\n## Engines and checkpoint kinds\n")
	for _, e := range o.Engines {
		kinds := make([]string, len(e.CheckpointKinds))
		for i, k := range e.CheckpointKinds {
			kinds[i] = "`" + k + "`"
		}
		w(fmt.Sprintf("- `%s`: %s. %s", e.Key, strings.Join(kinds, ", "), spaces.ReplaceAllString(strings.TrimSpace(e.Description), " ")))
	}
	w("\n## Domains (`domain`)\n")
	for _, d := range o.Domains {
		w(fmt.Sprintf("- `%s`: %s", d.Slug, d.Name))
	}
	w("\n## Lessons a lab may link to (`lesson`, or null)\n")
	w("| Slug | Title | Course |")
	w("|---|---|---|")
	for _, l := range o.Lessons {
		w(row("`"+l.Slug+"`", l.Title, l.Course))
	}
	return b.String()
}
