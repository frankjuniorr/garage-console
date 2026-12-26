package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
)

// columns spreads the width: fixed columns keep theirs, those with width 0 share what is left.
func columns(width int, cols ...table.Column) []table.Column {
	fixed, flexible := 0, 0
	for _, c := range cols {
		fixed += c.Width + 2 // cell padding
		if c.Width == 0 {
			flexible++
		}
	}
	for i := range cols {
		if cols[i].Width == 0 {
			cols[i].Width = max(12, (width-fixed)/flexible)
		}
	}
	return cols
}

// layout sizes the table for the current screen and fills it.
func (m *Model) layout() {
	chrome := 8 // header, footer and table borders
	switch m.screen {
	case scBuckets:
		chrome += 6
	case scFiles, scAccess:
		chrome += 5
	case scKeys:
		chrome += 5
	}
	if m.showHelp {
		chrome += 5
	}
	m.table.SetRows(nil) // rows must never have more cells than there are columns
	width := max(40, m.width-4)
	switch m.screen {
	case scBuckets:
		m.table.SetColumns(columns(width, table.Column{Title: "NOME"}, table.Column{Title: "OBJETOS", Width: 8},
			table.Column{Title: "TAMANHO", Width: 10}, table.Column{Title: "COTA", Width: 22}, table.Column{Title: "SITE", Width: 9}, table.Column{Title: "CHAVES", Width: 6}))
	case scFiles:
		m.table.SetColumns(columns(width, table.Column{Title: " ", Width: 1}, table.Column{Title: "NOME"},
			table.Column{Title: "TAMANHO", Width: 10}, table.Column{Title: "MODIFICADO", Width: 11}))
	case scAccess:
		m.table.SetColumns(columns(width, table.Column{Title: "CHAVE"}, table.Column{Title: "ID", Width: 26},
			table.Column{Title: "LEITURA", Width: 7}, table.Column{Title: "ESCRITA", Width: 7}, table.Column{Title: "DONO", Width: 5}))
	case scKeys:
		m.table.SetColumns(columns(width, table.Column{Title: "NOME", Width: 20}, table.Column{Title: "ACCESS KEY ID", Width: 26},
			table.Column{Title: "ACESSO"}))
	}
	m.table.SetWidth(width)
	m.table.SetHeight(m.fitReadme(width, max(4, m.height-chrome)))
	m.fill()
}

func (m *Model) matches(name string) bool {
	return strings.Contains(strings.ToLower(name), strings.ToLower(m.filter.Value()))
}

// fill loads the rows of the current screen, honouring the filter.
func (m *Model) fill() {
	var rows []table.Row
	switch m.screen {
	case scBuckets:
		for _, b := range m.visibleBuckets() {
			quota, site := "sem cota", "Privado"
			if q := b.Quotas.MaxSize; q != nil {
				quota = meter(float64(b.Bytes)/float64(*q), 10) + " " + bytesText(*q)
			}
			if b.Web {
				site = "● Público"
			}
			rows = append(rows, table.Row{clean(b.Name), fmt.Sprint(b.Objects), bytesText(b.Bytes), quota, site, fmt.Sprint(b.Keys)})
		}
	case scFiles:
		for _, e := range m.visibleEntries() {
			check := ""
			if m.marked[e.key] {
				check = "✓"
			}
			if e.folder {
				rows = append(rows, table.Row{check, "▸ " + clean(e.name) + "/", "", ""})
			} else {
				rows = append(rows, table.Row{check, "  " + clean(e.name), bytesText(e.size), day(e.modified)})
			}
		}
	case scAccess:
		if m.bucket != nil {
			for _, p := range m.bucket.Permissions {
				rows = append(rows, table.Row{clean(p.Name), p.ID, mark(p.Read), mark(p.Write), mark(p.Owner)})
			}
		}
	case scKeys:
		for _, k := range m.visibleKeys() {
			access := []string{}
			for _, b := range k.Buckets {
				access = append(access, b.Name+" ("+words(b.Perms)+")")
			}
			if len(access) == 0 {
				access = []string{"sem acesso a nenhum bucket"}
			}
			rows = append(rows, table.Row{clean(k.Name), k.ID, clean(strings.Join(access, " · "))})
		}
	}
	m.table.SetRows(rows)
	switch c := m.table.Cursor(); {
	case len(rows) == 0:
	case c < 0: // the list was empty until now
		m.table.SetCursor(0)
	case c >= len(rows):
		m.table.SetCursor(len(rows) - 1)
	}
}

func card(label, value, hint string, width int) string {
	return sCard.Width(width).Render(lipgloss.JoinVertical(lipgloss.Left,
		sMuted.Render(label), sTitle.Render(value), sMuted.Render(hint)))
}

func (m *Model) cards(items [][3]string) string {
	width := max(18, (m.width-len(items))/len(items))
	out := []string{}
	for _, it := range items {
		out = append(out, card(it[0], it[1], it[2], width))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, out...)
}

