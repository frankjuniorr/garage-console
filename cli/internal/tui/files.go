package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/filepicker"
	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"garage-console/cli/internal/client"
)

const maxEdit = 1_000_000

// transfer is an upload or download in progress.
type transfer struct {
	label       string
	total, done atomic.Int64
	cancel      context.CancelFunc
}

type progressTick struct{}

func tickProgress() tea.Cmd {
	return tea.Tick(150*time.Millisecond, func(time.Time) tea.Msg { return progressTick{} })
}

type counter struct {
	io.Reader
	n *atomic.Int64
}

func (c counter) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.n.Add(int64(n))
	return n, err
}

func (m *Model) transferView() string {
	t := m.transfer
	total, sent := t.total.Load(), t.done.Load()
	ratio := 0.0
	if total > 0 {
		ratio = min(1, float64(sent)/float64(total))
	}
	bar := progress.New(progress.WithColors(cDeep, cOrange), progress.WithWidth(min(60, max(20, m.width-12))))
	return sModal.Render(lipgloss.JoinVertical(lipgloss.Left,
		m.spinner.View()+" "+sTitle.Render(clean(t.label)), "", bar.ViewAs(ratio),
		sMuted.Render(bytesText(sent)+" de "+bytesText(total)+" · esc cancela")))
}

func (m *Model) upload(local string) tea.Cmd {
	api, id, prefix := m.api, m.bucket.ID, m.prefix
	ctx, cancel := context.WithCancel(m.ctx)
	name := filepath.Base(local)
	t := &transfer{label: "Enviando " + name, cancel: cancel}
	m.transfer = t
	send := m.run("Arquivo enviado.", func() (func() tea.Cmd, error) {
		defer cancel()
		refresh := func() tea.Cmd { return m.refreshBucket() }
		f, err := os.Open(local) // #nosec G304 -- chosen by the user
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, errors.New("só arquivos comuns podem ser enviados")
		}
		t.total.Store(info.Size())
		return refresh, api.Put(ctx, id, prefix+name, counter{f, &t.done}, info.Size())
	})
	return tea.Batch(send, tickProgress())
}

// save streams an object into dir without overwriting anything.
func save(ctx context.Context, api *client.Client, bucket, key, dir string, t *transfer) error {
	name := path.Base(key) // the key comes from the bucket: never let it choose the directory
	if name == "." || name == ".." || name == "/" {
		return fmt.Errorf("nome de arquivo inválido: %q", key)
	}
	body, size, err := api.Get(ctx, bucket, key)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	t.total.Store(size)
	t.done.Store(0)
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	var f *os.File
	for i := 0; ; i++ {
		candidate := name
		if i > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		f, err = os.OpenFile(filepath.Join(dir, candidate), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- dir chosen by the user
		if !errors.Is(err, os.ErrExist) {
			break
		}
	}
	if err != nil {
		return err
	}
	_, err = io.Copy(f, counter{body, &t.done})
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name()) // a partial file is worse than none
	}
	return err
}

func downloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	if dir := filepath.Join(home, "Downloads"); isDir(dir) {
		return dir
	}
	return home
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func (m *Model) askDownload(keys []string) tea.Cmd {
	files := []string{}
	for _, k := range keys {
		if !strings.HasSuffix(k, "/") {
			files = append(files, k)
		}
	}
	if len(files) == 0 {
		return m.say("Selecione arquivos (pastas não são baixadas).", true)
	}
	dir := downloadDir()
	api, id := m.api, m.bucket.ID
	return m.ask("Baixar "+plural(int64(len(files)), "arquivo", "arquivos"), func() tea.Cmd {
		ctx, cancel := context.WithCancel(m.ctx)
		t := &transfer{label: "Baixando", cancel: cancel}
		m.transfer = t
		get := m.run("Salvo em "+dir, func() (func() tea.Cmd, error) {
			defer cancel()
			for _, k := range files {
				if err := save(ctx, api, id, k, dir, t); err != nil {
					return nil, err
				}
			}
			return nil, nil
		})
		return tea.Batch(get, tickProgress())
	}, huh.NewInput().Title("Pasta de destino").Value(&dir).Validate(func(s string) error {
		if !isDir(s) {
			return errors.New("essa pasta não existe")
		}
		return nil
	}))
}

