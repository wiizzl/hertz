package soundcloud

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func transcoding(protocol string, snipped bool, preset, quality string) Transcoding {
	return Transcoding{URL: protocol + ":" + preset, Snipped: snipped, Preset: preset, Quality: quality, Format: Format{Protocol: protocol}}
}

func TestPickTranscodingNeverPicksDRMPrefersFullThenProgressive(t *testing.T) {
	if _, found := PickTranscoding([]Transcoding{transcoding("ctr-encrypted-hls", false, "", ""), transcoding("cbc-encrypted-hls", false, "", "")}); found {
		t.Fatal("picked a DRM stream")
	}

	best, _ := PickTranscoding([]Transcoding{transcoding("hls", true, "", ""), transcoding("hls", false, "", ""), transcoding("progressive", true, "", "")})
	if best != transcoding("hls", false, "", "") {
		t.Fatalf("got %+v", best)
	}

	best, _ = PickTranscoding([]Transcoding{transcoding("hls", false, "", ""), transcoding("progressive", false, "", "")})
	if best.Format.Protocol != "progressive" {
		t.Fatalf("got %+v", best)
	}
}

func TestPickTranscodingPrefersQualityThenBitrate(t *testing.T) {
	low := transcoding("hls", false, "aac_96k", "lq")
	standard := transcoding("hls", false, "aac_160k", "sq")
	adaptive := transcoding("hls", false, "abr_sq", "sq")
	high := transcoding("hls", false, "aac_256k", "hq")
	mp3 := transcoding("progressive", false, "mp3_0_0", "sq")
	opus := transcoding("hls", false, "opus_0_0", "sq")
	cases := []struct {
		candidates []Transcoding
		want       Transcoding
	}{
		{[]Transcoding{low, adaptive, standard}, standard},
		{[]Transcoding{standard, low, high, transcoding("ctr-encrypted-hls", false, "aac_256k", "hq")}, high},
		{[]Transcoding{opus, mp3, standard}, standard},
		{[]Transcoding{opus, mp3}, mp3},
		{[]Transcoding{transcoding("hls", true, "aac_256k", "hq"), low}, low},
	}

	for index, test := range cases {
		if got, _ := PickTranscoding(test.candidates); got != test.want {
			t.Errorf("case %d: got %s, want %s", index, got.URL, test.want.URL)
		}
	}
}

func TestPreviewOnlyWhenNoFullStream(t *testing.T) {
	snip := Track{Policy: "SNIP", Media: &Media{Transcodings: []Transcoding{transcoding("hls", true, "mp3_1_0", "sq")}}}
	if !snip.PreviewOnly() {
		t.Fatal("a snipped-only track is a preview")
	}

	snip.Media.Transcodings = append(snip.Media.Transcodings, transcoding("hls", false, "aac_256k", "hq"))
	if snip.PreviewOnly() {
		t.Fatal("a track with a full stream is not a preview")
	}
}

func TestPreviewLastsTheFullSong(t *testing.T) {
	preview := Track{DurationMs: 30_000, FullDurationMs: 186_593}
	if preview.Length() != 186_593*time.Millisecond {
		t.Fatalf("got %v", preview.Length())
	}

	full := Track{DurationMs: 180_000}
	if full.Length() != 3*time.Minute {
		t.Fatalf("got %v", full.Length())
	}
}

type memoryStore struct {
	mutex sync.Mutex
	data  map[string]string
}

func newMemoryStore() *memoryStore {
	return &memoryStore{data: map[string]string{}}
}

func (store *memoryStore) Get(key string) (string, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.data[key], nil
}

func (store *memoryStore) Set(key, value string) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.data[key] = value
	return nil
}

func jwt(expiresIn time.Duration) string {
	payload, _ := json.Marshal(map[string]any{"exp": float64(time.Now().Add(expiresIn).Unix()), "client_id": "cid"})
	return "h." + base64.RawURLEncoding.EncodeToString(payload) + ".s"
}

type recordedCall struct {
	path          string
	authorization string
	form          url.Values
}

type fakeSoundCloud struct {
	mutex    sync.Mutex
	calls    []recordedCall
	renewals int
	server   *httptest.Server
}

