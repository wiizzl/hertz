package tui

import (
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/wiizzl/hertz/internal/desktop"
	"github.com/wiizzl/hertz/internal/queue"
	"github.com/wiizzl/hertz/internal/soundcloud"
	"github.com/wiizzl/hertz/internal/waveform"
)

const maxFailuresInARow = 3

type nowPlaying struct {
	track      *soundcloud.Track
	position   float64
	duration   float64
	paused     bool
	loading    bool
	viaYouTube bool
	waveform   []float64
}

type streamReadyMsg struct {
	track   *soundcloud.Track
	address string
	err     error
}

type waveformLoadedMsg struct {
	track   *soundcloud.Track
	samples []float64
}

type coverLoadedMsg struct {
	address string
	picture *desktop.Picture
}

type similarTracksMsg struct {
	seed   *soundcloud.Track
	tracks []*soundcloud.Track
	err    error
}

func (model *Model) isPlaying(track *soundcloud.Track) bool {
	return model.playing != nil && model.playing.track == track
}

func (model *Model) playFrom(tracks []*soundcloud.Track, start int, source string) tea.Cmd {
	if start < 0 || start >= len(tracks) {
		return nil
	}

	first := tracks[start]
	if !model.streams.CanPlay(first) {
		return model.showError(soundcloud.Unplayable(first).Error())
	}

	model.queue.PlayFrom(tracks, start, source)

	return model.play(first)
}

func (model *Model) play(track *soundcloud.Track) tea.Cmd {
	model.listening.End(soundcloud.ReasonSkip)
	model.positionMs.Store(0)

	model.playing = &nowPlaying{
		track:      track,
		duration:   track.Length().Seconds(),
		loading:    true,
		viaYouTube: model.streams.NeedsFallback(track),
	}

	return tea.Batch(
		model.resolveStream(track),
		model.loadWaveform(track),
		model.loadCover(track),
	)
}

func (model *Model) resolveStream(track *soundcloud.Track) tea.Cmd {
	return func() tea.Msg {
		address, err := model.streams.Resolve(model.ctx, track)
		return streamReadyMsg{track: track, address: address, err: err}
	}
}

func (model *Model) loadWaveform(track *soundcloud.Track) tea.Cmd {
	if track.WaveformURL == "" {
		return nil
	}

	return func() tea.Msg {
		samples, _ := waveform.Fetch(model.ctx, track.WaveformURL)
		return waveformLoadedMsg{track: track, samples: samples}
	}
}

func (model *Model) loadCover(track *soundcloud.Track) tea.Cmd {
	address := soundcloud.Artwork(track)
	if address == model.coverAddress {
		return nil
	}

	model.coverAddress = address
	model.cover = nil

	if address == "" {
		return nil
	}

	return func() tea.Msg {
		picture, _ := desktop.LoadArtwork(model.ctx, address)
		return coverLoadedMsg{address: address, picture: picture}
	}
}

func (model *Model) streamReady(msg streamReadyMsg) tea.Cmd {
	if !model.isPlaying(msg.track) {
		return nil
	}

	if msg.err != nil {
		return model.playbackFailed(msg.err.Error())
	}

	model.playing.loading = false
	model.player.Load(msg.address)

	if !model.playing.viaYouTube && model.user != nil {
		model.listening.Start(msg.track, model.user.ID)
	}

	return nil
}

func (model *Model) playbackFailed(reason string) tea.Cmd {
	failed := model.playing.track
	showError := model.showError(fmt.Sprintf("Couldn't play %q: %s", failed.Title, reason))

	model.failuresInARow++
	if model.failuresInARow > maxFailuresInARow {
		model.stop()
		return showError
	}

	return tea.Batch(showError, model.continueAfter(failed))
}

func (model *Model) trackEnded() tea.Cmd {
	finished := model.playing.track
	model.listening.End(soundcloud.ReasonTrackFinished)

	if model.queue.Repeat == queue.RepeatOne {
		return model.play(finished)
	}

	return model.continueAfter(finished)
}

func (model *Model) continueAfter(finished *soundcloud.Track) tea.Cmd {
	next, found := model.queue.Next()
	if found {
		return model.play(next)
	}

	if model.config.AutoplayEnabled() {
		return model.playSimilarTo(finished)
	}

	model.stop()

	return nil
}

func (model *Model) playNextTrack() tea.Cmd {
	next, found := model.queue.Next()
	if found {
		return model.play(next)
	}

	if model.playing != nil && model.config.AutoplayEnabled() {
		return model.playSimilarTo(model.playing.track)
	}

	return model.showMessage("Nothing next in the queue")
}

func (model *Model) playPreviousTrack() tea.Cmd {
	if model.playing == nil {
		return nil
	}

	if model.playing.position > 3 {
		model.player.SeekTo(0)
		return nil
	}

	previous, found := model.queue.Previous()
	if found {
		return model.play(previous)
	}

	model.player.SeekTo(0)

	return nil
}

