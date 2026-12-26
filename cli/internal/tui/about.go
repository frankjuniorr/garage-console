package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Build identifies this binary.
type Build struct{ Version, Commit, Date string }

func (b Build) release() string {
	if b.Version == "" || b.Version == "dev" || strings.HasPrefix(b.Version, "v") {
		return b.Version
	}
	return "v" + b.Version
}

func (b Build) shortCommit() string { return b.Commit[:min(7, len(b.Commit))] }

// published is the build day in the local time zone.
func (b Build) published(zone *time.Location) string {
	t, err := time.Parse(time.RFC3339, b.Date)
	if err != nil {
		return ""
	}
	t = t.In(zone)
	return t.Format("2 ") + months[t.Month()-1] + t.Format(" 2006")
}

// copyText is what "c" puts on the clipboard, the same as the web page.
func (b Build) copyText() string {
	s := "Garage Console " + b.release()
	if b.Commit != "" {
		s += " (" + b.shortCommit() + ")"
	}
	return s
}

func (m *Model) openAbout() tea.Cmd {
	m.show(scAbout)
	return nil
}

func (m *Model) aboutView() string {
	width := max(20, min(m.width-4, 76))
	meta := []string{}
	if m.build.Commit != "" {
		meta = append(meta, sMuted.Render("Commit ")+m.build.shortCommit())
	}
	if day := m.build.published(time.Local); day != "" {
		meta = append(meta, sMuted.Render("Publicada em ")+day)
	}
	release := sModal.Width(width).Align(lipgloss.Center).Render(lipgloss.JoinVertical(lipgloss.Center,
		sBrand.Render("▟▙"),
		sMuted.Render("Release atual"),
		sTitle.Render(clean(m.build.release())),
		strings.Join(meta, "   "),
	))
	if m.height < 32 { // the box would push the text off a short terminal
		release = sTitle.Render(clean(m.build.release())) + "   " + strings.Join(meta, "   ")
	}
	text := lipgloss.NewStyle().Width(width)
	tour := []string{}
	for _, i := range [][3]string{
		{"1", "Cuidar dos arquivos", "Criar buckets, enviar, editar e publicar como site."},
		{"2", "Controlar o acesso", "Uma chave por aplicação, com permissão em cada bucket."},
		{"3", "Acompanhar o cluster", "Ver a saúde dos nós e o espaço em disco."},
	} {
		tour = append(tour, text.Render(sBrand.Render(i[0])+"  "+sTitle.Render(i[1])+"\n   "+sMuted.Render(i[2])))
	}
	return lipgloss.NewStyle().PaddingLeft(2).Render(lipgloss.JoinVertical(lipgloss.Left,
		release,
		"",
		sTitle.Render("Oi, eu sou o Garage Console."),
		text.Render("O Garage guarda os arquivos das suas aplicações no seu próprio servidor e conversa com elas pela API S3. Eu sou o painel dele: aqui no terminal, você resolve sem decorar comandos."),
		"",
		sTitle.Render("O que dá para fazer aqui"),
		strings.Join(tour, "\n"),
	))
}
