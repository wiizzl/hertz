package tui

import (
	"fmt"
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/wiizzl/hertz/internal/queue"
	"github.com/wiizzl/hertz/internal/waveform"
)

const minimumCoverHeight = 4

func (model *Model) renderSidePanel(left, height int) (string, *tea.Image) {
	if model.playing == nil {
		return model.renderUpNextPanel(height), nil
	}

	playing, cover := model.renderPlayingPanel(left, height)

	remainingHeight := height - lipgloss.Height(playing)
	if remainingHeight < 3 {
		return playing, cover
	}

	return lipgloss.JoinVertical(lipgloss.Left, playing, model.renderUpNextPanel(remainingHeight)), cover
}

func (model *Model) renderPlayingPanel(left, height int) (string, *tea.Image) {
	innerWidth := sideWidth - 4
	track := model.playing.track

	coverHeight := min(int(math.Round(float64(innerWidth)/model.cellRatio)), height-14)
	coverWidth := min(innerWidth, int(math.Round(float64(coverHeight)*model.cellRatio)))

	var lines []string
	var cover *tea.Image

	if coverHeight >= minimumCoverHeight {
		lines = make([]string, coverHeight)

		if model.cover != nil {
			cover = &tea.Image{
				Image:  model.cover.Image,
				Key:    model.cover.Path,
				X:      left + 2 + (innerWidth-coverWidth)/2,
				Y:      tabBarHeight + 1,
				Width:  coverWidth,
				Height: coverHeight,
				Fit:    tea.FitCover,
			}
		}
	}

	details := formatDate(track.CreatedAt, "02/01/06") + separator + icons.plays + " " + formatCount(track.PlaybackCount)
	if model.playing.viaYouTube {
		details += separator + icons.youtube
	}

	lines = append(lines,
		accentStyle.Bold(true).Render(track.Title),
		track.Artist(),
		mutedStyle.Render(details),
	)

	panelHeight := len(lines) + panelBordersHeight

	return model.renderPanel(lines, sideWidth, panelHeight, false), cover
}

func (model *Model) renderUpNextPanel(height int) string {
	lines := []string{panelTitle("Up next", false)}

	for _, track := range model.queue.Queued {
		lines = append(lines, track.Title)
	}

	for _, track := range model.queue.Upcoming() {
		lines = append(lines, mutedStyle.Render(track.Title))
	}

	if len(lines) == 1 {
		lines = append(lines, mutedStyle.Render("Nothing next"))
	}

	return model.renderPanel(lines, sideWidth, height, false)
}

func (model *Model) renderNowPlaying() string {
	innerWidth := max(0, model.width-4)
	elapsed, total := model.timeLabels()
	_, _, barWidth := model.progressBar()

	played := 0
	if model.playing != nil && model.playing.duration > 0 {
		played = int(float64(barWidth) * model.playing.position / model.playing.duration)
		played = min(barWidth, played)
	}

	waveTop := strings.Repeat(" ", barWidth)
	waveBottom := strings.Repeat("━", barWidth)
	if model.playing != nil && len(model.playing.waveform) > 0 {
		waveTop, waveBottom = waveformRows(model.playing.waveform, barWidth)
	}

	title := model.nowPlayingTitle()
	modes := model.playbackModes()

	lines := []string{
		fit(title, innerWidth-width(modes)) + modes,
		strings.Repeat(" ", width(elapsed)+1) + colorPlayed(waveTop, played),
		elapsed + " " + colorPlayed(waveBottom, played) + " " + total,
	}

	return model.renderPanel(lines, model.width, nowPlayingHeight, false)
}

func (model *Model) nowPlayingTitle() string {
	if model.playing == nil {
		return mutedStyle.Render("Nothing playing")
	}

	icon := icons.play
	if model.playing.paused {
		icon = icons.pause
	}

	track := model.playing.track
	title := icon + " " + accentStyle.Bold(true).Render(track.Title) + mutedStyle.Render(" — "+track.Artist())

	if model.playing.loading {
		title += mutedStyle.Render(separator + "loading…")
	}

	return title
}

func (model *Model) playbackModes() string {
	modes := ""

	if model.queue.Shuffle {
		modes += accentStyle.Render(icons.shuffle + " ")
	}

	switch model.queue.Repeat {
	case queue.RepeatAll:
		modes += accentStyle.Render(icons.repeat + " ")
	case queue.RepeatOne:
		modes += accentStyle.Render(icons.repeat + "1 ")
	}

	volumeIcon := icons.volumeHigh
	switch {
	case model.volume <= 0:
		volumeIcon = icons.volumeOff
	case model.volume < 50:
		volumeIcon = icons.volumeLow
	}

	volume := fmt.Sprintf("%d%%", int(math.Round(model.volume)))

	return modes + mutedStyle.Render(volumeIcon+" ") + volume
}

func (model *Model) timeLabels() (elapsed, total string) {
	if model.playing == nil {
		return formatSeconds(0), formatSeconds(0)
	}

	return formatSeconds(model.playing.position), formatSeconds(model.playing.duration)
}

func (model *Model) progressBar() (left, row, size int) {
	elapsed, total := model.timeLabels()

	left = 2 + width(elapsed) + 1
	row = model.height - footerHeight - 2
	size = max(0, model.width-4-width(elapsed)-width(total)-2)

	return left, row, size
}

func (model *Model) handleClick(mouse tea.Mouse) {
	if mouse.Button != tea.MouseLeft {
		return
	}

	if model.playing == nil || model.playing.duration <= 0 {
		return
	}

	left, row, size := model.progressBar()
	column := mouse.X - left

	onTheBar := mouse.Y == row || mouse.Y == row-1
	insideTheBar := column >= 0 && column < size
	if onTheBar && insideTheBar {
		model.seekTo(float64(column) / float64(size) * model.playing.duration)
	}
}

func colorPlayed(text string, played int) string {
	characters := []rune(text)
	played = min(played, len(characters))

	return accentStyle.Render(string(characters[:played])) + mutedStyle.Render(string(characters[played:]))
}

func waveformRows(samples []float64, size int) (top, bottom string) {
	blocks := []rune(" ▁▂▃▄▅▆▇█")

	var topRow, bottomRow strings.Builder
	for _, bar := range waveform.Bars(samples, size, 0.15) {
		level := int(math.Round(bar * 16))
		level = max(1, min(16, level))

		topRow.WriteRune(blocks[max(0, level-8)])
		bottomRow.WriteRune(blocks[min(8, level)])
	}

	return topRow.String(), bottomRow.String()
}
