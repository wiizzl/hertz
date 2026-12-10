package tui

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/wiizzl/hertz/internal/soundcloud"
)

type page struct {
	title    string
	header   string
	source   *soundcloud.Source
	playlist *soundcloud.Playlist
	isQueue  bool

	items    []soundcloud.Item
	nextHref string
	loading  bool
	loaded   bool
	failed   bool

	cursor int
	offset int
}

func (target *page) canLoad() bool {
	return target.source != nil || target.playlist != nil
}

type pageLoadedMsg struct {
	page     *page
	items    []soundcloud.Item
	nextHref string
	err      error
}

type moreItemsLoadedMsg struct {
	page     *page
	items    []soundcloud.Item
	nextHref string
	err      error
}

type linkResolvedMsg struct {
	item soundcloud.Item
	err  error
}

func listPage(title string, source soundcloud.Source) *page {
	return &page{title: title, source: &source}
}

func playlistPage(playlist *soundcloud.Playlist) *page {
	kind := "Playlist"
	if playlist.IsAlbum {
		kind = "Album"
	}

	duration := time.Duration(playlist.DurationMs) * time.Millisecond
	header := strings.Join([]string{
		kind + " by " + playlist.User.Username,
		fmt.Sprintf("%d tracks", playlist.TrackCount),
		formatDuration(duration),
	}, separator)

	return &page{title: playlist.Title, header: header, playlist: playlist}
}

func artistPage(user *soundcloud.User) *page {
	details := []string{
		formatCount(user.FollowersCount) + " followers",
		formatCount(user.TrackCount) + " tracks",
	}

	if user.City != "" {
		details = append(details, user.City)
	}

	artist := listPage(user.Username, soundcloud.Source{Kind: soundcloud.ArtistTracks, ID: user.ID})
	artist.header = strings.Join(details, separator)

	return artist
}

func singleTrackPage(track *soundcloud.Track) *page {
	return &page{
		title:  track.Title,
		items:  []soundcloud.Item{{Track: track}},
		loaded: true,
	}
}

func searchPage(kind searchKind, query string) *page {
	title := kind.name + separator + "\"" + query + "\""

	return listPage(title, soundcloud.Source{Kind: kind.source, Query: query})
}

func (model *Model) currentPage() *page {
	if len(model.openPages) > 0 {
		return model.openPages[len(model.openPages)-1]
	}

	return model.tabs[model.activeTab]
}

func (model *Model) visibleItems() []soundcloud.Item {
	current := model.currentPage()
	if current.isQueue {
		return model.queueItems()
	}

	return current.items
}

func (model *Model) queueItems() []soundcloud.Item {
	var items []soundcloud.Item
	for _, track := range model.queue.Ahead() {
		items = append(items, soundcloud.Item{Track: track})
	}

	return items
}

func (model *Model) selectedItem() (soundcloud.Item, bool) {
	items := model.visibleItems()
	cursor := model.currentPage().cursor

	if cursor < 0 || cursor >= len(items) {
		return soundcloud.Item{}, false
	}

	return items[cursor], true
}

func (model *Model) loadPage(target *page) tea.Cmd {
	if target.loading || !target.canLoad() {
		return nil
	}

	target.loading = true

	return func() tea.Msg {
		items, nextHref, err := model.fetchItems(target, "")
		return pageLoadedMsg{page: target, items: items, nextHref: nextHref, err: err}
	}
}

func (model *Model) loadMoreItems(target *page) tea.Cmd {
	if target.loading || target.nextHref == "" {
		return nil
	}

	target.loading = true
	nextHref := target.nextHref

	return func() tea.Msg {
		items, nextHref, err := model.fetchItems(target, nextHref)
		return moreItemsLoadedMsg{page: target, items: items, nextHref: nextHref, err: err}
	}
}

func (model *Model) fetchItems(target *page, nextHref string) ([]soundcloud.Item, string, error) {
	if target.playlist != nil {
		tracks, err := model.client.PlaylistTracks(model.ctx, target.playlist.ID)
		return trackItems(tracks), "", err
	}

	result, err := model.client.List(model.ctx, *target.source, nextHref)

	return result.Collection, result.NextHref, err
}

func (model *Model) pageLoaded(msg pageLoadedMsg) tea.Cmd {
	loaded := msg.page
	loaded.loading = false

	if msg.err != nil {
		loaded.failed = true
		return model.showError("Couldn't load " + loaded.title + ": " + msg.err.Error())
	}

	loaded.items = msg.items
	loaded.nextHref = msg.nextHref
	loaded.loaded = true
	loaded.failed = false

	return nil
}

