package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"cybercompass/internal/platform/httpx"
)

// The rules are ARCHITECTURE §6.6; counts are worked out here from the rows, never copied from the
// code under test.

func adminOf(t *testing.T, w *world) (*client, uint64) {
	t.Helper()
	c, id := signedIn(t, w)
	mustExec(t, w, `UPDATE users SET role = 'admin' WHERE id = ?`, id)
	return c, id
}

// onlyAdmins leaves exactly these accounts as the admins (the database is shared by the package).
func onlyAdmins(t *testing.T, w *world, ids ...uint64) {
	t.Helper()
	mustExec(t, w, `UPDATE users SET role = 'learner' WHERE role = 'admin'`)
	for _, id := range ids {
		mustExec(t, w, `UPDATE users SET role = 'admin' WHERE id = ?`, id)
	}
}

func auditRows(t *testing.T, w *world, action string, subject uint64) []map[string]any {
	t.Helper()
	rows, err := w.db.Query(`SELECT actor_id, changes, ip FROM admin_audit_logs WHERE action = ? AND subject_id = ? ORDER BY id`, action, subject)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var actor sql.NullInt64
		var changes, ip sql.NullString
		if err := rows.Scan(&actor, &changes, &ip); err != nil {
			t.Fatal(err)
		}
		out = append(out, map[string]any{"actor": actor, "changes": changes.String, "ip": ip})
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAdminRoutesAreForAdminsOnly(t *testing.T) {
	w := curriculumWorld(t)
	guest := newClient(t, w.h)
	learner, _ := signedIn(t, w)
	admin, _ := adminOf(t, w)
	for _, r := range [][2]string{
		{"GET", "/api/v1/admin/overview"}, {"GET", "/api/v1/admin/users"}, {"GET", "/api/v1/admin/users/1"}, {"GET", "/api/v1/admin/audit-logs"},
		{"PATCH", "/api/v1/admin/users/1/role"}, {"POST", "/api/v1/admin/users/1/suspend"}, {"POST", "/api/v1/admin/users/1/reactivate"}, {"POST", "/api/v1/admin/users/1/password-reset"},
	} {
		body := map[string]any{"role": "learner", "reason": "a good reason"}
		if rec := guest.do(r[0], r[1], body); rec.Code != 401 {
			t.Errorf("guest %s %s: %d", r[0], r[1], rec.Code)
		}
		if rec := learner.do(r[0], r[1], body); rec.Code != 403 {
			t.Errorf("learner %s %s: %d", r[0], r[1], rec.Code)
		}
	}
	if code, _ := get(t, admin, "/api/v1/admin/overview"); code != 200 {
		t.Fatalf("%d", code)
	}
}

func TestTheOverviewCountsWhatTheTablesHold(t *testing.T) {
	w := curriculumWorld(t)
	admin, _ := adminOf(t, w)
	_, body := get(t, admin, "/api/v1/admin/overview")
	d := body["data"].(obj)
	users := d["users"].(obj)
	if int(users["total"].(float64)) != w.count(`SELECT COUNT(*) FROM users`) ||
		int(users["admins"].(float64)) != w.count(`SELECT COUNT(*) FROM users WHERE role = 'admin'`) ||
		int(users["suspended"].(float64)) != w.count(`SELECT COUNT(*) FROM users WHERE suspended_at IS NOT NULL`) ||
		int(users["new_last_7_days"].(float64)) != w.count(`SELECT COUNT(*) FROM users WHERE created_at >= DATE_SUB(NOW(), INTERVAL 7 DAY)`) {
		t.Fatalf("%v", users)
	}
	lessons := d["lessons"].(obj)
	for _, s := range []string{"draft", "published", "archived"} {
		if int(lessons[s].(float64)) != w.count(`SELECT COUNT(*) FROM lessons WHERE status = ?`, s) {
			t.Errorf("%s: %v", s, lessons)
		}
	}
	if len(list(d["recent_activity"])) > 5 {
		t.Fatal("at most 5 entries")
	}
}

func TestTheUserListSearchesFiltersSortsAndHidesContactDetails(t *testing.T) {
	w := curriculumWorld(t)
	admin, adminID := adminOf(t, w)
	mustExec(t, w, `UPDATE user_profiles SET phone = '+84123456789', date_of_birth = '2000-01-01' WHERE user_id = ?`, adminID)
	tag := fmt.Sprint(time.Now().UnixNano())
	var ids []uint64
	for i, name := range []string{"Zed " + tag, "Amy " + tag, "50%_off " + tag} {
		_, id := signedIn(t, w)
		mustExec(t, w, `UPDATE users SET name = ?, last_login_at = ? WHERE id = ?`, name, []any{nil, "2026-01-01 00:00:00", "2026-02-01 00:00:00"}[i], id)
		ids = append(ids, id)
	}
	mustExec(t, w, `UPDATE users SET suspended_at = NOW(), suspension_reason = 'test reason' WHERE id = ?`, ids[0])
	names := func(path string) []string {
		code, body := get(t, admin, path)
		if code != 200 {
			t.Fatalf("%s: %d %v", path, code, body)
		}
		var out []string
		for _, u := range list(body["data"]) {
			out = append(out, str(u.(obj)["name"]))
		}
		return out
	}
	only := "q=" + tag
	if got := names("/api/v1/admin/users?" + only + "&sort=name"); strings.Join(got, "|") != "50%_off "+tag+"|Amy "+tag+"|Zed "+tag {
		t.Fatalf("name ascending: %v", got)
	}
	if got := names("/api/v1/admin/users?" + only + "&sort=-name"); got[0] != "Zed "+tag {
		t.Fatalf("name descending: %v", got)
	}
	// An account that never signed in is last in both directions.
	for _, sort := range []string{"last_login_at", "-last_login_at"} {
		if got := names("/api/v1/admin/users?" + only + "&sort=" + sort); got[len(got)-1] != "Zed "+tag {
			t.Fatalf("%s: %v", sort, got)
		}
	}
	if got := names("/api/v1/admin/users?" + only + "&sort=-last_login_at"); got[0] != "50%_off "+tag {
		t.Fatalf("newest sign-in first: %v", got)
	}
	// A search is a substring, case-insensitive, and % and _ are literal.
	if got := names("/api/v1/admin/users?q=" + url.QueryEscape(strings.ToLower("AMY "+tag))); len(got) != 1 || got[0] != "Amy "+tag {
		t.Fatalf("%v", got)
	}
	// "50Xoff" would match an unescaped 50%_off, so it proves the wildcards are literal.
	_, decoy := signedIn(t, w)
	mustExec(t, w, `UPDATE users SET name = ? WHERE id = ?`, "50Xoff "+tag, decoy)
	if got := names("/api/v1/admin/users?q=" + url.QueryEscape("50%_off "+tag)); len(got) != 1 || got[0] != "50%_off "+tag {
		t.Fatalf("literal percent: %v", got)
	}
	mustExec(t, w, `DELETE FROM users WHERE id = ?`, decoy)
	if got := names("/api/v1/admin/users?" + only + "&filter[status]=suspended"); len(got) != 1 || got[0] != "Zed "+tag {
		t.Fatalf("suspended: %v", got)
	}
	if got := names("/api/v1/admin/users?" + only + "&filter[status]=active"); len(got) != 2 {
		t.Fatalf("active: %v", got)
	}
	if got := names("/api/v1/admin/users?" + only + "&filter[role]=admin"); len(got) != 0 {
		t.Fatalf("admins: %v", got)
	}
	// Pages: the meta says how many there are; a page holds at most 50.
	_, body := get(t, admin, "/api/v1/admin/users?"+only+"&per_page=2&page=2")
	meta := body["meta"].(obj)
	if meta["total"].(float64) != 3 || meta["last_page"].(float64) != 2 || meta["page"].(float64) != 2 || len(list(body["data"])) != 1 {
		t.Fatalf("%v", body)
	}
	if code, _ := get(t, admin, "/api/v1/admin/users?per_page=51"); code != 422 {
		t.Fatalf("per_page 51: %d", code)
	}
	if code, _ := get(t, admin, "/api/v1/admin/users?sort=password"); code != 422 {
		t.Fatalf("an unknown sort: %d", code)
	}
	// Phone and date of birth are never in the answer.
	raw := admin.do("GET", "/api/v1/admin/users?q=Learner", nil).Body.String() + admin.do("GET", fmt.Sprintf("/api/v1/admin/users/%d", adminID), nil).Body.String()
	for _, secret := range []string{"123456789", "2000-01-01", `"phone"`, `"date_of_birth"`, `"password"`} {
		if strings.Contains(raw, secret) {
			t.Errorf("the admin API shows %s", secret)
		}
	}
	_, body = get(t, admin, "/api/v1/admin/users?q="+tag)
	for _, u := range list(body["data"]) {
		if u.(obj)["is_self"] != false {
			t.Errorf("%v", u)
		}
	}
}

func TestAUsersDetailHasTheirTotalsAndTheLastActionsAboutThem(t *testing.T) {
	w := curriculumWorld(t)
	admin, adminID := adminOf(t, w)
	_, target := signedIn(t, w)
	f := lessonWith(t, w, false)
	mustExec(t, w, `INSERT INTO enrollments (user_id, course_id, enrolled_at, created_at, updated_at) VALUES (?, ?, NOW(), NOW(), NOW())`, target, f.courseID)
	mustExec(t, w, `INSERT INTO lesson_progress (user_id, lesson_id, status, started_at, completed_at, created_at, updated_at) VALUES (?, ?, 'completed', NOW(), NOW(), NOW(), NOW())`, target, f.id)
	_, body := get(t, admin, fmt.Sprintf("/api/v1/admin/users/%d", target))
	d := body["data"].(obj)
	stats := d["stats"].(obj)
	if stats["enrollments"].(float64) != 1 || stats["completed_lessons"].(float64) != 1 || d["suspension"] != nil || d["is_self"] != false || d["locale"] != "en" {
		t.Fatalf("%v", d)
	}
	// A lesson that learners cannot see no longer counts.
	mustExec(t, w, `UPDATE lessons SET status = 'draft' WHERE id = ?`, f.id)
	_, body = get(t, admin, fmt.Sprintf("/api/v1/admin/users/%d", target))
	mustExec(t, w, `UPDATE lessons SET status = 'published' WHERE id = ?`, f.id)
	if body["data"].(obj)["stats"].(obj)["completed_lessons"].(float64) != 0 {
		t.Fatalf("%v", body["data"])
	}
	// is_last_active_admin: true only for the single active admin.
	onlyAdmins(t, w, adminID)
	_, body = get(t, admin, fmt.Sprintf("/api/v1/admin/users/%d", adminID))
	if body["data"].(obj)["is_last_active_admin"] != true || body["data"].(obj)["is_self"] != true {
		t.Fatalf("%v", body["data"])
	}
	if code, _ := get(t, admin, "/api/v1/admin/users/999999999"); code != 404 {
		t.Fatalf("%d", code)
	}
}

func TestRoleChangesKeepThePlatformAdministrable(t *testing.T) {
	w := curriculumWorld(t)
	a, aID := adminOf(t, w)
	b, bID := adminOf(t, w)
	onlyAdmins(t, w, aID, bID)
	roleOf := func(id uint64) string {
		var r string
		_ = w.db.QueryRow(`SELECT role FROM users WHERE id = ?`, id).Scan(&r)
		return r
	}
	path := func(id uint64) string { return fmt.Sprintf("/api/v1/admin/users/%d/role", id) }

	// An admin cannot demote themselves, and nothing is recorded for a refusal.
	var pd problem
	rec := a.do("PATCH", path(aID), obj{"role": "learner"})
	if rec.Code != 422 || len(decodeInto(t, rec, &pd).Issues) != 1 || pd.Issues[0].Path != "role" || pd.Issues[0].Code != "self_change" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if len(auditRows(t, w, "user.role_changed", aID)) != 0 || roleOf(aID) != "admin" {
		t.Fatal("a refusal changes and records nothing")
	}
	// Making an admin an admin again is a no-op without an entry.
	if rec := a.do("PATCH", path(bID), obj{"role": "admin"}); rec.Code != 200 || len(auditRows(t, w, "user.role_changed", bID)) != 0 {
		t.Fatalf("%d", rec.Code)
	}
	// The last active admin cannot lose the role, whoever asks (guard called as the platform would race into it).
	tx, err := w.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, w, `UPDATE users SET suspended_at = NOW() WHERE id = ?`, aID) // only b is active now
	_, _, err = w.svc.Auth.ChangeRole(context.Background(), tx, aID, bID, "learner")
	_ = tx.Rollback()
	mustExec(t, w, `UPDATE users SET suspended_at = NULL WHERE id = ?`, aID)
	var refused *httpx.Problem
	if !errors.As(err, &refused) || len(refused.Issues) != 1 || refused.Issues[0].Code != "last_admin" || refused.Issues[0].Path != "role" {
		t.Fatalf("the last active admin: %v", err)
	}
	// Demoting another admin works, ends their sessions and writes the entry with from and to.
	rec = a.do("PATCH", path(bID), obj{"role": "learner"})
	if rec.Code != 200 || roleOf(bID) != "learner" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if b.do("GET", "/api/v1/me", nil).Code != 401 {
		t.Fatal("a demoted user's sessions end")
	}
	rows := auditRows(t, w, "user.role_changed", bID)
	if len(rows) != 1 || rows[0]["changes"] != `{"role": ["admin", "learner"]}` || rows[0]["actor"].(sql.NullInt64).Int64 != int64(aID) || !rows[0]["ip"].(sql.NullString).Valid {
		t.Fatalf("%v", rows)
	}
	// Promoting a learner works.
	if rec := a.do("PATCH", path(bID), obj{"role": "admin"}); rec.Code != 200 || roleOf(bID) != "admin" {
		t.Fatalf("%d", rec.Code)
	}
}

