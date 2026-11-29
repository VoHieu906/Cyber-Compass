package apispec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const common = `
openapi: 3.0.3
info: {title: common, version: "1"}
paths: {}
components:
  schemas:
    Problem:
      type: object
      properties:
        code: {type: string}
  responses:
    Problem:
      description: error
      content:
        application/problem+json:
          schema: {$ref: "#/components/schemas/Problem"}
`

func module(path, opID, schema string) string {
	return `
openapi: 3.0.3
info: {title: m, version: "1"}
paths:
  ` + path + `:
    get:
      operationId: ` + opID + `
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema: {$ref: "#/components/schemas/` + schema + `"}
        default:
          $ref: "../../api/common.yaml#/components/responses/Problem"
components:
  schemas:
    ` + schema + `:
      type: object
`
}

func TestBundleMergesModulesAndRewritesCommonRefs(t *testing.T) {
	out, err := Bundle([]byte(common), []Source{
		{"b", []byte(module("/api/v1/b", "getB", "B"))},
		{"a", []byte(module("/api/v1/a", "getA", "A"))},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{`"/api/v1/a"`, `"/api/v1/b"`, `"#/components/responses/Problem"`, `"A": {`, `"B": {`} {
		if !strings.Contains(s, want) {
			t.Errorf("bundle lacks %s", want)
		}
	}
	if strings.Contains(s, "common.yaml#") {
		t.Error("a reference to common.yaml survived the bundle")
	}
	doc, err := Load(out)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Paths.Value("/api/v1/a").Get.OperationID != "getA" {
		t.Error("operation lost")
	}
}

func TestBundleRefusesDuplicates(t *testing.T) {
	cases := map[string]struct {
		modules []Source
		want    string
	}{
		"schema name across modules": {
			[]Source{{"a", []byte(module("/api/v1/a", "getA", "Thing"))}, {"b", []byte(module("/api/v1/b", "getB", "Thing"))}},
			"duplicate component schemas/Thing: defined by a and b",
		},
		"schema name shadowing a common one": {
			[]Source{{"a", []byte(module("/api/v1/a", "getA", "Problem"))}},
			"duplicate component schemas/Problem: defined by common and a",
		},
		"operationId": {
			[]Source{{"a", []byte(module("/api/v1/a", "getThing", "A"))}, {"b", []byte(module("/api/v1/b", "getThing", "B"))}},
			`duplicate operationId "getThing": in a and b`,
		},
		"path and method": {
			[]Source{{"a", []byte(module("/api/v1/x", "getA", "A"))}, {"b", []byte(module("/api/v1/x", "getB", "B"))}},
			"duplicate operation GET /api/v1/x: in a and b",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Bundle([]byte(common), tc.modules)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestBundleIsDeterministic(t *testing.T) {
	mods := []Source{{"a", []byte(module("/api/v1/a", "getA", "A"))}, {"b", []byte(module("/api/v1/b", "getB", "B"))}}
	first, err := Bundle([]byte(common), mods)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := Bundle([]byte(common), []Source{mods[1], mods[0]})
	if string(first) != string(second) {
		t.Fatal("bundle output depends on module order")
	}
}

func TestBundleRefusesTwoModulesSharingPathLevelParameters(t *testing.T) {
	withParams := func(opID, method string) string {
		return `
openapi: 3.0.3
info: {title: m, version: "1"}
paths:
  /api/v1/x/{id}:
    parameters:
      - {name: id, in: path, required: true, schema: {type: integer}}
    ` + method + `:
      operationId: ` + opID + `
      responses:
        "204": {description: ok}
`
	}
	_, err := Bundle([]byte(common), []Source{{"a", []byte(withParams("getX", "get"))}, {"b", []byte(withParams("deleteX", "delete"))}})
	if err == nil || !strings.Contains(err.Error(), "duplicate path-level parameters of /api/v1/x/{id}: in a and b") {
		t.Fatalf("got %v", err)
	}
}

func TestBundleDirRefusesANestedSpec(t *testing.T) {
	root := t.TempDir()
	for path, data := range map[string]string{
		"api/common.yaml":             common,
		"internal/a/openapi.yaml":     module("/api/v1/a", "getA", "A"),
		"internal/a/sub/openapi.yaml": module("/api/v1/b", "getB", "B"),
	} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := BundleDir(root); err == nil || !strings.Contains(err.Error(), "not at a module root") {
		t.Fatalf("got %v", err)
	}
}
