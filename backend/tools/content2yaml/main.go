// Command content2yaml is the one-off conversion of the Laravel content files to YAML (F8 Phase 1,
// go-migration-plan D.9). Input: the JSON printed by dump.php in the reference container. Output:
// backend/content/**.yaml in the shapes described by backend/contracts/content/*.schema.json.
//
//	go run ./tools/content2yaml --in content.json --out content
//
// Keyed PHP maps become ordered lists with an explicit key (their order is meaningful: positions),
// compact sections become explicit ones exactly as ContentImporter::fromCompact read them, and
// every written file is read back and compared with the data it came from: any difference stops
// the conversion. Whether the import of the result equals the import of the PHP files is proved
// separately (internal/app/contentimport oracle test).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"

	"cybercompass/internal/platform/yamlx"
)

func main() {
	in := flag.String("in", "", "JSON printed by dump.php")
	out := flag.String("out", "content", "the content directory to write")
	flag.Parse()
	if err := run(*in, *out); err != nil {
		fmt.Fprintln(os.Stderr, "content2yaml:", err)
		os.Exit(1)
	}
}

func run(in, out string) error {
	data, err := os.ReadFile(in) //nolint:gosec // a path the developer gives
	if err != nil {
		return err
	}
	root, err := yamlx.FromJSON(data)
	if err != nil {
		return err
	}
	files, ok := root.(yaml.MapSlice)
	if !ok {
		return errors.New("input is not an object of files")
	}
	written := 0
	for _, f := range files {
		name := f.Key.(string)
		docs, err := convert(name, f.Value)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		for path, doc := range docs {
			if err := write(out, path, doc); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			written++
		}
	}
	fmt.Printf("Wrote %d YAML files to %s\n", written, out)
	return nil
}

// doc is one output file: the schema it follows and its data.
type doc struct {
	schema string
	data   yaml.MapSlice
}

func convert(name string, v any) (map[string]doc, error) {
	m, ok := v.(yaml.MapSlice)
	if !ok {
		return nil, errors.New("expected an object")
	}
	switch {
	case name == "domains.php":
		return one("domains.yaml", "domains", yaml.MapSlice{{Key: "domains", Value: keyedList(m, "slug", func(d yaml.MapSlice) yaml.MapSlice {
			return replace(d, "skills", func(s any) any {
				var list []any
				for _, kv := range s.(yaml.MapSlice) {
					list = append(list, yaml.MapSlice{{Key: "slug", Value: kv.Key}, {Key: "name", Value: kv.Value}})
				}
				return list
			})
		})}}), nil
	case name == "topics.php":
		return one("topics.yaml", "topics", yaml.MapSlice{{Key: "topics", Value: keyedList(m, "slug", nil)}}), nil
	case name == "careers.php":
		return one("careers.yaml", "careers", yaml.MapSlice{{Key: "careers", Value: keyedList(m, "slug", func(c yaml.MapSlice) yaml.MapSlice {
			return replace(c, "domains", func(d any) any {
				var list []any
				for _, kv := range d.(yaml.MapSlice) {
					list = append(list, yaml.MapSlice{{Key: "domain", Value: kv.Key}, {Key: "level", Value: kv.Value}})
				}
				return list
			})
		})}}), nil
	case name == "assessment.php":
		return one("assessment.yaml", "assessment", replace(m, "questions", func(q any) any {
			return keyedList(q.(yaml.MapSlice), "key", nil)
		})), nil
	case strings.HasPrefix(name, "exercises/"):
		return one(strings.TrimSuffix(name, ".php")+".yaml", "exercises", yaml.MapSlice{{Key: "exercises", Value: keyedList(m, "lesson", func(e yaml.MapSlice) yaml.MapSlice {
			return replace(e, "questions", func(q any) any { return keyedList(q.(yaml.MapSlice), "key", nil) })
		})}}), nil
	case strings.HasPrefix(name, "courses/"):
		course, err := convertCourse(m)
		return one(strings.TrimSuffix(name, ".php")+".yaml", "course", course), err
	case strings.HasPrefix(name, "posts/"):
		post, err := withSections(m)
		return one(strings.TrimSuffix(name, ".php")+".yaml", "post", post), err
	case name == "labs.php":
		docs := map[string]doc{}
		for i, kv := range m {
			slug := kv.Key.(string)
			lab := append(yaml.MapSlice{{Key: "slug", Value: slug}, {Key: "position", Value: i + 1}}, kv.Value.(yaml.MapSlice)...)
			docs["labs/"+slug+".yaml"] = doc{"lab", lab}
		}
		return docs, nil
	}
	return nil, errors.New("no conversion for this file")
}

