package tui

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"garage-console/cli/internal/client"
)

var settingsKeys = []key.Binding{
	bind("a", "novo alias", "a"), bind("A", "remover alias", "A"), bind("c", "cotas", "c"), bind("s", "site", "s"),
	bind("o", "CORS", "o"), bind("e", "expiração", "e"), bind("u", "limpar uploads", "u"), bind("x", "excluir bucket", "x"),
}

type entry struct {
	name, key string
	folder    bool
	size      int64
	modified  time.Time
}

func (m *Model) visibleEntries() []entry {
	out := []entry{}
	if m.listing == nil {
		return out
	}
	for _, f := range m.listing.Folders {
		if m.matches(f.Name) {
			out = append(out, entry{name: f.Name, key: f.Prefix, folder: true})
		}
	}
	for _, f := range m.listing.Files {
		if m.matches(f.Name) {
			out = append(out, entry{name: f.Name, key: f.Key, size: f.Size, modified: f.Modified})
		}
	}
	return out
}

func (m *Model) current() (entry, bool) {
	list := m.visibleEntries()
	if c := m.table.Cursor(); c >= 0 && c < len(list) {
		return list[c], true
	}
	return entry{}, false
}

// targets are the marked entries, or the one under the cursor.
func (m *Model) targets() []string {
	out := []string{}
	for _, e := range m.visibleEntries() {
		if m.marked[e.key] {
			out = append(out, e.key)
		}
	}
	if len(out) == 0 {
		if e, ok := m.current(); ok {
			out = append(out, e.key)
		}
	}
	return out
}

func (m *Model) loadFiles() tea.Cmd {
	api, id, prefix := m.api, m.bucket.ID, m.prefix
	return m.run("", func() (func() tea.Cmd, error) {
		list, err := api.List(m.ctx, id, prefix)
		if err != nil {
			return nil, err
		}
		key, text := fetchReadme(m.ctx, api, id, list.Files)
		return func() tea.Cmd {
			if m.bucket != nil && m.bucket.ID == id && m.prefix == prefix { // a late answer for another folder is dropped
				m.listing = &list
				m.readme = readme{key: key, text: text}
				if m.screen == scFiles {
					cursor := m.table.Cursor()
					m.layout() // the table shrinks to make room for the README
					m.table.SetCursor(max(0, min(cursor, len(m.table.Rows())-1)))
				}
			}
			return nil
		}, nil
	})
}

// refreshBucket reloads the counters after objects changed.
func (m *Model) refreshBucket() tea.Cmd {
	api, id := m.api, m.bucket.ID
	info := m.run("", func() (func() tea.Cmd, error) {
		b, err := api.Bucket(m.ctx, id)
		if err != nil {
			return nil, err
		}
		return func() tea.Cmd { m.setBucket(b); return nil }, nil
	})
	return tea.Batch(info, m.loadFiles())
}

func (m *Model) setBucket(b client.Bucket) {
	if m.bucket != nil && m.bucket.ID == b.ID {
		m.bucket = &b
		m.fill()
	}
}

func (m *Model) enterFolder(prefix string) tea.Cmd {
	m.prefix, m.listing, m.readme = prefix, nil, readme{}
	m.show(scFiles)
	return m.loadFiles()
}

func (m *Model) bucketKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.bucket == nil {
		return m.openBuckets(), true
	}
	switch msg.String() {
	case "tab", "shift+tab":
		step := screen(1)
		if msg.String() == "shift+tab" {
			step = 2
		}
		m.show(scFiles + (m.screen-scFiles+step)%3)
		if m.screen == scFiles {
			return m.loadFiles(), true
		}
		return nil, true
	case "esc", "backspace":
		if m.screen == scFiles && m.filter.Value() != "" {
			m.filter.Reset()
			m.fill()
			return nil, true
		}
		if m.screen == scFiles && m.prefix != "" {
			parts := strings.Split(strings.TrimSuffix(m.prefix, "/"), "/")
			parent := strings.Join(parts[:len(parts)-1], "/")
			if parent != "" {
				parent += "/"
			}
			return m.enterFolder(parent), true
		}
		return m.openBuckets(), true
	}
	switch m.screen {
	case scFiles:
		return m.filesKey(msg)
	case scAccess:
		return m.accessKey(msg)
	}
	return m.settingsKey(msg), true
}

func (m *Model) accessKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	c := m.table.Cursor()
	flag := msg.String()
	if flag != "r" && flag != "w" && flag != "o" {
		return nil, false
	}
	if c < 0 || c >= len(m.bucket.Permissions) {
		return nil, true
	}
	grant := m.bucket.Permissions[c]
	next := grant.Perms
	switch flag {
	case "r":
		next.Read = !next.Read
	case "w":
		next.Write = !next.Write
	case "o":
		next.Owner = !next.Owner
	}
	api, id := m.api, m.bucket.ID
	return m.run("Permissão atualizada.", func() (func() tea.Cmd, error) {
		b, err := api.SetPermissions(m.ctx, id, grant.ID, next)
		if err != nil {
			return nil, err
		}
		return func() tea.Cmd { m.setBucket(b); return nil }, nil
	}), true
}

