package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/player"
)

// The full Now Playing screen shows previous and next in the same full color
// as the player bar; only the off toggles (shuffle, repeat) stay dim.
func TestNowPlayingArrowsMatchThePlayerBar(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue(queueOf(4), 1)
	a.pl.SetShuffle(false)
	a.pl.SetRepeat(player.RepeatOff)
	a.choosePane(paneQueue)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 390, 844)
	defer tt.Close()
	frames(tt, 5)
	img := tt.Image()
	brightness := func(label string) int {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("%q is not shown", label)
		}
		best := 0
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				c := img.RGBAAt(x, y)
				if v := (int(c.R) + int(c.G) + int(c.B)) / 3; v > best {
					best = v
				}
			}
		}
		return best
	}
	for _, label := range []string{locales.Previous(), locales.Next()} {
		if got := brightness(label); got < 220 {
			t.Fatalf("%q is dim in Now Playing: brightest pixel %d, want the player bar's full color", label, got)
		}
	}
	for _, label := range []string{locales.Shuffle(), locales.Repeat()} {
		if got := brightness(label); got > 200 {
			t.Fatalf("%q is bright while it is off: brightest pixel %d", label, got)
		}
	}
}
