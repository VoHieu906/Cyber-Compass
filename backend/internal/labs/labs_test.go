package labs

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contentfiles "cybercompass/content"
	"cybercompass/contracts"
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/yamlx"
)

// A lab is proven by its own reference solutions (every one must complete it) and decoys (none
// may), plus the engines' unit tests (J.6); nothing is compared with another implementation.

func definition(t *testing.T, raw map[string]any) Definition {
	t.Helper()
	return FromContent(raw)
}

func TestEveryLabOfTheContentFilesPassesItsOwnSolutionsAndFailsItsDecoys(t *testing.T) {
	v := NewValidator(Default())
	files, err := fs.Glob(contentfiles.FS, "labs/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no labs: %v", err)
	}
	for _, f := range files {
		raw, _ := fs.ReadFile(contentfiles.FS, f)
		data, err := yamlx.Generic(raw)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		def := definition(t, data.(map[string]any))
		if len(def.Solutions) == 0 || len(def.Decoys) == 0 {
			t.Errorf("%s: a lab needs at least one solution and one decoy to be proven", f)
		}
		report := v.Check(def, true)
		if !report.OK() {
			t.Errorf("%s:\n%s", f, strings.Join(report.Messages(), "\n"))
		}
		for path, w := range report.Warnings { // a warning does not block publishing; it is read, not failed
			t.Logf("%s: %s: %v", f, path, w)
		}
	}
}

func fixture(t *testing.T, path string, into any) {
	t.Helper()
	raw, err := fs.ReadFile(contracts.FS, "labs/fixtures/"+path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatal(err)
	}
}

type invalidCase struct {
	Name  string         `json:"name"`
	Check string         `json:"check"`
	Set   map[string]any `json:"set"`
	Error string         `json:"error"`
}

// apply changes a copy of the definition at "dotted.path" ("scenario.files./x" keeps its file name
// whole); an index just past the end of a list appends.
func apply(def map[string]any, set map[string]any) map[string]any {
	out := engine.Clone(def)
	for path, value := range set {
		keys := strings.Split(path, ".")
		if strings.Contains(path, "/") {
			keys = []string{"scenario", "files", strings.TrimPrefix(path, "scenario.files.")}
		}
		out = setPath(out, keys, value).(map[string]any)
	}
	return out
}

func setPath(node any, keys []string, value any) any {
	if len(keys) == 0 {
		return value
	}
	switch n := node.(type) {
	case map[string]any:
		n[keys[0]] = setPath(n[keys[0]], keys[1:], value)
		return n
	case []any:
		i := atoi(keys[0])
		if i >= len(n) {
			return append(n, setPath(nil, keys[1:], value))
		}
		n[i] = setPath(n[i], keys[1:], value)
		return n
	}
	return node
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

func TestEveryEnginesStarterLabWorksAndItsInvalidFixturesAreRefused(t *testing.T) {
	p := Default()
	v := NewValidator(p)
	for _, key := range p.Keys() {
		var starter map[string]any
		fixture(t, key+"/starter.json", &starter)
		starter["engine"] = key
		def := definition(t, starter)
		if report := v.Check(def, true); !report.OK() {
			t.Errorf("%s starter:\n%s", key, strings.Join(report.Messages(), "\n"))
		}
		var cases []invalidCase
		fixture(t, key+"/invalid.json", &cases)
		for _, c := range cases {
			changed := definition(t, apply(starter, c.Set))
			report := v.Check(changed, false)
			found := false
			for path := range report.Errors {
				found = found || strings.HasPrefix(path, c.Error)
			}
			if !found {
				t.Errorf("%s: %q should be refused at %s, got %v", key, c.Name, c.Error, report.Messages())
			}
		}
	}
	var codeReview map[string]any
	fixture(t, "evidence-review/code-review.json", &codeReview)
	codeReview["engine"] = "evidence-review"
	if report := v.Check(definition(t, codeReview), true); !report.OK() {
		t.Errorf("code review lab:\n%s", strings.Join(report.Messages(), "\n"))
	}
}

// ARCHITECTURE §7.1: engines are pure in-memory simulations. They may not import anything that
// reaches the process, the file system or the network.
func TestEnginesImportNothingThatTouchesTheOutsideWorld(t *testing.T) {
	forbidden := map[string]bool{
		"os": true, "os/exec": true, "os/signal": true, "os/user": true, "net": true, "net/http": true, "net/url": true, "syscall": true,
		"io/ioutil": true, "io/fs": true, "plugin": true, "unsafe": true, "database/sql": true, "runtime": true, "runtime/debug": true,
		"path/filepath": true, "log": true, "log/slog": true, "reflect": true, "crypto/rand": true, "math/rand": true, "time": true,
	}
	var scanned int
	for _, dir := range []string{"engine", "engines"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			scanned++
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, imp := range f.Imports {
				if name := strings.Trim(imp.Path.Value, `"`); forbidden[name] || strings.HasPrefix(name, "cybercompass/internal/") && !strings.HasPrefix(name, "cybercompass/internal/labs/") {
					t.Errorf("%s imports %s", path, name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 8 {
		t.Fatalf("scanned only %d engine files (run from the package directory: %s)", scanned, mustWd())
	}
}

func mustWd() string { wd, _ := os.Getwd(); return wd }

// ARCHITECTURE §7.2: every problem has a path, a stable code and a message an author can paste back
// to a chatbot; where it is knowable it says what was expected and what was found.
func TestEveryProblemHasACodeAndSaysWhatWasFound(t *testing.T) {
	p := Default()
	v := NewValidator(p)
	var problems, withFound int
	for _, key := range p.Keys() {
		var starter map[string]any
		fixture(t, key+"/starter.json", &starter)
		starter["engine"] = key
		var cases []invalidCase
		fixture(t, key+"/invalid.json", &cases)
		for _, c := range cases {
			for _, is := range v.Check(definition(t, apply(starter, c.Set)), false).Issues() {
				problems++
				if is.Code == "" || is.Path == "" || !strings.HasSuffix(is.Message, ".") {
					t.Errorf("%s %q: %+v", key, c.Name, is)
				}
				if f, ok := is.Params["found"].(string); ok {
					withFound++
					if !strings.Contains(is.Message, f) {
						t.Errorf("%s %q: the message must hold what was found (%s): %q", key, c.Name, f, is.Message)
					}
				}
			}
		}
	}
	if problems < 20 || withFound < problems/2 {
		t.Errorf("%d problems, %d say what was found", problems, withFound)
	}
}

func TestAWrongKindSaysWhatWasExpectedAndFound(t *testing.T) {
	var starter map[string]any
	fixture(t, "linux-shell/starter.json", &starter)
	starter["engine"] = "linux-shell"
	def := definition(t, apply(starter, map[string]any{"scenario.checkpoints.0.kind": "reed"}))
	issues := NewValidator(Default()).Check(def, false).Issues()
	var kind *httpx.Issue
	for i := range issues {
		if issues[i].Path == "scenario.checkpoints.0.kind" && issues[i].Code == "enum" {
			kind = &issues[i]
		}
	}
	if kind == nil || !strings.Contains(kind.Message, `Found: "reed"`) || !strings.Contains(kind.Message, "Choose one of") {
		t.Fatalf("%+v", issues)
	}
	if kind.Params["found"] != `"reed"` || !strings.Contains(kind.Params["expected"].(string), "read") {
		t.Errorf("%v", kind.Params)
	}
}
