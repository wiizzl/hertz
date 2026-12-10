package queue

import (
	"math/rand/v2"
	"slices"
)

type Repeat string

const (
	RepeatOff Repeat = "off"
	RepeatAll Repeat = "all"
	RepeatOne Repeat = "one"
)

type Queue[Entry comparable] struct {
	Queued  []Entry
	Source  string
	Shuffle bool
	Repeat  Repeat

	canPlay       func(Entry) bool
	original      []Entry
	playlist      []Entry
	position      int
	playingQueued bool
}

func New[Entry comparable](canPlay func(Entry) bool) *Queue[Entry] {
	return &Queue[Entry]{canPlay: canPlay, Repeat: RepeatOff}
}

func (queue *Queue[Entry]) PlayFrom(entries []Entry, start int, source string) Entry {
	first := entries[start]

	queue.original = slices.Clone(entries)
	queue.Source = source
	queue.playingQueued = false
	queue.arrangeAround(first)

	return first
}

func (queue *Queue[Entry]) SetShuffle(shuffle bool) {
	queue.Shuffle = shuffle

	if queue.position >= 0 && queue.position < len(queue.playlist) {
		current := queue.playlist[queue.position]
		queue.arrangeAround(current)
	}
}

func (queue *Queue[Entry]) arrangeAround(current Entry) {
	if !queue.Shuffle {
		queue.playlist = queue.original
		queue.position = slices.Index(queue.original, current)
		return
	}

	var others []Entry
	for _, entry := range queue.original {
		if entry != current {
			others = append(others, entry)
		}
	}

	rand.Shuffle(len(others), func(left, right int) {
		others[left], others[right] = others[right], others[left]
	})

	queue.playlist = append([]Entry{current}, others...)
	queue.position = 0
}

func (queue *Queue[Entry]) PlayNext(entries []Entry) []Entry {
	playable := queue.playable(entries)
	queue.Queued = append(playable, queue.Queued...)

	return playable
}

func (queue *Queue[Entry]) Add(entries []Entry) []Entry {
	playable := queue.playable(entries)
	queue.Queued = append(queue.Queued, playable...)

	return playable
}

func (queue *Queue[Entry]) playable(entries []Entry) []Entry {
	var playable []Entry
	for _, entry := range entries {
		if queue.canPlay(entry) {
			playable = append(playable, entry)
		}
	}

	return playable
}

func (queue *Queue[Entry]) Next() (Entry, bool) {
	if len(queue.Queued) > 0 {
		next := queue.Queued[0]
		queue.Queued = queue.Queued[1:]
		queue.playingQueued = true

		return next, true
	}

	next := queue.findPlayable(queue.position+1, forward)
	if next < 0 && queue.Repeat == RepeatAll {
		next = queue.findPlayable(0, forward)
	}

	return queue.moveTo(next)
}

func (queue *Queue[Entry]) Previous() (Entry, bool) {
	if queue.playingQueued {
		return queue.moveTo(queue.position)
	}

	previous := queue.findPlayable(queue.position-1, backward)

	return queue.moveTo(previous)
}

func (queue *Queue[Entry]) Upcoming() []Entry {
	var upcoming []Entry
	for _, entry := range queue.playlist[min(queue.position+1, len(queue.playlist)):] {
		if queue.canPlay(entry) {
			upcoming = append(upcoming, entry)
		}
	}

	return upcoming
}

func (queue *Queue[Entry]) Ahead() []Entry {
	ahead := slices.Clone(queue.Queued)

	return append(ahead, queue.Upcoming()...)
}

func (queue *Queue[Entry]) Jump(entry Entry) (Entry, bool) {
	queued := slices.Index(queue.Queued, entry)
	if queued >= 0 {
		queue.Queued = queue.Queued[queued+1:]
		queue.playingQueued = true

		return entry, true
	}

	for position := queue.position + 1; position < len(queue.playlist); position++ {
		if queue.playlist[position] == entry {
			return queue.moveTo(position)
		}
	}

	return entry, false
}

func (queue *Queue[Entry]) moveTo(position int) (Entry, bool) {
	if position < 0 || position >= len(queue.playlist) {
		var nothing Entry
		return nothing, false
	}

	queue.position = position
	queue.playingQueued = false

	return queue.playlist[position], true
}

const (
	forward  = 1
	backward = -1
)

func (queue *Queue[Entry]) findPlayable(start, direction int) int {
	for position := start; position >= 0 && position < len(queue.playlist); position += direction {
		if queue.canPlay(queue.playlist[position]) {
			return position
		}
	}

	return -1
}
