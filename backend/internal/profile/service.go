// Package profile is the signed-in user's own data: personal information, preferences, the
// learning goal and the password form (go-migration-plan B.2). It owns user_profiles,
// learning_goals and learning_goal_domains, and it builds the one user view the API answers with.
package profile

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
	"cybercompass/internal/platform/i18n"
	"cybercompass/internal/profile/store"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Service holds the profile use cases.
type Service struct {
	db       *sql.DB
	q        *store.Queries
	accounts Accounts
}

// New builds the service.
func New(db *sql.DB, accounts Accounts) *Service {
	return &Service{db: db, q: store.New(db), accounts: accounts}
}

// Create makes the profile row in the registration transaction, in the visitor's language.
func (s *Service) Create(ctx context.Context, tx *sql.Tx, userID uint64, locale string) error {
	if !i18n.Valid(locale) {
		locale = i18n.Supported[0]
	}
	return s.q.WithTx(tx).InsertProfile(ctx, store.InsertProfileParams{UserID: userID, Locale: store.UserProfilesLocale(locale)})
}

// View is the user as the API shows it: account, profile and learning goal. Every endpoint that
// answers with the user comes here, so the shape has one builder.
func (s *Service) View(ctx context.Context, userID uint64) (apicommon.User, error) {
	acc, err := s.accounts.Account(ctx, userID)
	if err != nil {
		return apicommon.User{}, err
	}
	profile := apicommon.UserProfile{Locale: apicommon.UserProfileLocale(i18n.Supported[0]), Theme: apicommon.System, CompassEnabled: true, Shortcuts: apicommon.Shortcuts{}}
	row, err := s.q.ProfileByUser(ctx, userID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// An account without a profile row reads as the defaults; the first save creates it.
	case err != nil:
		return apicommon.User{}, err
	default:
		profile = s.profileView(row)
	}
	goal, err := s.goalView(ctx, userID)
	if err != nil {
		return apicommon.User{}, err
	}
	return apicommon.User{
		Id:   apicommon.Id(acc.ID), //nolint:gosec // an auto-increment id is positive
		Name: acc.Name, Email: acc.Email, Role: apicommon.UserRole(acc.Role),
		EmailVerifiedAt: acc.EmailVerifiedAt, CreatedAt: acc.CreatedAt, Profile: profile, LearningGoal: goal,
	}, nil
}

func (s *Service) profileView(r store.ProfileByUserRow) apicommon.UserProfile {
	p := apicommon.UserProfile{
		Phone: nullStr(r.Phone), Timezone: nullStr(r.Timezone),
		Locale: apicommon.UserProfileLocale(r.Locale), Theme: apicommon.UserProfileTheme(r.Theme),
		CompassEnabled: r.CompassEnabled, Shortcuts: apicommon.Shortcuts{},
	}
	if r.AvatarPath.Valid {
		// The avatar URL needs the storage disk; it arrives with the avatar upload in Phase 2b.
		p.AvatarUrl = nil
	}
	if r.DateOfBirth.Valid {
		d := openapi_types.Date{Time: r.DateOfBirth.Time}
		p.DateOfBirth = &d
	}
	if r.EducationLevel.Valid {
		e := apicommon.UserProfileEducationLevel(r.EducationLevel.UserProfilesEducationLevel)
		p.EducationLevel = &e
	}
	if len(r.Shortcuts) > 0 {
		_ = json.Unmarshal(r.Shortcuts, &p.Shortcuts) // stored only after validation
		if p.Shortcuts == nil {
			p.Shortcuts = apicommon.Shortcuts{}
		}
	}
	return p
}