func one(path, schema string, data yaml.MapSlice) map[string]doc {
	return map[string]doc{path: {schema, data}}
}

// keyedList turns {key: {fields}} into [{field: key, fields...}], keeping the order.
func keyedList(m yaml.MapSlice, field string, each func(yaml.MapSlice) yaml.MapSlice) []any {
	list := make([]any, 0, len(m))
	for _, kv := range m {
		item := append(yaml.MapSlice{{Key: field, Value: kv.Key}}, kv.Value.(yaml.MapSlice)...)
		if each != nil {
			item = each(item)
		}
		list = append(list, item)
	}
	return list
}

func replace(m yaml.MapSlice, key string, fn func(any) any) yaml.MapSlice {
	out := slices.Clone(m)
	for i, kv := range out {
		if kv.Key == key {
			out[i].Value = fn(kv.Value)
		}
	}
	return out
}

func convertCourse(course yaml.MapSlice) (yaml.MapSlice, error) {
	var err error
	course = replace(course, "chapters", func(chapters any) any {
		for ci, ch := range chapters.([]any) {
			chapters.([]any)[ci] = replace(ch.(yaml.MapSlice), "lessons", func(lessons any) any {
				for li, l := range lessons.([]any) {
					lesson := replace(l.(yaml.MapSlice), "resources", func(r any) any {
						var list []any
						for _, pair := range r.([]any) {
							p := pair.([]any)
							list = append(list, yaml.MapSlice{{Key: "label", Value: p[0]}, {Key: "url", Value: p[1]}})
						}
						return list
					})
					var e error
					lesson, e = withSections(lesson)
					err = errors.Join(err, e)
					lessons.([]any)[li] = lesson
				}
				return lessons
			})
		}
		return chapters
	})
	return course, err
}

func withSections(m yaml.MapSlice) (yaml.MapSlice, error) {
	var err error
	return replace(m, "sections", func(s any) any {
		var list []any
		for i, raw := range s.([]any) {
			section, e := fromCompact(raw)
			if e != nil {
				err = errors.Join(err, fmt.Errorf("section %d: %w", i, e))
			}
			list = append(list, section)
		}
		return list
	}), err
}

// fromCompact is ContentImporter::fromCompact: [type, heading, body, extra, data] plus named
// 'key', 'uuid' and 'sources' elements, written out as an explicit section.
func fromCompact(raw any) (yaml.MapSlice, error) {
	pos := map[int]any{}
	named := map[string]any{}
	switch s := raw.(type) {
	case []any:
		for i, v := range s {
			pos[i] = v
		}
	case yaml.MapSlice: // a PHP array mixing positions and names encodes as an object
		for _, kv := range s {
			k := kv.Key.(string)
			if n, err := strconv.Atoi(k); err == nil {
				pos[n] = kv.Value
			} else {
				named[k] = kv.Value
			}
		}
	default:
		return nil, errors.New("a section must be a list")
	}
	for k := range named {
		if k != "key" && k != "uuid" && k != "sources" {
			return nil, fmt.Errorf("unknown named element %q", k)
		}
	}
	typ, _ := pos[0].(string)
	body := pos[2]
	orDefault := func(v any, def any) any {
		if v == nil {
			return def
		}
		return v
	}
	var payload any
	switch typ {
	case "prose":
		payload = yaml.MapSlice{{Key: "text", Value: body}}
	case "callout":
		payload = yaml.MapSlice{{Key: "text", Value: body}, {Key: "tone", Value: orDefault(pos[3], "info")}}
	case "steps":
		payload = yaml.MapSlice{{Key: "items", Value: body}}
	case "code":
		payload = yaml.MapSlice{{Key: "code", Value: body}, {Key: "language", Value: orDefault(pos[3], "text")}}
	case "diagram":
		payload = yaml.MapSlice{{Key: "key", Value: body}, {Key: "caption", Value: pos[3]}, {Key: "data", Value: orDefault(pos[4], []any{})}}
	default:
		switch body.(type) {
		case yaml.MapSlice, []any:
			payload = body
		default:
			payload = []any{}
		}
	}
	out := yaml.MapSlice{{Key: "type", Value: typ}, {Key: "heading", Value: pos[1]}}
	for _, k := range []string{"key", "uuid"} {
		if v, ok := named[k]; ok && v != nil {
			out = append(out, yaml.MapItem{Key: k, Value: v})
		}
	}
	out = append(out, yaml.MapItem{Key: "payload", Value: payload})
	if v, ok := named["sources"]; ok && v != nil {
		out = append(out, yaml.MapItem{Key: "sources", Value: v})
	}
	return out, nil
}

