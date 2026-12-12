package blocks

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/platform/httpx"
)

func allTypes() []*Type {
	return []*Type{
		{Key: "prose", Normalize: normalizeProse, Check: checkProse},
		{Key: "callout", Normalize: normalizeCallout, Hint: hintCallout},
		{Key: "steps", Normalize: normalizeSteps},
		{Key: "code", Normalize: normalizeCode},
		{Key: "diagram", Visual: true},
		{Key: "media", Visual: true, Normalize: normalizeMedia},
		{Key: "layer-stack", Visual: true},
		{Key: "sequence", Visual: true, Check: checkSequence},
		{Key: "flow", Visual: true, Check: checkFlow, Hint: hintFlow},
		{Key: "tree", Visual: true, Check: checkTree},
		{Key: "topology", Visual: true, Check: checkTopology},
		{Key: "comparison", Visual: true, Check: checkComparison},
		{Key: "timeline", Visual: true},
		{Key: "bitfield", Visual: true, Check: checkBitfield},
		{Key: "calculator", Visual: true, Normalize: normalizeCalculator, Check: checkCalculator},
		{Key: "step-through", Visual: true},
		{Key: "zoom", Visual: true, Check: checkZoom},
		{Key: "spectrum", Visual: true, Check: checkSpectrum},
		{Key: "tension", Visual: true, Check: checkTension},
		{Key: "cluster", Visual: true, Check: checkCluster, Hint: hintCluster},
		{Key: "knowledge-check", Check: checkKnowledgeCheck},
		{Key: "scene-3d", Visual: true, Normalize: normalizeScene, Check: checkScene},
		{Key: "script-3d", Visual: true, Normalize: normalizeScript},
	}
}

// --- normalizers (one per block type: the trimming and defaults applied before validation) ---

func normalizeProse(p map[string]any) map[string]any {
	if s, ok := p["text"].(string); ok {
		p["text"] = documents.Trim(s)
	}
	return p
}

func normalizeCallout(p map[string]any) map[string]any {
	if p["tone"] == nil {
		p["tone"] = "info"
	}
	if s, ok := p["text"].(string); ok {
		p["text"] = documents.Trim(s)
	}
	return p
}

func normalizeSteps(p map[string]any) map[string]any {
	if items, ok := p["items"].([]any); ok {
		for i, item := range items {
			if s, ok := item.(string); ok {
				items[i] = documents.Trim(s)
			}
		}
	}
	return p
}

func normalizeCode(p map[string]any) map[string]any {
	if p["language"] == nil {
		p["language"] = "text"
	}
	if s, ok := p["code"].(string); ok {
		p["code"] = documents.TrimRight(s)
	}
	return p
}

func normalizeMedia(p map[string]any) map[string]any {
	if s, ok := p["caption"].(string); ok {
		if t := documents.Trim(s); t == "" {
			p["caption"] = nil
		} else {
			p["caption"] = t
		}
	}
	if s, ok := p["media"].(string); ok {
		p["media"] = strings.ToLower(documents.Trim(s))
	}
	return p
}

func normalizeCalculator(p map[string]any) map[string]any {
	if s, ok := p["initial"].(string); ok {
		if t := documents.Trim(s); t == "" {
			delete(p, "initial")
		} else {
			p["initial"] = t
		}
	}
	return p
}

func normalize3D(p map[string]any) {
	for _, f := range []string{"title", "description"} {
		if s, ok := p[f].(string); ok {
			p[f] = documents.Trim(s)
		}
	}
	if s, ok := p["caption"].(string); ok && documents.Trim(s) == "" {
		p["caption"] = nil
	}
}

func normalizeScene(p map[string]any) map[string]any {
	normalize3D(p)
	if p["aspect"] == nil {
		p["aspect"] = "16:9"
	}
	return p
}

func normalizeScript(p map[string]any) map[string]any {
	normalize3D(p)
	if s, ok := p["code"].(string); ok {
		code := documents.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"))
		if code != "" {
			code += "\n" // whitespace-only code stays empty, so the schema reports it as missing
		}
		p["code"] = code
	}
	if p["aspect"] == nil {
		p["aspect"] = "16:9"
	}
	return p
}

