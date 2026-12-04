package golden

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"

	contentfiles "cybercompass/content"
	"cybercompass/internal/app"
	"cybercompass/internal/platform/config"
	"cybercompass/testkit"
)

const golden = "testdata/content.golden.json"

var update = flag.Bool("update", false, "rewrite "+golden+" from the current import (review the diff)")

// asJSONValues round-trips a dump through JSON so both sides hold the same value types.
func asJSONValues(t *testing.T, dump map[string][]map[string]any) map[string][]map[string]any {
	t.Helper()
	raw, err := json.Marshal(dump)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string][]map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// importedDB imports the embedded content files (curriculum, posts, exercises, assessment and
// labs) into a fresh database as many times as asked.
func importedDB(t *testing.T, imports int) *app.App {
	t.Helper()
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	cfg.UploadsRoot = t.TempDir()
	a := &app.App{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: testkit.NewDB(t)}
	for i := 1; i <= imports; i++ {
		if err := a.ImportContent(context.Background(), contentfiles.FS, false, io.Discard); err != nil {
			t.Fatalf("import %d: %v", i, err)
		}
	}
	return a
}

func dump(t *testing.T, db *sql.DB) map[string][]map[string]any {
	t.Helper()
	rows, err := Dump(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	return asJSONValues(t, rows)
}

func readGolden(t *testing.T) map[string][]map[string]any {
	t.Helper()
	data, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string][]map[string]any
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	return want
}

// TestUpdateGolden rewrites the golden file; it runs only with -update.
func TestUpdateGolden(t *testing.T) {
	if !*update {
		t.Skip("rewrites the golden file only with -update")
	}
	data, err := json.MarshalIndent(dump(t, importedDB(t, 1).DB), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(golden, append(data, '\n'), 0o644); err != nil { //nolint:gosec // a committed test file
		t.Fatal(err)
	}
}

// TestImportMatchesGolden imports the content files into a fresh database and requires the rows
// of the golden file, labs included; a second import must change nothing.
func TestImportMatchesGolden(t *testing.T) {
	if *update {
		t.Skip("updating")
	}
	want := readGolden(t)
	a := importedDB(t, 1)
	for run := 1; run <= 2; run++ {
		if run == 2 {
			if err := a.ImportContent(context.Background(), contentfiles.FS, false, io.Discard); err != nil {
				t.Fatal(err)
			}
		}
		got := dump(t, a.DB)
		for _, table := range Tables {
			if diff := cmp.Diff(want[table.Name], got[table.Name]); diff != "" {
				t.Errorf("import %d, table %s differs from the golden file (-golden +import):\n%s", run, table.Name, truncate(diff, 4000))
			}
		}
		if t.Failed() {
			return
		}
	}
	rows := 0
	for _, table := range Tables {
		rows += len(want[table.Name])
	}
	t.Logf("%d tables, %d rows equal to the golden file", len(Tables), rows)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + fmt.Sprintf("\n... (%d more bytes)", len(s)-n)
}
