package youtube

import (
	"testing"
	"time"
)

func TestMatchPrefersTheOfficialVersionOfTheSameLength(t *testing.T) {
	results := []Result{
		{ID: "live", Title: "ODESZA - Bloom (Live)", Channel: "ODESZA", Duration: 196},
		{ID: "video", Title: "Odesza - Bloom (Music Video)", Channel: "CHROME CASSETTE", Duration: 196},
		{ID: "audio", Title: "ODESZA - Bloom - Official Audio", Channel: "ODESZA", Duration: 195},
		{ID: "extended", Title: "Bloom (Extended)", Channel: "P", Duration: 908},
	}

	best, found := Match(results, "ODESZA", "Bloom", 195*time.Second)

	if !found || best.ID != "audio" {
		t.Fatalf("got %+v", best)
	}

	if _, found := Match(results, "ODESZA", "Bloom", 60*time.Second); found {
		t.Fatal("matched a different length")
	}
}

func TestQueryAddsTheArtistUnlessInTheTitle(t *testing.T) {
	if got := Query("ODESZA", "Bloom"); got != "ODESZA Bloom" {
		t.Fatalf("got %q", got)
	}

	if got := Query("odesza", "ODESZA - Bloom"); got != "ODESZA - Bloom" {
		t.Fatalf("got %q", got)
	}
}