// change runs a call that returns the updated bucket.
func (m *Model) change(toast string, fn func() (client.Bucket, error)) tea.Cmd {
	return m.run(toast, func() (func() tea.Cmd, error) {
		b, err := fn()
		if err != nil {
			return nil, err
		}
		return func() tea.Cmd { m.setBucket(b); return nil }, nil
	})
}

func positive(s string) *int64 {
	f, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 64)
	if err != nil || f <= 0 {
		return nil
	}
	n := int64(f)
	return &n
}

func number(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if f, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64); err != nil || f < 0 {
		return fmt.Errorf("use um número ou deixe vazio")
	}
	return nil
}

func (m *Model) settingsKey(msg tea.KeyPressMsg) tea.Cmd {
	api, b := m.api, *m.bucket
	update := func(toast string, change map[string]any) tea.Cmd {
		return m.change(toast, func() (client.Bucket, error) { return api.UpdateBucket(m.ctx, b.ID, change) })
	}
	switch msg.String() {
	case "r":
		return m.change("", func() (client.Bucket, error) { return api.Bucket(m.ctx, b.ID) })
	case "a":
		alias := ""
		return m.ask("Novo alias", func() tea.Cmd {
			return m.change("Alias adicionado.", func() (client.Bucket, error) { return api.AddAlias(m.ctx, b.ID, alias) })
		}, huh.NewInput().Title("Alias").Value(&alias).Validate(required("o alias")))
	case "A":
		if len(b.Aliases) < 2 {
			return m.say("O bucket precisa de pelo menos um alias.", true)
		}
		alias := ""
		return m.ask("Remover alias", func() tea.Cmd {
			return m.change("Alias removido.", func() (client.Bucket, error) { return api.RemoveAlias(m.ctx, b.ID, alias) })
		}, huh.NewSelect[string]().Title("Alias").Options(huh.NewOptions(b.Aliases...)...).Value(&alias))
	case "c":
		size, objects := "", ""
		if q := b.Quotas.MaxSize; q != nil {
			size = strconv.FormatFloat(float64(*q)/1e9, 'f', -1, 64)
		}
		if q := b.Quotas.MaxObjects; q != nil {
			objects = strconv.FormatInt(*q, 10)
		}
		return m.ask("Cotas", func() tea.Cmd {
			var maxSize *int64
			if f, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(size), ",", ".", 1), 64); err == nil && f > 0 {
				n := int64(f * 1e9)
				maxSize = &n
			}
			return update("Cotas salvas.", map[string]any{"quotas": client.Quotas{MaxSize: maxSize, MaxObjects: positive(objects)}})
		}, huh.NewInput().Title("Tamanho máximo (GB)").Placeholder("sem limite").Value(&size).Validate(number),
			huh.NewInput().Title("Máximo de objetos").Placeholder("sem limite").Value(&objects).Validate(number))
	case "s":
		web, index, errorDoc := b.Web, b.IndexDocument, b.ErrorDocument
		if index == "" {
			index, errorDoc = "index.html", "error.html"
		}
		return m.ask("Site estático", func() tea.Cmd {
			return update("Site atualizado.", map[string]any{"website": map[string]any{"enabled": web, "indexDocument": index, "errorDocument": errorDoc}})
		}, huh.NewConfirm().Title("Publicar como site (leitura pública)?").Affirmative("Público").Negative("Privado").Value(&web),
			huh.NewInput().Title("Documento de índice").Value(&index),
			huh.NewInput().Title("Documento de erro").Value(&errorDoc))
	case "o":
		raw, err := json.MarshalIndent(b.CORS, "", "  ")
		if err != nil {
			return m.say(err.Error(), true)
		}
		text := string(raw)
		parse := func(s string) ([]client.CORSRule, error) {
			rules := []client.CORSRule{}
			if strings.TrimSpace(s) == "" {
				return rules, nil
			}
			return rules, json.Unmarshal([]byte(s), &rules)
		}
		return m.ask("CORS", func() tea.Cmd {
			rules, err := parse(text)
			if err != nil {
				return m.say("JSON inválido: revise as regras.", true)
			}
			return update("CORS salvo.", map[string]any{"cors": rules})
		}, huh.NewText().Title("Regras em JSON (AllowedOrigins, AllowedMethods…)").Lines(12).CharLimit(20000).Value(&text).Validate(func(s string) error {
			if _, err := parse(s); err != nil {
				return fmt.Errorf("JSON inválido")
			}
			return nil
		}))
	case "e":
		days := ""
		if b.ExpireDays != nil {
			days = strconv.Itoa(*b.ExpireDays)
		}
		return m.ask("Ciclo de vida", func() tea.Cmd {
			n, _ := strconv.Atoi(strings.TrimSpace(days))
			toast := "Sem expiração automática."
			if n > 0 {
				toast = fmt.Sprintf("Objetos expiram após %d dias.", n)
			}
			return update(toast, map[string]any{"expireDays": n})
		}, huh.NewInput().Title("Expirar objetos após (dias)").Placeholder("nunca").Value(&days).Validate(func(s string) error {
			if s = strings.TrimSpace(s); s != "" {
				if n, err := strconv.Atoi(s); err != nil || n < 0 {
					return fmt.Errorf("use um número inteiro ou deixe vazio")
				}
			}
			return nil
		}))
	case "u":
		return m.run("Uploads incompletos com mais de 24 h removidos.", func() (func() tea.Cmd, error) {
			_, err := api.Cleanup(m.ctx, b.ID)
			return nil, err
		})
	case "x", "delete":
		return m.deleteBucket(b.ID, b.Name, b.Objects)
	}
	return nil
}