func (m *Model) pickFile() tea.Cmd {
	p := filepicker.New()
	p.CurrentDirectory, _ = os.Getwd()
	p.AutoHeight = false
	p.SetHeight(max(5, m.height-14))
	p.ShowPermissions = false
	p.Styles.Cursor = sBrand
	p.Styles.Selected = sBrand
	p.Styles.Directory = sAccent
	p.KeyMap.Back.SetKeys("h", "backspace", "left") // esc closes the overlay instead
	m.picker = &p
	return p.Init()
}

func (m *Model) pickerKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.picker = nil
		return nil
	case ".":
		m.picker.ShowHidden = !m.picker.ShowHidden
		return m.picker.Init()
	}
	p, cmd := m.picker.Update(msg)
	m.picker = &p
	if ok, file := p.DidSelectFile(msg); ok {
		m.picker = nil
		return m.upload(file)
	}
	return cmd
}

// open shows a text object in the editor; anything else offers a download.
func (m *Model) open(e entry) tea.Cmd {
	if e.folder {
		return m.enterFolder(e.key)
	}
	if e.size > maxEdit {
		return m.askDownload([]string{e.key})
	}
	api, id := m.api, m.bucket.ID
	return m.run("", func() (func() tea.Cmd, error) {
		body, _, err := api.Get(m.ctx, id, e.key)
		if err != nil {
			return nil, err
		}
		defer func() { _ = body.Close() }()
		b, err := io.ReadAll(io.LimitReader(body, maxEdit+1))
		if err != nil {
			return nil, err
		}
		return func() tea.Cmd {
			if !utf8.Valid(b) || strings.ContainsRune(string(b), 0) {
				return m.askDownload([]string{e.key}) // binary
			}
			text := string(b)
			// Editing is only safe when nothing in the text would be lost or could drive the terminal.
			editable := clean(text) == text && !strings.Contains(text, "\t") && strings.Count(text, "\n") < 5000
			ed := &editor{key: e.key, readOnly: !editable}
			width, height := max(20, m.width-6), max(5, m.height-10)
			m.editor = ed
			if isMarkdown(e.key) {
				if out, err := renderMarkdown(text, width); err == nil {
					ed.rendered, ed.raw = true, text
					ed.view = viewport.New(viewport.WithWidth(width), viewport.WithHeight(height))
					ed.view.SetContent(out)
					return nil
				}
			}
			if editable {
				return ed.edit(text, width, height)
			}
			ed.view = viewport.New(viewport.WithWidth(width), viewport.WithHeight(height))
			ed.view.SetContent(strings.ReplaceAll(clean(text), "\t", "    "))
			return nil
		}, nil
	})
}

// edit switches the overlay to the text area.
func (ed *editor) edit(text string, width, height int) tea.Cmd {
	ed.area = textarea.New()
	ed.area.CharLimit = 0
	ed.area.MaxHeight = 0
	ed.area.SetWidth(width)
	ed.area.SetHeight(height)
	ed.area.SetValue(text)
	ed.rendered, ed.readOnly = false, false
	return ed.area.Focus()
}

func (m *Model) editorKey(msg tea.KeyPressMsg) tea.Cmd {
	ed := m.editor
	switch {
	case msg.String() == "esc":
		m.editor = nil
		return nil
	case msg.String() == "e" && ed.rendered && !ed.readOnly:
		return ed.edit(ed.raw, ed.view.Width(), ed.view.Height())
	case msg.String() == "ctrl+s" && !ed.readOnly && !ed.rendered:
		api, id, text := m.api, m.bucket.ID, ed.area.Value()
		m.editor = nil
		return m.run("Arquivo salvo.", func() (func() tea.Cmd, error) {
			err := api.Put(m.ctx, id, ed.key, strings.NewReader(text), int64(len(text)))
			return func() tea.Cmd { return m.refreshBucket() }, err
		})
	}
	var cmd tea.Cmd
	if ed.readOnly || ed.rendered {
		ed.view, cmd = ed.view.Update(msg)
	} else {
		ed.area, cmd = ed.area.Update(msg)
	}
	return cmd
}

