// Package admin is user administration and the append-only audit log (ARCHITECTURE §6.6). It
// reads accounts and changes them only through the auth module's transactional methods
// (deps.go), writing the audit entry in the same transaction; other modules write the log through
// Service.Record.
package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/oapi-codegen/nullable"

	"cybercompass/internal/admin/apigen"
	"cybercompass/internal/admin/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
	"cybercompass/internal/platform/httpx/middleware"
	"cybercompass/internal/platform/like"
	"cybercompass/internal/platform/storage"
)

// Defaults and caps of the two lists.
const (
	usersPerPage = 20
	auditPerPage = 25
	maxPerPage   = 50
)

// Service is the admin use cases.
type Service struct {
	db       *sql.DB
	q        *store.Queries
	accounts Accounts
	disk     storage.Disk
}

// New builds the service.
func New(db *sql.DB, accounts Accounts, disk storage.Disk) *Service {
	return &Service{db: db, q: store.New(db), accounts: accounts, disk: disk}
}

func perPage(v *int, def int) int {
	if v == nil || *v < 1 {
		return def
	}
	return min(*v, maxPerPage)
}

func timeOf(t sql.NullTime) nullable.Nullable[time.Time] {
	var n nullable.Nullable[time.Time]
	if t.Valid {
		return nullable.NewNullableWithValue(t.Time)
	}
	n.SetNull()
	return n
}

func (s *Service) avatar(path sql.NullString) nullable.Nullable[string] {
	var n nullable.Nullable[string]
	if path.Valid && path.String != "" {
		return nullable.NewNullableWithValue(s.disk.URL(path.String))
	}
	n.SetNull()
	return n
}

// ---- users ----

// ListUsers is the user list of §6.6.
func (s *Service) ListUsers(ctx context.Context, actor uint64, p apigen.ListAdminUsersParams) ([]apigen.AdminUser, apicommon.PageMeta, error) {
	q := strings.TrimSpace(deref(p.Q))
	role, status := "", ""
	if p.Filter != nil {
		if p.Filter.Role != nil {
			role = string(*p.Filter.Role)
		}
		if p.Filter.Status != nil {
			status = string(*p.Filter.Status)
		}
	}
	sort := "-created_at"
	if p.Sort != nil {
		sort = string(*p.Sort)
	}
	page, size := 1, perPage(p.PerPage, usersPerPage)
	if p.Page != nil {
		page = max(1, *p.Page)
	}
	pattern := ""
	if q != "" {
		pattern = like.Pattern(q)
	}
	total, err := s.q.CountUsers(ctx, store.CountUsersParams{Q: q, Pattern: pattern, Role: store.UsersRole(role), Status: status})
	if err != nil {
		return nil, apicommon.PageMeta{}, err
	}
	rows, err := s.q.ListUsers(ctx, store.ListUsersParams{Q: q, Pattern: pattern, Role: store.UsersRole(role), Status: status, Sort: sort, Limit: int32(size), Offset: int32((page - 1) * size)}) //nolint:gosec // bounded by the spec
	if err != nil {
		return nil, apicommon.PageMeta{}, err
	}
	out := make([]apigen.AdminUser, len(rows))
	for i, r := range rows {
		out[i] = s.user(actor, r.ID, r.Name, r.Email, string(r.Role), r.SuspendedAt, r.EmailVerifiedAt, r.CreatedAt, r.LastLoginAt, r.AvatarPath)
	}
	return out, apicommon.PageMeta{Page: page, PerPage: size, Total: int(total), LastPage: max(1, (int(total)+size-1)/size)}, nil
}

// text reads a CAST(... AS CHAR) column, which the driver hands over as bytes.
func text(v any) string {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return fmt.Sprint(v)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s *Service) user(actor, id uint64, name, email, role string, suspended, verified, created, login sql.NullTime, avatar sql.NullString) apigen.AdminUser {
	status := apigen.AdminUserStatus("active")
	if suspended.Valid {
		status = "suspended"
	}
	return apigen.AdminUser{
		Id: int(id), Name: name, Email: email, Role: apigen.AdminUserRole(role), Status: status, AvatarUrl: s.avatar(avatar), //nolint:gosec // an auto-increment id
		EmailVerified: verified.Valid, CreatedAt: timeOf(created), LastLoginAt: timeOf(login), IsSelf: actor == id,
	}
}

