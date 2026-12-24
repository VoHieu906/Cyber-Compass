// Command cybercompass is the whole backend in one binary: the API server, the migrations and the
// maintenance commands (worker, scheduler and the content:* and cybercompass:* commands).
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the preferences form validates IANA names, and a distroless image has no zoneinfo

	contentfiles "cybercompass/content"
	"cybercompass/internal/app"
	"cybercompass/internal/content"
	"cybercompass/internal/platform/apispec"
	"cybercompass/internal/platform/buildinfo"
	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/db"
	"cybercompass/internal/platform/logging"
	"cybercompass/migrations"
)

type command struct {
	summary string
	run     func(ctx context.Context, args []string) error
}

var commands = map[string]command{
	"serve":                        {"Run the HTTP API", serve},
	"worker":                       {"Run the queue worker (mail and notifications; transfers later)", worker},
	"scheduler":                    {"Run the recurring tasks: reminders, pruning, queue metrics (one instance)", scheduler},
	"notifications:send-reminders": {"Send today's study reminders now (the scheduler does it hourly)", sendReminders},
	"migrate":                      {"Apply pending database migrations", migrate},
	"healthcheck":                  {"Exit 0 when the given URL answers 200 (container health checks)", healthcheck},
	"openapi:bundle":               {"Bundle api/common.yaml and internal/*/openapi.yaml into api/openapi.json", bundle},
	"cybercompass:preflight":       {"Refuse an unsafe production configuration (no database, no network)", preflight},
	"cybercompass:release":         {"The release task: preflight, migrate, content import, then the content health checks (never the demo accounts)", release},
	"content:import":               {"Import the content files (curriculum, posts, exercises, assessment)", contentImport},
	"content:export":               {"Write a course (or --post) from the database back to its YAML content file", contentExport},
	"content:package":              {"validate, import, export or overview a content package: content:package <action> [flags] [file]", contentPackage},
	"content:format-guide":         {"Generate the two AI authoring guides from their sources and the registries (--check only verifies)", formatGuide},
	"content:prune-transfers":      {"Remove expired content package transfers and stale temporary folders (the scheduler does it hourly)", pruneTransfers},
	"content:import-labs":          {"Import only the lab files (labs/*.yaml)", importLabs},
	"content:check-labs":           {"Replay every lab's reference solutions and decoys through the engines", checkLabs},
	"content:check-graphs":         {"Validate every course map and lesson architecture", checkGraphs},
	"content:upgrade-blocks":       {"Convert retired block types (zoom) and mark sections that no longer validate as broken, live, drafts and revisions (--dry-run, --report file)", upgradeBlocks},
	"content:apply-heading-levels": {"Give lessons edited in the admin the heading levels of the content files (--as <admin email>, --dry-run)", applyHeadingLevels},
	"content:check-markup":         {"List the lines of lessons and posts, live and draft, that render differently from 1.2.0 (changes nothing)", checkMarkup},
	"content:check-media":          {"List media rows whose file is missing and files with no row (changes nothing)", checkMedia},
	"content:hash-media":           {"Fill the content hash of images stored without one, so packages can reuse them (the release task runs it)", hashMedia},
	"db:seed":                      {"Seed the database: the content files and the demo accounts", seed},
	"cybercompass:make-admin":      {"Promote an existing account to admin (also lifts a suspension)", makeAdmin},
	"cybercompass:e2e-users":       {"Create or --purge throwaway accounts for end-to-end tests (local and testing only)", e2eUsers},
	"cybercompass:e2e-course-map":  {"Install or remove the test course map on Applied Cryptography (local and testing only)", e2eCourseMap},
	"version":                      {"Print the version", version},
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The first signal starts a graceful stop; a second one ends the process at once.
	go func() { <-ctx.Done(); stop() }()

	if len(os.Args) < 2 || os.Args[1] == "help" || os.Args[1] == "-h" || os.Args[1] == "--help" {
		usage()
		return
	}
	cmd, ok := commands[os.Args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	// Fail safe: without a known APP_ENV nothing runs but the two commands that need no config.
	if os.Args[1] != "version" && os.Args[1] != "healthcheck" {
		if err := config.CheckEnv(os.Getenv("APP_ENV")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if err := cmd.run(ctx, os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println("Usage: cybercompass <command> [flags]\n\nCommands:")
	names := make([]string, 0, len(commands))
	for name := range commands {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Printf("  %-16s %s\n", name, commands[name].summary)
	}
}

// load reads the configuration and builds the logger every command shares.
func load() (*app.App, error) {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return nil, fmt.Errorf("configuration:\n%w", err)
	}
	return &app.App{Config: cfg, Logger: logging.New(os.Stderr, cfg.LogFormat, cfg.LogLevel)}, nil
}

func serve(ctx context.Context, args []string) error {
	if err := flag.NewFlagSet("serve", flag.ExitOnError).Parse(args); err != nil {
		return err
	}
	a, err := load()
	if err != nil {
		return err
	}
	// Opened without a ping: the API starts and reports "degraded" while the database is down.
	pool, err := sql.Open("mysql", db.DSN(a.Config.DB))
	if err != nil {
		return err
	}
	defer pool.Close()
	a.DB = pool

	handler, err := a.Router()
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              a.Config.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute, // an 8 MB package part on a slow connection
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	a.Logger.Info("listening", "addr", srv.Addr, "env", a.Config.Env, "version", a.Config.Version)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	a.Logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func migrate(ctx context.Context, args []string) error {
	if err := flag.NewFlagSet("migrate", flag.ExitOnError).Parse(args); err != nil {
		return err
	}
	a, err := load()
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, a.Config.DB)
	if err != nil {
		return err
	}
	defer pool.Close()
	results, err := db.Migrate(ctx, pool, migrations.FS)
	if err != nil {
		return err
	}
	if len(results) == 0 {
		fmt.Println("Nothing to migrate.")
	}
	for _, r := range results {
		fmt.Printf("Migrated %s (%s)\n", r.Source.Path, r.Duration.Round(time.Millisecond))
	}
	return nil
}

func healthcheck(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("healthcheck", flag.ExitOnError)
	url := fs.String("url", "http://127.0.0.1:8080/up", "URL that must answer 200")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, *url, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d", *url, res.StatusCode)
	}
	return nil
}

func bundle(_ context.Context, args []string) error {
	fs := flag.NewFlagSet("openapi:bundle", flag.ExitOnError)
	root := fs.String("root", ".", "the backend directory")
	check := fs.Bool("check", false, "fail if api/openapi.json is not current instead of writing it")
	if err := fs.Parse(args); err != nil {
		return err
	}
	out, names, err := apispec.BundleDir(*root)
	if err != nil {
		return err
	}
	target := filepath.Join(*root, "api", "openapi.json")
	if *check {
		current, err := os.ReadFile(target) //nolint:gosec // a path under the --root the developer gave
		if err != nil || !slices.Equal(current, out) {
			return errors.New("api/openapi.json is out of date: run go generate ./... in backend/")
		}
		return nil
	}
	if err := os.WriteFile(target, out, 0o644); err != nil { //nolint:gosec // a committed, world-readable file
		return err
	}
	fmt.Printf("Bundled %d module specs (%s) into api/openapi.json\n", len(names), strings.Join(names, ", "))
	return nil
}

func version(context.Context, []string) error {
	fmt.Printf("cybercompass %s (%s, built %s; %s)\n", buildinfo.Version, buildinfo.Commit, buildinfo.BuildTime, runtime.Version())
	return nil
}

// open loads the configuration and a database pool that has answered a ping.
func open(ctx context.Context) (*app.App, func(), error) {
	a, err := load()
	if err != nil {
		return nil, nil, err
	}
	pool, err := db.Open(ctx, a.Config.DB)
	if err != nil {
		return nil, nil, err
	}
	a.DB = pool
	return a, func() { pool.Close() }, nil
}

// contentFS is the embedded content, or a directory given with --dir.
func contentFS(dir string) fs.FS {
	if dir == "" {
		return contentfiles.FS
	}
	return os.DirFS(dir)
}

func contentImport(ctx context.Context, args []string) error {
	fset := flag.NewFlagSet("content:import", flag.ExitOnError)
	force := fset.Bool("force", false, "also overwrite lessons, posts and course maps edited in the admin")
	yes := fset.Bool("yes", false, "confirm --force (it replaces admin edits with the files)")
	dir := fset.String("dir", "", "read the content from this directory instead of the files built into the binary")
	if err := fset.Parse(args); err != nil {
		return err
	}
	if *force && !*yes {
		return errors.New("--force overwrites lessons, posts and course maps edited in the admin: add --yes to confirm")
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	return a.ImportContent(ctx, contentFS(*dir), *force, os.Stdout)
}

func contentPackage(ctx context.Context, args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New("usage: content:package validate|import|export|overview [--as <admin email>] [--lesson <slug> | --post <slug>] [--sections a,b] [--course <slug>] [--chapter <n>] [--replace-map] [--json] [--out <file>] [<package file (.ccpkg.json or .ccpkg.zip)>|-]")
	}
	action := args[0]
	fset := flag.NewFlagSet("content:package", flag.ExitOnError)
	var o app.PackageOptions
	var sections string
	fset.StringVar(&o.As, "as", "", "the active admin an import or export is recorded for (their email)")
	fset.StringVar(&o.Lesson, "lesson", "", "export: the lesson slug")
	fset.StringVar(&o.Post, "post", "", "export: the post slug")
	fset.StringVar(&o.Lab, "lab", "", "export: the lab slug")
	fset.StringVar(&sections, "sections", "", "export: only these section keys or uuids, comma separated")
	fset.StringVar(&o.Course, "course", "", "overview or export: the course slug (a course export is a .ccpkg.zip: give --out)")
	fset.IntVar(&o.Chapter, "chapter", 0, "overview: only the chapter with this number in full, the other lessons as titles and objectives (0: the whole course)")
	fset.BoolVar(&o.ReplaceMap, "replace-map", false, "validate and import: let a course package replace a course map saved in the admin")
	fset.BoolVar(&o.JSON, "json", false, "print JSON (the report, or the overview) instead of text")
	fset.StringVar(&o.Out, "out", "", "write an export or overview to this file instead of standard output")
	if err := fset.Parse(args[1:]); err != nil {
		return err
	}
	o.Action, o.File = action, fset.Arg(0)
	if sections != "" {
		o.Sections = strings.Split(sections, ",")
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	return a.Package(ctx, o, os.Stdin, os.Stdout)
}

func formatGuide(ctx context.Context, args []string) error {
	fset := flag.NewFlagSet("content:format-guide", flag.ExitOnError)
	dir := fset.String("dir", "resources/content-format", "the folder with the guide sources; the guides are written next to them")
	check := fset.Bool("check", false, "fail if a guide is out of date instead of writing it")
	if err := fset.Parse(args); err != nil {
		return err
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	return a.FormatGuides(ctx, *dir, *check, os.Stdout)
}

func pruneTransfers(ctx context.Context, _ []string) error {
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	transfers, folders, err := a.PruneTransfers(ctx)
	fmt.Printf("Removed %d expired transfers and %d stale folders.\n", transfers, folders)
	return err
}

func importLabs(ctx context.Context, args []string) error {
	fset := flag.NewFlagSet("content:import-labs", flag.ExitOnError)
	force := fset.Bool("force", false, "also overwrite labs edited in the admin")
	yes := fset.Bool("yes", false, "confirm --force (it replaces admin edits with the files)")
	dir := fset.String("dir", "", "read the labs from this directory instead of the files built into the binary")
	if err := fset.Parse(args); err != nil {
		return err
	}
	if *force && !*yes {
		return errors.New("--force overwrites labs edited in the admin: add --yes to confirm")
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	return a.ImportLabs(ctx, contentFS(*dir), *force, os.Stdout)
}

func seed(ctx context.Context, args []string) error {
	fset := flag.NewFlagSet("db:seed", flag.ExitOnError)
	dir := fset.String("dir", "", "read the content from this directory instead of the files built into the binary")
	if err := fset.Parse(args); err != nil {
		return err
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	if err := a.ImportContent(ctx, contentFS(*dir), false, os.Stdout); err != nil {
		return err
	}
	return a.SeedDemoUsers(ctx, os.Stdout)
}

func worker(ctx context.Context, args []string) error {
	fset := flag.NewFlagSet("worker", flag.ExitOnError)
	concurrency := fset.Int("concurrency", 4, "jobs run at once")
	grace := fset.Duration("grace", 110*time.Second, "how long a shutdown waits for running jobs")
	health := fset.String("health-addr", ":8081", "address of GET /healthz for the container health check (empty to turn it off)")
	healthAge := fset.Duration("health-max-age", 30*time.Second, "GET /healthz fails when the claim loop has not turned for this long")
	if err := fset.Parse(args); err != nil {
		return err
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	mailer, err := a.Mailer(ctx)
	if err != nil {
		return err
	}
	w, err := a.Worker(mailer)
	if err != nil {
		return err
	}
	w.Concurrency, w.Grace = *concurrency, *grace
	if *health != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /healthz", func(rw http.ResponseWriter, r *http.Request) {
			if err := w.Healthy(r.Context(), *healthAge); err != nil {
				a.Logger.Warn("worker unhealthy", "error", err)
				rw.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			rw.WriteHeader(http.StatusOK)
		})
		srv := &http.Server{Addr: *health, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
		go func() {
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				a.Logger.Error("worker health endpoint stopped", "error", err)
			}
		}()
		defer srv.Close() //nolint:errcheck // the process is ending
	}
	a.Logger.Info("worker started", "concurrency", w.Concurrency)
	err = w.Run(ctx)
	a.Logger.Info("worker stopped")
	return err
}

func scheduler(ctx context.Context, _ []string) error {
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	sch, err := a.Scheduler()
	if err != nil {
		return err
	}
	a.Logger.Info("scheduler started")
	sch.Run(ctx)
	a.Logger.Info("scheduler stopped")
	return nil
}

func sendReminders(ctx context.Context, _ []string) error {
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	svc, err := a.Services()
	if err != nil {
		return err
	}
	n, err := svc.Notifications.SendReminders(ctx)
	fmt.Printf("Sent %d reminders.\n", n)
	return err
}

func makeAdmin(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: cybercompass cybercompass:make-admin <email>")
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	return a.MakeAdmin(ctx, args[0], os.Stdout)
}

func e2eUsers(ctx context.Context, args []string) error {
	fset := flag.NewFlagSet("cybercompass:e2e-users", flag.ExitOnError)
	learners := fset.Int("learners", 1, "learner accounts to create (0 to 20)")
	admins := fset.Int("admins", 0, "admin accounts to create (0 to 20)")
	purge := fset.Bool("purge", false, "delete every e2e-*@example.test account instead")
	clearLimits := fset.Bool("clear-limits", false, "only clear the stored rate limit windows")
	if err := fset.Parse(args); err != nil {
		return err
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	if *clearLimits {
		return a.E2EClearLimits(ctx, os.Stdout)
	}
	return a.E2EUsers(ctx, *learners, *admins, *purge, os.Stdout)
}

func e2eCourseMap(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: cybercompass cybercompass:e2e-course-map install|remove")
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	return a.E2ECourseMap(ctx, args[0], os.Stdout)
}

func contentExport(ctx context.Context, args []string) error {
	fset := flag.NewFlagSet("content:export", flag.ExitOnError)
	post := fset.Bool("post", false, "export a blog post instead of a course")
	out := fset.String("out", "content", "the content directory to write into (backend/content in development)")
	if err := fset.Parse(args); err != nil {
		return err
	}
	if fset.NArg() != 1 {
		return errors.New("usage: cybercompass content:export <slug> [--post] [--out dir]")
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	svc, err := a.Content(ctx)
	if err != nil {
		return err
	}
	var export *content.Export
	if *post {
		export, err = svc.ExportPost(ctx, fset.Arg(0))
	} else {
		export, err = svc.ExportCourse(ctx, fset.Arg(0))
	}
	if err != nil {
		return err
	}
	target := filepath.Join(*out, filepath.FromSlash(export.Path))
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(target, export.YAML, 0o644); err != nil { //nolint:gosec // a source file, world-readable
		return err
	}
	fmt.Printf("Wrote %s (%d lessons). Review the diff before committing.\n", target, export.Lessons)
	if len(export.SkippedDrafts) > 0 {
		fmt.Println("Unpublished drafts were not exported (their published version was): " + strings.Join(export.SkippedDrafts, ", "))
	}
	if len(export.EmptyChapters) > 0 {
		fmt.Println("Chapters without published lessons (kept, the importer matches chapters by position): " + strings.Join(export.EmptyChapters, ", "))
	}
	return nil
}

func checkLabs(_ context.Context, args []string) error {
	fset := flag.NewFlagSet("content:check-labs", flag.ExitOnError)
	dir := fset.String("dir", "", "a content directory with labs/*.yaml (default: the embedded content)")
	if err := fset.Parse(args); err != nil {
		return err
	}
	var files fs.FS = contentfiles.FS
	if *dir != "" {
		files = os.DirFS(*dir)
	}
	return app.CheckLabs(files, os.Stdout)
}

func checkGraphs(ctx context.Context, args []string) error {
	fset := flag.NewFlagSet("content:check-graphs", flag.ExitOnError)
	warnOnly := fset.Bool("warn-only", false, "report errors but always exit 0 (the release task)")
	if err := fset.Parse(args); err != nil {
		return err
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	content, err := a.Content(ctx)
	if err != nil {
		return err
	}
	check, err := content.CheckGraphs(ctx)
	if err != nil {
		return err
	}
	for _, e := range check.Errors {
		fmt.Println("  error " + e)
	}
	for _, w := range check.Warnings {
		fmt.Println("  warn  " + w)
	}
	fmt.Printf("Course maps: %d error(s), %d warning(s).\n", len(check.Errors), len(check.Warnings))
	if len(check.Errors) > 0 && !*warnOnly {
		return errors.New("course maps have errors")
	}
	return nil
}

// upgradeBlocks converts retired block types and marks broken sections (D105). Broken sections never
// fail it: they are kept as they were and listed, so a release goes on and an admin fixes them.
func upgradeBlocks(ctx context.Context, args []string) error {
	fset := flag.NewFlagSet("content:upgrade-blocks", flag.ExitOnError)
	dry := fset.Bool("dry-run", false, "report what would change and change nothing (it still locks the rows it reads until it ends)")
	reportFile := fset.String("report", "", "also write the full report as JSON to this file")
	if err := fset.Parse(args); err != nil {
		return err
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	content, err := a.Content(ctx)
	if err != nil {
		return err
	}
	report, err := content.UpgradeBlocks(ctx, *dry)
	if err != nil {
		return err
	}
	for _, it := range report.Items {
		fmt.Printf("  %-9s %s %s #%d (%s)\n", it.Outcome, it.Document, it.Where, it.Position, it.Type)
		for _, is := range it.Issues {
			fmt.Printf("            %s %s: %s\n", is.Path, is.Code, is.Message)
		}
	}
	verb := "Upgraded"
	if *dry {
		verb = "Dry run, nothing changed"
	}
	fmt.Printf("%s: %d converted, %d broken, %d cleared.\n", verb, report.Converted, report.Broken, report.Cleared)
	if *reportFile != "" {
		b, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(*reportFile, append(b, '\n'), 0o600)
	}
	return nil
}

func applyHeadingLevels(ctx context.Context, args []string) error {
	fset := flag.NewFlagSet("content:apply-heading-levels", flag.ExitOnError)
	as := fset.String("as", "", "the active admin the new revisions are recorded for (their email)")
	dry := fset.Bool("dry-run", false, "report what would change and change nothing")
	if err := fset.Parse(args); err != nil {
		return err
	}
	if fset.NArg() > 0 { // flag parsing stops at the first stray word: a --dry-run after it must not be lost
		return fmt.Errorf("unexpected argument %q", fset.Arg(0))
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	return a.ApplyHeadingLevels(ctx, contentfiles.FS, *as, *dry, os.Stdout)
}

func checkMarkup(ctx context.Context, args []string) error {
	if err := flag.NewFlagSet("content:check-markup", flag.ExitOnError).Parse(args); err != nil {
		return err
	}
	composition, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	content, err := composition.Content(ctx)
	if err != nil {
		return err
	}
	return content.CheckMarkup(ctx, os.Stdout)
}

func checkMedia(ctx context.Context, args []string) error {
	if err := flag.NewFlagSet("content:check-media", flag.ExitOnError).Parse(args); err != nil {
		return err
	}
	a, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	content, err := a.Content(ctx)
	if err != nil {
		return err
	}
	check, err := content.CheckMedia(ctx)
	if err != nil {
		return err
	}
	for _, m := range check.Missing {
		fmt.Println("  missing " + m)
	}
	for _, o := range check.Orphans {
		fmt.Println("  orphan  " + o)
	}
	fmt.Printf("Media: %d row(s), %d file(s), %d missing, %d orphan.\n", check.Rows, check.Files, len(check.Missing), len(check.Orphans))
	if len(check.Missing) > 0 {
		return errors.New("media rows have no file (content:import restores the ones that come from content files)")
	}
	return nil
}

func hashMedia(ctx context.Context, args []string) error {
	if err := flag.NewFlagSet("content:hash-media", flag.ExitOnError).Parse(args); err != nil {
		return err
	}
	composition, done, err := open(ctx)
	if err != nil {
		return err
	}
	defer done()
	content, err := composition.Content(ctx)
	if err != nil {
		return err
	}
	report, err := content.HashMedia(ctx)
	if report != nil {
		for _, missing := range report.Missing {
			fmt.Println("  missing " + missing)
		}
		fmt.Printf("Image hashes: %d filled, %d without a file.\n", report.Hashed, len(report.Missing))
	}
	return err
}

func preflight(_ context.Context, args []string) error {
	if err := flag.NewFlagSet("cybercompass:preflight", flag.ExitOnError).Parse(args); err != nil {
		return err
	}
	a, err := load()
	if err != nil {
		return err
	}
	return app.RunPreflight(a.Config, os.Stdout)
}

// release is what every deployment runs once, as its own task and never on container start (two api
// tasks would race): the preflight first, so an unsafe configuration stops it before anything
// changes; then the migrations; then the stored blocks upgraded (D105) and the images hashed
// (D123); then the content (idempotent, admin edits kept); then the health of the course maps
// (warnings only) and the replay of every lab's solutions and decoys.
func release(ctx context.Context, args []string) error {
	if err := flag.NewFlagSet("cybercompass:release", flag.ExitOnError).Parse(args); err != nil {
		return err
	}
	a, err := load()
	if err != nil {
		return err
	}
	if err := app.RunPreflight(a.Config, os.Stdout); err != nil {
		return err
	}
	steps := []struct {
		name string
		run  func(context.Context, []string) error
		args []string
	}{
		{"migrate", migrate, nil},
		{"content:upgrade-blocks", upgradeBlocks, nil},
		{"content:hash-media", hashMedia, nil},
		{"content:import", contentImport, nil},
		{"content:check-graphs", checkGraphs, []string{"--warn-only"}},
		{"content:check-labs", checkLabs, nil},
	}
	for _, s := range steps {
		fmt.Println("== " + s.name)
		if err := s.run(ctx, s.args); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
	}
	fmt.Printf("Release %s (%s) complete.\n", buildinfo.Version, buildinfo.Commit)
	return nil
}
