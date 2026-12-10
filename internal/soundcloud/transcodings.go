package soundcloud

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type Transcoding struct {
	URL     string `json:"url"`
	Snipped bool   `json:"snipped"`
	Preset  string `json:"preset"`
	Quality string `json:"quality"`
	Format  Format `json:"format"`
}

type Format struct {
	Protocol string `json:"protocol"`
	MimeType string `json:"mime_type"`
}

func (track *Track) transcodings() []Transcoding {
	if track.Media == nil {
		return nil
	}

	return track.Media.Transcodings
}

func (track *Track) BestTranscoding() (Transcoding, bool) {
	return PickTranscoding(track.transcodings())
}

func (track *Track) Playable() bool {
	_, found := track.BestTranscoding()

	return found
}

func (track *Track) PreviewOnly() bool {
	best, found := track.BestTranscoding()

	return found && best.Snipped
}

func (track *Track) DRMOnly() bool {
	return len(track.transcodings()) > 0 && !track.Playable()
}

func PickTranscoding(transcodings []Transcoding) (Transcoding, bool) {
	var unencrypted []Transcoding
	for _, transcoding := range transcodings {
		if isUnencrypted(transcoding) {
			unencrypted = append(unencrypted, transcoding)
		}
	}

	if len(unencrypted) == 0 {
		return Transcoding{}, false
	}

	slices.SortStableFunc(unencrypted, func(left, right Transcoding) int {
		return compareQuality(right, left)
	})

	return unencrypted[0], true
}

func isUnencrypted(transcoding Transcoding) bool {
	protocol := transcoding.Format.Protocol

	return protocol == "progressive" || protocol == "hls"
}

var qualityRank = map[string]int{"hq": 3, "sq": 2, "lq": 1}

func compareQuality(left, right Transcoding) int {
	return cmp.Or(
		compareBool(!left.Snipped, !right.Snipped),
		cmp.Compare(qualityRank[left.Quality], qualityRank[right.Quality]),
		cmp.Compare(Bitrate(left), Bitrate(right)),
		compareBool(left.Format.Protocol == "progressive", right.Format.Protocol == "progressive"),
	)
}

func compareBool(left, right bool) int {
	switch {
	case left == right:
		return 0
	case left:
		return 1
	}

	return -1
}

var presetBitrate = regexp.MustCompile(`_(\d+)k$`)

func Bitrate(transcoding Transcoding) int {
	match := presetBitrate.FindStringSubmatch(transcoding.Preset)
	if match != nil {
		kbps, _ := strconv.Atoi(match[1])
		return kbps
	}

	switch {
	case strings.HasPrefix(transcoding.Preset, "mp3"):
		return 128
	case strings.HasPrefix(transcoding.Preset, "opus"):
		return 64
	}

	return 0
}