// User is one user's detail.
func (s *Service) User(ctx context.Context, actor, id uint64) (apigen.AdminUserDetail, error) {
	r, err := s.q.UserDetail(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return apigen.AdminUserDetail{}, httpx.ErrNotFound
	}
	if err != nil {
		return apigen.AdminUserDetail{}, err
	}
	base := s.user(actor, r.ID, r.Name, r.Email, string(r.Role), r.SuspendedAt, r.EmailVerifiedAt, r.CreatedAt, r.LastLoginAt, r.AvatarPath)
	enrolled, err := s.q.UserEnrollments(ctx, id)
	if err != nil {
		return apigen.AdminUserDetail{}, err
	}
	completed, err := s.q.UserCompletedLessons(ctx, id)
	if err != nil {
		return apigen.AdminUserDetail{}, err
	}
	active, err := s.q.ActiveAdminCount(ctx)
	if err != nil {
		return apigen.AdminUserDetail{}, err
	}
	entries, err := s.audit(ctx, store.ListAuditParams{Actor: sql.NullInt64{Valid: true}, SubjectType: "user", SubjectID: sql.NullInt64{Int64: int64(id), Valid: true}, Limit: 10}) //nolint:gosec // an auto-increment id
	if err != nil {
		return apigen.AdminUserDetail{}, err
	}
	out := apigen.AdminUserDetail{
		Id: base.Id, Name: base.Name, Email: base.Email, Role: apigen.AdminUserDetailRole(base.Role), Status: apigen.AdminUserDetailStatus(base.Status),
		AvatarUrl: base.AvatarUrl, EmailVerified: base.EmailVerified, CreatedAt: base.CreatedAt, LastLoginAt: base.LastLoginAt, IsSelf: base.IsSelf,
		Locale: text(r.Locale), IsLastActiveAdmin: r.Role == "admin" && !r.SuspendedAt.Valid && active == 1,
		Stats: apigen.UserStats{Enrollments: int(enrolled), CompletedLessons: int(completed)}, RecentActivity: entries,
	}
	out.EducationLevel.SetNull()
	if r.EducationLevel.Valid {
		out.EducationLevel = nullable.NewNullableWithValue(string(r.EducationLevel.UserProfilesEducationLevel))
	}
	out.Suspension.SetNull()
	if r.SuspendedAt.Valid {
		sus := apigen.Suspension{At: r.SuspendedAt.Time}
		sus.Reason.SetNull()
		if r.SuspensionReason.Valid {
			sus.Reason = nullable.NewNullableWithValue(r.SuspensionReason.String)
		}
		out.Suspension = nullable.NewNullableWithValue(sus)
	}
	return out, nil
}

// inTx runs one admin change and its audit entry in one transaction.
func (s *Service) inTx(ctx context.Context, f func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func user(actor *uint64, id uint64) Entry {
	return Entry{Actor: actor, SubjectType: "user", SubjectID: &id}
}

// ChangeRole changes a role (no entry when it already is that role).
func (s *Service) ChangeRole(ctx context.Context, actor, id uint64, role string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		from, changed, err := s.accounts.ChangeRole(ctx, tx, actor, id, role)
		if err != nil || !changed {
			return err
		}
		e := user(&actor, id)
		e.Action, e.Changes = "user.role_changed", map[string]any{"role": []string{from, role}}
		return s.Record(ctx, tx, e)
	})
}

// Suspend suspends an account for a reason.
func (s *Service) Suspend(ctx context.Context, actor, id uint64, reason string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.accounts.Suspend(ctx, tx, actor, id, reason); err != nil {
			return err
		}
		e := user(&actor, id)
		e.Action, e.Changes = "user.suspended", map[string]any{"reason": reason}
		return s.Record(ctx, tx, e)
	})
}

// Reactivate lifts a suspension.
func (s *Service) Reactivate(ctx context.Context, actor, id uint64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		previous, err := s.accounts.Reactivate(ctx, tx, id)
		if err != nil {
			return err
		}
		e := user(&actor, id)
		e.Action, e.Changes = "user.reactivated", map[string]any{"previous_reason": previous}
		return s.Record(ctx, tx, e)
	})
}

// SendPasswordReset emails the user a reset link.
func (s *Service) SendPasswordReset(ctx context.Context, actor, id uint64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.accounts.SendReset(ctx, tx, id); err != nil {
			return err
		}
		e := user(&actor, id)
		e.Action = "user.password_reset_sent"
		return s.Record(ctx, tx, e)
	})
}

