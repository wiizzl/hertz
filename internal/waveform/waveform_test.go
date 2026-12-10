package waveform

import (
	"slices"
	"testing"
)

func TestBarsSpreadFromQuietTenthToLoudestAboveFloor(t *testing.T) {
	if got := Bars([]float64{0.25, 0.25, 0.5, 0.5, 0.75, 0.75}, 3, 0); !slices.Equal(got, []float64{0, 0.5, 1}) {
		t.Fatalf("got %v", got)
	}

	if got := Bars([]float64{0.25, 0.75}, 4, 0.5); !slices.Equal(got, []float64{0.5, 0.5, 1, 1}) {
		t.Fatalf("got %v", got)
	}
}
