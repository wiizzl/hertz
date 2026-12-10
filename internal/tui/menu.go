package tui

import (
	"os/exec"

	tea "charm.land/bubbletea/v2"

	"github.com/wiizzl/hertz/internal/soundcloud"
)

type menu struct {
	title   string
	actions []action
	cursor  int
}

type action struct {
	key   string
	label string
	run   func() tea.Cmd
}

type tracksAction int

const (
	playTracks tracksAction = iota
	playTracksNext
	addTracksToQueue
)

type tracksFetchedMsg struct {
	tracks []*soundcloud.Track
	source string
	then   tracksAction
	err    error
}

func (model *Model) openMenu() {
	item, found := model.selectedItem()
	if !found {
		return
	}

	switch {
	case item.Track != nil:
		model.menu = &menu{title: item.Track.Title, actions: model.trackActions(item.Track)}
	case item.User != nil:
		model.menu = &menu{title: item.User.Username, actions: model.artistActions(item.User)}
	case item.Playlist != nil:
		model.menu = &menu{title: item.Playlist.Title, actions: model.playlistActions(item.Playlist)}
	}
}

func (model *Model) handleMenuKey(key tea.KeyPressMsg) tea.Cmd {
	menu := model.menu

	switch key.String() {
	case "esc", "m", "q":
		model.menu = nil
		return nil
	case "up", "k":
		menu.moveUp()
		return nil
	case "down", "j":
		menu.moveDown()
		return nil
	case "enter":
		model.menu = nil
		return menu.actions[menu.cursor].run()
	}

	for _, choice := range menu.actions {
		if choice.key == key.String() {
			model.menu = nil
			return choice.run()
		}
	}

	return nil
}

func (menu *menu) moveUp() {
	menu.cursor--
	if menu.cursor < 0 {
		menu.cursor = len(menu.actions) - 1
	}
}

func (menu *menu) moveDown() {
	menu.cursor++
	if menu.cursor == len(menu.actions) {
		menu.cursor = 0
	}
}

func (model *Model) trackActions(track *soundcloud.Track) []action {
	justThisTrack := []*soundcloud.Track{track}

	likeLabel := "Like"
	if model.liked[track.ID] {
		likeLabel = "Unlike"
	}

	return []action{
		{"p", "Play now", model.openSelection},
		{"n", "Play next", func() tea.Cmd {
			return model.playNext(justThisTrack)
		}},
		{"a", "Add to queue", func() tea.Cmd {
			return model.addToQueue(justThisTrack)
		}},
		{"u", "Show artist", func() tea.Cmd {
			return model.openPage(artistPage(&track.User))
		}},
		{"s", "Similar tracks", func() tea.Cmd {
			return model.openPage(similarTracksPage(track))
		}},
		{"l", likeLabel, func() tea.Cmd {
			return model.toggleLike(track)
		}},
		{"i", "Track info", func() tea.Cmd {
			model.info = model.trackInfo(track)
			return nil
		}},
		{"o", "Open in browser", func() tea.Cmd {
			return model.openInBrowser(track.PermalinkURL)
		}},
	}
}

func (model *Model) artistActions(user *soundcloud.User) []action {
	return []action{
		{"g", "Go to artist", func() tea.Cmd {
			return model.openPage(artistPage(user))
		}},
		{"p", "Play popular tracks", func() tea.Cmd {
			return model.fetchPopularTracks(user, playTracks)
		}},
		{"n", "Play popular next", func() tea.Cmd {
			return model.fetchPopularTracks(user, playTracksNext)
		}},
		{"a", "Add popular to queue", func() tea.Cmd {
			return model.fetchPopularTracks(user, addTracksToQueue)
		}},
		{"o", "Open in browser", func() tea.Cmd {
			return model.openInBrowser(user.PermalinkURL)
		}},
	}
}

func (model *Model) playlistActions(playlist *soundcloud.Playlist) []action {
	kind := "playlist"
	if playlist.IsAlbum {
		kind = "album"
	}

	return []action{
		{"g", "Open " + kind, func() tea.Cmd {
			return model.openPage(playlistPage(playlist))
		}},
		{"p", "Play " + kind, func() tea.Cmd {
			return model.fetchPlaylistTracks(playlist, playTracks)
		}},
		{"n", "Play next", func() tea.Cmd {
			return model.fetchPlaylistTracks(playlist, playTracksNext)
		}},
		{"a", "Add to queue", func() tea.Cmd {
			return model.fetchPlaylistTracks(playlist, addTracksToQueue)
		}},
		{"u", "Show artist", func() tea.Cmd {
			return model.openPage(artistPage(&playlist.User))
		}},
		{"o", "Open in browser", func() tea.Cmd {
			return model.openInBrowser(playlist.PermalinkURL)
		}},
	}
}

func similarTracksPage(track *soundcloud.Track) *page {
	return listPage("Similar to "+track.Title, soundcloud.Source{Kind: soundcloud.Related, ID: track.ID})
}

func (model *Model) fetchPopularTracks(user *soundcloud.User, then tracksAction) tea.Cmd {
	return func() tea.Msg {
		source := soundcloud.Source{Kind: soundcloud.ArtistPopular, ID: user.ID}
		result, err := model.client.List(model.ctx, source, "")

		return tracksFetchedMsg{
			tracks: tracksOf(result.Collection),
			source: user.Username + separator + "Popular",
			then:   then,
			err:    err,
		}
	}
}

func (model *Model) fetchPlaylistTracks(playlist *soundcloud.Playlist, then tracksAction) tea.Cmd {
	return func() tea.Msg {
		tracks, err := model.client.PlaylistTracks(model.ctx, playlist.ID)

		return tracksFetchedMsg{
			tracks: tracksOf(trackItems(tracks)),
			source: playlist.Title,
			then:   then,
			err:    err,
		}
	}
}

func (model *Model) tracksFetched(msg tracksFetchedMsg) tea.Cmd {
	if msg.err != nil {
		return model.showError("Couldn't load the tracks: " + msg.err.Error())
	}

	switch msg.then {
	case playTracks:
		return model.playFrom(msg.tracks, 0, msg.source)
	case playTracksNext:
		return model.playNext(msg.tracks)
	case addTracksToQueue:
		return model.addToQueue(msg.tracks)
	}

	return nil
}

func (model *Model) openInBrowser(address string) tea.Cmd {
	err := exec.Command("xdg-open", address).Start()
	if err != nil {
		return model.showError("Couldn't open the browser: " + err.Error())
	}

	return nil
}
