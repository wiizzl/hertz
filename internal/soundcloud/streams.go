package soundcloud

import (
	"context"
	"time"
)

type Fallback interface {
	Find(ctx context.Context, artist, title string, length time.Duration) (string, error)
}

type Streams struct {
	client   *Client
	fallback Fallback
}

func NewStreams(client *Client, fallback Fallback) *Streams {
	return &Streams{client: client, fallback: fallback}
}

func (streams *Streams) NeedsFallback(track *Track) bool {
	if streams.fallback == nil {
		return false
	}

	return !track.Playable() || track.PreviewOnly()
}

func (streams *Streams) CanPlay(track *Track) bool {
	return track.Playable() || streams.fallback != nil
}

func (streams *Streams) Resolve(ctx context.Context, track *Track) (string, error) {
	if streams.NeedsFallback(track) {
		return streams.fallback.Find(ctx, track.Artist(), track.Title, track.Length())
	}

	return streams.client.Stream(ctx, track)
}
