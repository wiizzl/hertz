package waveform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
)

func Fetch(ctx context.Context, address string) ([]float64, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}

	defer response.Body.Close()

	if response.StatusCode >= 300 {
		return nil, fmt.Errorf("waveform: %d", response.StatusCode)
	}

	var waveform struct {
		Height  float64   `json:"height"`
		Samples []float64 `json:"samples"`
	}

	err = json.NewDecoder(response.Body).Decode(&waveform)
	if err != nil {
		return nil, err
	}

	if waveform.Height == 0 {
		waveform.Height = 1
	}

	samples := make([]float64, len(waveform.Samples))

	for index, sample := range waveform.Samples {
		samples[index] = sample / waveform.Height
	}

	return samples, nil
}

func Bars(samples []float64, count int, floor float64) []float64 {
	if len(samples) == 0 || count <= 0 {
		return nil
	}

	bars := averages(samples, count)
	stretch(bars, floor)

	return bars
}

func averages(samples []float64, count int) []float64 {
	bars := make([]float64, count)

	for index := range bars {
		from := index * len(samples) / count
		to := max(from+1, (index+1)*len(samples)/count)

		sum := 0.0
		for _, sample := range samples[from:to] {
			sum += sample
		}

		bars[index] = sum / float64(to-from)
	}

	return bars
}

func stretch(bars []float64, floor float64) {
	sorted := slices.Sorted(slices.Values(bars))
	quietest := sorted[len(sorted)/10]
	loudest := sorted[len(sorted)-1]

	span := loudest - quietest
	if span == 0 {
		span = 1
	}

	for index, bar := range bars {
		height := (bar - quietest) / span
		height = min(1, max(0, height))

		bars[index] = floor + (1-floor)*height
	}
}
