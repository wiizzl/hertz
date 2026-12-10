package desktop

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type Picture struct {
	Path  string
	Image image.Image
}

var artworkClient = &http.Client{Timeout: 15 * time.Second}

func LoadArtwork(ctx context.Context, address string) (*Picture, error) {
	hash := sha1.Sum([]byte(address))
	path := filepath.Join(CacheDir, "artwork", hex.EncodeToString(hash[:])+filepath.Ext(address))

	if !fileExists(path) {
		err := downloadArtwork(ctx, address, path)
		if err != nil {
			return nil, err
		}
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	defer file.Close()

	decoded, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}

	return &Picture{Path: path, Image: decoded}, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

func downloadArtwork(ctx context.Context, address, path string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}

	response, err := artworkClient.Do(request)
	if err != nil {
		return err
	}

	defer response.Body.Close()

	if response.StatusCode >= 300 {
		return fmt.Errorf("artwork: %d", response.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return err
	}

	return WriteFile(path, data)
}