func (m *Model) bucketView() string {
	b := m.bucket
	if b == nil {
		return ""
	}
	title := " " + sTitle.Render(clean(b.Name)) + sMuted.Render(fmt.Sprintf("  %s · %s · %s",
		b.ID[:min(8, len(b.ID))], plural(b.Objects, "objeto", "objetos"), bytesText(b.Bytes)))
	tabs := []string{}
	for i, name := range []string{"Arquivos", "Acesso", "Configurações"} {
		style := sSubTab
		if scFiles+screen(i) == m.screen {
			style = sSubTabOn
		}
		tabs = append(tabs, style.Render(name))
	}
	head := lipgloss.JoinVertical(lipgloss.Left, title, " "+strings.Join(tabs, ""))

	switch m.screen {
	case scFiles:
		path := " " + sAccent.Render(clean(b.Name+" / "+strings.ReplaceAll(strings.TrimSuffix(m.prefix, "/"), "/", " / ")))
		if n := len(m.marked); n > 0 {
			path += sBrand.Render("   " + plural(int64(n), "selecionado", "selecionados"))
		}
		if m.listing != nil && m.listing.Truncated {
			path += sErr.Render("   só os primeiros 5000 itens")
		}
		body := lipgloss.JoinVertical(lipgloss.Left, head, path, m.listPanel("Nada por aqui ainda. Aperte u para enviar o primeiro arquivo."))
		if m.readme.visible {
			body = lipgloss.JoinVertical(lipgloss.Left, body, m.readmeView())
		}
		return body
	case scAccess:
		hint := sMuted.Render(" A permissão é por chave, em cada bucket (sem ACL nem bucket policy).")
		return lipgloss.JoinVertical(lipgloss.Left, head, hint, m.listPanel("Nenhuma chave ainda. Crie uma em Chaves (2)."))
	}

	quota := func(v *int64, format func(int64) string) string {
		if v == nil {
			return "sem limite"
		}
		return format(*v)
	}
	site := "privado"
	if b.Web {
		site = sOK.Render("público") + sMuted.Render(" · índice "+b.IndexDocument+" · erro "+b.ErrorDocument)
		if b.SiteURL != "" {
			site += "\n" + sAccent.Render(b.SiteURL)
		} else {
			site += "\n" + sMuted.Render("sem rota no gateway para acessar")
		}
	}
	expire := "nunca"
	if b.ExpireDays != nil {
		expire = fmt.Sprintf("após %d dias", *b.ExpireDays)
	}
	width := max(30, m.width/2-1)
	box := func(name, body string) string {
		return sPanel.Padding(0, 2).Width(width).Height(5).Render(sTitle.Render(name) + "\n" + body)
	}
	left := lipgloss.JoinVertical(lipgloss.Left,
		box("Aliases  (a / A)", clean(strings.Join(b.Aliases, "  "))),
		box("Site estático  (s)", site),
		box("Ciclo de vida  (e) · limpeza  (u)", "expirar objetos: "+expire+"\n"+fmt.Sprintf("uploads incompletos: %d", b.Uploads)))
	cors := sMuted.Render("nenhuma regra")
	if len(b.CORS) > 0 {
		lines := []string{}
		for _, r := range b.CORS {
			lines = append(lines, clean(strings.Join(r.AllowedMethods, ",")+" ← "+strings.Join(r.AllowedOrigins, ", ")))
		}
		cors = strings.Join(lines, "\n")
	}
	right := lipgloss.JoinVertical(lipgloss.Left,
		box("Cotas  (c)", "tamanho: "+quota(b.Quotas.MaxSize, bytesText)+"\nobjetos: "+quota(b.Quotas.MaxObjects, func(n int64) string { return strconv.FormatInt(n, 10) })),
		box("CORS  (o)", cors),
		sDanger.Border(lipgloss.RoundedBorder()).Padding(0, 2).Width(width).Height(5).Render(sErr.Render("Zona de perigo  (x)")+"\nO Garage só exclui um bucket vazio."))
	return lipgloss.JoinVertical(lipgloss.Left, head, lipgloss.JoinHorizontal(lipgloss.Top, left, right))
}