func (s *Service) goalView(ctx context.Context, userID uint64) (*apicommon.LearningGoal, error) {
	g, err := s.q.GoalByUser(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	slugs, err := s.q.GoalDomains(ctx, g.ID)
	if err != nil {
		return nil, err
	}
	if slugs == nil {
		slugs = []string{}
	}
	out := &apicommon.LearningGoal{Domains: slugs}
	if g.CareerSlug.Valid {
		out.Career = &struct {
			Slug  string `json:"slug"`
			Title string `json:"title"`
		}{Slug: g.CareerSlug.String, Title: g.CareerTitle.String}
	}
	if g.SelfLevel.Valid {
		l := apicommon.LearningGoalSelfLevel(g.SelfLevel.LearningGoalsSelfLevel)
		out.SelfLevel = &l
	}
	if g.WeeklyMinutes.Valid {
		m := int(g.WeeklyMinutes.Int16)
		out.WeeklyMinutes = &m
	}
	return out, nil
}

// ProfileInput is the personal information form. Phone and date of birth are optional; a name is
// required.
type ProfileInput struct {
	Name           string
	Phone          *string
	DateOfBirth    *time.Time
	EducationLevel *string
}

var phonePattern = regexp.MustCompile(`^\+?[0-9\s\-().]{6,32}$`)

// UpdateProfile saves personal information. Blank text is trimmed, and a blank phone becomes none.
func (s *Service) UpdateProfile(ctx context.Context, userID uint64, in ProfileInput) error {
	var issues []httpx.Issue
	name := strings.TrimSpace(in.Name)
	if name == "" {
		issues = append(issues, issue("name", "min_length", map[string]any{"min": 1}))
	}
	var phone sql.NullString
	if in.Phone != nil {
		if p := strings.TrimSpace(*in.Phone); p != "" {
			if !phonePattern.MatchString(p) {
				issues = append(issues, issue("phone", "pattern", nil))
			}
			phone = sql.NullString{String: p, Valid: true}
		}
	}
	var dob sql.NullTime
	if in.DateOfBirth != nil {
		d := in.DateOfBirth.UTC()
		if !d.After(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)) || !d.Before(time.Now().UTC().Truncate(24*time.Hour)) {
			issues = append(issues, issue("date_of_birth", "date_range", map[string]any{"after": "1900-01-01", "before": "today"}))
		}
		dob = sql.NullTime{Time: d, Valid: true}
	}
	if len(issues) > 0 {
		return httpx.Validation(issues...)
	}
	var edu store.NullUserProfilesEducationLevel
	if in.EducationLevel != nil {
		edu = store.NullUserProfilesEducationLevel{UserProfilesEducationLevel: store.UserProfilesEducationLevel(*in.EducationLevel), Valid: true}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	if err := s.accounts.Rename(ctx, tx, userID, name); err != nil {
		return err
	}
	q := s.q.WithTx(tx)
	if err := q.EnsureProfile(ctx, userID); err != nil {
		return err
	}
	if err := q.UpdateProfile(ctx, store.UpdateProfileParams{Phone: phone, DateOfBirth: dob, EducationLevel: edu, UserID: userID}); err != nil {
		return err
	}
	return tx.Commit()
}

// PreferencesInput holds what the preferences form sent; a nil field is unchanged. Shortcuts, when
// not nil, replaces the whole map.
type PreferencesInput struct {
	Locale         *string
	Theme          *string
	Timezone       *string
	CompassEnabled *bool
	Shortcuts      apicommon.Shortcuts
}

// actionID is the shape of a keyboard shortcut action id (D53).
var (
	actionID = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*(\.[a-z][a-zA-Z0-9]*){0,3}$`)
	codeName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,31}$`)
)

