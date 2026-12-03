package app

import (
	"context"
	"database/sql"

	"cybercompass/internal/admin"
	"cybercompass/internal/assessment"
	"cybercompass/internal/auth"
	"cybercompass/internal/blog"
	"cybercompass/internal/careers"
	"cybercompass/internal/catalog"
	"cybercompass/internal/content"
	"cybercompass/internal/content/authoring"
	"cybercompass/internal/content/packages"
	"cybercompass/internal/content/transfers"
	"cybercompass/internal/labs"
	"cybercompass/internal/learning"
	"cybercompass/internal/notifications"
	"cybercompass/internal/platform/events"
	"cybercompass/internal/platform/ratelimit"
	"cybercompass/internal/platform/storage"
	"cybercompass/internal/profile"
	"cybercompass/internal/progress"
	"cybercompass/internal/roadmap"
	"cybercompass/internal/search"
)

// Services are the modules and platform services every entry point (the server, the commands, the
// tests) builds the same way. This file is where modules meet: each module declares what it needs
// in its deps.go, and the adapters below implement it over the module that provides it.
type Services struct {
	Auth          *auth.Service
	Profile       *profile.Service
	Limits        *ratelimit.Limiters
	Content       *content.Service
	Catalog       *catalog.Service
	Careers       *careers.Service
	Blog          *blog.Service
	Search        *search.Service
	Learning      *learning.Service
	Assessment    *assessment.Service
	Roadmap       *roadmap.Service
	Progress      *progress.Service
	Notifications *notifications.Service
	Labs          *labs.Service
	LabAdmin      *labs.Admin
	Admin         *admin.Service
	Authoring     *authoring.Service
	Packages      *packages.Service
	Transfers     *transfers.Service
	Events        *events.Bus
}

// Services wires the modules over the app's database.
func (a *App) Services() (*Services, error) {
	if a.services == nil {
		svc, err := a.buildServices()
		if err != nil {
			return nil, err
		}
		a.services = svc
	}
	return a.services, nil
}

func (a *App) buildServices() (*Services, error) {
	disk, err := a.Disk(context.Background())
	if err != nil {
		return nil, err
	}
	window := ratelimit.Window{DB: a.DB}
	accounts := &accountsForProfile{}
	prof := profile.New(a.DB, accounts, disk)
	au := auth.New(a.DB, a.Config.Session, prof, window, auth.ResetConfig{FrontendURL: a.Config.FrontendURL})
	accounts.svc = au
	cont, err := a.Content(context.Background())
	if err != nil {
		return nil, err
	}
	cat := catalog.New(a.DB, cont)
	bus := events.New(a.Logger)
	assess := assessment.New(a.DB, prof, bus)
	labSvc := labs.New(a.DB, labs.Default(), bus)
	road := roadmap.New(a.DB, &scoresForRoadmap{assess})
	streaks := &streaksForNotifications{}
	notif := notifications.New(a.DB, a.Config.FrontendURL, streaks)
	prog := progress.New(a.DB, &roadmapForProgress{road}, &coursesForProgress{cat}, notif, bus)
	streaks.prog = prog
	listen(bus, prog, notif)
	adm := admin.New(a.DB, &accountsForAdmin{au}, disk)
	authoring := cont.NewAuthoring(&auditForContent{adm}, bus)
	labAdmin := labs.NewAdmin(a.DB, labSvc, &auditForLabs{adm})
	pkgs := cont.NewPackages(&auditForContent{adm}, authoring)
	pkgs.RegisterLabs(&labsForPackages{labAdmin})
	blobs, err := a.TransferBlobs(context.Background())
	if err != nil {
		return nil, err
	}
	return &Services{
		Content:       cont,
		Catalog:       cat,
		Careers:       careers.New(a.DB, &coursesForCareers{cat}),
		Blog:          blog.New(a.DB, cont, disk),
		Search:        search.New(a.DB),
		Learning:      learning.New(a.DB, cont, cat, practiceLabs(labSvc), bus),
		Assessment:    assess,
		Roadmap:       road,
		Progress:      prog,
		Notifications: notif,
		Labs:          labSvc,
		LabAdmin:      labAdmin,
		Admin:         adm,
		Authoring:     authoring,
		Packages:      pkgs,
		Transfers:     transfers.New(a.DB, blobs, pkgs, &auditForContent{adm}, a.Logger),
		Events:        bus,
		Auth:          au,
		Profile:       prof,
		Limits:        &ratelimit.Limiters{Memory: ratelimit.NewMemory(), Window: window, InternalToken: a.Config.InternalAPIToken},
	}, nil
}

