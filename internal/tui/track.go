package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/wiizzl/hertz/internal/soundcloud"
)

type infoBox struct {
	title string
	rows  [][2]string
}

type likeChangedMsg struct {
	track *soundcloud.Track
	liked bool
	err   error
}

func (model *Model) toggleLike(track *soundcloud.Track) tea.Cmd {
	if model.user == nil {
		return nil
	}

	userID := model.user.ID
	wasLiked := model.liked[track.ID]

	return func() tea.Msg {
		if wasLiked {
			err := model.client.Unlike(model.ctx, userID, track.ID)
			return likeChangedMsg{track: track, liked: false, err: err}
		}

		err := model.client.Like(model.ctx, userID, track.ID)
		return likeChangedMsg{track: track, liked: true, err: err}
	}
}

func (model *Model) likeChanged(msg likeChangedMsg) tea.Cmd {
	if msg.err != nil {
		return model.showError("Couldn't update the like: " + msg.err.Error())
	}

	model.liked[msg.track.ID] = msg.liked
	model.forgetLikesPage()

	message := fmt.Sprintf("Liked %q", msg.track.Title)
	if !msg.liked {
		message = fmt.Sprintf("Removed %q from your likes", msg.track.Title)
	}

	return tea.Batch(
		model.showMessage(message),
		model.loadIfNeeded(model.currentPage()),
	)
}

func (model *Model) forgetLikesPage() {
	likes := model.tabs[likesTab]
	if likes.loading {
		return
	}

	likes.items = nil
	likes.loaded = false
}

func (model *Model) trackInfo(track *soundcloud.Track) *infoBox {
	rows := [][2]string{
		{"Artist", track.Artist()},
		{"Duration", formatDuration(track.Length())},
		{"Released", formatDate(track.CreatedAt, "2 Jan 2006")},
		{"Plays", formatCount(track.PlaybackCount)},
		{"Likes", formatCount(track.LikesCount)},
	}

	if track.Genre != "" {
		rows = append(rows, [2]string{"Genre", track.Genre})
	}

	best, found := track.BestTranscoding()
	if found {
		rows = append(rows, [2]string{"Stream", streamQuality(best)})
	}

	if track.PurchaseURL != "" {
		rows = append(rows, [2]string{"Link", track.PurchaseURL})
	}

	rows = append(rows,
		[2]string{"Status", model.playableStatus(track)},
		[2]string{"Page", track.PermalinkURL},
	)

	return &infoBox{title: track.Title, rows: rows}
}

func (model *Model) playableStatus(track *soundcloud.Track) string {
	switch {
	case model.streams.NeedsFallback(track):
		return "not streamable from SoundCloud, played via YouTube"
	case track.DRMOnly():
		return "DRM-protected, can't be played here (install yt-dlp for the YouTube fallback)"
	case track.PreviewOnly():
		return "30 s preview only"
	case !track.Playable():
		return "no stream available"
	}

	return "playable"
}

func streamQuality(transcoding soundcloud.Transcoding) string {
	codec, _, _ := strings.Cut(transcoding.Preset, "_")
	quality := strings.ToUpper(codec)

	bitrate := soundcloud.Bitrate(transcoding)
	isAdaptive := strings.HasPrefix(transcoding.Preset, "abr")
	if bitrate > 0 && !isAdaptive {
		quality = fmt.Sprintf("%s %d kbps", quality, bitrate)
	}

	if transcoding.Snipped {
		quality += ", 30 s preview"
	}

	return quality
}
