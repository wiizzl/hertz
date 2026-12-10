package tui

import tea "charm.land/bubbletea/v2"

type mediaKey int

const (
	playPauseKey mediaKey = iota
	playKey
	pauseKey
	stopKey
	nextKey
	previousKey
	seekKey
	setPositionKey
	quitKey
)

type mediaKeyMsg struct {
	key     mediaKey
	seconds float64
}

type mediaKeys struct {
	program *tea.Program
}

func (keys mediaKeys) PlayPause() {
	keys.program.Send(mediaKeyMsg{key: playPauseKey})
}

func (keys mediaKeys) Play() {
	keys.program.Send(mediaKeyMsg{key: playKey})
}

func (keys mediaKeys) Pause() {
	keys.program.Send(mediaKeyMsg{key: pauseKey})
}

func (keys mediaKeys) Stop() {
	keys.program.Send(mediaKeyMsg{key: stopKey})
}

func (keys mediaKeys) Next() {
	keys.program.Send(mediaKeyMsg{key: nextKey})
}

func (keys mediaKeys) Previous() {
	keys.program.Send(mediaKeyMsg{key: previousKey})
}

func (keys mediaKeys) Seek(seconds float64) {
	keys.program.Send(mediaKeyMsg{key: seekKey, seconds: seconds})
}

func (keys mediaKeys) SetPosition(seconds float64) {
	keys.program.Send(mediaKeyMsg{key: setPositionKey, seconds: seconds})
}

func (keys mediaKeys) Quit() {
	keys.program.Send(mediaKeyMsg{key: quitKey})
}

func (model *Model) handleMediaKey(msg mediaKeyMsg) tea.Cmd {
	switch msg.key {
	case playPauseKey:
		model.togglePause()
	case playKey:
		model.setPaused(false)
	case pauseKey:
		model.setPaused(true)
	case stopKey:
		model.stop()
	case nextKey:
		return model.playNextTrack()
	case previousKey:
		return model.playPreviousTrack()
	case seekKey:
		model.seek(msg.seconds)
	case setPositionKey:
		model.seekTo(msg.seconds)
	case quitKey:
		return tea.Quit
	}

	return nil
}