func (m *Model) editorView() string {
	ed := m.editor
	content, hint := "", "ctrl+s salva · esc descarta"
	switch {
	case ed.rendered && !ed.readOnly:
		content, hint = ed.view.View(), "↑↓ rola · e edita · esc fecha"
	case ed.readOnly:
		content, hint = ed.view.View(), "somente leitura · ↑↓ rola · esc fecha"
	default:
		content = ed.area.View()
	}
	return sModal.Padding(0, 1).Width(m.width).Render(lipgloss.JoinVertical(lipgloss.Left,
		sTitle.Render(clean(ed.key)), content, sMuted.Render(hint)))
}

func (m *Model) filesKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	api, id := m.api, m.bucket.ID
	switch msg.String() {
	case "J":
		m.readme.view.ScrollDown(3)
	case "K":
		m.readme.view.ScrollUp(3)
	case "enter":
		if e, ok := m.current(); ok {
			return m.open(e), true
		}
	case "r":
		return m.refreshBucket(), true
	case "space":
		if e, ok := m.current(); ok {
			if m.marked[e.key] {
				delete(m.marked, e.key)
			} else {
				m.marked[e.key] = true
			}
			m.fill()
			m.table.MoveDown(1)
		}
	case "u":
		return m.pickFile(), true
	case "d":
		return m.askDownload(m.targets()), true
	case "f":
		name := ""
		return m.ask("Nova pasta", func() tea.Cmd {
			prefix := m.prefix + strings.Trim(strings.ReplaceAll(name, "/", ""), " ") + "/"
			return m.run("Pasta criada.", func() (func() tea.Cmd, error) {
				if err := api.Put(m.ctx, id, prefix, strings.NewReader(""), 0); err != nil {
					return nil, err
				}
				return func() tea.Cmd { return m.enterFolder(prefix) }, nil
			})
		}, huh.NewInput().Title("Nome da pasta").Description("Pastas no S3 são só prefixos").Value(&name).Validate(required("o nome"))), true
	case "l":
		e, ok := m.current()
		if !ok || e.folder {
			return nil, true
		}
		ttl := time.Hour
		return m.ask("Link temporário", func() tea.Cmd {
			return m.run("", func() (func() tea.Cmd, error) {
				url, err := api.Link(m.ctx, id, e.key, ttl)
				if err != nil {
					return nil, err
				}
				return func() tea.Cmd {
					m.note = &note{title: "Link temporário · " + e.name, body: lipgloss.NewStyle().Width(min(m.width-10, 90)).Render(sAccent.Render(url)), copy: url}
					return nil
				}, nil
			})
		}, huh.NewSelect[time.Duration]().Title("Validade").Options(
			huh.NewOption("1 hora", time.Hour), huh.NewOption("1 dia", 24*time.Hour), huh.NewOption("7 dias", 7*24*time.Hour)).Value(&ttl)), true
	case "m":
		e, ok := m.current()
		if !ok || e.folder {
			return nil, true
		}
		to := e.key
		return m.ask("Renomear ou mover", func() tea.Cmd {
			to = strings.TrimSpace(to)
			if to == "" || to == e.key {
				return nil
			}
			return m.run("Objeto renomeado.", func() (func() tea.Cmd, error) {
				err := api.Move(m.ctx, id, e.key, to)
				return func() tea.Cmd { return m.refreshBucket() }, err
			})
		}, huh.NewInput().Title("Novo caminho (chave do objeto)").Description("No S3 é uma cópia seguida de exclusão").Value(&to)), true
	case "x", "delete":
		keys := m.targets()
		if len(keys) == 0 {
			return nil, true
		}
		what := strings.Join(keys, ", ")
		if len(keys) > 3 {
			what = fmt.Sprintf("%d itens", len(keys))
		}
		return m.confirm("Excluir?", what+" (pastas levam tudo o que há dentro). O Garage não tem versionamento: não dá para desfazer.", "Excluir", func() tea.Cmd {
			return m.run("Excluído.", func() (func() tea.Cmd, error) {
				_, err := api.Delete(m.ctx, id, keys)
				return func() tea.Cmd {
					m.marked = map[string]bool{}
					return m.refreshBucket()
				}, err
			})
		}), true
	default:
		return nil, false
	}
	return nil, true
}
