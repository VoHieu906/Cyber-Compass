package questiontypes

import (
	"slices"
	"testing"
)

func TestShuffleIsStableAndNeverTheAnswer(t *testing.T) {
	for _, key := range []string{"osi-model/layers", "subnetting/steps", "a/b"} {
		for n := 3; n <= 7; n++ {
			first := shuffle(key, n)
			if !slices.Equal(first, shuffle(key, n)) {
				t.Fatalf("%s/%d changes between runs", key, n)
			}
			sorted := slices.Clone(first)
			slices.Sort(sorted)
			for i, v := range sorted {
				if v != i {
					t.Fatalf("not a permutation: %v", first)
				}
			}
			identity := true
			for i, v := range first {
				identity = identity && v == i
			}
			if identity {
				t.Fatalf("%s/%d is already in order", key, n)
			}
		}
	}
}

func TestCompileOrderingAnswerUndoesTheShuffle(t *testing.T) {
	items := []any{"first", "second", "third", "fourth"}
	c := Compile("lesson/order", map[string]any{"type": "ordering", "items": items})
	shown := c.Payload.(map[string]any)["items"].([]any)
	order := c.Answer["order"].([]int)
	for original, position := range order {
		if shown[position].(map[string]any)["label"] != items[original] {
			t.Fatalf("answer %v does not point at the shown items %v", order, shown)
		}
	}
}

func TestValidate(t *testing.T) {
	ok := map[string]any{"type": "single_choice", "options": []any{"a", "b"}, "answer": int64(1)}
	if errs := Validate(ok); len(errs) != 0 {
		t.Fatal(errs)
	}
	for name, q := range map[string]map[string]any{
		"unknown type":     {"type": "essay"},
		"answer too big":   {"type": "single_choice", "options": []any{"a", "b"}, "answer": int64(2)},
		"same options":     {"type": "multi_choice", "options": []any{"a", "a", "b"}, "answer": []any{int64(0)}},
		"no blank":         {"type": "fill_blank", "text": "nothing", "answers": []any{}},
		"two right items":  {"type": "matching", "pairs": []any{[]any{"a", "1"}, []any{"b", "2"}}},
		"scenario missing": {"type": "scenario", "options": []any{"a", "b"}, "answer": int64(0)},
	} {
		if len(Validate(q)) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}
