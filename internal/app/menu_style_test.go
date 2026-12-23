package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

// TestDrawnMenusHaveTouchSizedRows: a menu drawn in the window is the
// app's own look, so it keeps the thumb-sized rows Android's system menu
// gave before icons put the menu in the window.
func TestDrawnMenusHaveTouchSizedRows(t *testing.T) {
	a := newTestApp(t)
	a.open(route{page: pagePlaylist, id: "pl1"})
	tt := ui.NewTester(a.view, 520, 840)
	defer tt.Close()
	tt.SetSystemMenus(false)
	tt.Frame()
	tt.RightClickAt(pointAt(t, tt, "晴天"))
	tt.Frame()

	first, ok := tt.Find(locales.AddToQueue())
	if !ok {
		t.Fatal("the song menu is not showing")
	}
	second, ok := tt.Find(locales.PlayThisPlaylist())
	if !ok {
		t.Fatal("the next song menu item is not showing")
	}
	if first.H < 40 || second.Y-first.Y < 40 {
		t.Fatalf("menu rows are %v and %v apart, want touch-sized rows", first, second.Y-first.Y)
	}
}
