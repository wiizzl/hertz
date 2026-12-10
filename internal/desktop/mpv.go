package desktop

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

type PlayerEvent struct {
	Position *float64
	Duration *float64
	Paused   *bool
	Volume   *float64
	Ended    bool
	Error    string
}

type MpvOptions struct {
	Volume    float64
	YtDlpPath string
}

type Mpv struct {
	process    *exec.Cmd
	connection net.Conn
	socketPath string
	writing    sync.Mutex
	Events     chan PlayerEvent
}

type mpvMessage struct {
	Event     string          `json:"event"`
	Reason    string          `json:"reason"`
	FileError string          `json:"file_error"`
	Name      string          `json:"name"`
	Data      json.RawMessage `json:"data"`
}

var observedProperties = []string{"time-pos", "duration", "pause", "volume"}

func StartMpv(options MpvOptions) (*Mpv, error) {
	binary, err := exec.LookPath("mpv")
	if err != nil {
		return nil, errors.New("mpv not found in PATH")
	}

	socketPath := filepath.Join(runtimeDir(), fmt.Sprintf("hertz-mpv-%d.sock", os.Getpid()))

	process := exec.Command(binary, mpvArguments(options, socketPath)...)
	err = process.Start()
	if err != nil {
		return nil, err
	}

	connection, err := connectTo(socketPath)
	if err != nil {
		_ = process.Process.Kill()
		return nil, err
	}

	mpv := &Mpv{
		process:    process,
		connection: connection,
		socketPath: socketPath,
		Events:     make(chan PlayerEvent, 64),
	}

	go mpv.readEvents()

	for index, property := range observedProperties {
		mpv.send("observe_property", index+1, property)
	}

	return mpv, nil
}

func runtimeDir() string {
	directory := os.Getenv("XDG_RUNTIME_DIR")
	if directory == "" {
		return os.TempDir()
	}

	return directory
}

func mpvArguments(options MpvOptions, socketPath string) []string {
	arguments := []string{
		"--idle=yes",
		"--no-video",
		"--no-terminal",
		"--input-ipc-server=" + socketPath,
		fmt.Sprintf("--volume=%g", options.Volume),
	}

	if options.YtDlpPath == "" {
		return append(arguments, "--ytdl=no")
	}

	return append(arguments,
		"--ytdl=yes",
		"--ytdl-format=bestaudio/best",
		"--script-opts=ytdl_hook-ytdl_path="+options.YtDlpPath+",ytdl_hook-exclude=soundcloud|sndcdn",
	)
}

func connectTo(socketPath string) (net.Conn, error) {
	for range 100 {
		connection, err := net.Dial("unix", socketPath)
		if err == nil {
			return connection, nil
		}

		time.Sleep(50 * time.Millisecond)
	}

	return nil, errors.New("could not connect to mpv")
}

func (mpv *Mpv) readEvents() {
	defer close(mpv.Events)

	scanner := bufio.NewScanner(mpv.connection)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)

	lastSecond := math.Inf(-1)

	for scanner.Scan() {
		var message mpvMessage
		err := json.Unmarshal(scanner.Bytes(), &message)
		if err != nil {
			continue
		}

		event, ok := eventFrom(message)
		if !ok {
			continue
		}

		if event.Position != nil {
			second := math.Floor(*event.Position)
			if second == lastSecond {
				continue
			}

			lastSecond = second
		}

		mpv.Events <- event
	}

	err := scanner.Err()
	if err != nil {
		mpv.Events <- PlayerEvent{Error: "mpv: lost the connection: " + err.Error()}
	}
}

func eventFrom(message mpvMessage) (PlayerEvent, bool) {
	if message.Event == "end-file" {
		switch message.Reason {
		case "eof":
			return PlayerEvent{Ended: true}, true
		case "error":
			return PlayerEvent{Error: "mpv: " + message.FileError}, true
		}

		return PlayerEvent{}, false
	}

	hasValue := len(message.Data) > 0 && string(message.Data) != "null"
	if message.Event != "property-change" || !hasValue {
		return PlayerEvent{}, false
	}

	switch message.Name {
	case "time-pos":
		var seconds float64
		err := json.Unmarshal(message.Data, &seconds)
		return PlayerEvent{Position: &seconds}, err == nil

	case "duration":
		var seconds float64
		err := json.Unmarshal(message.Data, &seconds)
		return PlayerEvent{Duration: &seconds}, err == nil

	case "pause":
		var paused bool
		err := json.Unmarshal(message.Data, &paused)
		return PlayerEvent{Paused: &paused}, err == nil

	case "volume":
		var volume float64
		err := json.Unmarshal(message.Data, &volume)
		return PlayerEvent{Volume: &volume}, err == nil
	}

	return PlayerEvent{}, false
}

func (mpv *Mpv) send(command ...any) {
	encoded, err := json.Marshal(map[string]any{"command": command})
	if err != nil {
		return
	}

	mpv.writing.Lock()
	defer mpv.writing.Unlock()

	_, _ = mpv.connection.Write(append(encoded, '\n'))
}

func (mpv *Mpv) Load(address string) {
	mpv.send("loadfile", address, "replace")
	mpv.send("set_property", "pause", false)
}

func (mpv *Mpv) TogglePause() {
	mpv.send("cycle", "pause")
}

func (mpv *Mpv) SetPause(paused bool) {
	mpv.send("set_property", "pause", paused)
}

func (mpv *Mpv) Stop() {
	mpv.send("stop")
}

func (mpv *Mpv) Seek(seconds float64) {
	mpv.send("seek", seconds, "relative")
}

func (mpv *Mpv) SeekTo(seconds float64) {
	mpv.send("seek", seconds, "absolute")
}

func (mpv *Mpv) AddVolume(delta float64) {
	mpv.send("add", "volume", delta)
}

func (mpv *Mpv) Close() {
	mpv.send("quit")
	_ = mpv.connection.Close()

	exited := make(chan struct{})
	go func() {
		_ = mpv.process.Wait()
		close(exited)
	}()

	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		_ = mpv.process.Process.Kill()
	}

	_ = os.Remove(mpv.socketPath)
}
