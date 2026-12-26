package tui

import (
	"strings"
	"testing"
)

// The markdown comes from the bucket: neither raw bytes nor entities may drive the terminal.
func TestRenderMarkdownKeepsOnlyColors(t *testing.T) {
	out, err := renderMarkdown("# Title\n\n\x1b]0;owned\x07 &#27;]52;c;eA==&#7; &#27;[2J [site](https://example.com) &#155;2J", 80)
	if err != nil {
		t.Fatal(err)
	}
	rest := sgr.ReplaceAllString(out, "")
	if strings.ContainsAny(rest, "\x1b\x07\u009b") {
		t.Fatalf("control characters left: %q", rest)
	}
	for _, want := range []string{"Title", "site", "https://example.com"} {
		if !strings.Contains(rest, want) {
			t.Fatalf("missing %q in %q", want, rest)
		}
	}
}

func TestIsReadme(t *testing.T) {
	for key, want := range map[string]bool{"README.md": true, "docs/readme.markdown": true, "README.txt": false, "notes.md": false} {
		if isReadme(key) != want {
			t.Fatalf("isReadme(%q) = %v", key, !want)
		}
	}
}
