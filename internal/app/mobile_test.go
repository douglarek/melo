package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

func TestMobileNavigationDrawer(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	if _, ok := tt.Find(locales.SignInWithGoogle()); ok {
		t.Fatal("the desktop sidebar is showing on a phone")
	}
	if err := tt.Click(locales.Navigation()); err != nil {
		t.Fatalf("open the navigation drawer: %v", err)
	}
	tt.Advance(500 * time.Millisecond)
	if _, ok := tt.Find(locales.SignInWithGoogle()); !ok {
		t.Fatal("the navigation drawer did not open")
	}
	if err := tt.Click(locales.Explore()); err != nil {
		t.Fatalf("open Explore from the drawer: %v", err)
	}
	tt.Frame()
	if a.route.page != pageExplore {
		t.Fatalf("route = %v, want Explore", a.route.page)
	}
	if a.mobileMenuShown.Peek() {
		t.Fatal("the navigation drawer stayed open after navigating")
	}

	tt.Resize(1200, 800)
	if _, ok := tt.Find(locales.Navigation()); ok {
		t.Fatal("the phone navigation button is showing on the desktop layout")
	}
	if _, ok := tt.Find(locales.SignInWithGoogle()); !ok {
		t.Fatal("the desktop sidebar did not come back after resizing")
	}
}

func TestMobileBackButton(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageExplore}
	a.history = []route{{page: pageHome}}

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("click back: %v", err)
	}
	if a.route.page != pageHome {
		t.Fatalf("route = %v, want Home", a.route.page)
	}
}

func TestMobileDrawerClosesOnBack(t *testing.T) {
	a := newTestApp(t)
	a.mobileMenuShown.Set(true)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Advance(500 * time.Millisecond)
	if _, ok := tt.Find(locales.SignInWithGoogle()); !ok {
		t.Fatal("the navigation drawer did not open")
	}
	tt.Key(0, ui.KeyEscape)
	if a.mobileMenuShown.Peek() {
		t.Fatal("Escape did not close the navigation drawer")
	}
}

func TestMobileNowPlayingLayout(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID:         "track1",
		Title:      "晴天",
		Artists:    []ytmusic.ArtistRef{{Name: "周杰伦"}},
		DurationMs: 269000,
	}}, 0)

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if _, ok := tt.Find(locales.Volume()); ok {
		t.Fatal("the phone player bar shows the desktop volume control")
	}

	a.setNowPlaying(true)
	tt.Advance(700 * time.Millisecond)
	if _, ok := tt.Find(locales.Volume()); ok {
		t.Fatal("the phone Now Playing view shows the desktop volume control")
	}
	if _, ok := tt.Find(locales.Lyrics()); !ok {
		t.Fatal("the phone Now Playing view has no Lyrics tab")
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.nowPlayingOpen {
		t.Fatal("Escape did not close Now Playing")
	}
}

func TestMobileNowPlayingPullDownDismiss(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID:         "track1",
		Title:      "晴天",
		Artists:    []ytmusic.ArtistRef{{Name: "周杰伦"}},
		DurationMs: 269000,
	}}, 0)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Advance(700 * time.Millisecond)
	if !a.nowPlayingOpen {
		t.Fatal("Now Playing did not open")
	}

	// Start on the top bar, clear of its close button, and pull down.
	tt.Drag(ui.Point{X: 90, Y: 24}, ui.Point{X: 90, Y: 420})
	tt.Advance(2500 * time.Millisecond)
	if a.nowPlayingOpen {
		t.Fatal("pulling Now Playing down did not dismiss it")
	}
}

func TestNowPlayingCoversStatusBar(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID:         "track1",
		Title:      "晴天",
		Artists:    []ytmusic.ArtistRef{{Name: "周杰伦"}},
		DurationMs: 269000,
	}}, 0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetDark(true)
	tt.SetInsets(24, 0, 0, 0)
	tt.Frame()

	a.setNowPlaying(true)
	tt.Advance(700 * time.Millisecond)
	open := tt.Image().RGBAAt(10, 5)

	a.setNowPlaying(false)
	tt.Advance(1000 * time.Millisecond)
	closed := tt.Image().RGBAAt(10, 5)

	if open == closed {
		t.Fatalf("Now Playing leaves the page header under the status bar: %v", open)
	}
}

func TestMobileModalsCloseOnBack(t *testing.T) {
	t.Run("settings", func(t *testing.T) {
		a := newTestApp(t)
		a.openSettings()
		tt := ui.NewTester(a.view, 390, 844)
		tt.Frame()
		tt.Key(0, ui.KeyEscape)
		if a.settingsModalOpen {
			t.Fatal("Escape did not close Settings")
		}
	})
	t.Run("account", func(t *testing.T) {
		a := newTestApp(t)
		a.openLogin()
		tt := ui.NewTester(a.view, 390, 844)
		tt.Frame()
		tt.Key(0, ui.KeyEscape)
		if a.accountModalOpen {
			t.Fatal("Escape did not close the account dialog")
		}
	})
}

func TestLoginCookiesComplete(t *testing.T) {
	for _, tt := range []struct {
		name   string
		cookie string
		want   bool
	}{
		{"sapisid and sid", "SAPISID=token; SID=session", true},
		{"secure sapisid and login info", "__Secure-3PAPISID=token; LOGIN_INFO=session", true},
		{"secure sid", "SAPISID=token; __Secure-3PSID=session", true},
		{"sapisid only", "SAPISID=token; PREF=lang=en", false},
		{"session only", "SID=session; PREF=lang=en", false},
		{"empty values", "SAPISID=; SID=", false},
		{"none", "PREF=lang=en", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := loginCookiesComplete(tt.cookie); got != tt.want {
				t.Fatalf("loginCookiesComplete(%q) = %v, want %v", tt.cookie, got, tt.want)
			}
		})
	}
}
