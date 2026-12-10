package main

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/wiizzl/hertz/internal/desktop"
	"github.com/wiizzl/hertz/internal/soundcloud"
	"github.com/wiizzl/hertz/internal/tui"
	"github.com/wiizzl/hertz/internal/youtube"
)

var version = "dev"

const usage = `Usage: hertz [command]

Commands:
  (none)    start the player
  login     log in with your SoundCloud session cookies
  logout    forget the stored session
  version   print the version

Configuration: ~/.config/hertz/config.toml
`

func currentVersion() string {
	if version != "dev" {
		return version
	}

	build, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}

	if build.Main.Version == "" || build.Main.Version == "(devel)" {
		return version
	}

	return build.Main.Version
}

func main() {
	command := ""
	if len(os.Args) > 1 {
		command = os.Args[1]
	}

	var err error
	switch command {
	case "":
		err = play()
	case "login":
		err = login()
	case "logout":
		err = logout()
	case "version", "--version":
		fmt.Println(currentVersion())
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("unknown command %q\n\n%s", command, usage)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "hertz:", err)
		os.Exit(1)
	}
}

func play() error {
	config, err := desktop.LoadConfig()
	if err != nil {
		return fmt.Errorf("%s: %w", desktop.ConfigPath(), err)
	}

	client := soundcloud.New(desktop.FileStore{})

	loggedIn, err := client.Restore()
	if err != nil {
		return err
	}

	if !loggedIn {
		return errors.New("you're not logged in yet, run `hertz login` first")
	}

	var fallback *youtube.Fallback
	if config.YouTube() {
		fallback = youtube.Find()
	}

	mpvOptions := desktop.MpvOptions{Volume: config.StartVolume()}
	if fallback != nil {
		mpvOptions.YtDlpPath = fallback.Binary
	}

	mpv, err := desktop.StartMpv(mpvOptions)
	if err != nil {
		return err
	}

	defer mpv.Close()

	deps := tui.Deps{
		SoundCloud: client,
		Player:     mpv,
		Events:     mpv.Events,
		Config:     config,
	}

	if fallback != nil {
		deps.Fallback = fallback
	}

	exitMessage, err := tui.Run(deps)
	if exitMessage != "" {
		fmt.Println(exitMessage)
	}

	return err
}