// --- checks ---

func issue(path, code, message string) httpx.Issue {
	return httpx.Issue{Path: path, Code: code, Message: message}
}

func list(p map[string]any, key string) []any { l, _ := p[key].([]any); return l }

func obj(v any) map[string]any { m, _ := v.(map[string]any); return m }

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

func num(v any) float64 {
	f, _ := strconv.ParseFloat(fmt.Sprint(v), 64)
	return f
}

// collectIDs indexes items by id, reporting repeats (ChecksReferences::collectIds).
func collectIDs(items []any, path string, out *[]httpx.Issue) map[string]int {
	ids := map[string]int{}
	for i, item := range items {
		id := str(obj(item)["id"])
		if _, dup := ids[id]; dup {
			*out = append(*out, issue(fmt.Sprintf("%s.%d.id", path, i), "duplicate_id", fmt.Sprintf("Duplicate id %q.", id)))
			continue
		}
		ids[id] = i
	}
	return ids
}

// mustExist reports a reference to an id that is not there (ChecksReferences::mustExist).
func mustExist(ref any, ids map[string]int, path string, out *[]httpx.Issue) bool {
	if s, ok := ref.(string); ok {
		if _, found := ids[s]; found {
			return true
		}
	}
	*out = append(*out, issue(path, "unknown_id", fmt.Sprintf("Unknown id %q.", str(ref))))
	return false
}

// checkZoom: ids are unique per level, every level but the last names an item to zoom into, the last
// names none, and "same as above" has no outer level to refer to on the first.
func checkZoom(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	levels := list(p, "levels")
	for li, l := range levels {
		level := obj(l)
		path := fmt.Sprintf("levels.%d", li)
		ids := collectIDs(list(level, "items"), path+".items", &out)
		focus, has := level["focus"]
		switch {
		case li == len(levels)-1 && has:
			out = append(out, issue(path+".focus", "focus_on_last", "The last level has nothing to zoom into: remove its focus."))
		case li < len(levels)-1 && !has:
			out = append(out, issue(path+".focus", "focus_required", "Name the item this level zooms into."))
		case has:
			mustExist(focus, ids, path+".focus", &out)
		}
		if _, ok := level["same_as_above"]; ok && li == 0 {
			out = append(out, issue(path+".same_as_above", "same_as_above_first", "The first level has no outer level to repeat: remove same_as_above."))
		}
	}
	return out
}

// checkSpectrum: a marker's value is required on linear and log (greater than 0 on log) and refused on
// ordinal; bands exist only on numeric scales, run from a lower to a higher value, lie inside the
// markers' range and never overlap (touching at an edge is fine).
func checkSpectrum(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	scale := str(p["scale"])
	markers := list(p, "markers")
	collectIDs(markers, "markers", &out)
	if _, ok := p["unit"]; ok && scale == "ordinal" {
		out = append(out, issue("unit", "unit_on_ordinal", "An ordinal scale has no numbers, so no unit: remove it."))
	}

	low, high, any := 0.0, 0.0, false
	for i, m := range markers {
		v, has := obj(m)["value"]
		path := fmt.Sprintf("markers.%d.value", i)
		switch {
		case scale == "ordinal" && has:
			out = append(out, issue(path, "value_forbidden", "An ordinal scale spaces markers in array order: remove the value."))
		case scale != "ordinal" && !has:
			out = append(out, issue(path, "value_required", "Give this marker a value on a linear or log scale."))
		case scale == "log" && num(v) <= 0:
			out = append(out, issue(path, "value_not_positive", "A log scale needs values greater than 0."))
		case has:
			f := num(v)
			if !any || f < low {
				low = f
			}
			if !any || f > high {
				high = f
			}
			any = true
		}
	}

	bands := list(p, "bands")
	if scale == "ordinal" {
		if len(bands) > 0 {
			out = append(out, issue("bands", "bands_on_ordinal", "Bands need numbers: remove them or use a linear or log scale."))
		}
		return out
	}
	type span struct {
		from, to float64
		index    int
	}
	var spans []span
	for i, b := range bands {
		band := obj(b)
		from, to := num(band["from"]), num(band["to"])
		path := fmt.Sprintf("bands.%d", i)
		switch {
		case scale == "log" && from <= 0:
			out = append(out, issue(path+".from", "value_not_positive", "A log scale needs values greater than 0."))
		case from >= to:
			out = append(out, issue(path, "band_order", "A band runs from a lower to a higher value."))
		case any && (from < low || to > high):
			out = append(out, issue(path, "band_outside", fmt.Sprintf("A band lies inside the markers' range (%g to %g).", low, high)))
		default:
			spans = append(spans, span{from, to, i})
		}
	}
	slices.SortFunc(spans, func(a, b span) int {
		switch {
		case a.from < b.from:
			return -1
		case a.from > b.from:
			return 1
		}
		return 0
	})
	for k := 1; k < len(spans); k++ {
		if spans[k].from < spans[k-1].to {
			out = append(out, issue(fmt.Sprintf("bands.%d", spans[k].index), "band_overlap", "Bands never overlap."))
		}
	}
	return out
}

