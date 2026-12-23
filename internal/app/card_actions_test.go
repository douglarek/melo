package app

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

func queueIDs(t *testing.T, a *app) []string {
	t.Helper()
	view, _ := a.pl.QueueView()
	ids := make([]string, len(view))
	for i, track := range view {
		ids[i] = track.ID
	}
	return ids
}

func TestHomeCardMenusActOnTheirContents(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{ID: "current", Title: "当前歌曲"}}, 0)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	tt.RightClickAt(pointAt(t, tt, "晴天"))
	for _, want := range []string{
		locales.AddToQueue(),
		locales.AddToPlaylist(),
		fmt.Sprintf(locales.GoToArtist(), "周杰伦"),
	} {
		if !slices.Contains(tt.Menu(), want) {
			t.Fatalf("a song card menu is missing %q: %v", want, tt.Menu())
		}
	}
	tt.CloseMenu()

	tt.RightClickAt(pointAt(t, tt, "华语流行精选"))
	if !slices.Contains(tt.Menu(), locales.PlayThisPlaylist()) {
		t.Fatalf("a playlist card has no play action: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(locales.PlayThisPlaylist()); err != nil {
		t.Fatalf("play a playlist card: %v", err)
	}
	if got, want := queueIDs(t, a), []string{"track1", "track2", "track3"}; !slices.Equal(got, want) {
		t.Fatalf("playing the playlist card made queue %v, want %v", got, want)
	}

	tt.RightClickAt(pointAt(t, tt, "叶惠美"))
	if !slices.Contains(tt.Menu(), locales.PlayThisAlbum()) {
		t.Fatalf("an album card has no play action: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(locales.PlayThisAlbum()); err != nil {
		t.Fatalf("play an album card: %v", err)
	}
	if got, want := queueIDs(t, a), []string{"track1", "track2"}; !slices.Equal(got, want) {
		t.Fatalf("playing the album card made queue %v, want %v", got, want)
	}
}

func TestSidebarPlaylistMenuPlaysThePlaylist(t *testing.T) {
	a := newTestApp(t)
	a.libraryPlaylists = []ytmusic.PlaylistItem{{ID: "pl1", Title: "华语流行精选"}}
	a.pl.SetQueue([]ytmusic.Track{{ID: "current", Title: "当前歌曲"}}, 0)
	a.route = route{page: pageLiked}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.RightClickAt(pointAt(t, tt, "华语流行精选"))
	if !slices.Contains(tt.Menu(), locales.PlayThisPlaylist()) {
		t.Fatalf("a sidebar playlist has no play action: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(locales.PlayThisPlaylist()); err != nil {
		t.Fatalf("play a sidebar playlist: %v", err)
	}
	if got, want := queueIDs(t, a), []string{"track1", "track2", "track3"}; !slices.Equal(got, want) {
		t.Fatalf("playing the sidebar playlist made queue %v, want %v", got, want)
	}
}

func TestPlayPlaylistCardFetchesAnUncachedPlaylist(t *testing.T) {
	a := newTestApp(t)
	pl := a.playlists["pl1"]
	delete(a.playlists, "pl1")
	old := browsePlaylistCard
	browsePlaylistCard = func(ctx context.Context, id string) (*ytmusic.Playlist, error) {
		if id != "pl1" {
			t.Errorf("fetching playlist %q, want pl1", id)
		}
		return pl, nil
	}
	t.Cleanup(func() { browsePlaylistCard = old })

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.RightClickAt(pointAt(t, tt, "华语流行精选"))
	uiQ := queueOnTest(t, a)
	if err := tt.ChooseMenuItem(locales.PlayThisPlaylist()); err != nil {
		t.Fatalf("play the uncached playlist: %v", err)
	}
	waitOnTest(t, uiQ, "the uncached playlist to load", func() bool {
		cur := a.pl.Current()
		return cur != nil && cur.ID == "track1"
	})
	if got, want := queueIDs(t, a), []string{"track1", "track2", "track3"}; !slices.Equal(got, want) {
		t.Fatalf("queue = %v, want %v", got, want)
	}
}

func TestPlayAlbumCardFetchesAnUncachedAlbum(t *testing.T) {
	a := newTestApp(t)
	al := a.albums["al1"]
	delete(a.albums, "al1")
	old := browseAlbumCard
	browseAlbumCard = func(ctx context.Context, id string) (*ytmusic.Album, error) {
		if id != "al1" {
			t.Errorf("fetching album %q, want al1", id)
		}
		return al, nil
	}
	t.Cleanup(func() { browseAlbumCard = old })

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.RightClickAt(pointAt(t, tt, "叶惠美"))
	uiQ := queueOnTest(t, a)
	if err := tt.ChooseMenuItem(locales.PlayThisAlbum()); err != nil {
		t.Fatalf("play the uncached album: %v", err)
	}
	waitOnTest(t, uiQ, "the uncached album to load", func() bool {
		cur := a.pl.Current()
		return cur != nil && cur.ID == "track1"
	})
	if got, want := queueIDs(t, a), []string{"track1", "track2"}; !slices.Equal(got, want) {
		t.Fatalf("queue = %v, want %v", got, want)
	}
}

func TestRelatedCardsHaveContextMenus(t *testing.T) {
	a := newTestApp(t)
	current := ytmusic.Track{ID: "track1", Title: "晴天"}
	playlist := ytmusic.CardItem{ID: "VLPL123", Title: "推荐歌单", Type: "playlist"}
	a.pl.SetQueue([]ytmusic.Track{current}, 0)
	a.relatedSections = []ytmusic.Section{{Title: "推荐的播放列表", Items: []ytmusic.CardItem{playlist}}}
	a.relatedVideoID = current.ID
	a.relatedLoaded = true
	a.choosePane(paneRelated)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1600, 1000)
	tt.Frame()
	tt.RightClickAt(pointAt(t, tt, "推荐歌单"))
	if !slices.Contains(tt.Menu(), locales.PlayThisPlaylist()) {
		t.Fatalf("a related playlist card has no play action: %v", tt.Menu())
	}
}
