// Package tui is the terminal interface of Garage Console.
package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	"charm.land/bubbles/v2/filepicker"
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"garage-console/cli/internal/client"
)

type screen int

const (
	scLogin screen = iota
	scBuckets
	scFiles
	scAccess
	scSettings
	scKeys
	scCluster
	scAbout
)

// Model is the whole interface.
type Model struct {
	ctx   context.Context
	cfg   client.Config
	api   *client.Client
	me    client.Me
	build Build

	screen        screen
	width, height int

	// data
	buckets []client.BucketSummary
	keys    []client.Key
	cluster *client.Cluster
	bucket  *client.Bucket
	listing *client.Listing
	readme  readme // of the current folder
	prefix  string
	marked  map[string]bool

	// widgets
	table   table.Model
	spinner spinner.Model
	help    help.Model
	filter  textinput.Model

	// overlays
	form     *huh.Form
	onSubmit func() tea.Cmd
	danger   bool
	title    string
	note     *note
	editor   *editor
	picker   *filepicker.Model
	transfer *transfer

	busy      int
	filtering bool
	toast     string
	toastErr  bool
	toastSeq  int
	showHelp  bool
}

// note is a read-only overlay (secret, link, configuration).
type note struct {
	title, body, copy string
}

type editor struct {
	key      string
	area     textarea.Model
	view     viewport.Model
	readOnly bool
	// Markdown opens rendered; raw keeps the source so "e" can edit it.
	rendered bool
	raw      string
}

// New builds the interface from the saved config.
func New(ctx context.Context, cfg client.Config, build Build) *Model {
	m := &Model{
		ctx: ctx, cfg: cfg, build: build, marked: map[string]bool{},
		spinner: spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(sBrand)),
		help:    help.New(),
		filter:  textinput.New(),
		table:   table.New(table.WithFocused(true), table.WithStyles(tableStyles())),
		width:   100, height: 30,
	}
	m.help.Styles = helpStyles()
	m.filter.Prompt = "/ "
	m.filter.Placeholder = "filtrar…"
	if cfg.URL != "" && cfg.Token != "" {
		if api, err := client.New(cfg.URL, cfg.Token); err == nil {
			m.api = api
		}
	}
	return m
}

// Init starts the session or asks for the login.
func (m *Model) Init() tea.Cmd {
	if m.api == nil {
		return tea.Batch(m.spinner.Tick, m.askLogin())
	}
	m.screen = scBuckets
	return tea.Batch(m.spinner.Tick, m.loadSession())
}

// done is the result of a background call: apply runs on the UI goroutine.
type done struct {
	apply func() tea.Cmd
	toast string
	err   error
}

type toastExpired int

// run calls fn in the background with the spinner on.
func (m *Model) run(toast string, fn func() (func() tea.Cmd, error)) tea.Cmd {
	m.busy++
	return func() tea.Msg {
		apply, err := fn()
		return done{apply: apply, toast: toast, err: err}
	}
}

func (m *Model) say(text string, isErr bool) tea.Cmd {
	m.toastSeq++
	m.toast, m.toastErr = text, isErr
	seq := m.toastSeq
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg { return toastExpired(seq) })
}

// Update handles one message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.SetWidth(msg.Width)
		m.layout()
		return m, m.forward(msg)
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case toastExpired:
		if int(msg) == m.toastSeq {
			m.toast = ""
		}
		return m, nil
	case progressTick:
		if m.transfer != nil {
			return m, tickProgress()
		}
		return m, nil
	case done:
		m.busy--
		m.transfer = nil
		if errors.Is(msg.err, client.ErrUnauthorized) {
			m.closeOverlays()
			return m, tea.Batch(m.say(msg.err.Error(), true), m.askLogin())
		}
		var cmds []tea.Cmd
		// apply also runs on errors: it refreshes what a partial action changed.
		if msg.apply != nil {
			cmds = append(cmds, msg.apply())
		}
		switch {
		case msg.err != nil:
			cmds = append(cmds, m.say(clean(msg.err.Error()), true))
			if m.screen == scLogin && m.form == nil {
				cmds = append(cmds, m.askLogin())
			}
		case msg.toast != "":
			cmds = append(cmds, m.say(msg.toast, false))
		}
		return m, tea.Batch(cmds...)
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		return m, m.key(msg)
	}
	return m, m.forward(msg)
}

