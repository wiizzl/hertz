package soundcloud

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	webAppID      = 46941
	webAppVersion = "1796370523"
)

type AudioAction string

const (
	ActionPlay       AudioAction = "play"
	ActionPause      AudioAction = "pause"
	ActionCheckpoint AudioAction = "checkpoint"
)

type PauseReason string

const (
	ReasonPause         PauseReason = "pause"
	ReasonSkip          PauseReason = "skip"
	ReasonTrackFinished PauseReason = "track_finished"
)

func (client *Client) ReportAudio(ctx context.Context, track *Track, userID int64, action AudioAction, positionMs int64, reason PauseReason) error {
	trigger := "auto"
	if action == ActionPlay && positionMs == 0 {
		trigger = "manual"
	}

	payload := map[string]any{
		"action":             action,
		"trigger":            trigger,
		"track":              fmt.Sprintf("soundcloud:tracks:%d", track.ID),
		"track_owner":        fmt.Sprintf("soundcloud:users:%d", track.User.ID),
		"track_length":       track.DurationMs,
		"playhead_position":  positionMs,
		"policy":             track.Policy,
		"monetization_model": track.MonetizationModel,
		"player_type":        "MaestroHLSMSE",
		"app_state":          "foreground",
		"anonymous_id":       client.anonymous(),
		"client_id":          webAppID,
		"app_version":        webAppVersion,
		"session_id":         client.listeningSessionID,
		"ts":                 time.Now().UnixMilli(),
		"url":                track.PermalinkURL,
		"user":               fmt.Sprintf("soundcloud:users:%d", userID),
	}

	if action == ActionPlay {
		payload["track_authorization"] = track.TrackAuthorization
	}

	if action == ActionPause {
		if reason == "" {
			reason = ReasonPause
		}

		payload["pause_reason"] = reason
	}

	event := map[string]any{"event": "audio", "version": "v1.27.47", "payload": payload}

	body := func(accessToken string) any {
		return map[string]any{
			"events":     []any{event},
			"sent_at":    time.Now().UTC().Format(time.RFC3339Nano),
			"auth_token": accessToken,
		}
	}

	return client.call(ctx, request{method: http.MethodPost, path: "/me", body: body}, nil)
}

func (client *Client) anonymous() string {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.anonymousID != "" {
		return client.anonymousID
	}

	if client.store != nil {
		client.anonymousID, _ = client.store.Get("anonymous_id")
	}

	if client.anonymousID == "" {
		client.anonymousID = randomAnonymousID()

		if client.store != nil {
			_ = client.store.Set("anonymous_id", client.anonymousID)
		}
	}

	return client.anonymousID
}

func randomAnonymousID() string {
	parts := make([]string, 4)
	for index := range parts {
		parts[index] = strconv.Itoa(rand.IntN(1_000_000))
	}

	return strings.Join(parts, "-")
}
