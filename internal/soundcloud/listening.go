package soundcloud

import (
	"context"
	"sync"
	"time"
)

type Reporter interface {
	ReportAudio(ctx context.Context, track *Track, userID int64, action AudioAction, positionMs int64, reason PauseReason) error
}

type audioReport struct {
	track      *Track
	userID     int64
	action     AudioAction
	positionMs int64
	reason     PauseReason
}

type listen struct {
	track           *Track
	userID          int64
	paused          bool
	stopCheckpoints chan struct{}
}

type Listening struct {
	reporter        Reporter
	positionMs      func() int64
	onError         func(error)
	checkpointEvery time.Duration

	mutex   sync.Mutex
	current *listen
	reports chan audioReport
}

func NewListening(reporter Reporter, positionMs func() int64, onError func(error), checkpointEvery time.Duration) *Listening {
	listening := &Listening{
		reporter:        reporter,
		positionMs:      positionMs,
		onError:         onError,
		checkpointEvery: checkpointEvery,
		reports:         make(chan audioReport, 64),
	}

	go listening.sendReports()

	return listening
}

func (listening *Listening) sendReports() {
	for report := range listening.reports {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := listening.reporter.ReportAudio(ctx, report.track, report.userID, report.action, report.positionMs, report.reason)
		cancel()

		if err != nil && listening.onError != nil {
			listening.onError(err)
		}
	}
}

func (listening *Listening) Start(track *Track, userID int64) {
	listening.mutex.Lock()
	defer listening.mutex.Unlock()

	listening.endCurrent(ReasonSkip)
	listening.current = &listen{track: track, userID: userID}
	listening.resume()
}

func (listening *Listening) SetPaused(paused bool) {
	listening.mutex.Lock()
	defer listening.mutex.Unlock()

	current := listening.current
	if current == nil || current.paused == paused {
		return
	}

	current.paused = paused
	listening.stopCheckpoints()

	if paused {
		listening.report(ActionPause, ReasonPause)
	} else {
		listening.resume()
	}
}

func (listening *Listening) End(reason PauseReason) {
	listening.mutex.Lock()
	defer listening.mutex.Unlock()

	listening.endCurrent(reason)
}

func (listening *Listening) endCurrent(reason PauseReason) {
	current := listening.current
	if current == nil {
		return
	}

	listening.stopCheckpoints()

	if !current.paused {
		listening.report(ActionPause, reason)
	}

	listening.current = nil
}

func (listening *Listening) resume() {
	listening.report(ActionPlay, "")

	stop := make(chan struct{})
	listening.current.stopCheckpoints = stop

	go listening.sendCheckpoints(stop)
}

func (listening *Listening) stopCheckpoints() {
	current := listening.current
	if current.stopCheckpoints != nil {
		close(current.stopCheckpoints)
		current.stopCheckpoints = nil
	}
}

func (listening *Listening) sendCheckpoints(stop chan struct{}) {
	ticker := time.NewTicker(listening.checkpointEvery)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			listening.checkpoint(stop)
		}
	}
}

func (listening *Listening) checkpoint(stop chan struct{}) {
	listening.mutex.Lock()
	defer listening.mutex.Unlock()

	select {
	case <-stop:
		return
	default:
		listening.report(ActionCheckpoint, "")
	}
}

func (listening *Listening) report(action AudioAction, reason PauseReason) {
	report := audioReport{
		track:      listening.current.track,
		userID:     listening.current.userID,
		action:     action,
		positionMs: listening.positionMs(),
		reason:     reason,
	}

	select {
	case listening.reports <- report:
	default:
	}
}