// forward hands messages the model does not handle to the widget in front.
func (m *Model) forward(msg tea.Msg) tea.Cmd {
	switch {
	case m.form != nil:
		return m.updateForm(msg)
	case m.picker != nil:
		p, cmd := m.picker.Update(msg)
		m.picker = &p
		return cmd
	case m.editor != nil && !m.editor.readOnly && !m.editor.rendered:
		var cmd tea.Cmd
		m.editor.area, cmd = m.editor.area.Update(msg)
		return cmd
	}
	return nil
}

func (m *Model) updateForm(msg tea.Msg) tea.Cmd {
	next, cmd := m.form.Update(msg)
	if f, ok := next.(*huh.Form); ok {
		m.form = f
	}
	switch m.form.State {
	case huh.StateCompleted:
		submit := m.onSubmit
		m.closeOverlays()
		if submit != nil {
			return tea.Batch(cmd, submit())
		}
	case huh.StateAborted:
		m.closeOverlays()
	}
	return cmd
}

func (m *Model) closeOverlays() {
	m.form, m.onSubmit, m.danger, m.title = nil, nil, false, ""
	m.note, m.editor, m.picker = nil, nil, nil
}

func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	esc := msg.String() == "esc"
	switch {
	case m.transfer != nil:
		if esc {
			m.transfer.cancel()
		}
		return nil
	case m.form != nil:
		if esc {
			if m.screen == scLogin {
				return tea.Quit
			}
			m.closeOverlays()
			return nil
		}
		return m.updateForm(msg)
	case m.picker != nil:
		return m.pickerKey(msg)
	case m.editor != nil:
		return m.editorKey(msg)
	case m.note != nil:
		switch msg.String() {
		case "c":
			return tea.Batch(tea.SetClipboard(m.note.copy), m.say("Copiado.", false))
		case "esc", "enter", "q":
			m.note = nil
		}
		return nil
	case m.filtering:
		switch msg.String() {
		case "esc":
			m.filtering = false
			m.filter.Reset()
			m.filter.Blur()
		case "enter", "down":
			m.filtering = false
			m.filter.Blur()
		default:
			var cmd tea.Cmd
			m.filter, cmd = m.filter.Update(msg)
			m.fill()
			return cmd
		}
		m.fill()
		return nil
	case m.screen == scLogin:
		if msg.String() == "q" || esc {
			return tea.Quit
		}
		return nil
	}
	return m.screenKey(msg)
}

func (m *Model) screenKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "q":
		return tea.Quit
	case "?":
		m.showHelp = !m.showHelp
		m.layout()
		return nil
	case "1":
		return m.openBuckets()
	case "2":
		return m.openKeys()
	case "3":
		return m.openCluster()
	case "4":
		return m.openAbout()
	case "L":
		return m.logout()
	case "/":
		if m.screen == scBuckets || m.screen == scFiles || m.screen == scKeys {
			m.filtering = true
			return m.filter.Focus()
		}
	}
	switch m.screen {
	case scBuckets:
		if cmd, ok := m.bucketsKey(msg); ok {
			return cmd
		}
	case scFiles, scAccess, scSettings:
		if cmd, ok := m.bucketKey(msg); ok {
			return cmd
		}
	case scKeys:
		if cmd, ok := m.keysKey(msg); ok {
			return cmd
		}
	case scCluster:
		if msg.String() == "r" {
			return m.loadCluster()
		}
		return nil
	case scAbout:
		if msg.String() == "c" {
			return tea.Batch(tea.SetClipboard(m.build.copyText()), m.say("Versão copiada.", false))
		}
		return nil
	}
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return cmd
}