func newFakeSoundCloud(t *testing.T, refreshStatus int) *fakeSoundCloud {
	fake := &fakeSoundCloud{}
	fake.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		form, _ := url.ParseQuery(string(body))
		fake.mutex.Lock()
		fake.calls = append(fake.calls, recordedCall{path: request.URL.Path, authorization: request.Header.Get("Authorization"), form: form})
		if request.URL.Path == "/oauth/token" {
			fake.renewals++
			renewals := fake.renewals
			fake.mutex.Unlock()
			writer.WriteHeader(refreshStatus)
			_ = json.NewEncoder(writer).Encode(map[string]string{"access_token": jwt(time.Hour), "refresh_token": fmt.Sprintf("r%d", renewals)})
			return
		}

		fake.mutex.Unlock()
		_ = json.NewEncoder(writer).Encode(map[string]any{"id": 1, "username": "me"})
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (fake *fakeSoundCloud) client(store Store) *Client {
	return New(store, WithEndpoints(fake.server.URL, fake.server.URL+"/oauth/token", fake.server.URL), WithClientID("scraped"))
}

func (fake *fakeSoundCloud) tokenCalls() []recordedCall {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	var renewals []recordedCall
	for _, call := range fake.calls {
		if call.path == "/oauth/token" {
			renewals = append(renewals, call)
		}
	}

	return renewals
}

func storedRefresh(t *testing.T, store *memoryStore) string {
	raw, _ := store.Get("session")
	var session Session
	if err := json.Unmarshal([]byte(raw), &session); err != nil {
		t.Fatalf("stored session: %v", err)
	}

	return session.Refresh
}

func TestLoginRenewsAndStoresRotatedRefreshToken(t *testing.T) {
	store := newMemoryStore()
	fake := newFakeSoundCloud(t, http.StatusOK)
	client := fake.client(store)
	user, err := client.Login(context.Background(), jwt(-10*time.Second), "r0")
	if err != nil || user.Username != "me" {
		t.Fatalf("login: %v %+v", err, user)
	}

	renewals := fake.tokenCalls()
	if len(renewals) != 1 || renewals[0].form.Get("grant_type") != "refresh_token" || renewals[0].form.Get("refresh_token") != "r0" || renewals[0].form.Get("client_id") != "cid" {
		t.Fatalf("renewals: %+v", renewals)
	}

	if refresh := storedRefresh(t, store); refresh != "r1" {
		t.Fatalf("stored refresh %q", refresh)
	}

	if fake.calls[1].authorization == "" || !strings.HasPrefix(fake.calls[1].authorization, "OAuth h.") {
		t.Fatalf("authorization %q", fake.calls[1].authorization)
	}

	if _, err := client.Me(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(fake.tokenCalls()) != 1 {
		t.Fatal("renewed a fresh token")
	}
}

func TestRenewedOnceWhenAboutToExpire(t *testing.T) {
	store := newMemoryStore()
	encoded, _ := json.Marshal(Session{Access: jwt(time.Minute), Refresh: "old"})
	_ = store.Set("session", string(encoded))
	fake := newFakeSoundCloud(t, http.StatusOK)
	client := fake.client(store)
	if restored, _ := client.Restore(); !restored {
		t.Fatal("not restored")
	}

	var group sync.WaitGroup
	for range 2 {
		group.Go(func() {
			if _, err := client.Me(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}

	group.Wait()
	renewals := fake.tokenCalls()
	if len(renewals) != 1 || renewals[0].form.Get("client_id") != "cid" {
		t.Fatalf("renewals: %+v", renewals)
	}

	if refresh := storedRefresh(t, store); refresh != "r1" {
		t.Fatalf("stored refresh %q", refresh)
	}
}

func TestRejectedRefreshTokenEndsSession(t *testing.T) {
	store := newMemoryStore()
	encoded, _ := json.Marshal(Session{Access: jwt(-10 * time.Second), Refresh: "old"})
	_ = store.Set("session", string(encoded))
	fake := newFakeSoundCloud(t, http.StatusBadRequest)
	client := fake.client(store)
	expired := false
	client.OnExpired = func() { expired = true }
	_, _ = client.Restore()
	_, err := client.Me(context.Background())
	var sessionExpired *SessionExpiredError
	if !errors.As(err, &sessionExpired) {
		t.Fatalf("got %v", err)
	}

	if client.LoggedIn() || !expired {
		t.Fatal("still logged in")
	}

	if raw, _ := store.Get("session"); raw != "" {
		t.Fatalf("session kept: %q", raw)
	}
}

type recordingReporter struct {
	mutex  sync.Mutex
	events []string
}

func (reporter *recordingReporter) ReportAudio(_ context.Context, track *Track, _ int64, action AudioAction, positionMs int64, reason PauseReason) error {
	reporter.mutex.Lock()
	defer reporter.mutex.Unlock()
	event := fmt.Sprintf("%s %s", track.Title, action)
	if reason != "" {
		event += "/" + string(reason)
	}

	reporter.events = append(reporter.events, fmt.Sprintf("%s %d", event, positionMs))
	return nil
}

func (reporter *recordingReporter) waitFor(count int) []string {
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		reporter.mutex.Lock()
		if len(reporter.events) >= count {
			events := slices.Clone(reporter.events)
			reporter.mutex.Unlock()
			return events
		}

		reporter.mutex.Unlock()
		time.Sleep(5 * time.Millisecond)
	}

	reporter.mutex.Lock()
	defer reporter.mutex.Unlock()
	return slices.Clone(reporter.events)
}

func TestListeningReportsLikeSoundCloud(t *testing.T) {
	reporter := &recordingReporter{}
	var position sync.Mutex
	positionMs := int64(0)
	listening := NewListening(reporter, func() int64 {
		position.Lock()
		defer position.Unlock()
		return positionMs
	}, nil, 20*time.Millisecond)
	first, second := &Track{Title: "a"}, &Track{Title: "b"}
	listening.Start(first, 1)
	listening.SetPaused(false)
	position.Lock()
	positionMs = 1000
	position.Unlock()
	time.Sleep(30 * time.Millisecond)
	listening.SetPaused(true)
	listening.SetPaused(true)
	time.Sleep(30 * time.Millisecond)
	listening.SetPaused(false)
	listening.Start(second, 1)
	listening.End(ReasonTrackFinished)
	listening.End(ReasonTrackFinished)
	want := []string{"a play 0", "a checkpoint 1000", "a pause/pause 1000", "a play 1000", "a pause/skip 1000", "b play 1000", "b pause/track_finished 1000"}
	if got := reporter.waitFor(len(want)); !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestLive(t *testing.T) {
	if os.Getenv("HERTZ_LIVE") == "" {
		t.Skip("set HERTZ_LIVE=1 to call SoundCloud")
	}

	ctx := context.Background()
	client := New(nil)
	artists, err := client.List(ctx, Source{Kind: SearchUsers, Query: "odesza"}, "")
	if err != nil || len(artists.Collection) == 0 || artists.Collection[0].User == nil {
		t.Fatalf("search users: %v", err)
	}

	artist := artists.Collection[0].User
	for _, kind := range []SourceKind{ArtistPopular, ArtistTracks, Likes} {
		page, err := client.List(ctx, Source{Kind: kind, ID: artist.ID}, "")
		if err != nil || len(page.Collection) == 0 {
			t.Fatalf("%s: %v", kind, err)
		}
	}

	page, err := client.List(ctx, Source{Kind: SearchTracks, Query: "odesza bloom"}, "")
	if err != nil || page.NextHref == "" {
		t.Fatalf("search tracks: %v", err)
	}

	more, err := client.List(ctx, Source{Kind: SearchTracks}, page.NextHref)
	if err != nil || len(more.Collection) == 0 {
		t.Fatalf("next page: %v", err)
	}

	for _, item := range page.Collection {
		if item.Track != nil && item.Track.Playable() && !item.Track.PreviewOnly() {
			address, err := client.Stream(ctx, item.Track)
			if err != nil || !strings.HasPrefix(address, "https://") {
				t.Fatalf("stream: %v", err)
			}

			tracks, err := client.Tracks(ctx, []int64{item.Track.ID})
			if err != nil || len(tracks) != 1 {
				t.Fatalf("tracks: %v", err)
			}

			return
		}
	}

	t.Fatal("no playable track")
}
