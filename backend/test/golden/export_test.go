package golden

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"

	contentfiles "cybercompass/content"
	"cybercompass/internal/app"
	"cybercompass/internal/platform/config"
	"cybercompass/testkit"
)

// TestExportRoundTrip: content:export writes files that import back to the same rows. Every course
// and post is imported and exported, the exported files replace the originals in a copy of the
// content tree, and that copy is imported into a second, fresh database: it must equal the
// golden rows, so nothing the export leaves out can hide behind rows already there.
func TestExportRoundTrip(t *testing.T) {
	if *update {
		t.Skip("updating")
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	cfg.UploadsRoot = t.TempDir()
	a := &app.App{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: testkit.NewDB(t)}
	ctx := context.Background()
	if err := a.ImportContent(ctx, contentfiles.FS, false, io.Discard); err != nil {
		t.Fatal(err)
	}

	tree := contentTree(t)
	svc, err := a.Content(ctx)
	if err != nil {
		t.Fatal(err)
	}
	exported := 0
	for name := range tree {
		dir, file := path.Split(name)
		slug := strings.TrimSuffix(file, ".yaml")
		switch dir {
		case "courses/":
			e, err := svc.ExportCourse(ctx, slug)
			if err != nil {
				t.Fatal(err)
			}
			tree[name] = &fstest.MapFile{Data: e.YAML}
			exported++
		case "posts/":
			if !strings.HasSuffix(file, ".yaml") {
				continue
			}
			e, err := svc.ExportPost(ctx, slug)
			if err != nil {
				t.Fatal(err)
			}
			tree[name] = &fstest.MapFile{Data: e.YAML}
			exported++
		}
	}
	if exported != 11 {
		t.Fatalf("exported %d files, want 10 courses and 1 post", exported)
	}

	fresh := &app.App{Config: cfg, Logger: a.Logger, DB: testkit.NewExtraDB(t, "rt")}
	if err := fresh.ImportContent(ctx, tree, false, io.Discard); err != nil {
		t.Fatalf("the exported files do not import: %v", err)
	}
	got := dump(t, fresh.DB)
	want := readGolden(t)
	for _, table := range Tables {
		if diff := cmp.Diff(want[table.Name], got[table.Name]); diff != "" {
			t.Errorf("after re-importing the exported files, %s differs from the golden file:\n%s", table.Name, truncate(diff, 3000))
		}
	}
}

// D113: a content file's heading levels import, export only where they are 2 or 3, and import back.
func TestExportKeepsHeadingLevels(t *testing.T) {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	cfg.UploadsRoot = t.TempDir()
	a := &app.App{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: testkit.NewExtraDB(t, "lv1")}
	ctx := context.Background()
	post := `slug: levels
title: Levels
summary: Headings at three levels.
tags: [docs]
published_at: "2026-12-21"
sections:
  - type: prose
    heading: Top
    payload: {text: One.}
  - type: prose
    heading: Part
    heading_level: 2
    payload: {text: Two.}
  - type: prose
    heading: Detail
    heading_level: 3
    payload: {text: Three.}
`
	tree := contentTree(t)
	tree["posts/levels.yaml"] = &fstest.MapFile{Data: []byte(post)}
	if err := a.ImportContent(ctx, tree, false, io.Discard); err != nil {
		t.Fatal(err)
	}
	svc, err := a.Content(ctx)
	if err != nil {
		t.Fatal(err)
	}
	e, err := svc.ExportPost(ctx, "levels")
	if err != nil {
		t.Fatal(err)
	}
	out := string(e.YAML)
	if strings.Count(out, "heading_level:") != 2 || !strings.Contains(out, "heading_level: 2") || !strings.Contains(out, "heading_level: 3") {
		t.Errorf("levels 2 and 3 only are exported:\n%s", out)
	}
	fresh := &app.App{Config: cfg, Logger: a.Logger, DB: testkit.NewExtraDB(t, "lv2")}
	tree["posts/levels.yaml"] = &fstest.MapFile{Data: e.YAML}
	if err := fresh.ImportContent(ctx, tree, false, io.Discard); err != nil {
		t.Fatalf("the export does not import: %v", err)
	}
	levels := func(db *sql.DB) []string {
		var out []string
		for _, r := range dump(t, db)["post_sections"] {
			if r["post"] == "levels" {
				out = append(out, fmt.Sprint(r["heading"], " ", r["heading_level"]))
			}
		}
		sort.Strings(out)
		return out
	}
	if got, want := levels(fresh.DB), levels(a.DB); fmt.Sprint(got) != "[Detail 3 Part 2 Top 1]" || cmp.Diff(want, got) != "" {
		t.Errorf("levels after the round trip: %v, before: %v", got, want)
	}
}

// contentTree is a writable copy of the embedded content files.
func contentTree(t *testing.T) fstest.MapFS {
	t.Helper()
	tree := fstest.MapFS{}
	err := fs.WalkDir(contentfiles.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(contentfiles.FS, p)
		tree[p] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}
