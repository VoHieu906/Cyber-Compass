package coursemap

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
)

func toList(v any) []any { l, _ := v.([]any); return l }

func clone(m map[string]any) map[string]any { return maps.Clone(m) }

func sortedKeys(m map[string]any) []string { return slices.Sorted(maps.Keys(m)) }

// asInt reads a whole number from decoded YAML or JSON (any integer type, or a float without a
// fraction, which is how decoded JSON holds an integer).
func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case uint64:
		return int(x), true //nolint:gosec // map versions and grid cells are small
	case float64:
		if x == float64(int(x)) {
			return int(x), true
		}
	case string:
		return 0, false
	}
	if n, err := strconv.Atoi(fmt.Sprint(v)); err == nil {
		return n, true
	}
	return 0, false
}
