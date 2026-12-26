package app

import (
	"math"
	"testing"
	"time"

	"github.com/douglarek/melo/internal/ytmusic"
)

// The mini player's disc turns only while music plays in the foreground: it
// freezes where a pause or backgrounding leaves it and picks up from there.
func TestMiniDiscSpinsOnlyWhilePlaying(t *testing.T) {
	a := newTestApp(t)
	cur := &ytmusic.Track{ID: "disc-1", Title: "歌曲"}
	t0 := time.Unix(1000, 0)

	angle, spinning := a.discSprite(cur, t0, true, true)
	if angle != 0 || !spinning {
		t.Fatalf("first playing frame = %.1f, spinning=%v; want 0 and spinning", angle, spinning)
	}
	angle, spinning = a.discSprite(cur, t0.Add(400*time.Millisecond), true, true)
	if want := float32(0.4 * 45); math.Abs(float64(angle-want)) > 0.01 || !spinning {
		t.Fatalf("after 400ms angle = %.2f, spinning=%v; want %.2f and spinning", angle, spinning, want)
	}
	if a.discSpinAt != t0.Add(400*time.Millisecond) {
		t.Fatalf("discSpinAt = %v, want the last frame", a.discSpinAt)
	}

	// Paused: the angle stays and no more frames are asked for.
	angle, spinning = a.discSprite(cur, t0.Add(2*time.Second), false, true)
	if math.Abs(float64(angle-18)) > 0.01 || spinning {
		t.Fatalf("paused angle = %.2f, spinning=%v; want 18 and stopped", angle, spinning)
	}
	// Backgrounded while playing: same, no frames and no progress.
	angle, spinning = a.discSprite(cur, t0.Add(3*time.Second), true, false)
	if math.Abs(float64(angle-18)) > 0.01 || spinning {
		t.Fatalf("background angle = %.2f, spinning=%v; want 18 and stopped", angle, spinning)
	}
	// Resuming after a long pause starts from the frozen angle, without a
	// jump over the time it was paused.
	angle, spinning = a.discSprite(cur, t0.Add(60*time.Second), true, true)
	if math.Abs(float64(angle-18)) > 0.01 || !spinning {
		t.Fatalf("resumed angle = %.2f, spinning=%v; want 18 and spinning", angle, spinning)
	}
	angle, _ = a.discSprite(cur, t0.Add(60*time.Second+200*time.Millisecond), true, true)
	if want := float32(18 + 0.2*45); math.Abs(float64(angle-want)) > 0.01 {
		t.Fatalf("after resume angle = %.2f, want %.2f", angle, want)
	}

	// Next track starts from the top again.
	next := &ytmusic.Track{ID: "disc-2", Title: "下一首"}
	angle, spinning = a.discSprite(next, t0.Add(61*time.Second), true, true)
	if angle != 0 || !spinning {
		t.Fatalf("new track angle = %.1f, spinning=%v; want 0 and spinning", angle, spinning)
	}
	// Clearing the queue resets the disc.
	if angle, spinning = a.discSprite(nil, t0.Add(62*time.Second), false, false); angle != 0 || spinning {
		t.Fatalf("cleared queue angle = %.1f, spinning=%v; want 0 and stopped", angle, spinning)
	}
}

// A frame gap from a hidden window does not jump the disc ahead.
func TestMiniDiscDoesNotJumpAfterAHiddenGap(t *testing.T) {
	a := newTestApp(t)
	cur := &ytmusic.Track{ID: "disc-gap", Title: "歌曲"}
	t0 := time.Unix(2000, 0)
	a.discSprite(cur, t0, true, true)
	a.discSprite(cur, t0.Add(100*time.Millisecond), true, true)
	angleBefore := a.discSpinAngle
	angle, spinning := a.discSprite(cur, t0.Add(10*time.Second), true, true)
	if !spinning || math.Abs(float64(angle-angleBefore)) > 0.01 {
		t.Fatalf("after a 10s gap angle = %.2f (was %.2f), spinning=%v; want unchanged", angle, angleBefore, spinning)
	}
}
