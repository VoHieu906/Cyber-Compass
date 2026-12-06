package blocks

import "testing"

func spec(over map[string]any, markers ...any) map[string]any {
	p := map[string]any{"scale": "linear", "ends": map[string]any{"low": "a", "high": "b"}, "markers": markers}
	for k, v := range over {
		p[k] = v
	}
	return p
}

func mk(id string, value any) map[string]any {
	m := map[string]any{"id": id, "label": id}
	if value != nil {
		m["value"] = value
	}
	return m
}

func specIssues(t *testing.T, payload map[string]any) map[string]string {
	t.Helper()
	_, issues, err := New(true).ValidateSections([]Section{{Type: "spectrum", Payload: payload}}, "s")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, i := range issues {
		out[i.Path] = i.Code
	}
	return out
}

func band(from, to float64) map[string]any {
	return map[string]any{"from": from, "to": to, "label": "band"}
}

func TestSpectrumChecks(t *testing.T) {
	a, b := mk("a", 1.0), mk("b", 100.0)
	if got := specIssues(t, spec(map[string]any{"scale": "log", "unit": "ns", "bands": []any{band(1, 10), band(10.5, 100)}}, a, b)); len(got) != 0 {
		t.Fatalf("a valid log spectrum was refused: %v", got)
	}
	if got := specIssues(t, spec(map[string]any{"scale": "ordinal"}, mk("a", nil), mk("b", nil))); len(got) != 0 {
		t.Fatalf("a valid ordinal spectrum was refused: %v", got)
	}

	cases := []struct {
		name    string
		payload map[string]any
		path    string
		code    string
	}{
		{"linear value missing", spec(nil, mk("a", nil), b), "s.0.payload.markers.0.value", "value_required"},
		{"ordinal value given", spec(map[string]any{"scale": "ordinal"}, mk("a", 1.0), mk("b", nil)), "s.0.payload.markers.0.value", "value_forbidden"},
		{"log value zero", spec(map[string]any{"scale": "log"}, mk("a", 0.0), b), "s.0.payload.markers.0.value", "value_not_positive"},
		{"log value negative", spec(map[string]any{"scale": "log"}, mk("a", -3.0), b), "s.0.payload.markers.0.value", "value_not_positive"},
		{"duplicate marker id", spec(nil, a, mk("a", 5.0)), "s.0.payload.markers.1.id", "duplicate_id"},
		{"bands on ordinal", spec(map[string]any{"scale": "ordinal", "bands": []any{band(1, 2)}}, mk("a", nil), mk("b", nil)), "s.0.payload.bands", "bands_on_ordinal"},
		{"band reversed", spec(map[string]any{"bands": []any{band(50, 10)}}, a, b), "s.0.payload.bands.0", "band_order"},
		{"band empty", spec(map[string]any{"bands": []any{band(10, 10)}}, a, b), "s.0.payload.bands.0", "band_order"},
		{"band below the markers", spec(map[string]any{"bands": []any{band(0, 50)}}, a, b), "s.0.payload.bands.0", "band_outside"},
		{"band above the markers", spec(map[string]any{"bands": []any{band(50, 200)}}, a, b), "s.0.payload.bands.0", "band_outside"},
		{"bands overlap", spec(map[string]any{"bands": []any{band(1, 60), band(50, 100)}}, a, b), "s.0.payload.bands.1", "band_overlap"},
		{"log band not positive", spec(map[string]any{"scale": "log", "bands": []any{band(-1, 50)}}, a, b), "s.0.payload.bands.0.from", "value_not_positive"},
		{"unit on ordinal", spec(map[string]any{"scale": "ordinal", "unit": "ns"}, mk("a", nil), mk("b", nil)), "s.0.payload.unit", "unit_on_ordinal"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := specIssues(t, c.payload)[c.path]; got != c.code {
				t.Errorf("%s: want %s, got %q", c.path, c.code, got)
			}
		})
	}

	// Bands that touch at an edge are not an overlap.
	if got := specIssues(t, spec(map[string]any{"bands": []any{band(1, 50), band(50, 100)}}, a, b)); len(got) != 0 {
		t.Errorf("touching bands: %v", got)
	}
}
