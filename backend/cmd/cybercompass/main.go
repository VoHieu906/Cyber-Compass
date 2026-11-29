// Command cybercompass is the whole backend in one binary: the API server, the migrations and the
// maintenance commands. Later phases add worker, scheduler and the content:* and cybercompass:*
// commands (go-migration-plan section F).
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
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

	"cybercompass/internal/app"
	"cybercompass/internal/platform/apispec"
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
	"serve":          {"Run the HTTP API", serve},
	"migrate":        {"Apply pending database migrations", migrate},
	"healthcheck":    {"Exit 0 when the given URL answers 200 (container health checks)", healthcheck},
	"openapi:bundle": {"Bundle api/common.yaml and internal/*/openapi.yaml into api/openapi.json", bundle},
	"version":        {"Print the version", version},
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
	a, err := load()
	if err != nil {
		return err
	}
	fmt.Printf("cybercompass %s (%s)\n", a.Config.Version, runtime.Version())
	return nil
}