// checkTension: setting ids are unique, positions rise strictly (the range 0 to 100 is the schema's), and
// `initial` and `recommended.setting` name a setting.
func checkTension(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	settings := list(p, "settings")
	ids := collectIDs(settings, "settings", &out)
	for i := 1; i < len(settings); i++ {
		if num(obj(settings[i])["position"]) <= num(obj(settings[i-1])["position"]) {
			out = append(out, issue(fmt.Sprintf("settings.%d.position", i), "position_order", "Positions rise from one setting to the next."))
		}
	}
	if ref, ok := p["initial"]; ok {
		mustExist(ref, ids, "initial", &out)
	}
	if rec, ok := p["recommended"]; ok {
		mustExist(obj(rec)["setting"], ids, "recommended.setting", &out)
	}
	return out
}

var proseLink = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\s]*)\)`)

func checkProse(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	for _, m := range proseLink.FindAllStringSubmatch(str(p["text"]), -1) {
		link := m[2]
		u, err := url.Parse(link)
		if !strings.HasPrefix(link, "https://") || err != nil || u.Host == "" {
			shown := link
			if r := []rune(shown); len(r) > 60 {
				shown = string(r[:57]) + "..."
			}
			out = append(out, issue("text", "link_not_https", fmt.Sprintf("Links must start with https:// (found %q).", shown)))
		}
	}
	return out
}

func checkFlow(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	nodes := collectIDs(list(p, "nodes"), "nodes", &out)
	seen := map[string]bool{}
	for i, e := range list(p, "edges") {
		edge := obj(e)
		a := mustExist(edge["from"], nodes, fmt.Sprintf("edges.%d.from", i), &out)
		b := mustExist(edge["to"], nodes, fmt.Sprintf("edges.%d.to", i), &out)
		if !a || !b {
			continue
		}
		key := str(edge["from"]) + ">" + str(edge["to"])
		if edge["from"] == edge["to"] {
			out = append(out, issue(fmt.Sprintf("edges.%d.to", i), "same_ends", "An edge needs two different nodes."))
		} else if seen[key] {
			out = append(out, issue(fmt.Sprintf("edges.%d", i), "duplicate_edge", "This edge is listed twice."))
		}
		seen[key] = true
	}
	return append(out, checkFlowLoop(p, nodes)...)
}

func checkSequence(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	actors := collectIDs(list(p, "actors"), "actors", &out)
	for i, m := range list(p, "messages") {
		msg := obj(m)
		from := mustExist(msg["from"], actors, fmt.Sprintf("messages.%d.from", i), &out)
		mustExist(msg["to"], actors, fmt.Sprintf("messages.%d.to", i), &out)
		if from && msg["from"] == msg["to"] {
			out = append(out, issue(fmt.Sprintf("messages.%d.to", i), "same_ends", "A message needs two different actors."))
		}
		states := obj(msg["states"])
		keys := make([]string, 0, len(states))
		for k := range states {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, actor := range keys {
			mustExist(actor, actors, fmt.Sprintf("messages.%d.states.%s", i, actor), &out)
		}
	}
	return out
}

func checkTree(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	nodes := list(p, "nodes")
	ids := collectIDs(nodes, "nodes", &out)
	parents := map[string]any{}
	roots := 0
	for _, n := range nodes {
		node := obj(n)
		parents[str(node["id"])] = node["parent"]
		if node["parent"] == nil {
			roots++
		}
	}
	if roots != 1 {
		out = append(out, issue("nodes", "root_count", fmt.Sprintf("A tree needs exactly one node without a parent (it has %d).", roots)))
	}
	for i, n := range nodes {
		node := obj(n)
		if node["parent"] == nil || !mustExist(node["parent"], ids, fmt.Sprintf("nodes.%d.parent", i), &out) {
			continue
		}
		seen := map[string]bool{str(node["id"]): true}
		for parent := node["parent"]; parent != nil; parent = parents[str(parent)] {
			if seen[str(parent)] {
				out = append(out, issue(fmt.Sprintf("nodes.%d.parent", i), "loop", "Parents form a loop."))
				break
			}
			seen[str(parent)] = true
		}
	}
	return out
}

func checkTopology(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	zones := collectIDs(list(p, "zones"), "zones", &out)
	devices := collectIDs(list(p, "devices"), "devices", &out)
	shared := make([]string, 0)
	for id := range zones {
		if _, ok := devices[id]; ok {
			shared = append(shared, id)
		}
	}
	slices.Sort(shared)
	for _, id := range shared {
		out = append(out, issue(fmt.Sprintf("zones.%d.id", zones[id]), "duplicate_id", fmt.Sprintf("Duplicate id %q.", id)))
	}
	for i, z := range list(p, "zones") {
		zone := obj(z)
		if num(zone["x"])+num(zone["w"]) > 100 || num(zone["y"])+num(zone["h"]) > 100 {
			out = append(out, issue(fmt.Sprintf("zones.%d", i), "outside_canvas", "The zone goes past the edge of the canvas."))
		}
	}
	for i, l := range list(p, "links") {
		link := obj(l)
		a := mustExist(link["from"], devices, fmt.Sprintf("links.%d.from", i), &out)
		b := mustExist(link["to"], devices, fmt.Sprintf("links.%d.to", i), &out)
		if a && b && link["from"] == link["to"] {
			out = append(out, issue(fmt.Sprintf("links.%d.to", i), "same_ends", "A link needs two different devices."))
		}
	}
	return out
}

func checkComparison(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	columns := len(list(p, "columns"))
	for i, r := range list(p, "rows") {
		if len(list(obj(r), "values")) != columns {
			out = append(out, issue(fmt.Sprintf("rows.%d.values", i), "column_count", fmt.Sprintf("Give one value per column (%d).", columns)))
		}
	}
	return out
}

const maxRowBits = 64

func checkBitfield(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	for i, r := range list(p, "rows") {
		bits := 0
		for _, f := range list(obj(r), "fields") {
			bits += len(str(obj(f)["bits"]))
		}
		if bits > maxRowBits {
			out = append(out, issue(fmt.Sprintf("rows.%d.fields", i), "row_bits", fmt.Sprintf("A row holds at most %d bits (this one has %d).", maxRowBits, bits)))
		}
	}
	return out
}

var (
	cidrPattern  = regexp.MustCompile(`^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})/(\d{1,2})$`)
	chmodPattern = regexp.MustCompile(`^([0-7]{3,4}|[r-][w-][xsS-][r-][w-][xsS-][r-][w-][xtT-])$`)
)

func checkCalculator(_ *Registry, p map[string]any) []httpx.Issue {
	initial, ok := p["initial"].(string)
	if !ok {
		return nil
	}
	switch str(p["tool"]) {
	case "cidr":
		m := cidrPattern.FindStringSubmatch(initial)
		valid := m != nil
		for i := 1; valid && i <= 4; i++ {
			n, _ := strconv.Atoi(m[i])
			valid = n <= 255
		}
		if valid {
			prefix, _ := strconv.Atoi(m[5])
			valid = prefix <= 32
		}
		if !valid {
			return []httpx.Issue{issue("initial", "pattern", "Use an address with a prefix, like 192.168.1.10/24.")}
		}
	case "chmod":
		if !chmodPattern.MatchString(initial) {
			return []httpx.Issue{issue("initial", "pattern", "Use octal digits like 754, or letters like rwxr-xr--.")}
		}
	}
	return nil
}

func checkKnowledgeCheck(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	for i, q := range list(p, "questions") {
		correct := false
		for _, o := range list(obj(q), "options") {
			if obj(o)["correct"] == true {
				correct = true
			}
		}
		if !correct {
			out = append(out, issue(fmt.Sprintf("questions.%d.options", i), "no_correct_option", "Mark at least one option as correct."))
		}
	}
	return out
}

func checkScene(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	objects := list(p, "objects")
	parents := map[string]any{}
	for i, o := range objects {
		object := obj(o)
		id := str(object["id"])
		if _, dup := parents[id]; dup {
			out = append(out, issue(fmt.Sprintf("objects.%d.id", i), "duplicate_id", fmt.Sprintf("Duplicate id %q.", id)))
		}
		parents[id] = object["parent"]
	}
	for i, o := range objects {
		object := obj(o)
		if object["parent"] == nil {
			continue
		}
		if _, ok := parents[str(object["parent"])]; !ok {
			out = append(out, issue(fmt.Sprintf("objects.%d.parent", i), "unknown_id", fmt.Sprintf("Unknown object %q.", str(object["parent"]))))
			continue
		}
		seen := map[string]bool{str(object["id"]): true}
		for parent := object["parent"]; parent != nil; parent = parents[str(parent)] {
			if seen[str(parent)] {
				out = append(out, issue(fmt.Sprintf("objects.%d.parent", i), "loop", "Parents form a loop."))
				break
			}
			seen[str(parent)] = true
		}
	}
	for i, l := range list(p, "links") {
		link := obj(l)
		for _, end := range []string{"from", "to"} {
			if _, ok := parents[str(link[end])]; !ok {
				out = append(out, issue(fmt.Sprintf("links.%d.%s", i, end), "unknown_id", fmt.Sprintf("Unknown object %q.", str(link[end]))))
			}
		}
	}
	for i, s := range list(p, "steps") {
		step := obj(s)
		for _, field := range []string{"show", "hide", "highlight"} {
			for j, ref := range list(step, field) {
				if _, ok := parents[str(ref)]; !ok {
					out = append(out, issue(fmt.Sprintf("steps.%d.%s.%d", i, field, j), "unknown_id", fmt.Sprintf("Unknown object %q.", str(ref))))
				}
			}
		}
	}
	return out
}

// checkDiagram validates a diagram's data against the schema its key names.
func (r *Registry) checkDiagram(p map[string]any) []httpx.Issue {
	key, _ := p["key"].(string)
	keys := DiagramKeys()
	if !slices.Contains(keys, key) {
		var offered []string
		for _, k := range keys {
			if k != "osi-model" && k != "tcp-handshake" {
				offered = append(offered, k)
			}
		}
		return []httpx.Issue{issue("key", "enum", "Unknown diagram. Allowed: "+strings.Join(offered, ", "))}
	}
	data := p["data"]
	if l, ok := data.([]any); ok && len(l) == 0 {
		data = map[string]any{}
	}
	if data == nil {
		data = map[string]any{}
	}
	found, err := r.schemas.Validate("blocks/schemas/diagrams/"+key+".json", data)
	if err != nil {
		return []httpx.Issue{issue("data", "invalid", err.Error())}
	}
	for i := range found {
		found[i].Path = join("data", found[i].Path)
	}
	return found
}