func TestTwoAdminsDemotingEachOtherAtOnceCannotRemoveEveryAdmin(t *testing.T) {
	w := curriculumWorld(t)
	a, aID := adminOf(t, w)
	b, bID := adminOf(t, w)
	onlyAdmins(t, w, aID, bID)
	var wg sync.WaitGroup
	for _, r := range []struct {
		c      *client
		target uint64
	}{{a, bID}, {b, aID}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.c.do("PATCH", fmt.Sprintf("/api/v1/admin/users/%d/role", r.target), obj{"role": "learner"})
		}()
	}
	wg.Wait()
	if n := w.count(`SELECT COUNT(*) FROM users WHERE role = 'admin' AND suspended_at IS NULL`); n < 1 {
		t.Fatalf("%d active admins left", n)
	}
}

func TestSuspendingAndReactivatingAnAccount(t *testing.T) {
	w := curriculumWorld(t)
	admin, adminID := adminOf(t, w)
	other, otherID := adminOf(t, w)
	onlyAdmins(t, w, adminID, otherID)
	victim, victimID := signedIn(t, w)
	path := func(id uint64, verb string) string { return fmt.Sprintf("/api/v1/admin/users/%d/%s", id, verb) }
	issue := func(rec interface {
		Result() interface{}
	}) {
	}
	_ = issue

	// The reason is 5 to 300 characters after trimming.
	for _, reason := range []string{"", "no", "   ab   ", strings.Repeat("x", 301)} {
		if rec := admin.do("POST", path(victimID, "suspend"), obj{"reason": reason}); rec.Code != 422 {
			t.Errorf("reason %q: %d", reason, rec.Code)
		}
	}
	if len(auditRows(t, w, "user.suspended", victimID)) != 0 {
		t.Fatal("a refusal records nothing")
	}
	// Yourself: refused. Another admin: fine (the platform keeps an active admin).
	var pd problem
	rec := admin.do("POST", path(adminID, "suspend"), obj{"reason": "just testing"})
	if rec.Code != 422 || decodeInto(t, rec, &pd).Issues[0].Code != "self_change" || pd.Issues[0].Path != "user" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rec = admin.do("POST", path(victimID, "suspend"), obj{"reason": "  Repeated spam in comments  "})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	d := decode[obj](t, rec)["data"].(obj)
	if d["status"] != "suspended" || d["suspension"].(obj)["reason"] != "Repeated spam in comments" {
		t.Fatalf("%v", d)
	}
	if victim.do("GET", "/api/v1/me", nil).Code != 401 {
		t.Fatal("every session of a suspended account ends")
	}
	if rec := newClient(t, w.h).do("POST", "/api/v1/auth/login", obj{"email": emailOf(t, w, victimID), "password": password}); rec.Code != 422 {
		t.Fatalf("a suspended account cannot sign in: %d", rec.Code)
	}
	if rec := admin.do("POST", path(victimID, "suspend"), obj{"reason": "again and again"}); rec.Code != 422 || decodeInto(t, rec, &pd).Issues[0].Code != "already_suspended" {
		t.Fatalf("%d", rec.Code)
	}
	rows := auditRows(t, w, "user.suspended", victimID)
	if len(rows) != 1 || rows[0]["changes"] != `{"reason": "Repeated spam in comments"}` {
		t.Fatalf("%v", rows)
	}
	// A suspended account gets no reset email until it is reactivated.
	if rec := admin.do("POST", path(victimID, "password-reset"), nil); rec.Code != 422 || decodeInto(t, rec, &pd).Issues[0].Code != "suspended" {
		t.Fatalf("%d", rec.Code)
	}
	// Reactivating restores the account, and says so in the log.
	if rec := admin.do("POST", path(victimID, "reactivate"), nil); rec.Code != 200 || decode[obj](t, rec)["data"].(obj)["status"] != "active" {
		t.Fatalf("%d", rec.Code)
	}
	if rows := auditRows(t, w, "user.reactivated", victimID); len(rows) != 1 || rows[0]["changes"] != `{"previous_reason": "Repeated spam in comments"}` {
		t.Fatalf("%v", rows)
	}
	if rec := admin.do("POST", path(victimID, "reactivate"), nil); rec.Code != 422 || decodeInto(t, rec, &pd).Issues[0].Code != "not_suspended" {
		t.Fatalf("%d", rec.Code)
	}
	// Suspending the other admin keeps one active admin; the sessions of the suspended one are gone.
	if rec := admin.do("POST", path(otherID, "suspend"), obj{"reason": "away for a while"}); rec.Code != 200 || other.do("GET", "/api/v1/me", nil).Code != 401 {
		t.Fatalf("%d", rec.Code)
	}
}

