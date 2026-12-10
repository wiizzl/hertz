package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const separator = " · "

var (
	accentColor = lipgloss.ANSIColor(4)
	mutedColor  = lipgloss.ANSIColor(8)
	redColor    = lipgloss.ANSIColor(1)
)

var (
	plainStyle  = lipgloss.NewStyle()
	accentStyle = lipgloss.NewStyle().Foreground(accentColor)
	mutedStyle  = lipgloss.NewStyle().Foreground(mutedColor)
	redStyle    = lipgloss.NewStyle().Foreground(redColor)
	boldStyle   = lipgloss.NewStyle().Bold(true)
)

var icons = struct {
	youtube, artist, playlist, album, plays, play, pause, shuffle, repeat, volumeOff, volumeLow, volumeHigh string
}{
	youtube:    "",
	artist:     "",
	playlist:   "",
	album:      "",
	plays:      "",
	play:       "",
	pause:      "",
	shuffle:    "",
	repeat:     "",
	volumeOff:  "",
	volumeLow:  "",
	volumeHigh: "",
}

var borders = map[string]lipgloss.Border{
	"rounded": lipgloss.RoundedBorder(),
	"single":  lipgloss.NormalBorder(),
	"double":  lipgloss.DoubleBorder(),
	"heavy":   lipgloss.ThickBorder(),
}

func borderNamed(name string) lipgloss.Border {
	border, found := borders[name]
	if !found {
		return lipgloss.RoundedBorder()
	}

	return border
}

func width(text string) int {
	return ansi.StringWidth(text)
}

func fit(text string, size int) string {
	if size <= 0 {
		return ""
	}

	if width(text) > size {
		text = ansi.Truncate(text, size, "…")
	}

	padding := strings.Repeat(" ", max(0, size-width(text)))

	return text + padding
}

func cut(text string, size int) string {
	if size <= 0 {
		return ""
	}

	return ansi.Truncate(text, size, "")
}

func shorten(text string, size int) string {
	if size <= 0 {
		return ""
	}

	return ansi.Truncate(text, size, "…")
}

func panelStyle(border lipgloss.Border, active bool) lipgloss.Style {
	color := mutedColor
	if active {
		color = accentColor
	}

	return lipgloss.NewStyle().
		Border(border).
		BorderForeground(color).
		Padding(0, 1)
}

func panelTitle(title string, active bool) string {
	if active {
		return accentStyle.Bold(true).Render(title)
	}

	return boldStyle.Render(title)
}

func (model *Model) renderPanel(lines []string, panelWidth, panelHeight int, active bool) string {
	innerWidth := panelWidth - 4
	innerHeight := panelHeight - 2

	var shown []string
	for _, line := range lines[:min(len(lines), max(0, innerHeight))] {
		shown = append(shown, shorten(line, innerWidth))
	}

	style := panelStyle(model.border(), active).Width(panelWidth).Height(panelHeight)

	return style.Render(strings.Join(shown, "\n"))
}

func (model *Model) renderModalPanel(lines []string, modalWidth int) string {
	var shown []string
	for _, line := range lines {
		shown = append(shown, shorten(line, modalWidth-4))
	}

	style := panelStyle(model.border(), true).Width(modalWidth)

	return style.Render(strings.Join(shown, "\n"))
}

func selector(names []string, active int) string {
	activeStyle := accentStyle.Bold(true).Underline(true)

	var rendered strings.Builder
	for index, name := range names {
		if index == active {
			rendered.WriteString(activeStyle.Render(name))
		} else {
			rendered.WriteString(boldStyle.Render(name))
		}

		rendered.WriteString("   ")
	}

	return rendered.String()
}
