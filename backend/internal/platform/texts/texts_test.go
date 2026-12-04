package texts

import "testing"

func TestTrimUsesTheContentSetOnly(t *testing.T) {
	if got := Trim("\x00 \tx \n\r\x0b"); got != "x" {
		t.Fatalf("got %q", got)
	}
	if got := Trim("\u00a0x\u00a0"); got != "\u00a0x\u00a0" {
		t.Fatalf("a no-break space is text, got %q", got)
	}
	if got := TrimRight("  x \t\x0b"); got != "  x" {
		t.Fatalf("got %q", got)
	}
	if !Blank(" \t\n\r\x00\x0b") || Blank("\u00a0") || Blank("a") {
		t.Fatal("Blank is true only for the trim set")
	}
}