func emailOf(t *testing.T, w *world, id uint64) string {
	t.Helper()
	var e string
	if err := w.db.QueryRow(`SELECT email FROM users WHERE id = ?`, id).Scan(&e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestAnAdminCanEmailAResetLinkOncePerMinute(t *testing.T) {
	w := curriculumWorld(t)
	admin, _ := adminOf(t, w)
	_, id := signedIn(t, w)
	url := fmt.Sprintf("/api/v1/admin/users/%d/password-reset", id)
	before := w.count(`SELECT COUNT(*) FROM jobs WHERE kind = 'mail.send' AND JSON_UNQUOTE(JSON_EXTRACT(payload, '$.to')) = ?`, emailOf(t, w, id))
	rec := admin.do("POST", url, nil)
	if rec.Code != 202 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if n := w.count(`SELECT COUNT(*) FROM jobs WHERE kind = 'mail.send' AND JSON_UNQUOTE(JSON_EXTRACT(payload, '$.to')) = ?`, emailOf(t, w, id)); n != before+1 {
		t.Fatalf("one email queued: %d then %d", before, n)
	}
	if rec := admin.do("POST", url, nil); rec.Code != 429 {
		t.Fatalf("a second link within a minute: %d", rec.Code)
	}
	if len(auditRows(t, w, "user.password_reset_sent", id)) != 1 {
		t.Fatal("one entry, for the link that was sent")
	}
	// Nothing the admin does ever shows a token or a password in the log.
	if n := w.count(`SELECT COUNT(*) FROM admin_audit_logs WHERE changes LIKE '%token%' OR changes LIKE '%password"%'`); n != 0 {
		t.Fatalf("%d entries hold a secret", n)
	}
}

func TestTheAuditLogIsNewestFirstFilterableAndNamesItsSubjects(t *testing.T) {
	w := curriculumWorld(t)
	admin, adminID := adminOf(t, w)
	_, id := signedIn(t, w)
	for _, role := range []string{"admin", "learner", "admin"} {
		admin.do("PATCH", fmt.Sprintf("/api/v1/admin/users/%d/role", id), obj{"role": role})
	}
	_, body := get(t, admin, fmt.Sprintf("/api/v1/admin/audit-logs?filter[subject_type]=user&filter[subject_id]=%d", id))
	entries := list(body["data"])
	if len(entries) != 3 {
		t.Fatalf("%v", body)
	}
	if entries[0].(obj)["changes"].(obj)["role"].([]any)[1] != "admin" || entries[2].(obj)["changes"].(obj)["role"].([]any)[1] != "admin" {
		t.Fatalf("newest first: %v", entries)
	}
	first := entries[0].(obj)
	var name string
	_ = w.db.QueryRow(`SELECT name FROM users WHERE id = ?`, id).Scan(&name)
	if first["subject"].(obj)["label"] != name || first["actor"].(obj)["id"].(float64) != float64(adminID) || first["action"] != "user.role_changed" {
		t.Fatalf("%v", first)
	}
	// Filters by actor and action; an entry without changes shows an empty object.
	_, body = get(t, admin, fmt.Sprintf("/api/v1/admin/audit-logs?filter[actor]=%d&filter[action]=user.role_changed", adminID))
	for _, e := range list(body["data"]) {
		if e.(obj)["action"] != "user.role_changed" || e.(obj)["actor"].(obj)["id"].(float64) != float64(adminID) {
			t.Fatalf("%v", e)
		}
	}
	mustExec(t, w, `INSERT INTO admin_audit_logs (actor_id, action, subject_type, subject_id, changes, created_at) VALUES (NULL, 'lesson.published', 'lesson', 999999, NULL, NOW())`)
	_, body = get(t, admin, "/api/v1/admin/audit-logs?filter[action]=lesson.published&per_page=1")
	e := list(body["data"])[0].(obj)
	if len(e["changes"].(obj)) != 0 || e["actor"] != nil || e["subject"].(obj)["label"] != nil || body["meta"].(obj)["per_page"].(float64) != 1 {
		t.Fatalf("%v", e)
	}
	// 25 a page by default, 50 at most.
	_, body = get(t, admin, "/api/v1/admin/audit-logs")
	if body["meta"].(obj)["per_page"].(float64) != 25 {
		t.Fatalf("%v", body["meta"])
	}
	if code, _ := get(t, admin, "/api/v1/admin/audit-logs?per_page=51"); code != 422 {
		t.Fatalf("%d", code)
	}
}

func TestTheMakeAdminCommandWritesAnEntryWithNoActor(t *testing.T) {
	w := curriculumWorld(t)
	_, id := signedIn(t, w)
	var out bytes.Buffer
	if err := w.app.MakeAdmin(context.Background(), emailOf(t, w, id), &out); err != nil {
		t.Fatal(err)
	}
	rows := auditRows(t, w, "user.promoted_from_cli", id)
	if len(rows) != 1 || rows[0]["actor"].(sql.NullInt64).Valid || rows[0]["ip"].(sql.NullString).Valid {
		t.Fatalf("no actor and no address from the command line: %v", rows)
	}
	// Running it again changes nothing and records nothing.
	if err := w.app.MakeAdmin(context.Background(), emailOf(t, w, id), &out); err != nil || len(auditRows(t, w, "user.promoted_from_cli", id)) != 1 {
		t.Fatal("already an admin")
	}
}