// ---- overview ----

// Overview is the counts and the latest actions.
func (s *Service) Overview(ctx context.Context) (apigen.AdminOverview, error) {
	c, err := s.q.UserCounts(ctx)
	if err != nil {
		return apigen.AdminOverview{}, err
	}
	rows, err := s.q.LessonCountsByStatus(ctx)
	if err != nil {
		return apigen.AdminOverview{}, err
	}
	out := apigen.AdminOverview{Users: apigen.UserCounts{Total: int(c.Total), Admins: int(c.Admins), Suspended: int(c.Suspended), NewLast7Days: int(c.NewLast7Days), ActiveLast7Days: int(c.ActiveLast7Days)}}
	for _, r := range rows {
		switch r.Status {
		case "draft":
			out.Lessons.Draft = int(r.Total)
		case "published":
			out.Lessons.Published = int(r.Total)
		case "archived":
			out.Lessons.Archived = int(r.Total)
		}
	}
	out.RecentActivity, err = s.audit(ctx, store.ListAuditParams{Actor: sql.NullInt64{Valid: true}, SubjectID: sql.NullInt64{Valid: true}, Limit: 5})
	return out, err
}

// ---- the audit log ----

// AuditLog lists entries newest first.
func (s *Service) AuditLog(ctx context.Context, p apigen.ListAuditLogsParams) ([]apigen.AuditEntry, apicommon.PageMeta, error) {
	var actor, subjectID int64
	var subjectType, action string
	if f := p.Filter; f != nil {
		if f.Actor != nil {
			actor = int64(*f.Actor)
		}
		if f.SubjectId != nil {
			subjectID = int64(*f.SubjectId)
		}
		subjectType, action = deref(f.SubjectType), deref(f.Action)
	}
	page, size := 1, perPage(p.PerPage, auditPerPage)
	if p.Page != nil {
		page = max(1, *p.Page)
	}
	total, err := s.q.CountAudit(ctx, store.CountAuditParams{Actor: sql.NullInt64{Int64: actor, Valid: true}, SubjectType: subjectType, SubjectID: sql.NullInt64{Int64: subjectID, Valid: true}, Action: action})
	if err != nil {
		return nil, apicommon.PageMeta{}, err
	}
	entries, err := s.audit(ctx, store.ListAuditParams{
		Actor: sql.NullInt64{Int64: actor, Valid: true}, SubjectType: subjectType, SubjectID: sql.NullInt64{Int64: subjectID, Valid: true}, Action: action,
		Limit: int32(size), Offset: int32((page - 1) * size), //nolint:gosec // bounded by the spec
	})
	return entries, apicommon.PageMeta{Page: page, PerPage: size, Total: int(total), LastPage: max(1, (int(total)+size-1)/size)}, err
}

// audit reads entries and names their subjects with one query per subject type.
func (s *Service) audit(ctx context.Context, p store.ListAuditParams) ([]apigen.AuditEntry, error) {
	rows, err := s.q.ListAudit(ctx, p)
	if err != nil {
		return nil, err
	}
	ids := map[string][]uint64{}
	for _, r := range rows {
		if r.SubjectID.Valid {
			ids[r.SubjectType] = append(ids[r.SubjectType], uint64(r.SubjectID.Int64)) //nolint:gosec // an auto-increment id
		}
	}
	labels := map[string]map[uint64]string{}
	for typ, list := range ids {
		m, err := s.labels(ctx, typ, list)
		if err != nil {
			return nil, err
		}
		labels[typ] = m
	}
	out := make([]apigen.AuditEntry, len(rows))
	for i, r := range rows {
		e := apigen.AuditEntry{Id: int(r.ID), Action: r.Action, Changes: map[string]any{}, CreatedAt: timeOf(sql.NullTime{Time: r.CreatedAt, Valid: true})} //nolint:gosec // an auto-increment id
		e.Actor.SetNull()
		if r.ActorID.Valid {
			e.Actor = nullable.NewNullableWithValue(apigen.AuditActor{Id: int(r.ActorID.Int64), Name: r.ActorName.String})
		}
		e.Subject = apigen.AuditSubject{Type: r.SubjectType}
		e.Subject.Id.SetNull()
		e.Subject.Label.SetNull()
		if r.SubjectID.Valid {
			e.Subject.Id = nullable.NewNullableWithValue(int(r.SubjectID.Int64))
			if label, ok := labels[r.SubjectType][uint64(r.SubjectID.Int64)]; ok { //nolint:gosec // an auto-increment id
				e.Subject.Label = nullable.NewNullableWithValue(label)
			}
		}
		if len(r.Changes) > 0 {
			_ = json.Unmarshal(r.Changes, &e.Changes)
			if e.Changes == nil {
				e.Changes = map[string]any{}
			}
		}
		out[i] = e
	}
	return out, nil
}

