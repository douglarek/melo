package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

type playlistRemovalCall struct {
	playlistID string
	videoID    string
	setVideoID string
}

// TestPlaylistSongMenuRemovesTheSong: a playlist's song menu offers the
// counterpart of adding it: removing this entry from this playlist.
func TestPlaylistSongMenuRemovesTheSong(t *testing.T) {
	a := newTestApp(t)
	a.profile = &ytmusic.Profile{Name: "测试用户"}
	a.libraryPlaylists = []ytmusic.PlaylistItem{{ID: "pl1", Title: "华语流行精选"}}
	pl := a.playlists["pl1"]
	for i := range pl.Tracks {
		pl.Tracks[i].SetVideoID = fmt.Sprintf("set-%d", i)
	}
	uiQ := queueOnTest(t, a)
	calls := make(chan playlistRemovalCall, 1)
	old := removeTrackFromPlaylistAPI
	removeTrackFromPlaylistAPI = func(ctx context.Context, playlistID, videoID, setVideoID string) error {
		calls <- playlistRemovalCall{playlistID, videoID, setVideoID}
		return nil
	}
	t.Cleanup(func() { removeTrackFromPlaylistAPI = old })

	a.open(route{page: pagePlaylist, id: "pl1"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.RightClickAt(pointAt(t, tt, "晴天"))
	menu := tt.Menu()
	if !slices.Contains(menu, locales.RemoveFromPlaylist()) {
		t.Fatalf("song menu = %v, want %q", menu, locales.RemoveFromPlaylist())
	}
	if err := tt.ChooseMenuItem(locales.RemoveFromPlaylist()); err != nil {
		t.Fatalf("choose %q: %v", locales.RemoveFromPlaylist(), err)
	}

	var got playlistRemovalCall
	select {
	case got = <-calls:
	case <-time.After(2 * time.Second):
		t.Fatal("removing the song did not call the API")
	}
	if got != (playlistRemovalCall{"pl1", "track1", "set-0"}) {
		t.Fatalf("removal called for %+v, want pl1 track1 set-0", got)
	}
	waitOnTest(t, uiQ, "the song to leave the playlist", func() bool {
		return len(pl.Tracks) == 2
	})
	tt.Frame()

	for _, track := range pl.Tracks {
		if track.ID == "track1" {
			t.Fatal("the removed song is still in the playlist")
		}
	}
	if pl.TrackCount != 2 {
		t.Fatalf("playlist count = %d, want 2", pl.TrackCount)
	}
	if !tt.HasText(fmt.Sprintf(locales.RemovedFromPlaylist(), "晴天")) {
		t.Fatal("the playlist did not confirm the removal")
	}
	if _, ok := tt.AccessNamed(locales.LikePrefix() + "晴天"); ok {
		t.Fatal("the removed song's row is still shown")
	}
}

// TestPlaylistRemovalNeedsAnOwnedPlaylist: a public playlist, or the liked
// songs list, does not offer removing its songs.
func TestPlaylistRemovalNeedsAnOwnedPlaylist(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(a *app)
	}{
		{name: "signed out", edit: func(a *app) {}},
		{name: "not in the library", edit: func(a *app) { a.profile = &ytmusic.Profile{Name: "测试用户"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			tc.edit(a)
			a.open(route{page: pagePlaylist, id: "pl1"})
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			tt.RightClickAt(pointAt(t, tt, "晴天"))
			if menu := tt.Menu(); slices.Contains(menu, locales.RemoveFromPlaylist()) {
				t.Fatalf("song menu = %v, want no %q", menu, locales.RemoveFromPlaylist())
			}
			tt.Key(0, ui.KeyEscape)
		})
	}
}

// TestPlaylistRemovalFailureKeepsTheSong: the song stays and the menu's action
// reports what went wrong when the server refuses the removal.
func TestPlaylistRemovalFailureKeepsTheSong(t *testing.T) {
	a := newTestApp(t)
	a.profile = &ytmusic.Profile{Name: "测试用户"}
	a.libraryPlaylists = []ytmusic.PlaylistItem{{ID: "pl1", Title: "华语流行精选"}}
	uiQ := queueOnTest(t, a)
	old := removeTrackFromPlaylistAPI
	called := make(chan struct{}, 1)
	removeTrackFromPlaylistAPI = func(context.Context, string, string, string) error {
		called <- struct{}{}
		return errors.New("boom")
	}
	t.Cleanup(func() { removeTrackFromPlaylistAPI = old })

	a.open(route{page: pagePlaylist, id: "pl1"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.RightClickAt(pointAt(t, tt, "晴天"))
	if err := tt.ChooseMenuItem(locales.RemoveFromPlaylist()); err != nil {
		t.Fatalf("choose %q: %v", locales.RemoveFromPlaylist(), err)
	}
	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("the removal did not call the API")
	}
	waitOnTest(t, uiQ, "the failed removal to be reported", func() bool {
		tt.Frame()
		return tt.HasText(fmt.Sprintf(locales.RemoveFromPlaylistFailed(), "boom"))
	})

	if len(a.playlists["pl1"].Tracks) != 3 {
		t.Fatal("a failed removal took the song out of the playlist")
	}
	if !tt.HasText(fmt.Sprintf(locales.RemoveFromPlaylistFailed(), "boom")) {
		t.Fatal("the failed removal said nothing")
	}
}
