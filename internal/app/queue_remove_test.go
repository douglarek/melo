package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

// The queue rows' menu takes upcoming songs out of the queue; the playing
// song and the history keep their places and offer no removal.
func TestQueueRowMenuRemovesUpcomingSong(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue(queueOf(5), 2)
	a.npPane = paneQueue
	a.setNowPlaying(true)
	a.npMobileExpanded = true

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(24, 0, 24, 0)
	frames(tt, 5)

	for _, title := range []string{"歌曲 0", "歌曲 1"} {
		fingerLongPress(tt, pointAt(t, tt, title))
		menu := tt.Menu()
		if len(menu) == 0 {
			t.Fatalf("%q offered no menu", title)
		}
		if slices.Contains(menu, locales.RemoveFromQueue()) {
			t.Fatalf("%q offered %q; menu = %v", title, locales.RemoveFromQueue(), menu)
		}
		tt.CloseMenu()
	}

	// The playing song's title also heads Now Playing, so press the row
	// above the next one instead of finding its title.
	next := pointAt(t, tt, "歌曲 3")
	fingerLongPress(tt, ui.Point{X: next.X, Y: next.Y - npQueueRowHeight})
	menu := tt.Menu()
	if len(menu) == 0 {
		t.Fatal("the playing song's queue row offered no menu")
	}
	if slices.Contains(menu, locales.RemoveFromQueue()) {
		t.Fatalf("the playing song offered %q; menu = %v", locales.RemoveFromQueue(), menu)
	}
	tt.CloseMenu()

	fingerLongPress(tt, pointAt(t, tt, "歌曲 3"))
	if menu := tt.Menu(); !slices.Contains(menu, locales.RemoveFromQueue()) {
		t.Fatalf("an upcoming song offered no %q; menu = %v", locales.RemoveFromQueue(), menu)
	}
	if err := tt.ChooseMenuItem(locales.RemoveFromQueue()); err != nil {
		t.Fatalf("choose %q: %v", locales.RemoveFromQueue(), err)
	}
	tt.Frame()

	view, at := a.pl.QueueView()
	want := []string{"queue-0", "queue-1", "queue-2", "queue-4"}
	if got := queueViewIDs(view); !slices.Equal(got, want) {
		t.Fatalf("queue = %v, want %v", got, want)
	}
	if at != 2 || a.pl.Current() == nil || a.pl.Current().ID != "queue-2" {
		t.Fatalf("current at %d = %+v, want queue-2 at 2", at, a.pl.Current())
	}
	if tt.HasText("歌曲 3") {
		t.Fatalf("the removed song is still on screen: %v", tt.Texts())
	}
}
