package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

var removeTrackFromPlaylistAPI = func(ctx context.Context, playlistID, videoID, setVideoID string) error {
	return ytmusic.DefaultClient.RemoveFromPlaylist(ctx, playlistID, videoID, setVideoID)
}

// editablePlaylist reports whether id names a playlist of the account, the
// pages whose songs can be removed.
func (a *app) editablePlaylist(id string) bool {
	if a.profile == nil || isLikedPlaylistID(id) || ytmusic.IsPodcastShowID(id) {
		return false
	}
	target := playlistWriteID(id)
	return slices.ContainsFunc(a.playlistChoices(), func(item ytmusic.PlaylistItem) bool {
		return playlistWriteID(item.ID) == target
	})
}

// removeTrackFromPlaylist removes the song as the playlist shows it and
// forgets it from the copies the app holds once the server accepts the edit.
func (a *app) removeTrackFromPlaylist(playlistID string, t ytmusic.Track) {
	if a.profile == nil {
		return
	}
	gen, acctCtx := a.currentAccount()
	go func() {
		ctx, cancel := context.WithTimeout(acctCtx, 30*time.Second)
		defer cancel()
		err := removeTrackFromPlaylistAPI(ctx, playlistID, t.ID, t.SetVideoID)
		a.post(func() {
			if !a.isAccountCurrent(gen) {
				return
			}
			if err != nil {
				a.notice = fmt.Sprintf(locales.RemoveFromPlaylistFailed(), err)
				a.touch()
				return
			}
			a.forgetTrackInPlaylist(playlistID, t)
			a.saveLibraryCache()
			a.notice = fmt.Sprintf(locales.RemovedFromPlaylist(), t.Title)
			a.touch()
		})
	}()
}

// forgetTrackInPlaylist takes the removed entry out of every loaded view of
// the playlist. The setVideoId picks the entry when the song is in it twice.
func (a *app) forgetTrackInPlaylist(playlistID string, t ytmusic.Track) {
	target := playlistWriteID(playlistID)
	seen := map[*ytmusic.Playlist]bool{}
	for key, pl := range a.playlists {
		if pl == nil || seen[pl] {
			continue
		}
		if playlistWriteID(key) != target && playlistWriteID(pl.ID) != target {
			continue
		}
		seen[pl] = true
		idx := -1
		if t.SetVideoID != "" {
			idx = slices.IndexFunc(pl.Tracks, func(other ytmusic.Track) bool {
				return other.SetVideoID == t.SetVideoID
			})
		}
		if idx == -1 {
			idx = slices.IndexFunc(pl.Tracks, func(other ytmusic.Track) bool {
				return other.ID == t.ID
			})
		}
		if idx == -1 {
			continue
		}
		pl.Tracks = append(pl.Tracks[:idx], pl.Tracks[idx+1:]...)
		if pl.TrackCount > 0 {
			pl.TrackCount--
		}
	}
}
