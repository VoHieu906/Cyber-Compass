package app

import (
	"strings"
	"testing"
	"time"
)

func TestProfileUpdate(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	w.register(c, "Profile")

	rec := c.do("PATCH", "/api/v1/me/profile", map[string]any{
		"name": "  Linh Tran  ", "phone": " +84 90 123 4567 ", "date_of_birth": "2001-04-05", "education_level": "undergraduate",
	})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	u := decode[userBody](t, rec).Data
	if u.Name != "Linh Tran" || *u.Prof.Phone != "+84 90 123 4567" || *u.Prof.Birth != "2001-04-05" || *u.Prof.Edu != "undergraduate" {
		t.Fatalf("got %+v", u)
	}

	// A blank phone clears it; optional fields left out are cleared too (the form sends them all).
	rec = c.do("PATCH", "/api/v1/me/profile", map[string]any{"name": "Linh", "phone": "   "})
	if u := decode[userBody](t, rec).Data; u.Prof.Phone != nil || u.Prof.Birth != nil || u.Prof.Edu != nil {
		t.Fatalf("got %+v", u.Prof)
	}

	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02")
	for name, tc := range map[string]struct {
		body map[string]any
		want map[string]string
	}{
		"blank name":    {map[string]any{"name": "  "}, map[string]string{"name": "min_length"}},
		"bad phone":     {map[string]any{"name": "N", "phone": "call me"}, map[string]string{"phone": "pattern"}},
		"future birth":  {map[string]any{"name": "N", "date_of_birth": tomorrow}, map[string]string{"date_of_birth": "date_range"}},
		"ancient birth": {map[string]any{"name": "N", "date_of_birth": "1899-12-31"}, map[string]string{"date_of_birth": "date_range"}},
		"bad level":     {map[string]any{"name": "N", "education_level": "wizard"}, map[string]string{"education_level": "enum"}},
		"unknown field": {map[string]any{"name": "N", "role": "admin"}, map[string]string{"role": "unknown_field"}},
	} {
		rec := c.do("PATCH", "/api/v1/me/profile", tc.body)
		if rec.Code != 422 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
			continue
		}
		got := issueCodes(t, rec)
		for path, code := range tc.want {
			if got[path] != code {
				t.Errorf("%s: %s is %q, want %q", name, path, got[path], code)
			}
		}
	}
	// Nothing a refused request sent was stored.
	if me := decode[userBody](t, c.do("GET", "/api/v1/me", nil)).Data; me.Name != "Linh" {
		t.Fatalf("name %q", me.Name)
	}
}

