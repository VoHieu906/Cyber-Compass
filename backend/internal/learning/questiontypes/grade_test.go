package questiontypes

import (
	"encoding/json"
	"testing"
)

// The cases follow ARCHITECTURE §6.4 and the API_SPECIFICATION table (Learning).

func decoded(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func response(t *testing.T, raw string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestScoreIsAWholePercentRoundedHalfUp(t *testing.T) {
	for _, c := range []struct{ correct, total, want int }{
		{2, 3, 67}, {1, 8, 13}, {1, 3, 33}, {7, 10, 70}, {0, 5, 0}, {5, 5, 100}, {0, 0, 0}, {1, 200, 1}, {1, 400, 0},
	} {
		if got := Score(c.correct, c.total); got != c.want {
			t.Errorf("Score(%d, %d) = %d, want %d", c.correct, c.total, got, c.want)
		}
	}
}

func TestNormalizeIgnoresCaseAndSpacing(t *testing.T) {
	if Normalize("  Transport\t LAYER \n") != "transport layer" || Normalize("ÉCOLE") != "école" {
		t.Fatal(Normalize("  Transport\t LAYER \n"))
	}
}

func TestGradingByType(t *testing.T) {
	cases := []struct {
		typ, payload, answer, response string
		shapeOK, correct               bool
	}{
		{"single_choice", `{"options":[{"id":0,"label":"a"},{"id":1,"label":"b"}]}`, `{"option":1}`, `{"option":1}`, true, true},
		{"single_choice", `{"options":[{"id":0,"label":"a"},{"id":1,"label":"b"}]}`, `{"option":1}`, `{"option":0}`, true, false},
		{"single_choice", `{"options":[{"id":0,"label":"a"},{"id":1,"label":"b"}]}`, `{"option":1}`, `{"option":5}`, false, false},
		{"scenario", `{"scenario":"s","options":[{"id":0,"label":"a"},{"id":1,"label":"b"}]}`, `{"option":0}`, `{"option":0}`, true, true},
		// The exact set, in any order.
		{"multi_choice", `{"options":[{"id":0,"label":"a"},{"id":1,"label":"b"},{"id":2,"label":"c"}]}`, `{"options":[0,2]}`, `{"options":[2,0]}`, true, true},
		{"multi_choice", `{"options":[{"id":0,"label":"a"},{"id":1,"label":"b"},{"id":2,"label":"c"}]}`, `{"options":[0,2]}`, `{"options":[0]}`, true, false},
		{"multi_choice", `{"options":[{"id":0,"label":"a"},{"id":1,"label":"b"},{"id":2,"label":"c"}]}`, `{"options":[0,2]}`, `{"options":[0,1,2]}`, true, false},
		{"multi_choice", `{"options":[{"id":0,"label":"a"},{"id":1,"label":"b"},{"id":2,"label":"c"}]}`, `{"options":[0,2]}`, `{"options":[0,0]}`, false, false},
		{"true_false", `[]`, `{"value":false}`, `{"value":false}`, true, true},
		{"true_false", `{}`, `{"value":false}`, `{"value":"false"}`, false, false},
		// Any accepted text per blank, case and spacing ignored.
		{"fill_blank", `{"text":"a ___ b ___","blanks":2}`, `{"blanks":[["Segment"],["packet","datagram"]]}`, `{"blanks":["  segment ","DATAGRAM"]}`, true, true},
		{"fill_blank", `{"text":"a ___ b ___","blanks":2}`, `{"blanks":[["Segment"],["packet","datagram"]]}`, `{"blanks":["segment","frame"]}`, true, false},
		{"fill_blank", `{"text":"a ___ b ___","blanks":2}`, `{"blanks":[["Segment"],["packet"]]}`, `{"blanks":["segment"]}`, false, false},
		// case_sensitive: upper and lower case must match; spacing is still ignored.
		{"fill_blank", `{"text":"use ___","blanks":1,"case_sensitive":true}`, `{"blanks":[["-L"]],"case_sensitive":true}`, `{"blanks":["  -L "]}`, true, true},
		{"fill_blank", `{"text":"use ___","blanks":1,"case_sensitive":true}`, `{"blanks":[["-L"]],"case_sensitive":true}`, `{"blanks":["-l"]}`, true, false},
		{"fill_blank", `{"text":"use ___","blanks":1,"case_sensitive":true}`, `{"blanks":[["PATH","$PATH"]],"case_sensitive":true}`, `{"blanks":["$PATH"]}`, true, true},
		{"fill_blank", `{"text":"use ___","blanks":1,"case_sensitive":true}`, `{"blanks":[["PATH"]],"case_sensitive":true}`, `{"blanks":["path"]}`, true, false},
		// Not set, or false: case is ignored (the default).
		{"fill_blank", `{"text":"use ___","blanks":1}`, `{"blanks":[["-L"]]}`, `{"blanks":["-l"]}`, true, true},
		{"matching", `{"left":[{"id":0},{"id":1},{"id":2}],"right":[{"id":0},{"id":1},{"id":2}]}`, `{"matches":[2,0,1]}`, `{"matches":[2,0,1]}`, true, true},
		{"matching", `{"left":[{"id":0},{"id":1},{"id":2}],"right":[{"id":0},{"id":1},{"id":2}]}`, `{"matches":[2,0,1]}`, `{"matches":[2,0,null]}`, true, false},
		{"matching", `{"left":[{"id":0},{"id":1},{"id":2}],"right":[{"id":0},{"id":1},{"id":2}]}`, `{"matches":[2,0,1]}`, `{"matches":[2,0]}`, false, false},
		{"ordering", `{"items":[{"id":0},{"id":1},{"id":2}]}`, `{"order":[1,2,0]}`, `{"order":[1,2,0]}`, true, true},
		{"ordering", `{"items":[{"id":0},{"id":1},{"id":2}]}`, `{"order":[1,2,0]}`, `{"order":[0,1,2]}`, true, false},
		{"ordering", `{"items":[{"id":0},{"id":1},{"id":2}]}`, `{"order":[1,2,0]}`, `{"order":[1,1,0]}`, false, false},
	}
	for i, c := range cases {
		var payload map[string]any
		_ = json.Unmarshal([]byte(c.payload), &payload)
		resp := response(t, c.response)
		if got := ResponseError(c.typ, payload, resp) == ""; got != c.shapeOK {
			t.Errorf("%d %s %s: shape ok %v, want %v", i, c.typ, c.response, got, c.shapeOK)
			continue
		}
		if c.shapeOK {
			if got := IsCorrect(c.typ, decoded(t, c.answer), resp); got != c.correct {
				t.Errorf("%d %s %s: correct %v, want %v", i, c.typ, c.response, got, c.correct)
			}
		}
	}
}

func TestCaseSensitiveIsCompiledOnlyForFillBlank(t *testing.T) {
	on := Compile("l/q", map[string]any{"type": "fill_blank", "text": "x ___", "answers": []any{[]any{"A"}}, "case_sensitive": true})
	if on.Answer["case_sensitive"] != true || on.Payload.(map[string]any)["case_sensitive"] != true {
		t.Fatalf("%+v", on)
	}
	off := Compile("l/q", map[string]any{"type": "fill_blank", "text": "x ___", "answers": []any{[]any{"A"}}})
	if _, has := off.Answer["case_sensitive"]; has {
		t.Fatalf("absent means the default: %+v", off)
	}
	base := map[string]any{"type": "fill_blank", "text": "x ___", "answers": []any{[]any{"A"}}}
	if errs := Validate(base); len(errs) != 0 {
		t.Fatal(errs)
	}
	base["case_sensitive"] = true
	if errs := Validate(base); len(errs) != 0 {
		t.Fatal(errs)
	}
	base["case_sensitive"] = "yes"
	if errs := Validate(base); len(errs) != 1 {
		t.Fatalf("a text is not a boolean: %v", errs)
	}
	tf := map[string]any{"type": "true_false", "answer": true, "case_sensitive": true}
	if errs := Validate(tf); len(errs) != 1 {
		t.Fatalf("only fill_blank takes it: %v", errs)
	}
}

func TestUnansweredIsAllowedAndWrong(t *testing.T) {
	if ResponseError("single_choice", map[string]any{}, nil) != "" || IsCorrect("single_choice", map[string]any{"option": 0.0}, nil) {
		t.Fatal("nil is unanswered: allowed, never correct")
	}
	if ResponseError("single_choice", map[string]any{}, "x") == "" {
		t.Fatal("a response is an object")
	}
}

func TestCompiledKeysGradeTheirOwnCorrectResponse(t *testing.T) {
	entries := []map[string]any{
		{"type": "single_choice", "options": []any{"a", "b"}, "answer": int64(1)},
		{"type": "multi_choice", "options": []any{"a", "b", "c"}, "answer": []any{int64(2), int64(0)}},
		{"type": "true_false", "answer": true},
		{"type": "fill_blank", "text": "x ___", "answers": []any{[]any{"One", "1"}}},
		{"type": "matching", "pairs": []any{[]any{"a", "1"}, []any{"b", "2"}, []any{"c", "3"}}},
		{"type": "ordering", "items": []any{"a", "b", "c", "d"}},
		{"type": "scenario", "scenario": "s", "options": []any{"a", "b"}, "answer": int64(0)},
	}
	for _, e := range entries {
		c := Compile("lesson/q", e)
		// Through JSON, as stored and as sent.
		var payload, answer map[string]any
		p, _ := json.Marshal(c.Payload)
		a, _ := json.Marshal(c.Answer)
		_ = json.Unmarshal(p, &payload)
		_ = json.Unmarshal(a, &answer)
		resp := response(t, string(must(json.Marshal(CorrectResponse(e["type"].(string), answer)))))
		if msg := ResponseError(e["type"].(string), payload, resp); msg != "" {
			t.Errorf("%s: %s", e["type"], msg)
		}
		if !IsCorrect(e["type"].(string), answer, resp) {
			t.Errorf("%s: the key's own response is wrong", e["type"])
		}
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}
