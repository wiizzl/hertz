package soundcloud

import (
	"strings"
	"time"
)

type User struct {
	ID             int64  `json:"id"`
	Username       string `json:"username"`
	PermalinkURL   string `json:"permalink_url"`
	AvatarURL      string `json:"avatar_url"`
	FollowersCount int64  `json:"followers_count"`
	TrackCount     int64  `json:"track_count"`
	City           string `json:"city"`
}

type Track struct {
	ID                 int64              `json:"id"`
	Title              string             `json:"title"`
	DurationMs         int64              `json:"duration"`
	FullDurationMs     int64              `json:"full_duration"`
	Genre              string             `json:"genre"`
	PermalinkURL       string             `json:"permalink_url"`
	ArtworkURL         string             `json:"artwork_url"`
	WaveformURL        string             `json:"waveform_url"`
	PlaybackCount      int64              `json:"playback_count"`
	LikesCount         int64              `json:"likes_count"`
	CreatedAt          string             `json:"created_at"`
	Policy             string             `json:"policy"`
	MonetizationModel  string             `json:"monetization_model"`
	TrackAuthorization string             `json:"track_authorization"`
	PurchaseURL        string             `json:"purchase_url"`
	User               User               `json:"user"`
	PublisherMetadata  *PublisherMetadata `json:"publisher_metadata"`
	Media              *Media             `json:"media"`
}

type PublisherMetadata struct {
	Artist string `json:"artist"`
}

type Media struct {
	Transcodings []Transcoding `json:"transcodings"`
}

type Playlist struct {
	ID           int64   `json:"id"`
	Title        string  `json:"title"`
	TrackCount   int64   `json:"track_count"`
	DurationMs   int64   `json:"duration"`
	IsAlbum      bool    `json:"is_album"`
	PermalinkURL string  `json:"permalink_url"`
	User         User    `json:"user"`
	Tracks       []Track `json:"tracks"`
}

type Item struct {
	Track    *Track
	Playlist *Playlist
	User     *User
}

type Page struct {
	Collection []Item
	NextHref   string
}

func (track *Track) Length() time.Duration {
	longest := max(track.DurationMs, track.FullDurationMs)

	return time.Duration(longest) * time.Millisecond
}

func (track *Track) Artist() string {
	if track.PublisherMetadata != nil && track.PublisherMetadata.Artist != "" {
		return track.PublisherMetadata.Artist
	}

	return track.User.Username
}

func Artwork(track *Track) string {
	address := track.ArtworkURL
	if address == "" {
		address = track.User.AvatarURL
	}

	return strings.Replace(address, "-large.", "-t500x500.", 1)
}