func TestPreferencesChangeOnlyWhatIsSent(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	w.register(c, "Prefs")
	if !decode[userBody](t, c.do("GET", "/api/v1/me", nil)).Data.Prof.SyncFolds {
		t.Fatal("the list folds with the content by default (D113)")
	}

	rec := c.do("PATCH", "/api/v1/me/preferences", map[string]any{"locale": "vi", "theme": "dark", "timezone": "Asia/Ho_Chi_Minh", "compass_enabled": false, "sync_outline_folding": false})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	p := decode[userBody](t, rec).Data.Prof
	if p.Locale != "vi" || p.Theme != "dark" || *p.Timezone != "Asia/Ho_Chi_Minh" || p.Compass || p.SyncFolds {
		t.Fatalf("got %+v", p)
	}

	rec = c.do("PATCH", "/api/v1/me/preferences", map[string]any{"theme": "light"})
	p = decode[userBody](t, rec).Data.Prof
	if p.Theme != "light" || p.Locale != "vi" || *p.Timezone != "Asia/Ho_Chi_Minh" || p.Compass || p.SyncFolds {
		t.Fatalf("an unsent field changed: %+v", p)
	}

	// Shortcuts replace the whole map; null disables an action; {} clears.
	body := map[string]any{"shortcuts": map[string]any{
		"search.open": map[string]any{"key": "/", "mod": true},
		"go.home":     nil,
		"help.show":   map[string]any{"code": "KeyK", "shift": true},
	}}
	p = decode[userBody](t, c.do("PATCH", "/api/v1/me/preferences", body)).Data.Prof
	if len(p.Shortcuts) != 3 || p.Shortcuts["go.home"] != nil || p.Shortcuts["search.open"] == nil {
		t.Fatalf("got %v", p.Shortcuts)
	}
	p = decode[userBody](t, c.do("PATCH", "/api/v1/me/preferences", map[string]any{"shortcuts": map[string]any{"go.home": nil}})).Data.Prof
	if len(p.Shortcuts) != 1 {
		t.Fatalf("shortcuts replace the map: %v", p.Shortcuts)
	}
	p = decode[userBody](t, c.do("PATCH", "/api/v1/me/preferences", map[string]any{"theme": "dark"})).Data.Prof
	if len(p.Shortcuts) != 1 {
		t.Fatalf("an unsent map is kept: %v", p.Shortcuts)
	}
	p = decode[userBody](t, c.do("PATCH", "/api/v1/me/preferences", map[string]any{"shortcuts": map[string]any{}})).Data.Prof
	if len(p.Shortcuts) != 0 {
		t.Fatalf("got %v", p.Shortcuts)
	}

	for name, tc := range map[string]struct {
		body map[string]any
		want string
	}{
		"bad timezone":         {map[string]any{"timezone": "Mars/Olympus"}, "timezone"},
		"local is no timezone": {map[string]any{"timezone": "Local"}, "timezone"},
		"bad locale":           {map[string]any{"locale": "fr"}, "enum"},
		"both code and key":    {map[string]any{"shortcuts": map[string]any{"a.b": map[string]any{"code": "KeyA", "key": "a"}}}, "invalid"},
		"neither code nor key": {map[string]any{"shortcuts": map[string]any{"a.b": map[string]any{"mod": true}}}, "invalid"},
		"bad action id":        {map[string]any{"shortcuts": map[string]any{"Not An Id": nil}}, "pattern"},
		"key of two letters":   {map[string]any{"shortcuts": map[string]any{"a.b": map[string]any{"key": "ab"}}}, "max_length"},
		"unknown flag":         {map[string]any{"shortcuts": map[string]any{"a.b": map[string]any{"key": "a", "super": true}}}, "unknown_field"},
	} {
		rec := c.do("PATCH", "/api/v1/me/preferences", tc.body)
		if rec.Code != 422 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
			continue
		}
		found := false
		for _, code := range issueCodes(t, rec) {
			found = found || code == tc.want
		}
		if !found {
			t.Errorf("%s: want issue %s, got %s", name, tc.want, rec.Body.String())
		}
	}
}

