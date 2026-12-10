# hertz

SoundCloud in your terminal: feed, likes, playlists, search, artist pages, a queue with shuffle and repeat, the cover and waveform of the playing track, and media keys through MPRIS.

## Requirements

- Linux
- [mpv](https://mpv.io) for playback
- [yt-dlp](https://github.com/yt-dlp/yt-dlp), optional: plays tracks SoundCloud only previews or locks behind DRM from YouTube instead
- A terminal with an image protocol for the cover and a Nerd Font for icons

## Install

With [mise](https://mise.jdx.dev), from the latest release:

```sh
mise use -g github:wiizzl/hertz
```

Or with Go:

```sh
go install github.com/wiizzl/hertz/cmd/hertz@latest
```

Then:

```sh
hertz login
hertz
```

`hertz login` explains how to copy your session cookies from soundcloud.com and stores the session in `~/.config/hertz`. `hertz logout` forgets it. In the player, press `?` for every key.

## Configuration

`~/.config/hertz/config.toml`, every key optional:

```toml
youtube_fallback = true
autoplay = true
volume = 60
border = "rounded"
```

`border` is one of `rounded`, `single`, `double`, `heavy`. `autoplay` keeps playing similar tracks when the queue ends.

## License

See [LICENSE](LICENSE).