type label struct {
	ID    uint64
	Label string
}

func (s *Service) labels(ctx context.Context, typ string, ids []uint64) (map[uint64]string, error) {
	var rows []label
	switch typ {
	case "user":
		r, err := s.q.UserNames(ctx, ids)
		for _, x := range r {
			rows = append(rows, label{x.ID, x.Label})
		}
		if err != nil {
			return nil, err
		}
	case "lesson":
		r, err := s.q.LessonTitles(ctx, ids)
		for _, x := range r {
			rows = append(rows, label{x.ID, x.Label})
		}
		if err != nil {
			return nil, err
		}
	case "post":
		r, err := s.q.PostTitles(ctx, ids)
		for _, x := range r {
			rows = append(rows, label{x.ID, x.Label})
		}
		if err != nil {
			return nil, err
		}
	case "lab":
		r, err := s.q.LabTitles(ctx, ids)
		for _, x := range r {
			rows = append(rows, label{x.ID, x.Label})
		}
		if err != nil {
			return nil, err
		}
	case "chapter":
		r, err := s.q.ChapterTitles(ctx, ids)
		for _, x := range r {
			rows = append(rows, label{x.ID, x.Label})
		}
		if err != nil {
			return nil, err
		}
	case "course":
		r, err := s.q.CourseTitles(ctx, ids)
		for _, x := range r {
			rows = append(rows, label{x.ID, x.Label})
		}
		if err != nil {
			return nil, err
		}
	case "media":
		r, err := s.q.MediaAlts(ctx, ids)
		for _, x := range r {
			rows = append(rows, label{x.ID, x.Label})
		}
		if err != nil {
			return nil, err
		}
	}
	out := make(map[uint64]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.Label
	}
	return out, nil
}

// ---- writing the log ----

// Entry is one audit entry to write.
type Entry struct {
	Actor       *uint64 // nil from the command line
	Action      string  // user.role_changed, lesson.published, ...
	SubjectType string  // user, lesson, chapter, ...
	SubjectID   *uint64
	Changes     map[string]any // usually {field: [from, to]} plus context such as a reason
}

// redacted are the keys that never reach the log, at any depth.
var redacted = map[string]bool{"password": true, "password_confirmation": true, "current_password": true, "remember_token": true, "token": true, "secret": true}

func redact(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if !redacted[strings.ToLower(k)] {
				out[k] = redact(val)
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = redact(val)
		}
		return out
	}
	return v
}

// redactAny redacts whatever the caller passes (typed maps, slices, structs) by way of its JSON form.
func redactAny(v any) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, err
	}
	return redact(generic), nil
}

// Record appends an entry inside the caller's transaction, so the change and its record stand or fall
// together. The address is the request's (empty from the command line).
func (s *Service) Record(ctx context.Context, tx *sql.Tx, e Entry) error {
	var changes json.RawMessage
	if len(e.Changes) > 0 {
		var err error
		clean, err := redactAny(e.Changes)
		if err != nil {
			return err
		}
		if changes, err = json.Marshal(clean); err != nil {
			return err
		}
	}
	ip := sql.NullString{}
	if r := httpx.RequestFrom(ctx); r != nil {
		ip = sql.NullString{String: middleware.ClientIP(r), Valid: true}
	}
	actor, subject := sql.NullInt64{}, sql.NullInt64{}
	if e.Actor != nil {
		actor = sql.NullInt64{Int64: int64(*e.Actor), Valid: true} //nolint:gosec // an auto-increment id
	}
	if e.SubjectID != nil {
		subject = sql.NullInt64{Int64: int64(*e.SubjectID), Valid: true} //nolint:gosec // an auto-increment id
	}
	return s.q.WithTx(tx).InsertAudit(ctx, store.InsertAuditParams{ActorID: actor, Action: e.Action, SubjectType: e.SubjectType, SubjectID: subject, Changes: changes, Ip: ip})
}
