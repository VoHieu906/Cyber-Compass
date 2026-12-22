package documents

// Heading levels (F26, D113): a section heading is level 1, 2 or 3. Level 1 is the default, so a
// section stored, exported or sent without a level is level 1, and only levels 2 and 3 are written
// into snapshots, exports and packages (existing ones stay byte for byte the same).

// MaxHeadingLevel is the deepest heading level.
const MaxHeadingLevel = 3

// LevelOf reads a stored or validated heading level (JSON number, YAML int or Go int): absent or
// out of range is 1. Validation (blocks.ValidateSections) has refused anything else before storing.
func LevelOf(v any) int {
	var n int
	switch x := v.(type) {
	case int:
		n = x
	case int64:
		n = int(x)
	case uint8:
		n = int(x)
	case float64:
		n = int(x)
	}
	if n < 1 || n > MaxHeadingLevel {
		return 1
	}
	return n
}

// Deeper is the level to write into a snapshot, export or package: the level when it is 2 or 3,
// else nil (left out).
func Deeper(level int) any {
	if level > 1 && level <= MaxHeadingLevel {
		return level
	}
	return nil
}
