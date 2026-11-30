package content

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"testing"

	"github.com/google/go-cmp/cmp"

	contentfiles "cybercompass/content"
	"cybercompass/internal/app"
	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/db"
	"cybercompass/testkit"
)

const fixture = "../fixtures/content/import.json"

var record = flag.Bool("record", false, "record the fixture from the Laravel reference database (ORACLE_REF_HOST, ORACLE_REF_PORT)")

// TestRecordFromReference writes the fixture from the reference database, where the Laravel
// reference ran `php artisan migrate:fresh` and `db:seed --class=ContentSeeder` on the original
// PHP content files. Run by hand (go-migration-plan G.2):
//
//	ORACLE_REF_HOST=host.docker.internal ORACLE_REF_PORT=3308 go test ./test/oracle/content -run Record -record
func TestRecordFromReference(t *testing.T) {
	if !*record {
		t.Skip("records only with -record")
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DB.Host = os.Getenv("ORACLE_REF_HOST")
	if cfg.DB.Port, err = strconv.Atoi(os.Getenv("ORACLE_REF_PORT")); err != nil {
		t.Fatal("ORACLE_REF_PORT:", err)
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, cfg.DB)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	dump, err := Dump(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(dump, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fixture, append(data, '\n'), 0o644); err != nil { //nolint:gosec // a committed fixture
		t.Fatal(err)
	}
	for _, table := range Tables {
		t.Logf("%s: %d rows", table.Name, len(dump[table.Name]))
	}
}

// TestImportMatchesReference imports the YAML content into a fresh database and requires exactly
// the rows the Laravel reference wrote from the PHP files; a second import must change nothing.
func TestImportMatchesReference(t *testing.T) {
	if *record {
		t.Skip("recording")
	}
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string][]map[string]any
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	cfg.UploadsRoot = t.TempDir()
	a := &app.App{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: testkit.NewDB(t)}
	ctx := context.Background()

	for run := 1; run <= 2; run++ {
		if err := a.ImportContent(ctx, contentfiles.FS, false, io.Discard); err != nil {
			t.Fatalf("import %d: %v", run, err)
		}
		got, err := Dump(ctx, a.DB)
		if err != nil {
			t.Fatal(err)
		}
		// Round-trip through JSON so both sides hold the same value types.
		raw, _ := json.Marshal(got)
		var normalized map[string][]map[string]any
		if err := json.Unmarshal(raw, &normalized); err != nil {
			t.Fatal(err)
		}
		for _, table := range Tables {
			if diff := cmp.Diff(want[table.Name], normalized[table.Name]); diff != "" {
				t.Errorf("import %d, table %s differs from the reference (-reference +go):\n%s", run, table.Name, truncate(diff, 4000))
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
	t.Logf("%d tables, %d rows equal to the reference", len(Tables), rows)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + fmt.Sprintf("\n... (%d more bytes)", len(s)-n)
}
