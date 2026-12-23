// Package notifications owns the learner's notifications, their preferences and the one-off keys
// (ARCHITECTURE §6.5, D34). Other modules never write here: they raise events, and the listeners
// in this package create the notifications.
package notifications

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"cybercompass/internal/notifications/apigen"
	"cybercompass/internal/notifications/store"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
	"cybercompass/internal/platform/mail"
	"cybercompass/internal/platform/queue"
)

// The notification types, in the order the preferences list them.
const (
	Recommendation  = "recommendation"
	LessonCompleted = "lesson_completed"
	Milestone       = "milestone"
	Reminder        = "reminder"
	AssessmentScore = "assessment_result"
)

var types = []string{Recommendation, LessonCompleted, Milestone, Reminder, AssessmentScore}

// Streaks is what the reminder needs from the progress module: the learner's current streak.
type Streaks interface {
	CurrentStreak(ctx context.Context, userID uint64) (int, error)
}

// Service creates and serves notifications.
type Service struct {
	db          *sql.DB
	q           *store.Queries
	frontendURL string
	streaks     Streaks
	now         func() time.Time
}

// New builds the service; frontendURL is the web app's origin, for the links in emails.
func New(db *sql.DB, frontendURL string, streaks Streaks) *Service {
	return &Service{db: db, q: store.New(db), frontendURL: frontendURL, streaks: streaks, now: time.Now}
}

// Claim claims a one-off key for a learner: true the first time, ever (deleting the notification
// does not free it). Milestones use it before they are announced.
func (s *Service) Claim(ctx context.Context, userID uint64, key string) (bool, error) {
	n, err := s.q.ClaimSend(ctx, store.ClaimSendParams{UserID: userID, Key: key})
	return n == 1, err
}

type channels struct{ inApp, email bool }

// channelsOf reads the learner's channels for a type: the stored row, else in the app on, email off.
func (s *Service) channelsOf(ctx context.Context, userID uint64, typ string) (channels, error) {
	rows, err := s.q.PreferencesOf(ctx, userID)
	if err != nil {
		return channels{}, err
	}
	for _, r := range rows {
		if string(r.Type) == typ {
			return channels{inApp: r.InApp, email: r.Email}, nil
		}
	}
	return channels{inApp: true}, nil
}

// messageKey picks the email wording: milestones have one per kind.
func messageKey(typ string, params map[string]any) string {
	if typ == Milestone {
		return Milestone + "_" + fmt.Sprint(params["kind"])
	}
	if typ == Recommendation && params["kind"] == "course" {
		return Recommendation + "_course"
	}
	return typ
}

