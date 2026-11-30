package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

type ownership struct {
	Owners map[string][]string          `yaml:"owners"`
	Reads  map[string]map[string]string `yaml:"reads"`
}

var (
	comment = regexp.MustCompile(`--[^\n]*`)
	writes  = regexp.MustCompile("(?i)\\b(?:INSERT\\s+(?:IGNORE\\s+)?INTO|REPLACE\\s+INTO|UPDATE|DELETE\\s+FROM)\\s+`?([a-z0-9_]+)`?")
	reads   = regexp.MustCompile("(?i)\\b(?:FROM|JOIN)\\s+`?([a-z0-9_]+)`?")
	// Statements the scanner cannot attribute safely (multi-table writes, comma joins) are refused.
	unclear  = regexp.MustCompile("(?i)\\bUPDATE\\s+`?[a-z0-9_]+`?(?:\\s+\\w+)?\\s+JOIN\\b|\\bDELETE\\s+\\w+\\s+FROM\\b|\\bFROM\\s+`?[a-z0-9_]+`?(?:\\s+\\w+)?\\s*,")
	keywords = map[string]bool{"select": true, "dual": true}
	// The UPDATE of an upsert names columns, not a table.
	upsert = regexp.MustCompile(`(?i)ON\s+DUPLICATE\s+KEY\s+UPDATE`)
)

// scanSQL lists the tables each query file writes and reads.
func scanSQL(sql string) (written, read []string) {
	sql = comment.ReplaceAllString(sql, "")
	sql = upsert.ReplaceAllString(sql, "ON DUPLICATE SET")
	for _, m := range writes.FindAllStringSubmatch(sql, -1) {
		written = append(written, strings.ToLower(m[1]))
	}
	for _, m := range reads.FindAllStringSubmatch(sql, -1) {
		if t := strings.ToLower(m[1]); !keywords[t] {
			read = append(read, t)
		}
	}
	return written, read
}

// TestSQLOwnership: a module writes only its own tables and reads another module's table only when
// tables.yaml lists it with a reason.
func TestSQLOwnership(t *testing.T) {
	data, err := os.ReadFile("tables.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var own ownership
	if err := yaml.UnmarshalWithOptions(data, &own, yaml.Strict()); err != nil {
		t.Fatal(err)
	}
	owner := map[string]string{}
	for module, tables := range own.Owners {
		for _, table := range tables {
			if prev, dup := owner[table]; dup {
				t.Fatalf("%s is owned by both %s and %s", table, prev, module)
			}
			owner[table] = module
		}
	}
	files, err := filepath.Glob("../../*/queries/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 3 {
		t.Fatalf("found only %d query files", len(files))
	}
	var problems []string
	for _, f := range files {
		module := filepath.Base(filepath.Dir(filepath.Dir(f)))
		sql, err := os.ReadFile(f) //nolint:gosec // a repository file
		if err != nil {
			t.Fatal(err)
		}
		if m := unclear.FindString(comment.ReplaceAllString(string(sql), "")); m != "" {
			problems = append(problems, f+": "+strings.TrimSpace(m)+"...: write multi-table statements and comma joins as JOINs on one written table, so ownership can be checked")
		}
		written, read := scanSQL(string(sql))
		for _, table := range written {
			if owner[table] != module {
				problems = append(problems, f+": writes "+table+", which belongs to "+ownerOf(owner, table))
			}
		}
		for _, table := range read {
			if owner[table] == module {
				continue
			}
			if _, allowed := own.Reads[module][table]; !allowed {
				problems = append(problems, f+": reads "+table+" ("+ownerOf(owner, table)+") without an entry under reads."+module+" in tables.yaml")
			}
		}
	}
	if len(problems) > 0 {
		t.Fatalf("SQL ownership:\n  %s", strings.Join(problems, "\n  "))
	}
}

func ownerOf(owner map[string]string, table string) string {
	if m, ok := owner[table]; ok {
		return "module " + m
	}
	return "no module: give it an owner in tables.yaml"
}

func TestSQLScanner(t *testing.T) {
	w, r := scanSQL("-- name: X :exec\nINSERT INTO lessons (a) SELECT id FROM courses c JOIN `domains` d ON d.id = c.domain_id WHERE EXISTS (SELECT 1 FROM lesson_drafts)\nON DUPLICATE KEY UPDATE title = VALUES(title);\nUPDATE topics SET x = 1;\nDELETE FROM skills WHERE id = ?;")
	if strings.Join(w, ",") != "lessons,topics,skills" || strings.Join(r, ",") != "courses,domains,lesson_drafts,skills" {
		t.Fatalf("writes %v reads %v", w, r)
	}
	if w, _ := scanSQL("INSERT IGNORE INTO career_2 (a) VALUES (1); REPLACE INTO posts (a) VALUES (1);"); strings.Join(w, ",") != "career_2,posts" {
		t.Fatalf("writes %v", w)
	}
	for _, sql := range []string{"UPDATE lessons l JOIN courses c ON c.id = l.course_id SET c.title = 'x'", "DELETE s FROM skills s JOIN domains d", "SELECT 1 FROM lessons l, courses c"} {
		if unclear.FindString(sql) == "" {
			t.Errorf("not refused: %s", sql)
		}
	}
	for _, sql := range []string{"UPDATE lessons SET title = ? WHERE id = ?", "SELECT id FROM lessons l JOIN courses c ON c.id = l.id"} {
		if m := unclear.FindString(sql); m != "" {
			t.Errorf("refused a plain statement %q at %q", sql, m)
		}
	}
}
