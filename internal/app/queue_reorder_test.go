package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/ytmusic"
)

func queueViewIDs(view []ytmusic.Track) []string {
	ids := make([]string, len(view))
	for i, track := range view {
		ids[i] = track.ID
	}
	return ids
}

// TestQueuePaneDragReordersUpcomingTracks drags a queued song above another
// one with the pointer, as a desktop user would.
func TestQueuePaneDragReordersUpcomingTracks(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue(queueOf(6), 2)
	a.choosePane(paneQueue)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1200, 800)
	frames(tt, 5)
	from := pointAt(t, tt, "歌曲 4")
	over := pointAt(t, tt, "歌曲 3")
	tt.Drag(from, ui.Point{X: over.X, Y: over.Y - 8})
	tt.Frame()
	if y4, y3 := rowTextY(t, tt, "歌曲 4"), rowTextY(t, tt, "歌曲 3"); y4 >= y3 {
		t.Fatalf("歌曲 4 is not above 歌曲 3 after the drag: y=%v/%v", y4, y3)
	}

	view, at := a.pl.QueueView()
	want := []string{"queue-0", "queue-1", "queue-2", "queue-4", "queue-3", "queue-5"}
	if got := queueViewIDs(view); !slices.Equal(got, want) {
		t.Fatalf("queue = %v, want %v", got, want)
	}
	if at != 2 || a.pl.Current() == nil || a.pl.Current().ID != "queue-2" {
		t.Fatalf("current at %d = %+v, want queue-2 at 2", at, a.pl.Current())
	}
}

// TestQueuePaneTouchDragReordersUpcomingTracks holds a queued row still, then
// moves it below its neighbour: a finger reorders rows after a long press.
func TestQueuePaneTouchDragReordersUpcomingTracks(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue(queueOf(4), 1)
	a.npPane = paneQueue
	a.setNowPlaying(true)
	a.npMobileExpanded = true

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(24, 0, 24, 0)
	frames(tt, 5)
	from := pointAt(t, tt, "歌曲 2")
	over := pointAt(t, tt, "歌曲 3")
	target := ui.Point{X: from.X, Y: over.Y + 24}

	tt.FingerDown(from)
	tt.Advance(600 * time.Millisecond)
	for i := 1; i <= 4; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{
			X: from.X,
			Y: from.Y + (target.Y-from.Y)*float32(i)/4,
		})
	}
	tt.FingerUp(target)
	tt.Frame()
	if y3, y2 := rowTextY(t, tt, "歌曲 3"), rowTextY(t, tt, "歌曲 2"); y3 >= y2 {
		t.Fatalf("歌曲 3 is not above 歌曲 2 after the drag: y=%v/%v", y3, y2)
	}

	view, at := a.pl.QueueView()
	want := []string{"queue-0", "queue-1", "queue-3", "queue-2"}
	if got := queueViewIDs(view); !slices.Equal(got, want) {
		t.Fatalf("queue = %v, want %v", got, want)
	}
	if at != 1 || a.pl.Current() == nil || a.pl.Current().ID != "queue-1" {
		t.Fatalf("current at %d = %+v, want queue-1 at 1", at, a.pl.Current())
	}
}

func rowTextY(t *testing.T, tt *ui.Tester, text string) float32 {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("%q is not shown", text)
	}
	return r.Y
}
