package content

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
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
// reference, so nothing the export leaves out can hide behind rows already there.
func TestExportRoundTrip(t *testing.T) {
	if *record {
		t.Skip("recording")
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

	tree := fstest.MapFS{}
	err = fs.WalkDir(contentfiles.FS, ".", func(p string, d fs.DirEntry, err error) error {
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
	if exported != 9 {
		t.Fatalf("exported %d files, want 8 courses and 1 post", exported)
	}

	fresh := &app.App{Config: cfg, Logger: a.Logger, DB: testkit.NewExtraDB(t, "rt")}
	if err := fresh.ImportContent(ctx, tree, false, io.Discard); err != nil {
		t.Fatalf("the exported files do not import: %v", err)
	}
	got, err := Dump(ctx, fresh.DB)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	var normalized map[string][]map[string]any
	if err := json.Unmarshal(raw, &normalized); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string][]map[string]any
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	for _, table := range Tables {
		if diff := cmp.Diff(want[table.Name], normalized[table.Name]); diff != "" {
			t.Errorf("after re-importing the exported files, %s differs from the reference:\n%s", table.Name, truncate(diff, 3000))
		}
	}
}
