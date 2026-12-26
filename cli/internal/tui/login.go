package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"garage-console/cli/internal/client"
)

func required(what string) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New("informe " + what)
		}
		return nil
	}
}

func (m *Model) askLogin() tea.Cmd {
	m.screen = scLogin
	address, user, password := m.cfg.URL, m.cfg.User, ""
	m.form = huh.NewForm(huh.NewGroup(
		huh.NewInput().Title("Endereço do console").Placeholder("https://garage.exemplo").Value(&address).Validate(required("o endereço")),
		huh.NewInput().Title("Usuário").Value(&user).Validate(required("o usuário")),
		huh.NewInput().Title("Senha").EchoMode(huh.EchoModePassword).Value(&password).Validate(required("a senha")),
	)).WithTheme(formTheme).WithWidth(min(46, max(30, m.width-12))).WithShowHelp(false)
	m.onSubmit = func() tea.Cmd { return m.login(address, user, password) }
	return m.form.Init()
}

func (m *Model) login(address, user, password string) tea.Cmd {
	return m.run("", func() (func() tea.Cmd, error) {
		api, err := client.New(address, "")
		if err != nil {
			return nil, err
		}
		if err := api.Login(m.ctx, strings.TrimSpace(user), password); err != nil {
			return nil, err
		}
		cfg := client.Config{URL: api.Base, User: strings.TrimSpace(user), Token: api.Token}
		saveErr := cfg.Save()
		return func() tea.Cmd {
			m.api, m.cfg = api, cfg
			m.show(scBuckets)
			return m.loadSession()
		}, saveErr
	})
}

func (m *Model) logout() tea.Cmd {
	m.cfg.Token = ""
	err := m.cfg.Save()
	m.api, m.cluster, m.buckets, m.keys, m.bucket, m.listing = nil, nil, nil, nil, nil, nil
	m.closeOverlays()
	cmds := []tea.Cmd{m.askLogin()}
	if err != nil {
		cmds = append(cmds, m.say(err.Error(), true))
	}
	return tea.Batch(cmds...)
}

func (m *Model) loginView() string {
	slat := lipgloss.NewStyle().Foreground(cLine).Render(strings.Repeat("▆", 52))
	door := lipgloss.JoinVertical(lipgloss.Left, slat, slat, slat, sBrand.Render(strings.Repeat("▀", 52)))
	brand := sTitle.Render("▟▙  Garage ") + sBrand.Render("Console")
	body := []string{}
	switch {
	case m.form != nil:
		body = append(body, sTitle.Render("Entrar"), "", m.form.View())
	default:
		body = append(body, m.spinner.View()+" Entrando…")
	}
	if m.toast != "" && m.toastErr {
		body = append(body, "", sErr.Render("✗ "+m.toast))
	}
	card := sPanel.Render(lipgloss.JoinVertical(lipgloss.Left, door,
		lipgloss.NewStyle().Padding(1, 3).Width(52).Render(lipgloss.JoinVertical(lipgloss.Left, body...))))
	if m.height < lipgloss.Height(card)+4 {
		card = lipgloss.NewStyle().Padding(0, 2).Render(lipgloss.JoinVertical(lipgloss.Left, body...))
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
		lipgloss.JoinVertical(lipgloss.Center, brand, "", card, sMuted.Render("enter avança · esc sai")))
}