func (model *Model) moreItemsLoaded(msg moreItemsLoadedMsg) tea.Cmd {
	loaded := msg.page
	loaded.loading = false

	if msg.err != nil {
		return model.showError("Couldn't load more of " + loaded.title + ": " + msg.err.Error())
	}

	loaded.items = append(loaded.items, msg.items...)
	loaded.nextHref = msg.nextHref

	return nil
}

func (model *Model) loadIfNeeded(target *page) tea.Cmd {
	if target.loaded || target.failed {
		return nil
	}

	return model.loadPage(target)
}

func (model *Model) reloadCurrentPage() tea.Cmd {
	current := model.currentPage()
	if current.loading || !current.canLoad() {
		return nil
	}

	current.items = nil
	current.nextHref = ""
	current.loaded = false
	current.failed = false
	current.cursor = 0
	current.offset = 0

	return model.loadPage(current)
}

func (model *Model) openPage(target *page) tea.Cmd {
	model.openPages = append(model.openPages, target)

	return model.loadIfNeeded(target)
}

func (model *Model) goBack() {
	if len(model.openPages) > 0 {
		model.openPages = model.openPages[:len(model.openPages)-1]
	}
}

func (model *Model) showTab(tab int) tea.Cmd {
	model.activeTab = tab
	model.openPages = nil

	return model.loadIfNeeded(model.currentPage())
}

func (model *Model) showNextTab() tea.Cmd {
	if model.activeTab == len(model.tabs)-1 {
		return model.showTab(0)
	}

	return model.showTab(model.activeTab + 1)
}

func (model *Model) showPreviousTab() tea.Cmd {
	if model.activeTab == 0 {
		return model.showTab(len(model.tabs) - 1)
	}

	return model.showTab(model.activeTab - 1)
}

func (model *Model) moveCursor(steps int) tea.Cmd {
	current := model.currentPage()
	count := len(model.visibleItems())
	if count == 0 {
		return nil
	}

	current.cursor = min(max(current.cursor+steps, 0), count-1)
	model.scrollToCursor()

	nearTheEnd := current.cursor >= count-5
	if nearTheEnd {
		return model.loadMoreItems(current)
	}

	return nil
}

func (model *Model) scrollToCursor() {
	current := model.currentPage()
	rows := model.listRows()

	lastItem := max(0, len(model.visibleItems())-1)
	current.cursor = min(current.cursor, lastItem)

	if current.cursor < current.offset {
		current.offset = current.cursor
	}

	if current.cursor >= current.offset+rows {
		current.offset = current.cursor - rows + 1
	}
}

func (model *Model) openSelection() tea.Cmd {
	item, found := model.selectedItem()
	if !found {
		return nil
	}

	switch {
	case item.Track != nil && model.currentPage().isQueue:
		return model.jumpTo(item.Track)
	case item.Track != nil:
		return model.playFromCurrentPage(item.Track)
	case item.Playlist != nil:
		return model.openPage(playlistPage(item.Playlist))
	case item.User != nil:
		return model.openPage(artistPage(item.User))
	}

	return nil
}

func (model *Model) playFromCurrentPage(track *soundcloud.Track) tea.Cmd {
	current := model.currentPage()
	tracks := tracksOf(current.items)
	start := slices.Index(tracks, track)

	return model.playFrom(tracks, start, current.title)
}

func isSoundCloudLink(text string) bool {
	link, err := url.Parse(text)
	if err != nil {
		return false
	}

	if link.Scheme != "http" && link.Scheme != "https" {
		return false
	}

	host := strings.TrimPrefix(link.Hostname(), "www.")
	switch host {
	case "soundcloud.com", "m.soundcloud.com", "on.soundcloud.com", "snd.sc":
		return true
	}

	return false
}

func (model *Model) openLink(link string) tea.Cmd {
	return func() tea.Msg {
		item, err := model.client.Resolve(model.ctx, link)
		return linkResolvedMsg{item: item, err: err}
	}
}

func (model *Model) linkResolved(msg linkResolvedMsg) tea.Cmd {
	if msg.err != nil {
		return model.showError("Couldn't open this link: " + msg.err.Error())
	}

	item := msg.item
	switch {
	case item.Track != nil:
		return model.openPage(singleTrackPage(item.Track))
	case item.Playlist != nil:
		return model.openPage(playlistPage(item.Playlist))
	case item.User != nil:
		return model.openPage(artistPage(item.User))
	}

	return nil
}

func trackItems(tracks []soundcloud.Track) []soundcloud.Item {
	items := make([]soundcloud.Item, len(tracks))
	for index := range tracks {
		items[index] = soundcloud.Item{Track: &tracks[index]}
	}

	return items
}

func tracksOf(items []soundcloud.Item) []*soundcloud.Track {
	var tracks []*soundcloud.Track
	for _, item := range items {
		if item.Track != nil {
			tracks = append(tracks, item.Track)
		}
	}

	return tracks
}