// Disk is the uploads disk: a local directory served under /storage in development, or the S3
// bucket (UPLOADS_DISK=s3). Content images and avatars are stored through it.
func (a *App) Disk(ctx context.Context) (storage.Disk, error) {
	if a.Config.UploadsDisk == "s3" {
		return storage.NewS3(ctx, a.Config.S3)
	}
	return storage.Local{Root: a.Config.UploadsRoot, BaseURL: a.Config.URL + "/storage"}, nil
}

// TransferBlobs is the disk content package uploads and exports live on between steps: a local
// directory in development, the private transfers bucket (TRANSFERS_DISK=s3) in production.
func (a *App) TransferBlobs(ctx context.Context) (storage.Blobs, error) {
	if a.Config.TransfersDisk == "s3" {
		c := a.Config.S3
		c.Bucket = a.Config.TransfersBucket
		return storage.NewS3Blobs(ctx, c)
	}
	return storage.LocalBlobs{Root: a.Config.TransfersRoot}, nil
}

// accountsForProfile implements profile.Accounts over the auth module.
type accountsForProfile struct{ svc *auth.Service }

func (a *accountsForProfile) Account(ctx context.Context, id uint64) (profile.Account, error) {
	acc, err := a.svc.Account(ctx, id)
	return profile.Account{
		ID: acc.ID, Name: acc.Name, Email: acc.Email, Role: acc.Role,
		EmailVerifiedAt: acc.EmailVerifiedAt, CreatedAt: acc.CreatedAt,
	}, err
}

func (a *accountsForProfile) Rename(ctx context.Context, tx *sql.Tx, id uint64, name string) error {
	return a.svc.Rename(ctx, tx, id, name)
}

func (a *accountsForProfile) ChangePassword(ctx context.Context, userID uint64, current, next, confirmation string) error {
	return a.svc.ChangePassword(ctx, userID, current, next, confirmation)
}

// coursesForCareers implements careers.Courses over the catalog: the course card has one builder.
type coursesForCareers struct{ cat *catalog.Service }

func (c *coursesForCareers) InDomains(ctx context.Context, ids []uint64) ([]careers.SuggestedCourse, error) {
	found, err := c.cat.InDomains(ctx, ids)
	out := make([]careers.SuggestedCourse, len(found))
	for i, f := range found {
		out[i] = careers.SuggestedCourse{Course: f.Course, DomainID: f.DomainID, Difficulty: f.Difficulty}
	}
	return out, err
}

// listen registers every domain event listener (ARCHITECTURE D33): the one place where events
// meet the modules that react to them. Progress records activity and finds milestones first;
// notifications then tell the learner.
func listen(bus *events.Bus, prog *progress.Service, notif *notifications.Service) {
	events.On(bus, prog.LessonStarted)
	events.On(bus, prog.LessonCompleted)
	events.On(bus, prog.ExerciseSubmitted)
	events.On(bus, prog.AssessmentSubmitted)
	events.On(bus, prog.LabCompleted)
	events.On(bus, notif.LessonCompleted)
	events.On(bus, notif.AssessmentSubmitted)
	events.On(bus, notif.MilestoneReached)
	events.On(bus, notif.LessonPublished)
}

// roadmapForProgress implements progress.Roadmap over the roadmap module.
type roadmapForProgress struct{ svc *roadmap.Service }

func (r *roadmapForProgress) Summary(ctx context.Context, userID uint64, limit int) (*progress.RoadmapSummary, error) {
	s, err := r.svc.Summary(ctx, userID, limit)
	if s == nil || err != nil {
		return nil, err
	}
	out := &progress.RoadmapSummary{Career: s.Career, CareerSlug: s.CareerSlug, CompletionPercent: s.CompletionPercent}
	for _, l := range s.Next {
		out.Next = append(out.Next, progress.OpenLesson(l))
	}
	return out, nil
}

// coursesForProgress implements progress.Courses over the catalog.
type coursesForProgress struct{ svc *catalog.Service }

func (c *coursesForProgress) Enrolled(ctx context.Context, userID uint64) ([]progress.EnrolledCourse, error) {
	found, err := c.svc.Enrolled(ctx, userID)
	out := make([]progress.EnrolledCourse, len(found))
	for i, f := range found {
		out[i] = progress.EnrolledCourse(f)
	}
	return out, err
}

func (c *coursesForProgress) CompletedLessons(ctx context.Context, userID uint64) (int, error) {
	return c.svc.CompletedLessons(ctx, userID)
}

// accountsForAdmin implements admin.Accounts over the auth module.
type accountsForAdmin struct{ svc *auth.Service }

func (a *accountsForAdmin) ChangeRole(ctx context.Context, tx *sql.Tx, actor, id uint64, role string) (string, bool, error) {
	return a.svc.ChangeRole(ctx, tx, actor, id, role)
}

