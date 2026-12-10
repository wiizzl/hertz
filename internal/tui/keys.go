package tui

import (
	tea "charm.land/bubbletea/v2"
)

var helpRows = [][2]string{
	{"↑ ↓  j k", "move"},
	{"enter", "play or open"},
	{"m", "actions for the selection"},
	{"esc", "go back"},
	{"tab  1-4", "switch tab"},
	{"/", "search, or paste a SoundCloud link"},
	{"r", "reload"},
	{"space", "pause"},
	{"s", "stop"},
	{"n  p", "next / previous"},
	{"← →", "seek 10 s"},
	{"click", "seek on the progress bar"},
	{"+  -", "volume"},
	{"z", "shuffle"},
	{"R", "repeat off / all / one"},
	{"q", "quit"},
}

func (model *Model) handleKey(key tea.KeyPressMsg) tea.Cmd {
	if key.String() == "ctrl+c" {
		return tea.Quit
	}

	if model.search != nil {
		return model.handleSearchKey(key)
	}

	if model.menu != nil {
		return model.handleMenuKey(key)
	}

	if model.info != nil {
		model.info = nil
		return nil
	}

	return model.handleMainKey(key)
}

func (model *Model) handleMainKey(key tea.KeyPressMsg) tea.Cmd {
	switch key.String() {
	case "q":
		return tea.Quit

	case "up", "k":
		return model.moveCursor(-1)
	case "down", "j":
		return model.moveCursor(1)
	case "pgup", "ctrl+u":
		return model.moveCursor(-model.listRows())
	case "pgdown", "ctrl+d":
		return model.moveCursor(model.listRows())
	case "home", "g":
		return model.moveCursor(-len(model.visibleItems()))
	case "end", "G":
		return model.moveCursor(len(model.visibleItems()))

	case "enter":
		return model.openSelection()
	case "m":
		model.openMenu()
	case "esc", "backspace":
		model.goBack()
	case "r":
		return model.reloadCurrentPage()
	case "/":
		model.search = &searchBox{}
	case "?":
		model.info = &infoBox{title: "Keys", rows: helpRows}

	case "tab":
		return model.showNextTab()
	case "shift+tab":
		return model.showPreviousTab()
	case "1":
		return model.showTab(feedTab)
	case "2":
		return model.showTab(likesTab)
	case "3":
		return model.showTab(playlistsTab)
	case "4":
		return model.showTab(queueTab)

	case "space":
		model.togglePause()
	case "s":
		model.stop()
	case "n":
		return model.playNextTrack()
	case "p":
		return model.playPreviousTrack()
	case "right", ".":
		model.seek(10)
	case "left", ",":
		model.seek(-10)
	case "+", "=":
		model.player.AddVolume(5)
	case "-":
		model.player.AddVolume(-5)
	case "z":
		model.toggleShuffle()
	case "R":
		model.cycleRepeat()
	}

	return nil
}
