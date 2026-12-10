package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	sideWidth          = 36
	nowPlayingHeight   = 5
	sidePanelFromWidth = 100
	tabBarHeight       = 1
	footerHeight       = 1
	panelBordersHeight = 2
	panelTitleHeight   = 1
	pageHeaderHeight   = 2
)

func (model *Model) View() tea.View {
	view := tea.NewView("")
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	view.WindowTitle = "hertz"

	middleHeight := max(0, model.height-tabBarHeight-nowPlayingHeight-footerHeight)
	middle, images := model.renderMiddle(middleHeight)

	screen := lipgloss.JoinVertical(lipgloss.Left,
		model.renderTabBar(),
		middle,
		model.renderNowPlaying(),
		model.renderFooter(),
	)

	screen = lipgloss.NewStyle().MaxWidth(model.width).MaxHeight(model.height).Render(screen)

	modal := model.renderModal()
	if modal != "" {
		screen = model.drawOnTop(screen, modal)
		images = nil
	}

	view.Content = screen
	view.Images = images

	return view
}

func (model *Model) renderMiddle(height int) (string, []tea.Image) {
	if model.width < sidePanelFromWidth {
		return model.renderList(model.width, height), nil
	}

	listWidth := model.width - sideWidth
	list := model.renderList(listWidth, height)
	side, cover := model.renderSidePanel(listWidth, height)

	middle := lipgloss.JoinHorizontal(lipgloss.Top, list, side)
	if cover == nil {
		return middle, nil
	}

	return middle, []tea.Image{*cover}
}

func (model *Model) drawOnTop(screen, modal string) string {
	left := max(0, (model.width-lipgloss.Width(modal))/2)
	top := max(0, (model.height-lipgloss.Height(modal))/3)

	background := lipgloss.NewLayer(screen)
	foreground := lipgloss.NewLayer(modal).X(left).Y(top).Z(1)

	return lipgloss.NewCompositor(background, foreground).Render()
}

func (model *Model) border() lipgloss.Border {
	return borderNamed(model.config.Border)
}

func (model *Model) renderTabBar() string {
	names := make([]string, len(model.tabs))
	for index, tab := range model.tabs {
		names[index] = tab.title
	}

	left := " " + accentStyle.Bold(true).Render("hertz") + "   " + selector(names, model.activeTab)

	right := ""
	if model.user != nil {
		right = mutedStyle.Render("@"+model.user.Username) + " "
	}

	return fit(left, model.width-width(right)) + right
}

func (model *Model) renderFooter() string {
	if model.status != "" {
		style := accentStyle
		if model.statusIsError {
			style = redStyle
		}

		return style.Render(cut(" "+model.status, model.width))
	}

	hints := []string{"m actions", "/ search", "p/n previous/next", "? keys", "q quit"}

	return mutedStyle.Render(cut(" "+strings.Join(hints, separator), model.width))
}

func (model *Model) renderModal() string {
	switch {
	case model.search != nil:
		return model.renderSearch()
	case model.menu != nil:
		return model.renderMenu()
	case model.info != nil:
		return model.renderInfo()
	}

	return ""
}

func (model *Model) renderSearch() string {
	input := mutedStyle.Render("artist, track, album… or a SoundCloud link")
	if model.search.input != "" {
		input = model.search.input
	}

	names := make([]string, len(searchKinds))
	for index, kind := range searchKinds {
		names[index] = kind.name
	}

	lines := []string{
		accentStyle.Render("/ ") + input + accentStyle.Render("▏"),
		"",
		mutedStyle.Render("Search ") + selector(names, model.search.kind),
	}

	return model.modal("Search", lines, "tab type · enter search · esc close", 72)
}

func (model *Model) renderMenu() string {
	var lines []string
	for index, choice := range model.menu.actions {
		marker := "  "
		label := choice.label

		if index == model.menu.cursor {
			marker = accentStyle.Render("▸ ")
			label = accentStyle.Bold(true).Render(label)
		}

		lines = append(lines, marker+accentStyle.Render(choice.key)+"  "+label)
	}

	return model.modal(model.menu.title, lines, "enter select · esc close", 44)
}

func (model *Model) renderInfo() string {
	var lines []string
	modalWidth := 30

	for _, row := range model.info.rows {
		label := mutedStyle.Render(fmt.Sprintf("%-10s", row[0]))
		lines = append(lines, label+" "+row[1])

		modalWidth = max(modalWidth, width(row[1])+15)
	}

	return model.modal(model.info.title, lines, "any key to close", modalWidth)
}

func (model *Model) modal(title string, lines []string, footer string, preferredWidth int) string {
	body := []string{panelTitle(title, true), ""}
	body = append(body, lines...)
	body = append(body, "", mutedStyle.Render(footer))

	return model.renderModalPanel(body, min(preferredWidth, model.width-4))
}