// show switches screen and resets the list state.
func (m *Model) show(s screen) {
	m.screen = s
	m.filter.Reset()
	m.filter.Blur()
	m.filtering = false
	m.marked = map[string]bool{}
	m.table.SetRows(nil)
	m.table.SetCursor(0)
	m.layout()
}

// View draws the whole screen.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "Garage Console"
	v.BackgroundColor = cBg
	v.ForegroundColor = cText
	return v
}

func (m *Model) render() string {
	if m.screen == scLogin {
		return m.loginView()
	}
	header := m.headerView()
	footer := m.footerView()
	bodyHeight := max(3, m.height-lipgloss.Height(header)-lipgloss.Height(footer))

	var body string
	switch {
	case m.transfer != nil:
		body = m.place(bodyHeight, m.transferView())
	case m.form != nil:
		style := sModal
		if m.danger {
			style = sDanger
		}
		body = m.place(bodyHeight, style.Render(lipgloss.JoinVertical(lipgloss.Left, sTitle.Render(m.title), "", m.form.View(), sMuted.Render("esc cancela"))))
	case m.picker != nil:
		body = m.place(bodyHeight, sModal.Width(min(m.width-2, 90)).Render(lipgloss.JoinVertical(lipgloss.Left,
			sTitle.Render("Enviar arquivo"), sMuted.Render(clean(m.picker.CurrentDirectory)), "", m.picker.View(),
			sMuted.Render("enter escolhe · ← → navega · . ocultos · esc cancela"))))
	case m.editor != nil:
		body = m.editorView()
	case m.note != nil:
		body = m.place(bodyHeight, sModal.Width(min(m.width-2, 100)).Render(lipgloss.JoinVertical(lipgloss.Left,
			sTitle.Render(clean(m.note.title)), "", m.note.body, "", sMuted.Render("c copia · esc fecha"))))
	default:
		body = m.screenView()
	}
	body = lipgloss.NewStyle().Height(bodyHeight).MaxHeight(bodyHeight).Render(body)
	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m *Model) place(height int, content string) string {
	return lipgloss.Place(m.width, height, lipgloss.Center, lipgloss.Center, content)
}

func (m *Model) headerView() string {
	brand := sTitle.Render(" ▟▙ Garage ") + sBrand.Render("Console")
	tabs := []string{}
	section := 0
	switch m.screen {
	case scKeys:
		section = 1
	case scCluster:
		section = 2
	case scAbout:
		section = 3
	}
	for i, name := range []string{"1 Buckets", "2 Chaves", "3 Cluster", "4 Sobre"} {
		style := sTab
		if i == section {
			style = sTabOn
		}
		tabs = append(tabs, style.Render(name))
	}
	status := sMuted.Render("○ verificando")
	if m.cluster != nil {
		switch m.cluster.Health.Status {
		case "healthy":
			status = sOK.Render("● cluster saudável")
		case "degraded":
			status = sBrand.Render("● cluster degradado")
		default:
			status = sErr.Render("● cluster indisponível")
		}
	}
	left := brand + "   " + strings.Join(tabs, " ")
	gap := max(1, m.width-lipgloss.Width(left)-lipgloss.Width(status)-1)
	return sHeader.Width(m.width).Render(left + strings.Repeat(" ", gap) + status)
}

func (m *Model) footerView() string {
	status := ""
	switch {
	case m.toast != "" && m.toastErr:
		status = sToast.Foreground(cRed).Render("✗ " + m.toast)
	case m.toast != "":
		status = sToast.Render("✓ " + m.toast)
	case m.busy > 0:
		status = m.spinner.View() + sMuted.Render(" carregando…")
	}
	m.help.ShowAll = m.showHelp
	return lipgloss.JoinVertical(lipgloss.Left, status, " "+m.help.View(m.keyMap()))
}
