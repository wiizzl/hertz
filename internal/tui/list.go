package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/wiizzl/hertz/internal/soundcloud"
)

const (
	detailWidth    = 14
	maxArtistWidth = 28
)

type row struct {
	title  string
	artist string
	detail string
	style  lipgloss.Style
}

func (model *Model) listRows() int {
	rows := model.height - tabBarHeight - nowPlayingHeight - footerHeight - panelBordersHeight - panelTitleHeight
	if model.currentPage().header != "" {
		rows -= pageHeaderHeight
	}

	return max(1, rows)
}

func (model *Model) breadcrumb() string {
	titles := []string{model.tabs[model.activeTab].title}
	for _, opened := range model.openPages {
		titles = append(titles, opened.title)
	}

	return strings.Join(titles, " › ")
}

func (model *Model) renderList(panelWidth, panelHeight int) string {
	current := model.currentPage()
	items := model.visibleItems()
	innerWidth := max(1, panelWidth-4)
	nothingOnTop := model.search == nil && model.menu == nil && model.info == nil

	lines := []string{panelTitle(model.breadcrumb(), nothingOnTop)}
	if current.header != "" {
		lines = append(lines, mutedStyle.Render(current.header), "")
	}

	last := min(len(items), current.offset+model.listRows())
	for index := current.offset; index < last; index++ {
		isSelected := index == current.cursor
		lines = append(lines, model.renderRow(items[index], isSelected, innerWidth))
	}

	emptyMessage := model.emptyMessage(current, len(items))
	if emptyMessage != "" {
		lines = append(lines, mutedStyle.Render(emptyMessage))
	}

	return model.renderPanel(lines, panelWidth, panelHeight, nothingOnTop)
}

func (model *Model) emptyMessage(current *page, itemCount int) string {
	switch {
	case current.loading && itemCount > 0:
		return "Loading more…"
	case current.failed:
		return "Couldn't load this page, press r to retry"
	case current.isQueue && itemCount == 0:
		return "Nothing next. Press enter on a track to start playing."
	case current.isQueue:
		return ""
	case !current.loaded:
		return "Loading…"
	case itemCount == 0:
		return "Nothing here"
	}

	return ""
}

func (model *Model) renderRow(item soundcloud.Item, isSelected bool, innerWidth int) string {
	var columns row
	switch {
	case item.Track != nil:
		columns = model.trackRow(item.Track)
	case item.Playlist != nil:
		columns = playlistRow(item.Playlist)
	case item.User != nil:
		columns = artistRow(item.User)
	}

	marker := "  "
	if isSelected {
		marker = accentStyle.Render("▸ ")
		columns.style = accentStyle.Bold(true)
	}

	artistWidth := min(maxArtistWidth, (innerWidth-2-detailWidth)/3)
	titleWidth := innerWidth - 2 - artistWidth - detailWidth - 2

	title := columns.style.Render(fit(columns.title, titleWidth))
	artist := mutedStyle.Render(fit(columns.artist, artistWidth))
	detail := mutedStyle.Render(fmt.Sprintf("%*s", detailWidth, cut(columns.detail, detailWidth)))

	return marker + title + "  " + artist + detail
}

func (model *Model) trackRow(track *soundcloud.Track) row {
	columns := row{
		title:  track.Title,
		artist: track.Artist(),
		detail: formatDuration(track.Length()),
		style:  plainStyle,
	}

	if model.streams.NeedsFallback(track) {
		columns.detail = icons.youtube + " " + columns.detail
	} else if track.PreviewOnly() {
		columns.title += " (preview)"
	}

	if !model.streams.CanPlay(track) {
		columns.style = mutedStyle
	}

	if model.isPlaying(track) {
		columns.title = icons.play + " " + columns.title
		columns.style = accentStyle
	}

	return columns
}

func playlistRow(playlist *soundcloud.Playlist) row {
	icon := icons.playlist
	if playlist.IsAlbum {
		icon = icons.album
	}

	return row{
		title:  icon + " " + playlist.Title,
		artist: playlist.User.Username,
		detail: fmt.Sprintf("%d tracks", playlist.TrackCount),
		style:  plainStyle,
	}
}

func artistRow(user *soundcloud.User) row {
	return row{
		title:  icons.artist + " " + user.Username,
		detail: formatCount(user.FollowersCount) + " followers",
		style:  plainStyle,
	}
}
