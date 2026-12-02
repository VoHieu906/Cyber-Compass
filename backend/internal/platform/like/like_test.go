package like

import "testing"

func TestEscapesWildcards(t *testing.T) {
	if got := Pattern(`50%_off\`); got != `%50\%\_off\\%` {
		t.Fatalf("%q", got)
	}
	if got := Prefix("net"); got != "net%" {
		t.Fatalf("%q", got)
	}
}
