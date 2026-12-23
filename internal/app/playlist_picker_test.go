package app

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

func openPlaylistPickerForTest(t *testing.T, a *app) (*ui.Tester, chan func()) {
	t.Helper()
	a.liked = []ytmusic.Track{{ID: "track1", Title: "晴天"}}
	a.pl.SetQueue([]ytmusic.Track{{ID: "current", Title: "当前歌曲"}}, 0)
	a.route = route{page: pageLiked}
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(24, 0, 24, 0)
	tt.Frame()
	tt.RightClickAt(pointAt(t, tt, "晴天"))
	if err := tt.ChooseMenuItem(locales.AddToPlaylist()); err != nil {
		t.Fatalf("choose %q: %v", locales.AddToPlaylist(), err)
	}
	tt.Frame()
	if !a.playlistPickerOpen {
		t.Fatal("choosing add to playlist did not open the picker")
	}
	if !tt.HasText(locales.AddToPlaylistTitle()) {
		t.Fatal("the picker did not show its title")
	}
	uiQ := queueOnTest(t, a)
	return tt, uiQ
}

func TestPlaylistPickerAddsToExistingPlaylist(t *testing.T) {
	a := newTestApp(t)
	a.profile = &ytmusic.Profile{Name: "测试用户"}
	a.libraryPlaylists = []ytmusic.PlaylistItem{{ID: "VLPLone", Title: "华语精选"}}
	a.playlists["VLPLone"] = &ytmusic.Playlist{
		ID:         "VLPLone",
		Title:      "华语精选",
		TrackCount: 1,
		Tracks:     []ytmusic.Track{{ID: "other", Title: "别的歌"}},
	}
	added := make(chan [2]string, 1)
	old := addTrackToPlaylistAPI
	addTrackToPlaylistAPI = func(ctx context.Context, playlistID, videoID string) error {
		added <- [2]string{playlistID, videoID}
		return nil
	}
	t.Cleanup(func() { addTrackToPlaylistAPI = old })

	tt, uiQ := openPlaylistPickerForTest(t, a)
	if err := tt.Click("华语精选"); err != nil {
		t.Fatalf("choose playlist: %v", err)
	}
	waitOnTest(t, uiQ, "the song to join the playlist", func() bool {
		return !a.playlistPickerOpen
	})
	tt.Frame()

	select {
	case got := <-added:
		if got[0] != "VLPLone" || got[1] != "track1" {
			t.Fatalf("added %v, want VLPLone and track1", got)
		}
	default:
		t.Fatal("the picker did not call AddToPlaylist")
	}
	pl := a.playlists["VLPLone"]
	if pl == nil || len(pl.Tracks) != 2 || pl.Tracks[1].ID != "track1" || pl.TrackCount != 2 {
		t.Fatalf("cached playlist = %+v, want the new track at the end", pl)
	}
	if !tt.HasText(fmt.Sprintf(locales.AddedToPlaylist(), "华语精选")) {
		t.Fatal("no confirmation that the song joined the playlist")
	}
}

func TestPlaylistPickerCreatesAPlaylistWithTheSong(t *testing.T) {
	a := newTestApp(t)
	a.profile = &ytmusic.Profile{Name: "测试用户"}
	created := make(chan [2]string, 1)
	old := createPlaylistAPI
	createPlaylistAPI = func(ctx context.Context, title, videoID string) (string, error) {
		created <- [2]string{title, videoID}
		return "PLnew", nil
	}
	t.Cleanup(func() { createPlaylistAPI = old })

	tt, uiQ := openPlaylistPickerForTest(t, a)
	if err := tt.Click(locales.CreatePlaylistAndAdd()); err != nil {
		t.Fatalf("create with an empty name: %v", err)
	}
	tt.Frame()
	if !tt.HasText(locales.PlaylistNameRequired()) {
		t.Fatal("an empty playlist name did not show its error")
	}
	select {
	case got := <-created:
		t.Fatalf("an empty name called CreatePlaylist: %v", got)
	default:
	}

	if err := tt.Focus(locales.NewPlaylistName()); err != nil {
		t.Fatalf("focus the playlist name: %v", err)
	}
	tt.Type("夜跑歌单")
	tt.Frame()
	if got := a.playlistName.Peek(); got != "夜跑歌单" {
		t.Fatalf("playlist name = %q, want 夜跑歌单", got)
	}
	if err := tt.Click(locales.CreatePlaylistAndAdd()); err != nil {
		t.Fatalf("create the playlist: %v", err)
	}
	waitOnTest(t, uiQ, "the playlist to be created", func() bool {
		return !a.playlistPickerOpen
	})
	tt.Frame()

	select {
	case got := <-created:
		if got[0] != "夜跑歌单" || got[1] != "track1" {
			t.Fatalf("created %v, want 夜跑歌单 with track1", got)
		}
	default:
		t.Fatal("the picker did not call CreatePlaylist")
	}
	if len(a.libraryPlaylists) != 1 || a.libraryPlaylists[0].ID != "PLnew" || a.libraryPlaylists[0].Title != "夜跑歌单" {
		t.Fatalf("library playlists = %+v, want the new playlist", a.libraryPlaylists)
	}
	if pl := a.playlists["PLnew"]; pl == nil || len(pl.Tracks) != 1 || pl.Tracks[0].ID != "track1" {
		t.Fatalf("cached new playlist = %+v, want it holding track1", pl)
	}
	if !tt.HasText(fmt.Sprintf(locales.AddedToPlaylist(), "夜跑歌单")) {
		t.Fatal("no confirmation that the song joined the new playlist")
	}
}

func TestPlaylistPickerShowsAFailedAddAndStaysOpen(t *testing.T) {
	a := newTestApp(t)
	a.profile = &ytmusic.Profile{Name: "测试用户"}
	a.libraryPlaylists = []ytmusic.PlaylistItem{{ID: "VLPLone", Title: "华语精选"}}
	old := addTrackToPlaylistAPI
	addTrackToPlaylistAPI = func(context.Context, string, string) error {
		return errors.New("network down")
	}
	t.Cleanup(func() { addTrackToPlaylistAPI = old })

	tt, uiQ := openPlaylistPickerForTest(t, a)
	if err := tt.Click("华语精选"); err != nil {
		t.Fatalf("choose playlist: %v", err)
	}
	waitOnTest(t, uiQ, "the add to fail", func() bool {
		return !a.playlistPickerBusy
	})
	tt.Frame()

	if !a.playlistPickerOpen {
		t.Fatal("a failed add closed the picker")
	}
	if !tt.HasText(fmt.Sprintf(locales.AddToPlaylistFailed(), "network down")) {
		t.Fatal("the picker did not show the add error")
	}
}

func TestLongPressAddToPlaylistShowsSignIn(t *testing.T) {
	a := newTestApp(t)
	a.liked = []ytmusic.Track{{ID: "track1", Title: "晴天"}}
	a.pl.SetQueue([]ytmusic.Track{{ID: "current", Title: "当前歌曲"}}, 0)
	a.route = route{page: pageLiked}

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(24, 0, 24, 0)
	tt.Frame()
	fingerLongPress(tt, pointAt(t, tt, "晴天"))
	if err := tt.ChooseMenuItem(locales.AddToPlaylist()); err != nil {
		t.Fatalf("choose %q: %v", locales.AddToPlaylist(), err)
	}
	tt.Frame()
	if !a.playlistPickerOpen || !tt.HasText(locales.SignInToAddToPlaylist()) {
		t.Fatal("a signed-out long press did not offer the sign-in prompt")
	}
}