// UpdatePreferences saves language, theme, timezone, the compass switch and shortcuts. The shape of
// a shortcut belongs to the web app (D53), so only its form is checked here.
func (s *Service) UpdatePreferences(ctx context.Context, userID uint64, in PreferencesInput) error {
	var issues []httpx.Issue
	if in.Timezone != nil {
		if _, err := time.LoadLocation(*in.Timezone); err != nil || *in.Timezone == "Local" || *in.Timezone == "" {
			issues = append(issues, issue("timezone", "timezone", nil))
		}
	}
	issues = append(issues, checkShortcuts(in.Shortcuts)...)
	if len(issues) > 0 {
		return httpx.Validation(issues...)
	}

	arg := store.UpdatePreferencesParams{UserID: userID, SetShortcuts: false}
	if in.Locale != nil {
		arg.Locale = store.NullUserProfilesLocale{UserProfilesLocale: store.UserProfilesLocale(*in.Locale), Valid: true}
	}
	if in.Theme != nil {
		arg.Theme = store.NullUserProfilesTheme{UserProfilesTheme: store.UserProfilesTheme(*in.Theme), Valid: true}
	}
	if in.Timezone != nil {
		arg.Timezone = sql.NullString{String: *in.Timezone, Valid: true}
	}
	if in.CompassEnabled != nil {
		arg.CompassEnabled = sql.NullBool{Bool: *in.CompassEnabled, Valid: true}
	}
	if in.Shortcuts != nil {
		raw, err := json.Marshal(in.Shortcuts)
		if err != nil {
			return err
		}
		arg.SetShortcuts, arg.Shortcuts = true, json.RawMessage(raw)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	if err := q.EnsureProfile(ctx, userID); err != nil {
		return err
	}
	if err := q.UpdatePreferences(ctx, arg); err != nil {
		return err
	}
	return tx.Commit()
}

func checkShortcuts(m apicommon.Shortcuts) []httpx.Issue {
	var issues []httpx.Issue
	for action, b := range m {
		path := "shortcuts." + action
		if !actionID.MatchString(action) || len(action) > 64 {
			issues = append(issues, issue("shortcuts", "pattern", nil))
			continue
		}
		if b == nil {
			continue // disabled
		}
		if (b.Code == nil) == (b.Key == nil) {
			issues = append(issues, issue(path, "invalid", nil)) // exactly one of code and key
		}
		if b.Code != nil && !codeName.MatchString(*b.Code) {
			issues = append(issues, issue(path+".code", "pattern", nil))
		}
	}
	return issues
}

// GoalInput is the learning goal form: a field that is not Set is unchanged; a Set field with a
// nil value clears it. Domains, when not nil, replaces the list.
type GoalInput struct {
	Career        Optional[string]
	SelfLevel     Optional[string]
	WeeklyMinutes Optional[int]
	Domains       []string
}

// Optional is a value that may be absent, null, or set.
type Optional[T any] struct {
	Set   bool
	Value *T
}

// UpdateLearningGoal creates or updates the goal. Careers and domains are named by slug; a career
// must be published. Changing the career never rebuilds the roadmap (D26).
func (s *Service) UpdateLearningGoal(ctx context.Context, userID uint64, in GoalInput) error {
	var issues []httpx.Issue
	var careerID sql.NullInt64
	if in.Career.Set && in.Career.Value != nil {
		id, err := s.q.PublishedCareerID(ctx, *in.Career.Value)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			issues = append(issues, issue("career", "exists", nil))
		case err != nil:
			return err
		default:
			careerID = sql.NullInt64{Int64: int64(id), Valid: true} //nolint:gosec // an id from the database
		}
	}
	var domainIDs []uint64
	if in.Domains != nil {
		found := map[string]uint64{}
		if len(in.Domains) > 0 {
			rows, err := s.q.DomainIDsBySlugs(ctx, in.Domains)
			if err != nil {
				return err
			}
			for _, r := range rows {
				found[r.Slug] = r.ID
			}
		}
		for i, slug := range in.Domains {
			id, ok := found[slug]
			if !ok {
				issues = append(issues, issue(fmt.Sprintf("domains.%d", i), "exists", nil))
				continue
			}
			domainIDs = append(domainIDs, id)
		}
	}
	if len(issues) > 0 {
		return httpx.Validation(issues...)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	q := s.q.WithTx(tx)
	if err := q.EnsureGoal(ctx, userID); err != nil {
		return err
	}
	arg := store.UpdateGoalParams{UserID: userID, SetCareer: in.Career.Set, SetLevel: in.SelfLevel.Set, SetMinutes: in.WeeklyMinutes.Set}
	if careerID.Valid {
		arg.CareerID = careerID.Int64
	}
	if in.SelfLevel.Value != nil {
		arg.SelfLevel = *in.SelfLevel.Value
	}
	if in.WeeklyMinutes.Value != nil {
		arg.WeeklyMinutes = *in.WeeklyMinutes.Value
	}
	if err := q.UpdateGoal(ctx, arg); err != nil {
		return err
	}
	if in.Domains != nil {
		goalID, err := q.GoalID(ctx, userID)
		if err != nil {
			return err
		}
		if err := q.ClearGoalDomains(ctx, goalID); err != nil {
			return err
		}
		for _, id := range domainIDs {
			if err := q.AddGoalDomain(ctx, store.AddGoalDomainParams{LearningGoalID: goalID, DomainID: id}); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// ChangePassword changes the password and ends every session of the user (J5).
func (s *Service) ChangePassword(ctx context.Context, userID uint64, current, next, confirmation string) error {
	return s.accounts.ChangePassword(ctx, userID, current, next, confirmation)
}

func issue(path, code string, params map[string]any) httpx.Issue {
	return httpx.Issue{Path: path, Code: code, Params: params, Message: message(code, params)}
}

func message(code string, params map[string]any) string {
	switch code {
	case "timezone":
		return "This is not a timezone name."
	case "exists":
		return "This does not exist."
	case "date_range":
		return fmt.Sprintf("The date must be after %v and before %v.", params["after"], params["before"])
	}
	return httpx.IssueMessage(code, params)
}

func nullStr(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}