// write writes doc at rel (a path inside the content directory out); the schema reference is
// relative to rel, so it resolves from the file wherever out is.
func write(out, rel string, d doc) error {
	path := filepath.Join(out, rel)
	body, err := yamlx.Marshal(d.data)
	if err != nil {
		return err
	}
	depth := strings.Count(filepath.ToSlash(filepath.Clean(rel)), "/") + 1
	schema := strings.Repeat("../", depth) + "contracts/content/" + d.schema + ".schema.json"
	header := "# yaml-language-server: $schema=" + schema + "\n"
	if err := verify(body, d.data); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, append([]byte(header), body...), 0o600)
}

// verify reads the YAML back and requires exactly the data it was written from.
func verify(body []byte, want yaml.MapSlice) error {
	var got any
	if err := yaml.UnmarshalWithOptions(body, &got, yaml.UseOrderedMap()); err != nil {
		return fmt.Errorf("written YAML does not parse: %w", err)
	}
	if a, b := canonical(got), canonical(want); !reflect.DeepEqual(a, b) {
		return fmt.Errorf("written YAML reads back differently:\n%s", firstDiff(a, b, "$"))
	}
	return nil
}

// canonical turns decoded values into comparable ones: ordered maps keep their order, numbers
// become exact rationals (2 and 2.0 are equal, as they are in JSON).
func canonical(v any) any {
	switch x := v.(type) {
	case yaml.MapSlice:
		out := make([][2]any, len(x))
		for i, kv := range x {
			out[i] = [2]any{fmt.Sprint(kv.Key), canonical(kv.Value)}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = canonical(e)
		}
		return out
	case json.Number:
		r, ok := new(big.Rat).SetString(x.String())
		if !ok {
			return x.String()
		}
		return r.RatString()
	case int, int64, uint64, float64:
		r, _ := new(big.Rat).SetString(fmt.Sprint(x))
		return r.RatString()
	}
	return v
}

func firstDiff(a, b any, at string) string {
	switch x := a.(type) {
	case [][2]any:
		y, ok := b.([][2]any)
		if !ok || len(x) != len(y) {
			return at + ": object differs"
		}
		for i := range x {
			if x[i][0] != y[i][0] {
				return fmt.Sprintf("%s: key %v vs %v", at, x[i][0], y[i][0])
			}
			if !reflect.DeepEqual(x[i][1], y[i][1]) {
				return firstDiff(x[i][1], y[i][1], at+"."+fmt.Sprint(x[i][0]))
			}
		}
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return at + ": list differs"
		}
		for i := range x {
			if !reflect.DeepEqual(x[i], y[i]) {
				return firstDiff(x[i], y[i], fmt.Sprintf("%s[%d]", at, i))
			}
		}
	}
	return fmt.Sprintf("%s: %q vs %q", at, fmt.Sprint(a), fmt.Sprint(b))
}
