package soundcloud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (client *Client) Me(ctx context.Context) (*User, error) {
	var user User
	err := client.get(ctx, "/me", nil, &user)

	return &user, err
}

func (client *Client) List(ctx context.Context, source Source, nextHref string) (Page, error) {
	path := nextHref
	params := url.Values{}

	if nextHref == "" {
		path = source.path()
		params.Set("limit", strconv.Itoa(PageSize))

		if source.isSearch() {
			params.Set("q", source.Query)
		}
	}

	var response struct {
		Collection []json.RawMessage `json:"collection"`
		NextHref   string            `json:"next_href"`
	}

	err := client.get(ctx, path, params, &response)
	if err != nil {
		return Page{}, err
	}

	page := Page{NextHref: response.NextHref}
	for _, raw := range response.Collection {
		item, ok := parseItem(raw)
		if ok {
			page.Collection = append(page.Collection, item)
		}
	}

	return page, nil
}

func parseItem(raw json.RawMessage) (Item, bool) {
	var wrapper struct {
		Kind     string    `json:"kind"`
		Track    *Track    `json:"track"`
		Playlist *Playlist `json:"playlist"`
	}

	err := json.Unmarshal(raw, &wrapper)
	if err != nil {
		return Item{}, false
	}

	if wrapper.Track != nil {
		return Item{Track: wrapper.Track}, true
	}

	if wrapper.Playlist != nil {
		return Item{Playlist: wrapper.Playlist}, true
	}

	switch wrapper.Kind {
	case "track":
		var track Track
		err = json.Unmarshal(raw, &track)
		return Item{Track: &track}, err == nil

	case "playlist", "system-playlist":
		var playlist Playlist
		err = json.Unmarshal(raw, &playlist)
		return Item{Playlist: &playlist}, err == nil

	case "user":
		var user User
		err = json.Unmarshal(raw, &user)
		return Item{User: &user}, err == nil
	}

	return Item{}, false
}

func (client *Client) Tracks(ctx context.Context, ids []int64) ([]Track, error) {
	const batchSize = 50
	found := map[int64]Track{}

	for start := 0; start < len(ids); start += batchSize {
		batch := ids[start:min(start+batchSize, len(ids))]

		var tracks []Track
		err := client.get(ctx, "/tracks", url.Values{"ids": {joinIDs(batch)}}, &tracks)
		if err != nil {
			return nil, err
		}

		for _, track := range tracks {
			found[track.ID] = track
		}
	}

	var inOrder []Track
	for _, id := range ids {
		track, ok := found[id]
		if ok {
			inOrder = append(inOrder, track)
		}
	}

	return inOrder, nil
}

func joinIDs(ids []int64) string {
	texts := make([]string, len(ids))
	for index, id := range ids {
		texts[index] = strconv.FormatInt(id, 10)
	}

	return strings.Join(texts, ",")
}

func (client *Client) PlaylistTracks(ctx context.Context, playlistID int64) ([]Track, error) {
	var playlist Playlist
	err := client.get(ctx, fmt.Sprintf("/playlists/%d", playlistID), nil, &playlist)
	if err != nil {
		return nil, err
	}

	var missingIDs []int64
	for _, track := range playlist.Tracks {
		if track.Title == "" {
			missingIDs = append(missingIDs, track.ID)
		}
	}

	missingTracks, err := client.Tracks(ctx, missingIDs)
	if err != nil {
		return nil, err
	}

	fetched := map[int64]Track{}
	for _, track := range missingTracks {
		fetched[track.ID] = track
	}

	var tracks []Track
	for _, track := range playlist.Tracks {
		if track.Title != "" {
			tracks = append(tracks, track)
			continue
		}

		full, ok := fetched[track.ID]
		if ok {
			tracks = append(tracks, full)
		}
	}

	return tracks, nil
}

func (client *Client) Resolve(ctx context.Context, link string) (Item, error) {
	var raw json.RawMessage
	err := client.get(ctx, "/resolve", url.Values{"url": {link}}, &raw)
	if err != nil {
		return Item{}, err
	}

	item, ok := parseItem(raw)
	if !ok {
		return Item{}, fmt.Errorf("soundcloud: %s is not a track, playlist or user", link)
	}

	return item, nil
}

func (client *Client) Stream(ctx context.Context, track *Track) (string, error) {
	transcoding, found := track.BestTranscoding()
	if !found {
		return "", Unplayable(track)
	}

	params := url.Values{}
	if track.TrackAuthorization != "" {
		params.Set("track_authorization", track.TrackAuthorization)
	}

	var response struct {
		URL string `json:"url"`
	}

	err := client.get(ctx, transcoding.URL, params, &response)
	if err != nil {
		return "", err
	}

	if response.URL == "" {
		return "", ErrNoStream
	}

	return response.URL, nil
}

func Unplayable(track *Track) error {
	if track.DRMOnly() {
		return ErrDRM
	}

	return ErrNoStream
}

func (client *Client) LikedTrackIDs(ctx context.Context) ([]int64, error) {
	var response struct {
		Collection []int64 `json:"collection"`
	}

	err := client.get(ctx, "/me/track_likes/ids", url.Values{"limit": {"5000"}}, &response)

	return response.Collection, err
}

func (client *Client) Like(ctx context.Context, userID, trackID int64) error {
	return client.call(ctx, request{method: http.MethodPut, path: likePath(userID, trackID)}, nil)
}

func (client *Client) Unlike(ctx context.Context, userID, trackID int64) error {
	return client.call(ctx, request{method: http.MethodDelete, path: likePath(userID, trackID)}, nil)
}

func likePath(userID, trackID int64) string {
	return fmt.Sprintf("/users/%d/track_likes/%d", userID, trackID)
}
