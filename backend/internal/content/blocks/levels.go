package blocks

import (
	"fmt"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/platform/httpx"
)

// checkHeadingLevels reads each section's heading level and checks the outline rules (D113), the
// same rules as the editor's zod mirror (contracts/content/heading-levels.cases.json):
//   - a level is 1, 2 or 3, or absent for 1;
//   - a level above 1 needs a heading, and a callout's title is not a heading (it takes no level);
//   - a heading goes at most one level deeper than the heading before it, so the first is level 1
//     (1, 2, 3 and back up to any level; never 1 then 3).
//
// Sections without a heading belong to the heading above them and do not count. Issues are per
// section, so they keep the order of the other issues of the section.
func checkHeadingLevels(sections []Section, at func(int, string) string) ([]int, [][]httpx.Issue) {
	levels := make([]int, len(sections))
	issues := make([][]httpx.Issue, len(sections))
	previous := 0
	for i, s := range sections {
		path := at(i, "heading_level")
		level, ok := readLevel(s.HeadingLevel)
		if !ok {
			issues[i] = append(issues[i], documents.Mismatch(path, "enum", "A heading level is 1, 2 or 3.",
				"1, 2 or 3 (or leave it out for 1)", documents.Describe(s.HeadingLevel), nil))
			level = 1
		}
		levels[i] = level
		h, _ := s.Heading.(string)
		titled := documents.Trim(h) != "" && s.Type != "callout"
		if !titled {
			levels[i] = 1
			if level > 1 {
				lead := "Only a section with a heading has a heading level."
				if s.Type == "callout" {
					lead = "A callout's title is not a heading, so it has no heading level."
				}
				issues[i] = append(issues[i], documents.Mismatch(path, "heading_level_without_heading", lead,
					"no heading level, or 1", fmt.Sprintf("level %d", level), nil))
			}
			continue
		}
		if level > previous+1 {
			is := documents.Mismatch(path, "heading_level_skip", "A heading goes at most one level deeper than the heading before it.",
				fmt.Sprintf("level %d or less", previous+1), fmt.Sprintf("level %d", level), nil)
			is.Params["max"] = previous + 1
			issues[i] = append(issues[i], is)
		}
		previous = level
	}
	return levels, issues
}

// readLevel accepts nil (1) and a whole number 1 to 3 from JSON (float64) or YAML (an integer type).
func readLevel(v any) (int, bool) {
	switch x := v.(type) {
	case nil:
		return 1, true
	case int:
		return x, x >= 1 && x <= documents.MaxHeadingLevel
	case int64:
		return int(x), x >= 1 && x <= documents.MaxHeadingLevel
	case uint64:
		return int(x), x >= 1 && x <= documents.MaxHeadingLevel //nolint:gosec // range checked
	case float64:
		n := int(x)
		return n, float64(n) == x && n >= 1 && n <= documents.MaxHeadingLevel
	}
	return 0, false
}
