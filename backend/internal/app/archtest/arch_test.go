// Package archtest enforces the module boundaries (go-migration-plan D.2, D82). It reads the real
// import graph with `go list` and fails on any import the rules below do not allow:
//
//   - a module (internal/<m>) imports only the standard library, third-party packages,
//     internal/platform/..., internal/shared/..., the embedded data packages (contracts, content, resources)
//     and its own subpackages (tests may add testkit; a platform test may use testkit too);
//   - platform packages import only the standard library, third-party packages and other platform
//     packages: never a module, internal/shared or the composition root;
//   - internal/shared/... imports only the standard library (data only);
//   - only internal/app (the composition root), cmd/ and api tests may import several modules.
//
// The SQL rules (a module writes only its own tables; reads of another's are listed with a reason)
// are TestSQLOwnership, over tables.yaml. `go list` uses the default build constraints: a file behind a build tag
// is not checked, so add the tag to the go list call if the project ever uses one.
package archtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"testing"
)

const modulePath = "cybercompass"

type pkg struct {
	ImportPath   string
	Standard     bool
	Imports      []string
	TestImports  []string
	XTestImports []string
}

type kind int

const (
	kindOther kind = iota // cmd, api, migrations
	kindModule
	kindPlatform
	kindShared
	kindApp
	kindTestkit
	kindData // contracts, content, resources: embedded files, no code to depend on
)

func classify(path string) (kind, string) {
	rel, ok := strings.CutPrefix(path, modulePath+"/")
	if !ok {
		return kindOther, ""
	}
	parts := strings.Split(rel, "/")
	switch {
	case parts[0] == "testkit":
		return kindTestkit, ""
	case len(parts) == 1 && (parts[0] == "contracts" || parts[0] == "content" || parts[0] == "resources"):
		return kindData, ""
	case parts[0] != "internal" || len(parts) < 2:
		return kindOther, ""
	case parts[1] == "platform":
		return kindPlatform, ""
	case parts[1] == "shared":
		return kindShared, ""
	case parts[1] == "app":
		return kindApp, ""
	}
	return kindModule, parts[1]
}

func isOwn(path string) bool { return path == modulePath || strings.HasPrefix(path, modulePath+"/") }

// isStd reports a standard-library import path: no dot in its first element.
func isStd(path string) bool {
	return !strings.Contains(strings.SplitN(path, "/", 2)[0], ".") && !isOwn(path)
}

// violations checks one package's imports; test-only imports may also use testkit.
func violations(p pkg) []string {
	from, fromModule := classify(p.ImportPath)
	var out []string
	check := func(imp string, inTest bool) {
		to, toModule := classify(imp)
		bad := ""
		switch from {
		case kindModule:
			switch {
			case !isOwn(imp):
			case to == kindPlatform, to == kindShared, to == kindData:
			case to == kindModule && toModule == fromModule:
			case to == kindTestkit && inTest:
			default:
				bad = "a module may import only platform, shared and its own packages"
			}
		case kindPlatform:
			if isOwn(imp) && to != kindPlatform && (!inTest || (to != kindData && to != kindTestkit)) { // a test may read data and use testkit (its own database)
				bad = "platform packages may import only other platform packages"
			}
		case kindShared:
			if !isStd(imp) && (!isOwn(imp) || to != kindShared) {
				bad = "shared packages hold data only and import only the standard library"
			}
		case kindTestkit:
			if isOwn(imp) && to != kindPlatform && to != kindTestkit && imp != modulePath+"/migrations" {
				bad = "testkit may import only platform packages and migrations"
			}
		}
		if bad != "" {
			out = append(out, fmt.Sprintf("%s imports %s: %s", p.ImportPath, imp, bad))
		}
	}
	for _, imp := range p.Imports {
		check(imp, false)
	}
	for _, imp := range append(append([]string{}, p.TestImports...), p.XTestImports...) {
		check(imp, true)
	}
	return out
}

func TestModuleBoundaries(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", modulePath+"/...")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	seen := map[string]bool{}
	var problems []string
	for {
		var p pkg
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		seen[p.ImportPath] = true
		problems = append(problems, violations(p)...)
	}
	// Guard against a vacuous pass (a broken go list pattern lists nothing).
	for _, must := range []string{modulePath + "/internal/system", modulePath + "/internal/content/importer", modulePath + "/internal/platform/httpx"} {
		if !seen[must] {
			t.Fatalf("go list did not report %s", must)
		}
	}
	if len(problems) > 0 {
		t.Fatalf("module boundary violations:\n  %s", strings.Join(problems, "\n  "))
	}
}

// The rules themselves, on made-up packages.
func TestRules(t *testing.T) {
	cases := []struct {
		p    pkg
		want int
	}{
		{pkg{ImportPath: "cybercompass/internal/roadmap", Imports: []string{"context", "github.com/go-chi/chi/v5", "cybercompass/internal/platform/httpx", "cybercompass/internal/shared/events", "cybercompass/internal/roadmap/store"}}, 0},
		{pkg{ImportPath: "cybercompass/internal/roadmap", Imports: []string{"cybercompass/internal/learning"}}, 1},
		{pkg{ImportPath: "cybercompass/internal/roadmap/store", Imports: []string{"cybercompass/internal/app"}}, 1},
		{pkg{ImportPath: "cybercompass/internal/roadmap", TestImports: []string{"cybercompass/testkit"}}, 0},
		{pkg{ImportPath: "cybercompass/internal/roadmap", Imports: []string{"cybercompass/testkit"}}, 1},
		{pkg{ImportPath: "cybercompass/internal/platform/db", Imports: []string{"cybercompass/internal/platform/config", "github.com/pressly/goose/v3"}}, 0},
		{pkg{ImportPath: "cybercompass/internal/platform/db", Imports: []string{"cybercompass/internal/system"}}, 1},
		{pkg{ImportPath: "cybercompass/internal/platform/events", Imports: []string{"cybercompass/internal/shared/events"}}, 1},
		{pkg{ImportPath: "cybercompass/internal/shared/events", Imports: []string{"time"}}, 0},
		{pkg{ImportPath: "cybercompass/internal/shared/events", Imports: []string{"github.com/google/uuid"}}, 1},
		{pkg{ImportPath: "cybercompass/internal/app", Imports: []string{"cybercompass/internal/system", "cybercompass/internal/learning"}}, 0},
		{pkg{ImportPath: "cybercompass/testkit", Imports: []string{"cybercompass/internal/system"}}, 1},
		{pkg{ImportPath: "cybercompass/internal/content/blocks", Imports: []string{"cybercompass/contracts", "cybercompass/content"}}, 0},
		{pkg{ImportPath: "cybercompass/internal/platform/jsonschema", Imports: []string{"cybercompass/contracts"}}, 1},
		{pkg{ImportPath: "cybercompass/internal/platform/jsonschema", TestImports: []string{"cybercompass/contracts"}}, 0},
		{pkg{ImportPath: "cybercompass/internal/platform/ratelimit", TestImports: []string{"cybercompass/testkit"}}, 0},
		{pkg{ImportPath: "cybercompass/internal/platform/ratelimit", Imports: []string{"cybercompass/testkit"}}, 1},
	}
	for _, c := range cases {
		if got := violations(c.p); len(got) != c.want {
			t.Errorf("%s %v: want %d violations, got %v", c.p.ImportPath, c.p.Imports, c.want, got)
		}
	}
}
