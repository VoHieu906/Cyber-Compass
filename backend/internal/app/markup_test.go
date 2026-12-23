package app

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// §6.11: content:check-markup lists what the reader shows differently, live and draft, lesson and post.
func TestCheckMarkupListsLiveAndDraftStrings(t *testing.T) {
	w := authoringWorld(t)
	admin, _ := adminOf(t, w)
	chapter, _, _ := firstChapter(t, w)
	slug := newSlug()
	id := publishNew(t, admin, chapter, slug)
	if _, err := w.db.Exec(`UPDATE lesson_sections SET type = 'prose', payload = '{"text": "Live *term*, 2 * 3."}' WHERE lesson_id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := w.db.Exec(`UPDATE lessons SET key_takeaways = '["Keep *this*", "**Not** this"]' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	draft := `{"key_takeaways": [], "sections": [{"type": "callout", "payload": {"text": "Draft **` + "`fork()`" + `**"}}, {"type": "code", "payload": {"code": "/*a*/ *b*"}}]}`
	if _, err := w.db.Exec(`INSERT INTO lesson_drafts (lesson_id, snapshot) VALUES (?, ?)`, id, draft); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := w.svc.Content.CheckMarkup(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	var mine []string
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.Contains(line, "lesson:"+slug+" ") {
			mine = append(mine, strings.TrimSpace(line))
		}
	}
	want := []string{
		"lesson:" + slug + " live takeaway 1",
		"lesson:" + slug + " live section 1 (prose) text",
		"lesson:" + slug + " draft section 1 (callout) text",
	}
	if strings.Join(mine, "\n") != strings.Join(want, "\n") {
		t.Errorf("listed:\n%s\nwant:\n%s", strings.Join(mine, "\n"), strings.Join(want, "\n"))
	}
	for _, text := range []string{"now:    Live <i>term</i>, 2 * 3.", "before: Draft <b>`fork()`</b>", "Nothing was changed."} {
		if !strings.Contains(out.String(), text) {
			t.Errorf("the report lacks %q:\n%s", text, out.String())
		}
	}
}