func TestLearningGoal(t *testing.T) {
	w := newWorld(t, nil)
	for _, stmt := range []string{
		`INSERT INTO domains (slug, name, description, position, created_at, updated_at) VALUES
		 ('goal-a', 'A', 'A', 2, NOW(), NOW()), ('goal-b', 'B', 'B', 1, NOW(), NOW())`,
		`INSERT INTO careers (slug, title, summary, description, responsibilities, is_published, created_at, updated_at) VALUES
		 ('goal-career', 'Analyst', 'S', 'D', '[]', 1, NOW(), NOW()), ('goal-hidden', 'Hidden', 'S', 'D', '[]', 0, NOW(), NOW())`,
	} {
		if _, err := w.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	c := newClient(t, w.h)
	w.register(c, "Goal")
	if g := decode[userBody](t, c.do("GET", "/api/v1/me", nil)).Data.Goal; g != nil {
		t.Fatalf("no goal yet: %+v", g)
	}

	// The career alone, as "Set as my goal" sends it.
	rec := c.do("PUT", "/api/v1/me/learning-goal", map[string]any{"career": "goal-career"})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	g := decode[userBody](t, rec).Data.Goal
	if g.Career == nil || g.Career.Slug != "goal-career" || g.Career.Title != "Analyst" || g.Level != nil || g.Minute != nil || len(g.Domain) != 0 {
		t.Fatalf("got %+v", g)
	}

	// Other fields join without touching the career; domains come back in curriculum order.
	g = decode[userBody](t, c.do("PUT", "/api/v1/me/learning-goal", map[string]any{"self_level": "beginner", "weekly_minutes": 240, "domains": []string{"goal-a", "goal-b"}})).Data.Goal
	if g.Career == nil || *g.Level != "beginner" || *g.Minute != 240 || strings.Join(g.Domain, ",") != "goal-b,goal-a" {
		t.Fatalf("got %+v", g)
	}

	// null clears one field; an empty list clears the interests.
	g = decode[userBody](t, c.do("PUT", "/api/v1/me/learning-goal", map[string]any{"career": nil, "weekly_minutes": nil, "domains": []string{}})).Data.Goal
	if g.Career != nil || g.Minute != nil || *g.Level != "beginner" || len(g.Domain) != 0 {
		t.Fatalf("got %+v", g)
	}

	for name, tc := range map[string]struct {
		body map[string]any
		path string
		code string
	}{
		"unpublished career": {map[string]any{"career": "goal-hidden"}, "career", "exists"},
		"unknown career":     {map[string]any{"career": "nope"}, "career", "exists"},
		"unknown domain":     {map[string]any{"domains": []string{"goal-a", "nope"}}, "domains.1", "exists"},
		"too little time":    {map[string]any{"weekly_minutes": 10}, "weekly_minutes", "minimum"},
		"too much time":      {map[string]any{"weekly_minutes": 5000}, "weekly_minutes", "maximum"},
		"bad level":          {map[string]any{"self_level": "guru"}, "self_level", "enum"},
		"repeated domain":    {map[string]any{"domains": []string{"goal-a", "goal-a"}}, "domains", "unique_items"},
	} {
		rec := c.do("PUT", "/api/v1/me/learning-goal", tc.body)
		if rec.Code != 422 || issueCodes(t, rec)[tc.path] != tc.code {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	// A refused request stored nothing.
	if g := decode[userBody](t, c.do("GET", "/api/v1/me", nil)).Data.Goal; g == nil || *g.Level != "beginner" {
		t.Fatalf("got %+v", g)
	}
}

// Owner fix after the Phase 2a review: text is trimmed before its length and format are judged.
func TestTextIsTrimmedBeforeLengthAndFormatChecks(t *testing.T) {
	w := newWorld(t, nil)
	c := newClient(t, w.h)
	w.register(c, "Trim")

	name120 := strings.Repeat("n", 120)
	phone32 := "+" + strings.Repeat("1", 31)
	rec := c.do("PATCH", "/api/v1/me/profile", map[string]any{"name": "  \t" + name120 + " \n ", "phone": "  " + phone32 + "  "})
	if rec.Code != 200 {
		t.Fatalf("padding around text at the limit is not part of it: %d %s", rec.Code, rec.Body.String())
	}
	u := decode[userBody](t, rec).Data
	if u.Name != name120 || *u.Prof.Phone != phone32 {
		t.Fatalf("stored %q %q", u.Name, *u.Prof.Phone)
	}

	// One character over the limit is still refused once trimmed.
	rec = c.do("PATCH", "/api/v1/me/profile", map[string]any{"name": " " + name120 + "x "})
	if rec.Code != 422 || issueCodes(t, rec)["name"] != "max_length" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rec = c.do("PATCH", "/api/v1/me/profile", map[string]any{"name": "N", "phone": " +" + strings.Repeat("1", 32) + " "})
	if rec.Code != 422 || issueCodes(t, rec)["phone"] != "max_length" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	// Only whitespace is nothing.
	rec = c.do("PATCH", "/api/v1/me/profile", map[string]any{"name": " \t "})
	if rec.Code != 422 || issueCodes(t, rec)["name"] != "min_length" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	// A padded phone that is badly formed is judged without its padding.
	rec = c.do("PATCH", "/api/v1/me/profile", map[string]any{"name": "N", "phone": "  call me  "})
	if rec.Code != 422 || issueCodes(t, rec)["phone"] != "pattern" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}

	// Registration: name and email at their limits, padded.
	email := strings.Repeat("e", 255-len("@example.test")) + "@example.test"
	reg := newClient(t, w.h).do("POST", "/api/v1/auth/register", map[string]string{
		"name": " " + name120 + " ", "email": "  " + email + "  ", "password": password, "password_confirmation": password,
	})
	if reg.Code != 201 {
		t.Fatalf("%d %s", reg.Code, reg.Body.String())
	}
	if got := decode[userBody](t, reg).Data; got.Name != name120 || got.Email != email {
		t.Fatalf("stored %q %q", got.Name, got.Email)
	}
	// And a login with a padded email finds the account.
	if rec := newClient(t, w.h).do("POST", "/api/v1/auth/login", map[string]any{"email": " " + email + " ", "password": password}); rec.Code != 200 {
		t.Fatalf("login: %d %s", rec.Code, rec.Body.String())
	}
}