// Notify tells a learner something, by their preferences, now. A suspended account gets nothing.
// onceKey, when set, is claimed in the same transaction, so a retry or a second worker never sends
// it twice; the claim is skipped (nothing sent) when both channels are off. It says whether
// anything was sent.
func (s *Service) Notify(ctx context.Context, userID uint64, typ string, params map[string]any, url, onceKey string) (bool, error) {
	who, err := s.q.Recipient(ctx, userID)
	if err != nil {
		return false, err
	}
	if who.Suspended {
		return false, nil
	}
	ch, err := s.channelsOf(ctx, userID, typ)
	if err != nil || (!ch.inApp && !ch.email) {
		return false, err
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	if onceKey != "" {
		if n, err := q.ClaimSend(ctx, store.ClaimSendParams{UserID: userID, Key: onceKey}); err != nil || n == 0 {
			return false, err
		}
	}
	if ch.inApp {
		if err := q.InsertNotification(ctx, store.InsertNotificationParams{
			ID: uuid.NewString(), UserID: userID, Type: typ, Params: raw, Url: url, CreatedAt: s.now().UTC(),
		}); err != nil {
			return false, err
		}
	}
	if ch.email {
		data := map[string]any{"name": who.Name, "url": s.frontendURL + url}
		for k, v := range params {
			data[k] = fmt.Sprint(v)
		}
		if err := queue.Enqueue(ctx, tx, mail.JobKind, mail.Job{To: who.Email, Template: "notification." + messageKey(typ, params), Locale: text(who.Locale), Data: data}); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

func view(id, typ string, params json.RawMessage, url string, readAt sql.NullTime, createdAt time.Time) apigen.Notification {
	n := apigen.Notification{Id: uuid.MustParse(id), Type: apigen.NotificationType(typ), Url: url, CreatedAt: createdAt}
	_ = json.Unmarshal(params, &n.Params)
	if n.Params == nil {
		n.Params = map[string]any{}
	}
	n.ReadAt.SetNull()
	if readAt.Valid {
		n.ReadAt.Set(readAt.Time)
	}
	return n
}

// List is the learner's notifications, newest first, with the page meta.
func (s *Service) List(ctx context.Context, userID uint64, unreadOnly bool, page, perPage int) ([]apigen.Notification, apicommon.PageMeta, error) {
	all := int64(1)
	if unreadOnly {
		all = 0
	}
	total, err := s.q.CountNotifications(ctx, store.CountNotificationsParams{UserID: userID, All: all})
	if err != nil {
		return nil, apicommon.PageMeta{}, err
	}
	rows, err := s.q.ListNotifications(ctx, store.ListNotificationsParams{UserID: userID, All: all, Limit: int32(perPage), Offset: int32((page - 1) * perPage)}) //nolint:gosec // bounded by the spec
	if err != nil {
		return nil, apicommon.PageMeta{}, err
	}
	out := make([]apigen.Notification, len(rows))
	for i, r := range rows {
		out[i] = view(r.ID, r.Type, r.Params, r.Url, r.ReadAt, r.CreatedAt)
	}
	return out, apicommon.PageMeta{Page: page, PerPage: perPage, Total: int(total), LastPage: max(1, (int(total)+perPage-1)/perPage)}, nil
}

// UnreadCount is what the header polls.
func (s *Service) UnreadCount(ctx context.Context, userID uint64) (int, error) {
	n, err := s.q.CountNotifications(ctx, store.CountNotificationsParams{UserID: userID, All: 0})
	return int(n), err
}

func (s *Service) one(ctx context.Context, userID uint64, id string) (apigen.Notification, error) {
	r, err := s.q.GetNotification(ctx, store.GetNotificationParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return apigen.Notification{}, httpx.ErrNotFound
	}
	if err != nil {
		return apigen.Notification{}, err
	}
	return view(r.ID, r.Type, r.Params, r.Url, r.ReadAt, r.CreatedAt), nil
}

// Read marks one notification read (already read stays as it was); 404 for another learner's.
func (s *Service) Read(ctx context.Context, userID uint64, id string) (apigen.Notification, error) {
	if _, err := s.one(ctx, userID, id); err != nil {
		return apigen.Notification{}, err
	}
	if _, err := s.q.MarkRead(ctx, store.MarkReadParams{ReadAt: sql.NullTime{Time: s.now().UTC(), Valid: true}, ID: id, UserID: userID}); err != nil {
		return apigen.Notification{}, err
	}
	return s.one(ctx, userID, id)
}

// ReadAll marks every unread notification read and says how many there were.
func (s *Service) ReadAll(ctx context.Context, userID uint64) (int, error) {
	n, err := s.q.MarkAllRead(ctx, store.MarkAllReadParams{ReadAt: sql.NullTime{Time: s.now().UTC(), Valid: true}, UserID: userID})
	return int(n), err
}

// Delete removes one notification; 404 for another learner's.
func (s *Service) Delete(ctx context.Context, userID uint64, id string) error {
	n, err := s.q.DeleteNotification(ctx, store.DeleteNotificationParams{ID: id, UserID: userID})
	if err == nil && n == 0 {
		return httpx.ErrNotFound
	}
	return err
}

// Preferences lists every type with its channels (defaults for the unchanged ones).
func (s *Service) Preferences(ctx context.Context, userID uint64) ([]apigen.Preference, error) {
	out := make([]apigen.Preference, len(types))
	for i, t := range types {
		ch, err := s.channelsOf(ctx, userID, t)
		if err != nil {
			return nil, err
		}
		out[i] = apigen.Preference{Type: apigen.NotificationType(t), InApp: ch.inApp, Email: ch.email}
	}
	return out, nil
}

// SetPreferences stores the rows sent and returns the full list.
func (s *Service) SetPreferences(ctx context.Context, userID uint64, rows []apigen.Preference) ([]apigen.Preference, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	for _, r := range rows {
		if err := q.UpsertPreference(ctx, store.UpsertPreferenceParams{UserID: userID, Type: store.NotificationPreferencesType(r.Type), InApp: r.InApp, Email: r.Email}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Preferences(ctx, userID)
}

// text reads a CAST(... AS CHAR) column, which the driver hands over as bytes.
func text(v any) string {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return fmt.Sprint(v)
}
