package blocks

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"cybercompass/internal/platform/httpx"
)

// VennComfort is how many items a region holds before the circles stop fitting the reading column: past it
// the groups are shown as cards, which is valid but not what an author drawing a Venn expects.
const VennComfort = 3

// MaxVennRegion is how many items one region of a two or three group drawing holds (the renderer
// draws more groups as cards, which have no limit).
const MaxVennRegion = 6

var refPattern = regexp.MustCompile(`^(?:T[0-9]{4}(?:\.[0-9]{3})?|CWE-[0-9]{1,5}|CVE-[0-9]{4}-[0-9]{4,7}|CAPEC-[0-9]{1,4})$`)

// RefURL is the one place a security identifier becomes a link: ATT&CK, CWE, CVE (cve.org) or CAPEC.
// Anything that does not match the schema's pattern makes no link. The frontend mirrors this table
// (fixtures/cluster.refs.json is run by both).
func RefURL(ref string) (string, bool) {
	if !refPattern.MatchString(ref) {
		return "", false
	}
	switch {
	case strings.HasPrefix(ref, "T"):
		return "https://attack.mitre.org/techniques/" + strings.Replace(ref, ".", "/", 1) + "/", true
	case strings.HasPrefix(ref, "CWE-"):
		return "https://cwe.mitre.org/data/definitions/" + strings.TrimPrefix(ref, "CWE-") + ".html", true
	case strings.HasPrefix(ref, "CVE-"):
		return "https://www.cve.org/CVERecord?id=" + ref, true
	default:
		return "https://capec.mitre.org/data/definitions/" + strings.TrimPrefix(ref, "CAPEC-") + ".html", true
	}
}

// hintCluster warns, without refusing, that a two or three group cluster will be shown as cards.
func hintCluster(p map[string]any) []httpx.Issue {
	groups := map[string]bool{}
	for _, g := range list(p, "groups") {
		groups[str(obj(g)["id"])] = true
	}
	if len(groups) > 3 {
		return nil
	}
	regions := map[string]int{}
	var out []httpx.Issue
	cards := false
	for i, it := range list(p, "items") {
		var members []string
		for _, g := range list(obj(it), "groups") {
			if groups[str(g)] && !slices.Contains(members, str(g)) {
				members = append(members, str(g))
			}
		}
		slices.Sort(members)
		key := strings.Join(members, "+")
		regions[key]++
		if regions[key] == VennComfort+1 {
			cards = true
			out = append(out, issue(fmt.Sprintf("items.%d", i), "region_cards", fmt.Sprintf("More than %d items in one region (%s): circles won't be drawn; this will show as cards. Move some items to another group if you want the circles.", VennComfort, strings.ReplaceAll(key, "+", " and "))))
		}
	}
	if len(groups) == 3 && !cards {
		for i, it := range list(p, "items") {
			if obj(it)["icon"] != nil {
				out = append(out, issue(fmt.Sprintf("items.%d.icon", i), "icon_not_drawn", "Three groups are drawn as circles, whose chips have no room for an icon, so this one will not be shown. Use two groups, or four or more (cards show icons), or remove the icon."))
			}
		}
	}
	return out
}

// checkCluster: ids are unique, an item names existing groups (never one twice), every group has a
// member, and a two or three group drawing keeps each region within MaxVennRegion.
func checkCluster(_ *Registry, p map[string]any) []httpx.Issue {
	var out []httpx.Issue
	groups := collectIDs(list(p, "groups"), "groups", &out)
	collectIDs(list(p, "items"), "items", &out)
	used := map[string]bool{}
	regions := map[string]int{}
	at := map[string]int{}
	for i, it := range list(p, "items") {
		item := obj(it)
		seen := map[string]bool{}
		var members []string
		for j, g := range list(item, "groups") {
			path := fmt.Sprintf("items.%d.groups.%d", i, j)
			id := str(g)
			if !mustExist(g, groups, path, &out) {
				continue
			}
			if seen[id] {
				out = append(out, issue(path, "duplicate_id", fmt.Sprintf("Duplicate id %q.", id)))
				continue
			}
			seen[id] = true
			used[id] = true
			members = append(members, id)
		}
		if len(members) == 2 && members[0] > members[1] {
			members[0], members[1] = members[1], members[0]
		}
		key := strings.Join(members, "+")
		regions[key]++
		if regions[key] == MaxVennRegion+1 {
			at[key] = i
		}
	}
	for i, g := range list(p, "groups") {
		if id := str(obj(g)["id"]); groups[id] == i && !used[id] {
			out = append(out, issue(fmt.Sprintf("groups.%d", i), "group_empty", fmt.Sprintf("No item belongs to group %q.", id)))
		}
	}
	if len(groups) <= 3 {
		for key, i := range at {
			out = append(out, issue(fmt.Sprintf("items.%d", i), "region_full", fmt.Sprintf("A drawing of two or three groups holds up to %d items in one region (%s). Move some items to another group, or use four groups, which are drawn as cards.", MaxVennRegion, strings.ReplaceAll(key, "+", " and "))))
		}
	}
	return append(out, checkLegend(p, "items")...)
}
