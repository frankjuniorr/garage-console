package tui

import (
	"context"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"

	"garage-console/cli/internal/client"
)

// readme is the README of the current folder, shown below the file list as GitHub does.
type readme struct {
	key, text string
	view      viewport.Model
	width     int // the width the content was rendered for
	visible   bool
}

func isReadme(key string) bool {
	return isMarkdown(key) && strings.EqualFold(strings.TrimSuffix(path.Base(key), path.Ext(key)), "readme")
}

// fetchReadme returns nothing when the folder has none; a README that cannot be read does not break the listing.
func fetchReadme(ctx context.Context, api *client.Client, bucket string, files []client.File) (string, string) {
	for _, f := range files {
		if !isReadme(f.Key) || f.Size > maxEdit {
			continue
		}
		body, _, err := api.Get(ctx, bucket, f.Key)
		if err != nil {
			return "", ""
		}
		defer func() { _ = body.Close() }()
		b, err := io.ReadAll(io.LimitReader(body, maxEdit))
		if err != nil || !utf8.Valid(b) {
			return "", ""
		}
		return f.Key, string(b)
	}
	return "", ""
}

// fitReadme splits the height between the file table and the README and returns the table's share.
func (m *Model) fitReadme(width, height int) int {
	r := &m.readme
	r.visible = false
	if m.screen != scFiles || r.key == "" || m.listing == nil || height < 14 {
		return height
	}
	table := min(len(m.listing.Folders)+len(m.listing.Files)+2, height/2)
	table = max(4, table)
	if r.width != width {
		out, err := renderMarkdown(r.text, width)
		if err != nil {
			return height
		}
		r.view = viewport.New()
		r.view.SetContent(out)
		r.width = width
	}
	r.view.SetWidth(width)
	r.view.SetHeight(height - table - 3) // panel border and title
	r.visible = true
	return table
}

func (m *Model) readmeView() string {
	title := sTitle.Render(clean(path.Base(m.readme.key))) + sMuted.Render("  J/K rola")
	return sPanel.Width(m.width).Render(lipgloss.JoinVertical(lipgloss.Left, title, m.readme.view.View()))
}
