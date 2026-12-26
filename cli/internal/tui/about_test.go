package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	"garage-console/cli/internal/client"
)

func TestAbout(t *testing.T) {
	b := Build{Version: "0.3.0", Commit: "abcdef1234", Date: "2026-12-26T01:30:00Z"}
	if got := b.published(time.FixedZone("-03", -3*3600)); got != "25 dez 2026" {
		t.Errorf("published = %q", got)
	}
	m := New(context.Background(), client.Config{}, b)
	m.show(scAbout)
	view := m.aboutView()
	for _, want := range []string{"v0.3.0", "abcdef1", "Oi, eu sou o Garage Console."} {
		if !strings.Contains(view, want) {
			t.Errorf("About lacks %q", want)
		}
	}
	if b.copyText() != "Garage Console v0.3.0 (abcdef1)" {
		t.Errorf("copy = %q", b.copyText())
	}
}
