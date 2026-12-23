package app

import (
	"context"
	"time"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

var (
	browsePlaylistCard = func(ctx context.Context, id string) (*ytmusic.Playlist, error) {
		return ytmusic.DefaultClient.BrowsePlaylist(ctx, id)
	}
	browseAlbumCard = func(ctx context.Context, id string) (*ytmusic.Album, error) {
		return ytmusic.DefaultClient.BrowseAlbum(ctx, id)
	}
)

// openCard is what a click on a card does, wherever that card is shown.
func (a *app) openCard(item ytmusic.CardItem) {
	switch item.Type {
	case "track":
		if item.Track != nil {
			a.playTrackNow(*item.Track)
		} else {
			a.playTrackNow(ytmusic.Track{
				ID:        item.ID,
				Title:     item.Title,
				Thumbnail: item.Thumbnail,
				Artists:   item.Artists,
			})
		}
	case "playlist":
		if isLikedPlaylistID(item.ID) {
			a.open(route{page: pageLiked})
		} else {
			a.open(route{page: pagePlaylist, id: item.ID})
		}
	case "album":
		a.open(route{page: pageAlbum, id: item.ID})
	case "artist":
		a.open(route{page: pageArtist, id: item.ID})
	case "podcast":
		a.open(route{page: pagePlaylist, id: item.ID})
	case "profile":
		a.openSettings()
	default:
		if item.Track != nil {
			a.playTrackNow(*item.Track)
		}
	}
}

// playPlaylistCard starts a card's playlist from the top, replacing the queue.
// A cached playlist starts at once; another one is fetched first.
func (a *app) playPlaylistCard(item ytmusic.CardItem) {
	a.playPlaylistByID(item.ID)
}

func (a *app) playPlaylistByID(id string) {
	if isLikedPlaylistID(id) {
		tracks := a.likedTracks()
		if len(tracks) == 0 {
			if a.likedLoading {
				a.notice = locales.LoadingThePlaylist()
			} else {
				a.notice = locales.NoSongsYet()
			}
			return
		}
		if pl := a.playlists["LM"]; pl != nil {
			a.playListAt("LM", tracks, 0)
		} else {
			a.pl.SetQueue(tracks, 0)
		}
		return
	}
	if pl := a.playlists[id]; pl != nil && len(pl.Tracks) > 0 {
		a.playListAt(id, pl.Tracks, 0)
		return
	}
	a.loadAndPlayPlaylist(id)
}

func (a *app) loadAndPlayPlaylist(id string) {
	a.notice = locales.LoadingThePlaylist()
	gen, acctCtx := a.currentAccount()
	go func() {
		ctx, cancel := context.WithTimeout(acctCtx, 30*time.Second)
		defer cancel()
		pl, err := browsePlaylistCard(ctx, id)
		a.post(func() {
			if !a.isAccountCurrent(gen) {
				return
			}
			if err != nil || pl == nil {
				a.notice = locales.CouldNotLoadPlaylist()
				return
			}
			if len(pl.Tracks) == 0 {
				a.notice = locales.NoSongsYet()
				return
			}
			if a.playlists == nil {
				a.playlists = map[string]*ytmusic.Playlist{}
			}
			a.playlists[id] = pl
			a.playListAt(id, pl.Tracks, 0)
		})
	}()
}

// playAlbumCard starts a card's album from the top, replacing the queue.
func (a *app) playAlbumCard(item ytmusic.CardItem) {
	if al := a.albums[item.ID]; al != nil && len(al.Tracks) > 0 {
		a.pl.SetQueue(al.Tracks, 0)
		return
	}
	a.loadAndPlayAlbum(item.ID)
}

func (a *app) loadAndPlayAlbum(id string) {
	a.notice = locales.LoadingTheAlbum()
	gen, acctCtx := a.currentAccount()
	go func() {
		ctx, cancel := context.WithTimeout(acctCtx, 30*time.Second)
		defer cancel()
		al, err := browseAlbumCard(ctx, id)
		a.post(func() {
			if !a.isAccountCurrent(gen) {
				return
			}
			if err != nil || al == nil {
				a.notice = locales.CouldNotLoadAlbum()
				return
			}
			if len(al.Tracks) == 0 {
				a.notice = locales.NoSongsYet()
				return
			}
			if a.albums == nil {
				a.albums = map[string]*ytmusic.Album{}
			}
			a.albums[id] = al
			a.pl.SetQueue(al.Tracks, 0)
		})
	}()
}
