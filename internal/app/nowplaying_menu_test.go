package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

// TestNowPlayingMoreButtonOpensTheSongMenu: the three dots beside the
// playing song's heart open its song menu, without adding the song that is
// already playing to the queue.
func TestNowPlayingMoreButtonOpensTheSongMenu(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID:         "track1",
		Title:      "晴天",
		Artists:    []ytmusic.ArtistRef{{Name: "周杰伦"}},
		DurationMs: 269000,
	}}, 0)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if err := tt.Click(locales.MoreActions()); err != nil {
		t.Fatalf("click the three-dot button: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	if len(menu) == 0 {
		t.Fatal("the three-dot button opened no menu")
	}
	if slices.Contains(menu, locales.AddToQueue()) {
		t.Fatalf("menu = %v, want no %q for the song already playing", menu, locales.AddToQueue())
	}
	for _, want := range []string{locales.AddToPlaylist(), locales.CopySongName()} {
		if !slices.Contains(menu, want) {
			t.Fatalf("menu = %v, want %q", menu, want)
		}
	}
	tt.CloseMenu()
}
