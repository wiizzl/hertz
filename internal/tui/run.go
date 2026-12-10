package tui

import (
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"github.com/wiizzl/hertz/internal/desktop"
	"github.com/wiizzl/hertz/internal/soundcloud"
)

type Player interface {
	Load(address string)
	TogglePause()
	SetPause(paused bool)
	Stop()
	Seek(seconds float64)
	SeekTo(seconds float64)
	AddVolume(delta float64)
}

type Deps struct {
	SoundCloud *soundcloud.Client
	Fallback   soundcloud.Fallback
	Player     Player
	Events     <-chan desktop.PlayerEvent
	Config     desktop.Config
}

func Run(deps Deps) (exitMessage string, err error) {
	model := newModel(deps)
	program := tea.NewProgram(model)
	model.send = program.Send

	deps.SoundCloud.OnExpired = func() {
		program.Send(sessionExpiredMsg{})
	}

	go forwardPlayerEvents(deps.Events, program)
	go startMediaKeys(program)
	go quitOnSignal(program)

	_, err = program.Run()
	model.close()

	return model.exitMessage, err
}

func forwardPlayerEvents(events <-chan desktop.PlayerEvent, program *tea.Program) {
	for event := range events {
		program.Send(event)
	}

	program.Send(playerStoppedMsg{})
}

func startMediaKeys(program *tea.Program) {
	mpris, err := desktop.StartMpris(mediaKeys{program: program})
	if err != nil {
		return
	}

	program.Send(mediaKeysReadyMsg{mpris: mpris})
}

func quitOnSignal(program *tea.Program) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP)

	<-signals
	program.Quit()
}
