package desktop

import (
	"fmt"
	"math"
	"os"
	"reflect"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	mprisPath       = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	rootInterface   = "org.mpris.MediaPlayer2"
	playerInterface = "org.mpris.MediaPlayer2.Player"
)

type MprisTrack struct {
	ID      string
	Title   string
	Artist  string
	ArtPath string
	Length  float64
	URL     string
}

type MprisState struct {
	Track    *MprisTrack
	Status   string
	Position float64
}

type MprisControls interface {
	PlayPause()
	Play()
	Pause()
	Stop()
	Next()
	Previous()
	Seek(seconds float64)
	SetPosition(seconds float64)
	Quit()
}

type Mpris struct {
	connection *dbus.Conn
	properties *prop.Properties
	state      MprisState
}

type mprisRoot struct {
	controls MprisControls
}

func (root mprisRoot) Raise() *dbus.Error {
	return nil
}

func (root mprisRoot) Quit() *dbus.Error {
	root.controls.Quit()
	return nil
}

type mprisPlayer struct {
	controls MprisControls
}

func (player mprisPlayer) Next() *dbus.Error {
	player.controls.Next()
	return nil
}

func (player mprisPlayer) Previous() *dbus.Error {
	player.controls.Previous()
	return nil
}

func (player mprisPlayer) Pause() *dbus.Error {
	player.controls.Pause()
	return nil
}

func (player mprisPlayer) PlayPause() *dbus.Error {
	player.controls.PlayPause()
	return nil
}

func (player mprisPlayer) Stop() *dbus.Error {
	player.controls.Stop()
	return nil
}

func (player mprisPlayer) Play() *dbus.Error {
	player.controls.Play()
	return nil
}

func (player mprisPlayer) SeekBy(offset int64) *dbus.Error {
	player.controls.Seek(float64(offset) / 1e6)
	return nil
}

func (player mprisPlayer) SetPosition(_ dbus.ObjectPath, position int64) *dbus.Error {
	player.controls.SetPosition(float64(position) / 1e6)
	return nil
}

func (player mprisPlayer) OpenUri(string) *dbus.Error {
	return nil
}

func micros(seconds float64) int64 {
	return int64(math.Round(seconds * 1e6))
}

func metadata(track *MprisTrack) map[string]dbus.Variant {
	if track == nil {
		noTrack := dbus.ObjectPath("/org/mpris/MediaPlayer2/TrackList/NoTrack")
		return map[string]dbus.Variant{"mpris:trackid": dbus.MakeVariant(noTrack)}
	}

	values := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/dev/hertz/track/" + track.ID)),
		"mpris:length":  dbus.MakeVariant(micros(track.Length)),
		"xesam:title":   dbus.MakeVariant(track.Title),
		"xesam:artist":  dbus.MakeVariant([]string{track.Artist}),
		"xesam:url":     dbus.MakeVariant(track.URL),
	}

	if track.ArtPath != "" {
		values["mpris:artUrl"] = dbus.MakeVariant("file://" + track.ArtPath)
	}

	return values
}

func StartMpris(controls MprisControls) (*Mpris, error) {
	connection, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}

	properties, err := exportMpris(connection, controls)
	if err != nil {
		connection.Close()
		return nil, err
	}

	err = requestBusName(connection)
	if err != nil {
		connection.Close()
		return nil, err
	}

	return &Mpris{connection: connection, properties: properties, state: MprisState{Status: "Stopped"}}, nil
}

func exportMpris(connection *dbus.Conn, controls MprisControls) (*prop.Properties, error) {
	err := connection.Export(mprisRoot{controls}, mprisPath, rootInterface)
	if err != nil {
		return nil, err
	}

	err = connection.ExportWithMap(mprisPlayer{controls}, map[string]string{"SeekBy": "Seek"}, mprisPath, playerInterface)
	if err != nil {
		return nil, err
	}

	properties, err := prop.Export(connection, mprisPath, mprisProperties())
	if err != nil {
		return nil, err
	}

	description := introspect.NewIntrospectable(describeMpris(properties))

	err = connection.Export(description, mprisPath, "org.freedesktop.DBus.Introspectable")
	if err != nil {
		return nil, err
	}

	return properties, nil
}

func mprisProperties() prop.Map {
	readOnly := func(value any) *prop.Prop {
		return &prop.Prop{Value: value, Writable: false, Emit: prop.EmitTrue}
	}

	return prop.Map{
		rootInterface: {
			"CanQuit":             readOnly(true),
			"CanRaise":            readOnly(false),
			"HasTrackList":        readOnly(false),
			"Identity":            readOnly("hertz"),
			"SupportedUriSchemes": readOnly([]string{}),
			"SupportedMimeTypes":  readOnly([]string{}),
		},
		playerInterface: {
			"PlaybackStatus": readOnly("Stopped"),
			"Metadata":       readOnly(metadata(nil)),
			"Position":       {Value: int64(0), Writable: false, Emit: prop.EmitFalse},
			"Rate":           readOnly(1.0),
			"MinimumRate":    readOnly(1.0),
			"MaximumRate":    readOnly(1.0),
			"Volume":         readOnly(1.0),
			"CanGoNext":      readOnly(true),
			"CanGoPrevious":  readOnly(true),
			"CanPlay":        readOnly(true),
			"CanPause":       readOnly(true),
			"CanSeek":        readOnly(true),
			"CanControl":     {Value: true, Writable: false, Emit: prop.EmitFalse},
		},
	}
}

func describeMpris(properties *prop.Properties) *introspect.Node {
	seeked := introspect.Signal{Name: "Seeked", Args: []introspect.Arg{{Name: "Position", Type: "x"}}}

	return &introspect.Node{
		Name: string(mprisPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name:       rootInterface,
				Methods:    introspect.Methods(mprisRoot{}),
				Properties: properties.Introspection(rootInterface),
			},
			{
				Name:       playerInterface,
				Methods:    playerMethods(),
				Properties: properties.Introspection(playerInterface),
				Signals:    []introspect.Signal{seeked},
			},
		},
	}
}

func requestBusName(connection *dbus.Conn) error {
	name := "org.mpris.MediaPlayer2.hertz"

	reply, err := connection.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil {
		return err
	}

	if reply == dbus.RequestNameReplyPrimaryOwner {
		return nil
	}

	anotherInstanceName := fmt.Sprintf("%s.instance%d", name, os.Getpid())
	_, err = connection.RequestName(anotherInstanceName, dbus.NameFlagDoNotQueue)

	return err
}

func (mpris *Mpris) Sync(next MprisState) {
	if !reflect.DeepEqual(next.Track, mpris.state.Track) {
		mpris.properties.SetMust(playerInterface, "Metadata", metadata(next.Track))
	}

	if next.Status != mpris.state.Status {
		mpris.properties.SetMust(playerInterface, "PlaybackStatus", next.Status)
	}

	mpris.properties.SetMust(playerInterface, "Position", micros(next.Position))
	jumped := math.Abs(next.Position-mpris.state.Position) > 2
	mpris.state = next

	if jumped {
		_ = mpris.connection.Emit(mprisPath, playerInterface+".Seeked", micros(next.Position))
	}
}

func (mpris *Mpris) Close() {
	_ = mpris.connection.Close()
}

func playerMethods() []introspect.Method {
	methods := introspect.Methods(mprisPlayer{})

	for index := range methods {
		if methods[index].Name == "SeekBy" {
			methods[index].Name = "Seek"
		}
	}

	return methods
}
