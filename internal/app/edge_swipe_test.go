package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEdgeSwipeAllowed(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		width                         int
		nowPlaying, settings, account bool
		menu                          bool
		want                          bool
	}{
		{name: "phone", width: 411, want: true},
		{name: "desktop", width: 900, want: false},
		{name: "now playing", width: 411, nowPlaying: true, want: false},
		{name: "settings", width: 411, settings: true, want: false},
		{name: "account", width: 411, account: true, want: false},
		{name: "drawer", width: 411, menu: true, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &app{
				nowPlayingOpen:    tc.nowPlaying,
				settingsModalOpen: tc.settings,
				accountModalOpen:  tc.account,
				mobileMenuShown:   ui.NewSignal(tc.menu),
			}
			if got := a.edgeSwipeAllowedAt(tc.width); got != tc.want {
				t.Fatalf("edgeSwipeAllowedAt(%d) = %v, want %v", tc.width, got, tc.want)
			}
		})
	}
}
