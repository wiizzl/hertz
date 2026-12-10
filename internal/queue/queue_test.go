package queue

import (
	"slices"
	"testing"
)

type entry struct {
	title string
}

func titles(entries []*entry) []string {
	names := make([]string, len(entries))
	for index, item := range entries {
		names[index] = item.title
	}

	return names
}

func newQueue(canPlay func(*entry) bool) *Queue[*entry] {
	return New(canPlay)
}

func TestUserQueueFirstThenContextSkippingUnplayable(t *testing.T) {
	context := []*entry{{"ctx 1"}, {"ctx 2"}, {"ctx 3"}, {"ctx 4"}, {"ctx 5"}}
	queue := newQueue(func(item *entry) bool { return item.title != "ctx 3" })
	if first := queue.PlayFrom(context, 0, "Likes"); first.title != "ctx 1" {
		t.Fatalf("got %s", first.title)
	}

	queue.Add([]*entry{{"q 1"}})
	queue.PlayNext([]*entry{{"next 1"}})
	var played []string
	for range 4 {
		next, _ := queue.Next()
		played = append(played, next.title)
	}

	if !slices.Equal(played, []string{"next 1", "q 1", "ctx 2", "ctx 4"}) {
		t.Fatalf("got %v", played)
	}

	if previous, _ := queue.Previous(); previous.title != "ctx 2" {
		t.Fatalf("got %s", previous.title)
	}

	if upcoming := titles(queue.Upcoming()); !slices.Equal(upcoming, []string{"ctx 4", "ctx 5"}) {
		t.Fatalf("got %v", upcoming)
	}

	queue.Add([]*entry{{"q 1"}})
	if next, _ := queue.Next(); next.title != "q 1" {
		t.Fatalf("got %s", next.title)
	}

	if previous, _ := queue.Previous(); previous.title != "ctx 2" {
		t.Fatalf("got %s", previous.title)
	}
}

func TestShuffleKeepsCurrentAndEveryOtherOnce(t *testing.T) {
	entries := make([]*entry, 20)
	for index := range entries {
		entries[index] = &entry{title: string(rune('a' + index))}
	}

	queue := newQueue(func(*entry) bool { return true })
	queue.PlayFrom(entries, 5, "src")
	queue.SetShuffle(true)
	shuffled := queue.Upcoming()
	if len(shuffled) != 19 || slices.Contains(shuffled, entries[5]) {
		t.Fatalf("shuffled %v", titles(shuffled))
	}

	for index, item := range entries {
		if index != 5 && !slices.Contains(shuffled, item) {
			t.Fatalf("missing %s", item.title)
		}
	}

	next, _ := queue.Next()
	queue.SetShuffle(false)
	if !slices.Equal(queue.Upcoming(), entries[slices.Index(entries, next)+1:]) {
		t.Fatal("unshuffle didn't restore the order")
	}

	queue.SetShuffle(true)
	if first := queue.PlayFrom(entries, 2, "src"); first != entries[2] {
		t.Fatal("wrong start")
	}

	if slices.Contains(queue.Upcoming(), entries[2]) {
		t.Fatal("current track is upcoming")
	}
}

func TestRepeatAllWrapsAndJumpSkipsAhead(t *testing.T) {
	first, second, third, fourth := &entry{"a"}, &entry{"b"}, &entry{"c"}, &entry{"d"}
	queue := newQueue(func(*entry) bool { return true })
	queue.PlayFrom([]*entry{first, second, third}, 0, "src")
	queue.Add([]*entry{fourth})
	expect := func(want ...*entry) {
		t.Helper()
		if got := queue.Ahead(); !slices.Equal(got, want) {
			t.Fatalf("ahead %v, want %v", titles(got), titles(want))
		}
	}

	expect(fourth, second, third)
	if jumped, _ := queue.Jump(fourth); jumped != fourth {
		t.Fatal("jump to queued")
	}

	expect(second, third)
	if jumped, _ := queue.Jump(third); jumped != third {
		t.Fatal("jump in context")
	}

	expect()
	if _, found := queue.Next(); found {
		t.Fatal("played past the end")
	}

	queue.Repeat = RepeatAll
	if next, _ := queue.Next(); next != first {
		t.Fatal("repeat all didn't wrap")
	}
}
