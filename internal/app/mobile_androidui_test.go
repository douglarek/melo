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
