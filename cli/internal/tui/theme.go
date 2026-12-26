package tui

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/table"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// The palette of the web interface.
var (
	cBg     = lipgloss.Color("#100C1C")
	cPanel  = lipgloss.Color("#2A2347")
	cLine   = lipgloss.Color("#463C6E")
	cText   = lipgloss.Color("#EDEAF6")
	cMuted  = lipgloss.Color("#A9A1C2")
	cOrange = lipgloss.Color("#FF9429")
	cViolet = lipgloss.Color("#A995FF")
	cDeep   = lipgloss.Color("#6A4FE0")
	cGreen  = lipgloss.Color("#4FD18B")
	cRed    = lipgloss.Color("#FF9B9B")
	cInk    = lipgloss.Color("#1C1530")
)

var (
	sTitle    = lipgloss.NewStyle().Bold(true).Foreground(cText)
	sBrand    = lipgloss.NewStyle().Bold(true).Foreground(cOrange)
	sMuted    = lipgloss.NewStyle().Foreground(cMuted)
	sAccent   = lipgloss.NewStyle().Foreground(cViolet)
	sOK       = lipgloss.NewStyle().Foreground(cGreen)
	sErr      = lipgloss.NewStyle().Foreground(cRed)
	sTab      = lipgloss.NewStyle().Padding(0, 2).Foreground(cMuted)
	sTabOn    = lipgloss.NewStyle().Padding(0, 2).Bold(true).Foreground(cInk).Background(cOrange)
	sSubTab   = lipgloss.NewStyle().Padding(0, 2).Foreground(cMuted).Background(cPanel)
	sSubTabOn = lipgloss.NewStyle().Padding(0, 2).Bold(true).Foreground(cText).Background(cDeep)
	sCard     = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cLine).Padding(0, 2)
	sPanel    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cLine)
	sModal    = lipgloss.NewStyle().Border(lipgloss.ThickBorder()).BorderForeground(cViolet).Padding(1, 3)
	sDanger   = lipgloss.NewStyle().Border(lipgloss.ThickBorder()).BorderForeground(cRed).Padding(1, 3)
	sToast    = lipgloss.NewStyle().Padding(0, 2).Foreground(cText).Background(lipgloss.Color("#3A3163"))
	sHeader   = lipgloss.NewStyle().Border(lipgloss.NormalBorder(), false, false, true, false).BorderForeground(cLine)
)

func tableStyles() table.Styles {
	return table.Styles{
		Header:   lipgloss.NewStyle().Bold(true).Foreground(cMuted).Padding(0, 1).Border(lipgloss.NormalBorder(), false, false, true, false).BorderForeground(cLine),
		Cell:     lipgloss.NewStyle().Padding(0, 1),
		Selected: lipgloss.NewStyle().Bold(true).Foreground(cText).Background(cDeep),
	}
}

func helpStyles() help.Styles {
	s := help.DefaultDarkStyles()
	s.ShortKey = sAccent
	s.FullKey = sAccent
	s.ShortDesc = sMuted
	s.FullDesc = sMuted
	return s
}

var formTheme = huh.ThemeFunc(func(isDark bool) *huh.Styles {
	t := huh.ThemeCharm(isDark)
	t.Focused.Title = t.Focused.Title.Foreground(cViolet)
	t.Focused.Base = t.Focused.Base.BorderForeground(cOrange)
	t.Focused.SelectSelector = t.Focused.SelectSelector.Foreground(cOrange)
	t.Focused.FocusedButton = t.Focused.FocusedButton.Background(cOrange).Foreground(cInk)
	t.Focused.BlurredButton = t.Focused.BlurredButton.Background(cPanel).Foreground(cText)
	t.Focused.TextInput.Cursor = t.Focused.TextInput.Cursor.Foreground(cOrange)
	t.Focused.TextInput.Prompt = t.Focused.TextInput.Prompt.Foreground(cOrange)
	return t
})
