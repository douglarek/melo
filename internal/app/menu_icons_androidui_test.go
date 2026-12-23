//go:build android || androidtest

package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

// TestAndroidSongMenuIsDrawn: Android's system popup menus do not show an
// item's icon, so the song menu is drawn in the window, where it can.
func TestAndroidSongMenuIsDrawn(t *testing.T) {
	a := newTestApp(t)
	a.open(route{page: pagePlaylist, id: "pl1"})
	tt := ui.NewTester(a.view, 390, 844)
	defer tt.Close()
	tt.SetInsets(24, 0, 24, 0)
	tt.Frame()
	tt.RightClickAt(pointAt(t, tt, "晴天"))
	tt.Frame()

	if tt.Menu() != nil {
		t.Fatal("the song menu is the system's, which would drop its icons")
	}
	if !tt.HasText(locales.AddToQueue()) || !tt.HasText(locales.CacheSong()) {
		t.Fatal("the song menu did not draw its items")
	}
	if err := tt.Click(locales.AddToQueue()); err != nil {
		t.Fatalf("choose %q: %v", locales.AddToQueue(), err)
	}
	tt.Frame()
	if len(a.pl.Queue()) == 0 {
		t.Fatal("choosing a drawn menu item did not add the song")
	}
}
