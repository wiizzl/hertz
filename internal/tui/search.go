package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/wiizzl/hertz/internal/soundcloud"
)

type searchKind struct {
	name   string
	source soundcloud.SourceKind
}

var searchKinds = []searchKind{
	{"Tracks", soundcloud.SearchTracks},
	{"Artists", soundcloud.SearchUsers},
	{"Albums", soundcloud.SearchAlbums},
	{"Playlists", soundcloud.SearchPlaylists},
}

type searchBox struct {
	input string
	kind  int
}

func (search *searchBox) nextKind() {
	search.kind++
	if search.kind == len(searchKinds) {
		search.kind = 0
	}
}

func (search *searchBox) previousKind() {
	search.kind--
	if search.kind < 0 {
		search.kind = len(searchKinds) - 1
	}
}

func (search *searchBox) deleteLastCharacter() {
	characters := []rune(search.input)
	if len(characters) > 0 {
		search.input = string(characters[:len(characters)-1])
	}
}

func (model *Model) handleSearchKey(key tea.KeyPressMsg) tea.Cmd {
	search := model.search

	switch key.String() {
	case "esc":
		model.search = nil
	case "tab":
		search.nextKind()
	case "shift+tab":
		search.previousKind()
	case "backspace":
		search.deleteLastCharacter()
	case "enter":
		return model.submitSearch()
	default:
		if isTypedText(key) {
			search.input += key.Text
		}
	}

	return nil
}

func isTypedText(key tea.KeyPressMsg) bool {
	if key.Text == "" {
		return false
	}

	return !key.Mod.Contains(tea.ModCtrl) && !key.Mod.Contains(tea.ModAlt)
}

func (model *Model) submitSearch() tea.Cmd {
	query := strings.TrimSpace(model.search.input)
	if query == "" {
		return nil
	}

	kind := searchKinds[model.search.kind]
	model.search = nil

	if isSoundCloudLink(query) {
		return model.openLink(query)
	}

	return model.openPage(searchPage(kind, query))
}
