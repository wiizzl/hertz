package soundcloud

import "fmt"

type SourceKind string

const (
	Feed            SourceKind = "feed"
	Likes           SourceKind = "likes"
	UserPlaylists   SourceKind = "user_playlists"
	ArtistPopular   SourceKind = "artist_popular"
	ArtistTracks    SourceKind = "artist_tracks"
	Related         SourceKind = "related"
	SearchTracks    SourceKind = "search_tracks"
	SearchUsers     SourceKind = "search_users"
	SearchAlbums    SourceKind = "search_albums"
	SearchPlaylists SourceKind = "search_playlists"
)

type Source struct {
	Kind  SourceKind
	ID    int64
	Query string
}

func (source Source) isSearch() bool {
	switch source.Kind {
	case SearchTracks, SearchUsers, SearchAlbums, SearchPlaylists:
		return true
	}

	return false
}

func (source Source) path() string {
	switch source.Kind {
	case Feed:
		return "/stream"
	case Likes:
		return fmt.Sprintf("/users/%d/track_likes", source.ID)
	case UserPlaylists:
		return fmt.Sprintf("/users/%d/playlists", source.ID)
	case ArtistPopular:
		return fmt.Sprintf("/users/%d/toptracks", source.ID)
	case ArtistTracks:
		return fmt.Sprintf("/users/%d/tracks", source.ID)
	case Related:
		return fmt.Sprintf("/tracks/%d/related", source.ID)
	case SearchTracks:
		return "/search/tracks"
	case SearchUsers:
		return "/search/users"
	case SearchAlbums:
		return "/search/albums"
	case SearchPlaylists:
		return "/search/playlists_without_albums"
	}

	return "/"
}
