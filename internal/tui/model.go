package tui

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/wiizzl/hertz/internal/desktop"
	"github.com/wiizzl/hertz/internal/queue"
	"github.com/wiizzl/hertz/internal/soundcloud"
)

const (
	feedTab = iota
	likesTab
	playlistsTab
	queueTab
)

type Model struct {
	client  *soundcloud.Client
	streams *soundcloud.Streams
	player  Player
	config  desktop.Config
	ctx     context.Context
	cancel  context.CancelFunc
	send    func(tea.Msg)

	user  *soundcloud.User
	liked map[int64]bool

	tabs      []*page
	activeTab int
	openPages []*page

	queue          *queue.Queue[*soundcloud.Track]
	playing        *nowPlaying
	volume         float64
	listening      *soundcloud.Listening
	positionMs     atomic.Int64
	failuresInARow int
	mpris          *desktop.Mpris
	cover          *desktop.Picture
	coverAddress   string

	search *searchBox
	menu   *menu
	info   *infoBox

	status        string
	statusIsError bool
	statusID      int

	width     int
	height    int
	cellRatio float64

	exitMessage string
}

type userLoadedMsg struct {
	user  *soundcloud.User
	liked []int64
	err   error
}

type sessionExpiredMsg struct{}

type playerStoppedMsg struct{}

type mediaKeysReadyMsg struct {
	mpris *desktop.Mpris
}

type backgroundErrorMsg struct {
	text string
}

type clearStatusMsg struct {
	id int
}

func newModel(deps Deps) *Model {
	ctx, cancel := context.WithCancel(context.Background())
	streams := soundcloud.NewStreams(deps.SoundCloud, deps.Fallback)

	model := &Model{
		client:    deps.SoundCloud,
		streams:   streams,
		player:    deps.Player,
		config:    deps.Config,
		ctx:       ctx,
		cancel:    cancel,
		liked:     map[int64]bool{},
		queue:     queue.New(streams.CanPlay),
		volume:    deps.Config.StartVolume(),
		width:     80,
		height:    24,
		cellRatio: 2,
	}

	model.listening = soundcloud.NewListening(deps.SoundCloud, model.positionMs.Load, model.reportFailed, 30*time.Second)

	model.tabs = []*page{
		feedTab:      {title: "Feed", source: &soundcloud.Source{Kind: soundcloud.Feed}},
		likesTab:     {title: "Likes"},
		playlistsTab: {title: "Playlists"},
		queueTab:     {title: "Queue", isQueue: true},
	}

	return model
}

func (model *Model) reportFailed(err error) {
	if model.send != nil {
		model.send(backgroundErrorMsg{text: "Couldn't report the play to SoundCloud: " + err.Error()})
	}
}

func (model *Model) close() {
	model.listening.End(soundcloud.ReasonPause)

	if model.mpris != nil {
		model.mpris.Close()
	}

	model.cancel()
}

func (model *Model) Init() tea.Cmd {
	return tea.Batch(
		tea.RequestImageSupport,
		model.loadUser(),
		model.loadPage(model.tabs[feedTab]),
	)
}

func (model *Model) loadUser() tea.Cmd {
	return func() tea.Msg {
		user, err := model.client.Me(model.ctx)
		if err != nil {
			return userLoadedMsg{err: err}
		}

		liked, _ := model.client.LikedTrackIDs(model.ctx)

		return userLoadedMsg{user: user, liked: liked}
	}
}

func (model *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	command := model.handle(msg)
	model.updateMediaKeys()

	return model, command
}

func (model *Model) handle(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		model.width = msg.Width
		model.height = msg.Height
		model.scrollToCursor()

	case tea.ImageSupportMsg:
		if msg.CellWidth > 0 && msg.CellHeight > 0 {
			model.cellRatio = float64(msg.CellHeight) / float64(msg.CellWidth)
		}

	case tea.KeyPressMsg:
		return model.handleKey(msg)

	case tea.MouseClickMsg:
		model.handleClick(msg.Mouse())

	case tea.PasteMsg:
		if model.search != nil {
			model.search.input += msg.Content
		}

	case userLoadedMsg:
		return model.userLoaded(msg)

	case sessionExpiredMsg:
		return model.quitBecauseSessionExpired()

	case mediaKeysReadyMsg:
		model.mpris = msg.mpris

	case mediaKeyMsg:
		return model.handleMediaKey(msg)

	case backgroundErrorMsg:
		return model.showError(msg.text)

	case clearStatusMsg:
		if msg.id == model.statusID {
			model.status = ""
		}

	case pageLoadedMsg:
		return model.pageLoaded(msg)

	case moreItemsLoadedMsg:
		return model.moreItemsLoaded(msg)

	case linkResolvedMsg:
		return model.linkResolved(msg)

	case likeChangedMsg:
		return model.likeChanged(msg)

	case tracksFetchedMsg:
		return model.tracksFetched(msg)

	case similarTracksMsg:
		return model.similarTracksFetched(msg)

	case streamReadyMsg:
		return model.streamReady(msg)

	case waveformLoadedMsg:
		if model.isPlaying(msg.track) {
			model.playing.waveform = msg.samples
		}

	case coverLoadedMsg:
		if msg.address == model.coverAddress {
			model.cover = msg.picture
		}

	case desktop.PlayerEvent:
		return model.handlePlayerEvent(msg)

	case playerStoppedMsg:
		model.stop()
		return model.showError("mpv has stopped, restart hertz to play again")
	}

	return nil
}

func (model *Model) userLoaded(msg userLoadedMsg) tea.Cmd {
	if msg.err != nil {
		var unauthorized *soundcloud.UnauthorizedError
		var expired *soundcloud.SessionExpiredError
		if errors.As(msg.err, &unauthorized) || errors.As(msg.err, &expired) {
			return model.quitBecauseSessionExpired()
		}

		return model.showError("Couldn't load your account: " + msg.err.Error())
	}

	model.user = msg.user
	for _, id := range msg.liked {
		model.liked[id] = true
	}

	model.tabs[likesTab].source = &soundcloud.Source{Kind: soundcloud.Likes, ID: msg.user.ID}
	model.tabs[playlistsTab].source = &soundcloud.Source{Kind: soundcloud.UserPlaylists, ID: msg.user.ID}

	return model.loadIfNeeded(model.currentPage())
}

func (model *Model) quitBecauseSessionExpired() tea.Cmd {
	model.exitMessage = "Your SoundCloud session has expired. Run `hertz login` to log in again."

	return tea.Quit
}

func (model *Model) showMessage(text string) tea.Cmd {
	model.status = text
	model.statusIsError = false

	return model.clearStatusLater()
}

func (model *Model) showError(text string) tea.Cmd {
	model.status = text
	model.statusIsError = true

	return model.clearStatusLater()
}

func (model *Model) clearStatusLater() tea.Cmd {
	model.statusID++
	id := model.statusID

	return tea.Tick(5*time.Second, func(time.Time) tea.Msg {
		return clearStatusMsg{id: id}
	})
}