func (model *Model) jumpTo(track *soundcloud.Track) tea.Cmd {
	jumped, found := model.queue.Jump(track)
	if !found {
		return nil
	}

	model.currentPage().cursor = 0

	return model.play(jumped)
}

func (model *Model) playSimilarTo(seed *soundcloud.Track) tea.Cmd {
	return func() tea.Msg {
		source := soundcloud.Source{Kind: soundcloud.Related, ID: seed.ID}
		result, err := model.client.List(model.ctx, source, "")

		return similarTracksMsg{seed: seed, tracks: tracksOf(result.Collection), err: err}
	}
}

func (model *Model) similarTracksFetched(msg similarTracksMsg) tea.Cmd {
	if msg.err != nil {
		model.stop()
		return model.showError("Couldn't find similar tracks: " + msg.err.Error())
	}

	var playable []*soundcloud.Track
	for _, track := range msg.tracks {
		if model.streams.CanPlay(track) {
			playable = append(playable, track)
		}
	}

	if len(playable) == 0 {
		model.stop()
		return nil
	}

	source := "Tracks like " + msg.seed.Title
	showMessage := model.showMessage("Carrying on with " + source)

	return tea.Batch(showMessage, model.playFrom(playable, 0, source))
}

func (model *Model) playNext(tracks []*soundcloud.Track) tea.Cmd {
	added := model.queue.PlayNext(tracks)
	if len(added) == 0 {
		return model.showError("Nothing playable to add")
	}

	message := fmt.Sprintf("%d tracks play next", len(added))
	if len(added) == 1 {
		message = fmt.Sprintf("%q plays next", added[0].Title)
	}

	return model.startIfIdle(model.showMessage(message))
}

func (model *Model) addToQueue(tracks []*soundcloud.Track) tea.Cmd {
	added := model.queue.Add(tracks)
	if len(added) == 0 {
		return model.showError("Nothing playable to add")
	}

	message := fmt.Sprintf("Added %d tracks to the queue", len(added))
	if len(added) == 1 {
		message = fmt.Sprintf("Added %q to the queue", added[0].Title)
	}

	return model.startIfIdle(model.showMessage(message))
}

func (model *Model) startIfIdle(showMessage tea.Cmd) tea.Cmd {
	if model.playing != nil {
		return showMessage
	}

	return tea.Batch(showMessage, model.playNextTrack())
}

func (model *Model) togglePause() {
	if model.playing != nil {
		model.player.TogglePause()
	}
}

func (model *Model) setPaused(paused bool) {
	if model.playing != nil {
		model.player.SetPause(paused)
	}
}

func (model *Model) seek(seconds float64) {
	if model.playing != nil {
		model.player.Seek(seconds)
	}
}

func (model *Model) seekTo(seconds float64) {
	if model.playing != nil {
		model.player.SeekTo(seconds)
	}
}

func (model *Model) stop() {
	model.listening.End(soundcloud.ReasonPause)
	model.player.Stop()
	model.playing = nil
}

func (model *Model) toggleShuffle() {
	model.queue.SetShuffle(!model.queue.Shuffle)
}

func (model *Model) cycleRepeat() {
	switch model.queue.Repeat {
	case queue.RepeatOff:
		model.queue.Repeat = queue.RepeatAll
	case queue.RepeatAll:
		model.queue.Repeat = queue.RepeatOne
	case queue.RepeatOne:
		model.queue.Repeat = queue.RepeatOff
	}
}

func (model *Model) handlePlayerEvent(event desktop.PlayerEvent) tea.Cmd {
	if event.Volume != nil {
		model.volume = *event.Volume
	}

	playing := model.playing
	if playing == nil || playing.loading {
		return nil
	}

	switch {
	case event.Error != "":
		return model.playbackFailed(event.Error)

	case event.Ended:
		return model.trackEnded()

	case event.Position != nil:
		playing.position = *event.Position
		model.positionMs.Store(int64(playing.position * 1000))
		model.failuresInARow = 0

	case event.Duration != nil:
		playing.duration = *event.Duration

	case event.Paused != nil:
		playing.paused = *event.Paused
		model.listening.SetPaused(playing.paused)
	}

	return nil
}

func (model *Model) updateMediaKeys() {
	if model.mpris == nil {
		return
	}

	if model.playing == nil {
		model.mpris.Sync(desktop.MprisState{Status: "Stopped"})
		return
	}

	playing := model.playing
	status := "Playing"
	if playing.paused {
		status = "Paused"
	}

	track := &desktop.MprisTrack{
		ID:     strconv.FormatInt(playing.track.ID, 10),
		Title:  playing.track.Title,
		Artist: playing.track.Artist(),
		Length: playing.duration,
		URL:    playing.track.PermalinkURL,
	}

	if model.cover != nil {
		track.ArtPath = model.cover.Path
	}

	model.mpris.Sync(desktop.MprisState{Track: track, Status: status, Position: playing.position})
}
