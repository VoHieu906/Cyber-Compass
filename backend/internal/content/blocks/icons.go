package blocks

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"cybercompass/contracts"
	"cybercompass/internal/content/documents"
	"cybercompass/internal/platform/httpx"
)

// Icon is one entry of the icon registry (contracts/icons/registry.json, ARCHITECTURE D96): the
// stable id authors write, the Lucide icon that draws it, its group, labels and search keywords.
type Icon struct {
	ID       string            `json:"id"`
	Lucide   string            `json:"lucide"`
	Group    string            `json:"group"`
	Label    map[string]string `json:"label"`
	Keywords []string          `json:"keywords"`
}

// IconRegistry is the whole file.
type IconRegistry struct {
	Version int `json:"version"`
	Groups  []struct {
		ID    string            `json:"id"`
		Label map[string]string `json:"label"`
	} `json:"groups"`
	// Kinds maps topology and cluster device kinds to registry ids.
	Kinds map[string]string `json:"kinds"`
	Icons []Icon            `json:"icons"`
}

var icons = sync.OnceValue(func() *IconRegistry {
	raw, err := contracts.FS.ReadFile("icons/registry.json")
	if err != nil {
		panic(err)
	}
	var r IconRegistry
	if err := json.Unmarshal(raw, &r); err != nil {
		panic(fmt.Errorf("icons/registry.json: %w", err))
	}
	return &r
})

// Icons is the registry every icon check, the guide and the frontend's generated map read.
func Icons() *IconRegistry { return icons() }

// Find returns the icon with this id.
func (r *IconRegistry) Find(id string) (Icon, bool) {
	for _, i := range r.Icons {
		if i.ID == id {
			return i, true
		}
	}
	return Icon{}, false
}

// Close lists up to n registry ids nearest to a wrong one: ids that contain it or are contained in it,
// ids whose keywords or Lucide name equal it (a Lucide name such as "hard-drive" finds "disk"), then by edit distance.
func (r *IconRegistry) Close(id string, n int) []string {
	type scored struct {
		id    string
		score int
	}
	var all []scored
	for _, i := range r.Icons {
		score := editDistance(id, i.ID) * 2
		switch {
		case id == i.Lucide || slices.Contains(i.Keywords, id):
			score = 0
		case strings.Contains(i.ID, id) || strings.Contains(id, i.ID):
			score = 1
		case slices.ContainsFunc(i.Keywords, func(k string) bool { return strings.Contains(k, id) || strings.Contains(id, k) }):
			score = 2
		}
		all = append(all, scored{i.ID, score})
	}
	slices.SortStableFunc(all, func(a, b scored) int { return a.score - b.score })
	var out []string
	for _, s := range all {
		if len(out) == n || s.score > 8 {
			break
		}
		out = append(out, s.id)
	}
	return out
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// checkIcons reports every `icon` of a payload that is not a registry id. It walks the whole payload, so a
// block that gains an `icon` field is covered without code here (the schema has already checked the shape).
func checkIcons(p any) []httpx.Issue {
	var out []httpx.Issue
	reg := Icons()
	var walk func(v any, path string)
	walk = func(v any, path string) {
		switch x := v.(type) {
		case map[string]any:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				child := join(path, k)
				if id, ok := x[k].(string); ok && k == "icon" {
					if _, known := reg.Find(id); !known {
						out = append(out, unknownIcon(child, id, reg))
					}
					continue
				}
				walk(x[k], child)
			}
		case []any:
			for i, e := range x {
				walk(e, fmt.Sprintf("%s.%d", path, i))
			}
		}
	}
	walk(p, "")
	return out
}

func unknownIcon(path, id string, reg *IconRegistry) httpx.Issue {
	near := reg.Close(id, 3)
	lead := "Unknown icon."
	if len(near) > 0 {
		lead += " Close matches: " + strings.Join(near, ", ") + "."
	}
	is := documents.Mismatch(path, "unknown_icon", lead, "an icon id from the registry (the guide lists them)", fmt.Sprintf("%q", id), nil)
	is.Params["close"] = near
	return is
}
