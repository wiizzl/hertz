package desktop

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

type Config struct {
	YouTubeFallback *bool    `toml:"youtube_fallback"`
	Volume          *float64 `toml:"volume"`
	Border          string   `toml:"border"`
	Autoplay        *bool    `toml:"autoplay"`
}

func (config Config) YouTube() bool {
	if config.YouTubeFallback == nil {
		return true
	}

	return *config.YouTubeFallback
}

func (config Config) AutoplayEnabled() bool {
	if config.Autoplay == nil {
		return true
	}

	return *config.Autoplay
}

func (config Config) StartVolume() float64 {
	if config.Volume == nil {
		return 100
	}

	return min(max(*config.Volume, 0), 100)
}

var (
	ConfigDir = hertzDirectory("XDG_CONFIG_HOME", ".config")
	CacheDir  = hertzDirectory("XDG_CACHE_HOME", ".cache")
)

func hertzDirectory(variable, defaultInHome string) string {
	base := os.Getenv(variable)
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, defaultInHome)
	}

	return filepath.Join(base, "hertz")
}

func ConfigPath() string {
	return filepath.Join(ConfigDir, "config.toml")
}

func LoadConfig() (Config, error) {
	var config Config

	_, err := toml.DecodeFile(ConfigPath(), &config)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}

	return config, err
}

func WriteFile(path string, data []byte) error {
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err != nil {
		return err
	}

	temporary := path + ".tmp"

	err = os.WriteFile(temporary, data, 0o600)
	if err != nil {
		return err
	}

	return os.Rename(temporary, path)
}

type FileStore struct{}

func storePath(key string) string {
	if key == "session" {
		return filepath.Join(ConfigDir, "session.json")
	}

	return filepath.Join(CacheDir, key)
}

func (FileStore) Get(key string) (string, error) {
	data, err := os.ReadFile(storePath(key))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}

	return string(data), err
}

func (FileStore) Set(key, value string) error {
	return WriteFile(storePath(key), []byte(value))
}
