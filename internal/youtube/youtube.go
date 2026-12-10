package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

var ErrNoMatch = errors.New("no matching version found on YouTube")

type Result struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Channel  string  `json:"channel"`
	Duration float64 `json:"duration"`
}

var otherVersionWords = []string{
	"live", "remix", "cover", "sped up", "slowed", "nightcore", "karaoke",
	"instrumental", "acoustic", "8d", "reverb", "extended", "edit", "vip",
}

var artistSeparator = regexp.MustCompile(`[,&]`)

func Query(artist, title string) string {
	titleHasArtist := strings.Contains(strings.ToLower(title), strings.ToLower(artist))
	if artist == "" || titleHasArtist {
		return title
	}

	return artist + " " + title
}

func Match(results []Result, artist, title string, length time.Duration) (Result, bool) {
	seconds := length.Seconds()

	var sameLength []Result
	for _, result := range results {
		if hasSameLength(result, seconds) {
			sameLength = append(sameLength, result)
		}
	}

	if len(sameLength) == 0 {
		return Result{}, false
	}

	mainArtist := strings.ToLower(strings.TrimSpace(artistSeparator.Split(artist, 2)[0]))

	best := sameLength[0]
	bestScore := score(best, mainArtist, title, seconds)

	for _, result := range sameLength[1:] {
		resultScore := score(result, mainArtist, title, seconds)
		if resultScore > bestScore {
			best = result
			bestScore = resultScore
		}
	}

	return best, true
}

func hasSameLength(result Result, seconds float64) bool {
	if result.Duration <= 0 {
		return false
	}

	tolerance := math.Max(10, seconds*0.03)

	return math.Abs(result.Duration-seconds) <= tolerance
}

func score(result Result, mainArtist, title string, seconds float64) float64 {
	points := -math.Abs(result.Duration - seconds)

	channel := strings.ToLower(result.Channel)
	isArtistChannel := mainArtist != "" && strings.Contains(channel, mainArtist)
	isTopicChannel := strings.HasSuffix(channel, " - topic")
	if isArtistChannel || isTopicChannel {
		points += 5
	}

	if strings.Contains(strings.ToLower(result.Title), "official audio") {
		points += 3
	}

	for _, word := range otherVersionWords {
		if hasWord(result.Title, word) && !hasWord(title, word) {
			points -= 20
		}
	}

	return points
}

func hasWord(text, word string) bool {
	pattern := regexp.MustCompile(`(?i)(^|[^a-z0-9])` + regexp.QuoteMeta(word) + `($|[^a-z0-9])`)

	return pattern.MatchString(text)
}

type Fallback struct {
	Binary string

	mutex sync.Mutex
	found map[string]string
}

func Find() *Fallback {
	binary, err := exec.LookPath("yt-dlp")
	if err != nil {
		return nil
	}

	return &Fallback{Binary: binary, found: map[string]string{}}
}

func (fallback *Fallback) Find(ctx context.Context, artist, title string, length time.Duration) (string, error) {
	key := fmt.Sprintf("%s\x00%s\x00%d", artist, title, int(length.Round(time.Second).Seconds()))

	address, alreadyFound := fallback.remembered(key)
	if alreadyFound {
		return address, nil
	}

	best, err := fallback.Search(ctx, artist, title, length)
	if err != nil {
		return "", err
	}

	address = "ytdl://" + best.ID
	fallback.remember(key, address)

	return address, nil
}

func (fallback *Fallback) remembered(key string) (string, bool) {
	fallback.mutex.Lock()
	defer fallback.mutex.Unlock()

	address, found := fallback.found[key]

	return address, found
}

func (fallback *Fallback) remember(key, address string) {
	fallback.mutex.Lock()
	defer fallback.mutex.Unlock()

	fallback.found[key] = address
}

func (fallback *Fallback) Search(ctx context.Context, artist, title string, length time.Duration) (Result, error) {
	output, err := fallback.runYtDlp(ctx, "ytsearch5:"+Query(artist, title))
	if err != nil {
		return Result{}, err
	}

	var results []Result
	for line := range strings.SplitSeq(output, "\n") {
		var result Result
		err := json.Unmarshal([]byte(line), &result)
		if err == nil {
			results = append(results, result)
		}
	}

	best, found := Match(results, artist, title, length)
	if !found {
		return Result{}, ErrNoMatch
	}

	return best, nil
}

func (fallback *Fallback) runYtDlp(ctx context.Context, search string) (string, error) {
	var standardOutput, standardError bytes.Buffer

	command := exec.CommandContext(ctx, fallback.Binary,
		"--no-warnings",
		"--flat-playlist",
		"--print", "%(.{id,title,channel,duration})j",
		search,
	)
	command.Stdout = &standardOutput
	command.Stderr = &standardError

	err := command.Run()
	if err != nil {
		lines := strings.Split(strings.TrimSpace(standardError.String()), "\n")
		lastLine := lines[len(lines)-1]

		return "", fmt.Errorf("yt-dlp: %s", lastLine)
	}

	return strings.TrimSpace(standardOutput.String()), nil
}