func (a *accountsForAdmin) Suspend(ctx context.Context, tx *sql.Tx, actor, id uint64, reason string) error {
	return a.svc.AdminSuspend(ctx, tx, actor, id, reason)
}

func (a *accountsForAdmin) Reactivate(ctx context.Context, tx *sql.Tx, id uint64) (string, error) {
	return a.svc.AdminReactivate(ctx, tx, id)
}

func (a *accountsForAdmin) SendReset(ctx context.Context, tx *sql.Tx, id uint64) error {
	return a.svc.AdminResetIn(ctx, tx, id)
}

// streaksForNotifications implements notifications.Streaks over progress (set once both exist).
type streaksForNotifications struct{ prog *progress.Service }

func (s *streaksForNotifications) CurrentStreak(ctx context.Context, userID uint64) (int, error) {
	st, err := s.prog.StreakFor(ctx, userID)
	return st.Current, err
}

// practiceLabs implements learning.PracticeLabs over the labs module: the offered labs of a lesson.
func practiceLabs(svc *labs.Service) learning.PracticeLabs {
	return func(ctx context.Context, lessonID uint64) ([]learning.Lab, error) {
		found, err := svc.ForLesson(ctx, lessonID)
		out := make([]learning.Lab, len(found))
		for i, f := range found {
			out[i] = learning.Lab(f)
		}
		return out, err
	}
}

// scoresForRoadmap implements roadmap.Scores over the assessment module: the learner's latest
// submitted attempt and its domain scores.
type scoresForRoadmap struct{ svc *assessment.Service }

func (s *scoresForRoadmap) LatestScores(ctx context.Context, userID uint64) (*roadmap.Latest, error) {
	l, err := s.svc.LatestScores(ctx, userID)
	if l == nil || err != nil {
		return nil, err
	}
	out := &roadmap.Latest{AttemptID: l.AttemptID, Domains: map[string]roadmap.DomainScore{}}
	for slug, d := range l.Domains {
		out.Domains[slug] = roadmap.DomainScore{Score: d.Score, Band: d.Band}
	}
	return out, nil
}

// auditForContent implements content.AuditWriter over admin.Service.Record: the one way to write
// the audit log, in the transaction of the change.
type auditForContent struct{ svc *admin.Service }

func (a *auditForContent) Record(ctx context.Context, tx *sql.Tx, e content.AuditEntry) error {
	return a.svc.Record(ctx, tx, admin.Entry{Actor: &e.Actor, Action: e.Action, SubjectType: e.SubjectType, SubjectID: &e.SubjectID, Changes: e.Changes})
}

// auditForLabs implements labs.AuditWriter over admin.Service.Record: the one way to write the audit
// log, in the transaction of the change. A subject id of 0 is an entry with no single subject.
type auditForLabs struct{ svc *admin.Service }

func (a *auditForLabs) Record(ctx context.Context, tx *sql.Tx, e labs.AuditEntry) error {
	entry := admin.Entry{Actor: &e.Actor, Action: e.Action, SubjectType: e.SubjectType, Changes: e.Changes}
	if e.SubjectID != 0 {
		entry.SubjectID = &e.SubjectID
	}
	return a.svc.Record(ctx, tx, entry)
}

// labsForPackages implements packages.Labs over the labs admin: the `lab` package kind reaches the
// one lab validator and the draft writer through it (D76, D81).
type labsForPackages struct{ adm *labs.Admin }

func (l *labsForPackages) PlanLab(ctx context.Context, slug string, fields map[string]any) (packages.LabPlan, error) {
	p, err := l.adm.PlanPackage(ctx, slug, fields)
	out := packages.LabPlan{ID: p.ID, Exists: p.Exists, Lock: p.Lock, Title: p.Title, Fingerprint: p.Fingerprint, After: p.After, Definition: p.Definition,
		Issues: p.Issues, Warnings: p.Warnings, Breaking: p.Breaking}
	for _, f := range p.Fields {
		out.Fields = append(out.Fields, packages.FieldChange{Field: f.Field, Change: f.Change})
	}
	return out, err
}

func (l *labsForPackages) ImportLabIn(ctx context.Context, tx *sql.Tx, actor uint64, slug string, def map[string]any, lock uint32, audit map[string]any) (uint64, error) {
	return l.adm.ImportPackageIn(ctx, tx, actor, slug, def, lock, audit)
}

func (l *labsForPackages) LabWorkingCopy(ctx context.Context, id uint64) (string, map[string]any, string, error) {
	return l.adm.ExportCopy(ctx, id)
}

func (l *labsForPackages) LabExample(engine, path string) any { return labs.Example(engine, path) }
