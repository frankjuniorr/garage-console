package tui

import "testing"

func TestCleanDropsEscapeSequences(t *testing.T) {
	if got := clean("a\x1b]52;c;x\x07b\u009bm"); got != "a·]52;c;x·b·m" {
		t.Fatalf("clean = %q", got)
	}
}

func TestBytesText(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 999: "999 B", 1500: "1,5 KB", 2_100_000_000: "2,1 GB"} {
		if got := bytesText(n); got != want {
			t.Errorf("bytesText(%d) = %q, want %q", n, got, want)
		}
	}
}
