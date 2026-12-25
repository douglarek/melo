package app

import (
	"bytes"
	"context"
	"image/png"
	"testing"

	"github.com/egoist/mygo"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

func TestTrayIcons(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		width    int
		height   int
		template bool
	}{
		{"template", trayTemplate, 36, 36, true},
		{"color", trayColor, 64, 64, false},
	}

	for _, tt := range tests {
		img, err := png.Decode(bytes.NewReader(tt.data))
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := img.Bounds().Dx(); got != tt.width {
			t.Fatalf("%s width = %d, want %d", tt.name, got, tt.width)
		}
		if got := img.Bounds().Dy(); got != tt.height {
			t.Fatalf("%s height = %d, want %d", tt.name, got, tt.height)
		}

		var opaque, transparent, black, colored int
		for y := 0; y < tt.height; y++ {
			for x := 0; x < tt.width; x++ {
				r, g, b, a := img.At(x, y).RGBA()
				if a == 0 {
					transparent++
					continue
				}
				opaque++
				if r == 0 && g == 0 && b == 0 {
					black++
				}
				if r != g || g != b {
					colored++
				}
			}
		}
		if opaque == 0 {
			t.Fatalf("%s has no visible pixels", tt.name)
		}
		if tt.template {
			if transparent == 0 {
				t.Fatalf("%s has no transparent pixels", tt.name)
			}
			if black == 0 {
				t.Fatalf("%s has no black pixels", tt.name)
			}
		}
		if !tt.template && colored == 0 {
			t.Fatalf("%s has no colored pixels", tt.name)
		}
	}
}

func trayMenuHasIDs(menu *mygo.Menu, ids ...string) bool {
	for _, id := range ids {
		if menu.ItemByID(id) == nil {
			return false
		}
	}
	return true
}

// TestTrayMenuReflectsNowPlaying checks that the menu made for each opening
// names the track and follows the play/pause state, with stable item IDs.
func TestTrayMenuReflectsNowPlaying(t *testing.T) {
	a := newTestApp(t)
	a.update.supported = true
	actionIDs := []string{
		trayItemShowHide, trayItemPlayPause, trayItemPrevious,
		trayItemNext, trayItemUpdate, trayItemQuit,
	}

	menu := a.trayMenu()
	if !trayMenuHasIDs(menu, actionIDs...) {
		t.Fatal("the tray menu lost the stable IDs of its actions")
	}
	if menu.ItemByID(trayItemNowPlaying) != nil {
		t.Fatal("an idle player showed a now-playing item")
	}
	if got := menu.ItemByID(trayItemPlayPause).Label; got != locales.Play() {
		t.Fatalf("play/pause label = %q, want %q while idle", got, locales.Play())
	}

	// Keep the stream loading so the player stays in its pending-play state.
	a.pl.Resolve = func(ctx context.Context, _ ytmusic.Track) (*ytmusic.StreamInfo, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	a.pl.SetQueue(queueOf(3), 1)
	menu = a.trayMenu()
	if !trayMenuHasIDs(menu, append(actionIDs, trayItemNowPlaying)...) {
		t.Fatal("the playing menu lost stable item IDs")
	}
	now := menu.ItemByID(trayItemNowPlaying)
	if now == nil || now.Label != locales.NowPlayingPrefix()+"歌曲 1" ||
		now.Subtitle != "歌手" || !now.Disabled {
		t.Fatalf("now-playing item = %+v, want the current title and artist", now)
	}
	if got := menu.ItemByID(trayItemPlayPause).Label; got != locales.Pause() {
		t.Fatalf("play/pause label = %q, want %q while loading", got, locales.Pause())
	}

	a.pl.Pause()
	if got := a.trayMenu().ItemByID(trayItemPlayPause).Label; got != locales.Play() {
		t.Fatalf("play/pause label = %q, want %q after pausing", got, locales.Play())
	}

	a.pl.Next()
	menu = a.trayMenu()
	if got := menu.ItemByID(trayItemNowPlaying); got == nil || got.Label != locales.NowPlayingPrefix()+"歌曲 2" {
		t.Fatalf("now-playing item after next = %+v, want 歌曲 2", got)
	}
	if got := menu.ItemByID(trayItemPlayPause).Label; got != locales.Pause() {
		t.Fatalf("play/pause label = %q, want %q after next", got, locales.Pause())
	}
}
