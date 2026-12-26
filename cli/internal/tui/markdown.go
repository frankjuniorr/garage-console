package tui

import (
	"path"
	"regexp"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/styles"
)

var (
	sgr  = regexp.MustCompile(`\x1b\[[0-9;:]*m`)
	osc8 = regexp.MustCompile(`\x1b\]8;[^\x07\x1b]*(\x07|\x1b\\)`)
)

func isMarkdown(key string) bool {
	ext := strings.ToLower(path.Ext(key))
	return ext == ".md" || ext == ".markdown"
}

// renderMarkdown styles an object from a bucket, which is untrusted. The source goes through clean(), and so does
// the output: entities such as &#27; turn into control characters during parsing. Only colors survive.
func renderMarkdown(text string, width int) (string, error) {
	style := styles.DarkStyleConfig
	accent, heading := "#A995FF", "#FF9429"
	style.Heading.Color = &accent
	style.H1.Color, style.H1.BackgroundColor = &heading, nil
	style.Link.Color, style.LinkText.Color = &accent, &accent
	r, err := glamour.NewTermRenderer(glamour.WithStyles(style), glamour.WithWordWrap(width))
	if err != nil {
		return "", err
	}
	out, err := r.Render(clean(text))
	if err != nil {
		return "", err
	}
	return onlyColors(osc8.ReplaceAllString(out, "")), nil
}

func onlyColors(s string) string {
	var b strings.Builder
	last := 0
	for _, at := range sgr.FindAllStringIndex(s, -1) {
		b.WriteString(clean(s[last:at[0]]))
		b.WriteString(s[at[0]:at[1]])
		last = at[1]
	}
	b.WriteString(clean(s[last:]))
	return b.String()
}
