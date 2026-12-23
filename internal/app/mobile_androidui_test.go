//go:build android || androidtest

package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

// Android's media notification already follows the song, so the desktop
// song notification section has nothing to set there.
func TestAndroidSettingsHideSongNotifications(t *testing.T) {
	a := newTestApp(t)
	a.update = updateStatus{version: "0.7.1"}
	a.settingsModalOpen = true
	tt := ui.NewTester(a.view, 390, 2400)
	tt.Frame()

	for _, text := range []string{
		locales.SongNotifications(),
		locales.NotificationsToggle(),
		locales.NotificationsHint(),
	} {
		if tt.HasText(text) {
			t.Fatalf("the Android settings still show the desktop song notification section (%q)", text)
		}
	}
}

// Android has no menu-bar tray: closing the window leaves the app in the
// background under the system's control rather than quitting or minimizing.
func TestAndroidSettingsHideCloseBehavior(t *testing.T) {
	a := newTestApp(t)
	a.update = updateStatus{version: "0.7.3"}
	a.settingsModalOpen = true
	tt := ui.NewTester(a.view, 390, 2400)
	tt.Frame()

	for _, text := range []string{
		locales.WhenTheWindowCloses(),
		locales.CloseToTrayHint(),
		locales.QuitTheApp(),
		locales.KeepInTheMenuBar(),
	} {
		if tt.HasText(text) {
			t.Fatalf("the Android settings still show the desktop close-behavior section (%q)", text)
		}
	}
}

// TestAndroidScrollingDismissesTheSearchKeyboard: a finger that pans the
// page has left the field it typed in, as the system's own scrolling does.
func TestAndroidScrollingDismissesTheSearchKeyboard(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pagePlaylist, id: "pl1"}
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	if err := tt.Click(locales.SearchPlaceholder()); err != nil {
		t.Fatalf("focus the search box: %v", err)
	}
	tt.Frame()
	if !tt.TextInputState().Active {
		t.Fatal("the search box did not take the keyboard")
	}
	row, ok := tt.Find("晴天")
	if !ok {
		t.Fatal("the track list was not found")
	}
	tt.FingerDown(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	tt.FingerMove(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2 - 40})
	tt.FingerUp(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2 - 40})
	tt.Frame()
	if tt.TextInputState().Active {
		t.Fatal("panning the page kept the search keyboard")
	}
}