func (m *Model) listPanel(empty string) string {
	content := m.table.View()
	if len(m.table.Rows()) == 0 && m.busy == 0 {
		content = lipgloss.JoinVertical(lipgloss.Left, content, "", sMuted.Render("  "+empty))
	}
	panel := sPanel.Width(m.width).Render(content)
	if m.filtering || m.filter.Value() != "" {
		panel = lipgloss.JoinVertical(lipgloss.Left, " "+m.filter.View(), panel)
	}
	return panel
}

func (m *Model) screenView() string {
	switch m.screen {
	case scBuckets:
		var objects, size int64
		web := 0
		for _, b := range m.buckets {
			objects += b.Objects
			size += b.Bytes
			if b.Web {
				web++
			}
		}
		stats := m.cards([][3]string{
			{"Buckets", fmt.Sprint(len(m.buckets)), fmt.Sprintf("%d como site", web)},
			{"Objetos", fmt.Sprint(objects), "em todos os buckets"},
			{"Armazenado", bytesText(size), "tamanho lógico"},
			{"Chaves", fmt.Sprint(len(m.keys)), "ativas"},
		})
		if m.height < 24 {
			return m.listPanel("Nenhum bucket. Aperte n para criar.")
		}
		return lipgloss.JoinVertical(lipgloss.Left, stats, m.listPanel("Nenhum bucket. Aperte n para criar."))
	case scFiles, scAccess, scSettings:
		return m.bucketView()
	case scAbout:
		return m.aboutView()
	case scKeys:
		title := sTitle.Render(" Chaves de acesso") + sMuted.Render("  uma por aplicação facilita revogar sem quebrar as outras")
		return lipgloss.JoinVertical(lipgloss.Left, title, "", m.listPanel("Nenhuma chave. Aperte n para criar."))
	case scCluster:
		return m.clusterView()
	}
	return ""
}

func (m *Model) clusterView() string {
	c := m.cluster
	if c == nil {
		return "\n " + sMuted.Render("Sem dados do cluster.")
	}
	var queue int64
	for _, n := range c.Nodes {
		queue += n.ResyncQueue
	}
	replica := "cópias de cada objeto"
	if c.ReplicationFactor == 1 {
		replica = "sem redundância"
	}
	out := []string{m.cards([][3]string{
		{"Status", statusName(c.Health.Status), fmt.Sprintf("%d de %d nós", c.Health.ConnectedNodes, c.Health.KnownNodes)},
		{"Partições ok", fmt.Sprintf("%d/%d", c.Health.PartitionsAllOk, c.Health.Partitions), fmt.Sprintf("%d com quórum", c.Health.PartitionsQuorum)},
		{"Replicação", fmt.Sprint(c.ReplicationFactor), replica},
		{"Fila de resync", fmt.Sprint(queue), "blocos pendentes"},
	})}
	width := max(20, m.width-8)
	for _, n := range c.Nodes {
		used := n.DiskTotal - n.DiskFree
		ratio := 0.0
		if n.DiskTotal > 0 {
			ratio = float64(used) / float64(n.DiskTotal)
		}
		state := sOK.Render("●")
		if !n.Up {
			state = sErr.Render("● fora do ar")
		}
		out = append(out, sPanel.Padding(0, 2).Width(m.width).Render(lipgloss.JoinVertical(lipgloss.Left,
			state+" "+sTitle.Render(clean(n.Hostname))+sMuted.Render(fmt.Sprintf("  zona %s · Garage %s · capacidade %s", n.Zone, n.Version, bytesText(n.Capacity))),
			sBrand.Render(meter(ratio, width)),
			sMuted.Render(bytesText(used)+" usados no disco · "+bytesText(n.DiskFree)+" livres"))))
	}
	endpoints := []string{sTitle.Render("Endpoints")}
	for _, e := range c.Endpoints {
		endpoints = append(endpoints, fmt.Sprintf("%-22s %s", e.Label, sAccent.Render(e.URL)))
	}
	out = append(out, sPanel.Padding(0, 2).Width(m.width).Render(lipgloss.JoinVertical(lipgloss.Left, endpoints...)))
	return lipgloss.JoinVertical(lipgloss.Left, out...)
}

func (m *Model) keyMap() keyMap {
	nav := []key.Binding{kTabs, kRefresh, kLogout, kQuit}
	switch m.screen {
	case scBuckets:
		return keyMap{[]key.Binding{kOpen, kNew, kDelete, kFilter, kHelp, kQuit}, nav}
	case scFiles:
		return keyMap{[]key.Binding{kOpen, kUpload, kDownload, kMark, kLink, kRename, kDelete, kFolder, kNext, kBack, kHelp}, append(nav, kFilter, kReadme)}
	case scAccess:
		return keyMap{[]key.Binding{kRead, kWrite, kOwner, kNext, kBack, kHelp}, []key.Binding{kTabs, kLogout, kQuit}}
	case scSettings:
		return keyMap{settingsKeys, append(nav, kBack, kNext)}
	case scKeys:
		return keyMap{[]key.Binding{kNew, bind("enter", "configuração", "enter"), kDelete, kFilter, kHelp, kQuit}, nav}
	case scAbout:
		return keyMap{[]key.Binding{bind("c", "copiar versão", "c"), kTabs, kHelp, kQuit}, []key.Binding{kLogout}}
	}
	return keyMap{[]key.Binding{kRefresh, kTabs, kHelp, kQuit}, nav}
}
