package tui

import (
	"fmt"
	"strings"
	"time"

	"garage-console/cli/internal/client"
)

func bytesText(n int64) string {
	for _, u := range []struct {
		size float64
		name string
	}{{1e12, "TB"}, {1e9, "GB"}, {1e6, "MB"}, {1e3, "KB"}} {
		if float64(n) >= u.size {
			return strings.Replace(fmt.Sprintf("%.1f %s", float64(n)/u.size, u.name), ".", ",", 1)
		}
	}
	return fmt.Sprintf("%d B", n)
}

var months = [...]string{"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"}

func day(t time.Time) string {
	t = t.Local()
	out := fmt.Sprintf("%02d %s", t.Day(), months[t.Month()-1])
	if t.Year() != time.Now().Year() {
		out += fmt.Sprintf(" %d", t.Year())
	}
	return out
}

func plural(n int64, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func words(p client.Perms) string {
	var out []string
	if p.Read {
		out = append(out, "ler")
	}
	if p.Write {
		out = append(out, "escrever")
	}
	if p.Owner {
		out = append(out, "dono")
	}
	return strings.Join(out, ", ")
}

func mark(on bool) string {
	if on {
		return "  ✓"
	}
	return "  ·"
}

// meter draws a bar of width cells filled to ratio.
func meter(ratio float64, width int) string {
	full := int(ratio*float64(width) + 0.5)
	if ratio > 0 && full == 0 {
		full = 1
	}
	full = min(width, max(0, full))
	return strings.Repeat("█", full) + strings.Repeat("░", width-full)
}

// clean drops control characters: names and contents come from the bucket, and an escape sequence in them
// would drive the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return '·'
		}
		return r
	}, s)
}

func statusName(s string) string {
	switch s {
	case "healthy":
		return "Saudável"
	case "degraded":
		return "Degradado"
	case "unavailable":
		return "Indisponível"
	}
	return s
}
