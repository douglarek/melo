package player

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/douglarek/melo/internal/ytmusic"
)

func newTestPlayer(t *testing.T) *Player {
	t.Helper()
	p := New(func(fn func()) { fn() })
	p.Cache = NewCache(t.TempDir(), 0)
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return nil, errors.New("test mock offline")
	}
	t.Cleanup(func() { _ = p.Close() })
	return p
}

func TestChangedCallbackRunsOutsidePlayerLock(t *testing.T) {
	p := newTestPlayer(t)
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return nil, errors.New("resolver failed")
	}

	notifications := make(chan struct{}, 4)
	p.Changed = func() {
		_ = p.Playing()
		notifications <- struct{}{}
	}

	p.SetQueue([]ytmusic.Track{{ID: "v1", Title: "Song"}}, 0)

	for range 2 {
		select {
		case <-notifications:
		case <-time.After(2 * time.Second):
			t.Fatal("changed callback deadlocked with the player lock")
		}
	}
}

func TestCloseKeepsPosition(t *testing.T) {
	p := newTestPlayer(t)
	p.mu.Lock()
	p.pauseOffset = 5 * time.Second
	p.playing = true
	p.playStart = time.Now().Add(-2 * time.Second)
	p.mu.Unlock()

	if err := p.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got := p.Position(); got < 6900*time.Millisecond || got > 7200*time.Millisecond {
		t.Fatalf("position after close = %v, want about 7s", got)
	}
}

func TestTakePendingSeek(t *testing.T) {
	p := newTestPlayer(t)
	p.mu.Lock()
	p.resumeAt = 30 * time.Second
	p.resumeID = "v1"
	pos, ok := p.takePendingSeekLocked("v1")
	moved := p.resumeID
	p.mu.Unlock()
	if !ok || pos != 30*time.Second {
		t.Fatalf("pending seek = %v/%v, want 30s/true", pos, ok)
	}
	if moved != "" {
		t.Fatalf("pending seek was not cleared: %q", moved)
	}

	p.mu.Lock()
	pos, ok = p.takePendingSeekLocked("v1")
	p.mu.Unlock()
	if ok || pos != 0 {
		t.Fatalf("second take = %v/%v, want 0/false", pos, ok)
	}
}

func TestCloseInvalidatesPendingLoad(t *testing.T) {
	p := newTestPlayer(t)
	p.mu.Lock()
	gen := p.gen
	p.mu.Unlock()

	if err := p.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	p.mu.Lock()
	closed, got := p.closed, p.gen
	p.mu.Unlock()
	if !closed {
		t.Fatal("player was not closed")
	}
	if got <= gen {
		t.Fatalf("generation = %d, want above %d so pending loads are dropped", got, gen)
	}
}

func TestPlayerCloseCancelsLoad(t *testing.T) {
	p := newTestPlayer(t)
	started := make(chan struct{})
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	p.SetQueue([]ytmusic.Track{{ID: "v1", Title: "Song"}}, 0)

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("resolver did not start")
	}

	done := make(chan struct{})
	go func() {
		_ = p.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not wait for the canceled load")
	}
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestSeekDuringLoadIsRetained(t *testing.T) {
	p := newTestPlayer(t)
	started := make(chan struct{})
	release := make(chan struct{})
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		close(started)
		<-release
		return nil, errors.New("load failed")
	}
	p.SetQueue([]ytmusic.Track{{ID: "v1", Title: "Song"}}, 0)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("resolver did not start")
	}

	p.Seek(30 * time.Second)
	if got := p.Position(); got != 30*time.Second {
		t.Fatalf("position during load = %v, want 30s", got)
	}
	close(release)

	deadline := time.Now().Add(2 * time.Second)
	for p.Loading() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	p.mu.Lock()
	resumeAt, resumeID := p.resumeAt, p.resumeID
	p.mu.Unlock()
	if resumeAt != 30*time.Second || resumeID != "v1" {
		t.Fatalf("retained resume = %v/%q, want 30s/v1", resumeAt, resumeID)
	}
}

func TestShuffleTogglePreservesCurrentTrack(t *testing.T) {
	p := newTestPlayer(t)
	tracks := []ytmusic.Track{
		{ID: "v1", Title: "One"},
		{ID: "v2", Title: "Two"},
		{ID: "v3", Title: "Three"},
		{ID: "v4", Title: "Four"},
	}
	p.SetQueue(tracks, 2)
	if cur := p.Current(); cur == nil || cur.ID != "v3" {
		t.Fatalf("current = %+v, want v3", cur)
	}

	p.SetShuffle(true)
	if cur := p.Current(); cur == nil || cur.ID != "v3" {
		t.Fatalf("shuffle changed current to %+v", cur)
	}
	view, at := p.QueueView()
	if at != 0 || len(view) == 0 || view[0].ID != "v3" {
		t.Fatalf("shuffle view at=%d first=%+v, want v3 first", at, view)
	}

	p.SetShuffle(false)
	if cur := p.Current(); cur == nil || cur.ID != "v3" {
		t.Fatalf("disabling shuffle changed current to %+v", cur)
	}
}

func TestSetQueueWithShuffleStartsAtChosenTrack(t *testing.T) {
	p := newTestPlayer(t)
	tracks := []ytmusic.Track{
		{ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"},
	}
	p.SetShuffle(true)
	p.SetQueue(tracks, 2)
	view, at := p.QueueView()
	if at != 0 || len(view) == 0 || view[0].ID != "v3" {
		t.Fatalf("view at=%d first=%+v, want v3 first", at, view)
	}
}

func TestInsertNextInsertsAfterCurrent(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}}, 1)
	p.InsertNext(ytmusic.Track{ID: "x1"}, ytmusic.Track{ID: "x2"})

	view, at := p.QueueView()
	if at != 1 || view[at].ID != "v2" {
		t.Fatalf("current at=%d view=%+v, want v2", at, view)
	}
	got := make([]string, len(view))
	for i, track := range view {
		got[i] = track.ID
	}
	want := []string{"v1", "v2", "x1", "x2", "v3"}
	if !slices.Equal(got, want) {
		t.Fatalf("queue view = %v, want %v", got, want)
	}
}

func TestPlayNowKeepsTheQueueAroundTheCurrentTrack(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}}, 1)
	p.PlayNow(ytmusic.Track{ID: "x1"})

	view, at := p.QueueView()
	got := make([]string, len(view))
	for i, track := range view {
		got[i] = track.ID
	}
	want := []string{"v1", "v2", "x1", "v3"}
	if !slices.Equal(got, want) || at != 2 || p.Current() == nil || p.Current().ID != "x1" {
		t.Fatalf("queue = %v at %d current %+v, want %v at 2 playing x1", got, at, p.Current(), want)
	}
	p.Prev()
	if cur := p.Current(); cur == nil || cur.ID != "v2" {
		t.Fatalf("previous after the inserted song = %+v, want v2", cur)
	}
	p.Next()
	if cur := p.Current(); cur == nil || cur.ID != "x1" {
		t.Fatalf("next after previous = %+v, want x1", cur)
	}
	p.Next()
	if cur := p.Current(); cur == nil || cur.ID != "v3" {
		t.Fatalf("next after the inserted song = %+v, want v3", cur)
	}
}

func TestPlayNowKeepsAnAppendedQueue(t *testing.T) {
	p := newTestPlayer(t)
	p.Append(ytmusic.Track{ID: "v1"})
	p.PlayNow(ytmusic.Track{ID: "x1"})

	view, at := p.QueueView()
	if len(view) != 2 || view[0].ID != "x1" || view[1].ID != "v1" || at != 0 {
		t.Fatalf("queue = %+v at %d, want x1 then the appended v1 at 0: %+v", view, at, p.Queue())
	}
	if cur := p.Current(); cur == nil || cur.ID != "x1" {
		t.Fatalf("current = %+v, want x1", cur)
	}
}

func TestPlayNowWithAnEmptyQueuePlaysTheTrack(t *testing.T) {
	p := newTestPlayer(t)
	p.PlayNow(ytmusic.Track{ID: "x1"})

	view, at := p.QueueView()
	if len(view) != 1 || view[0].ID != "x1" || at != 0 {
		t.Fatalf("queue = %+v at %d, want x1 at 0", view, at)
	}
	if cur := p.Current(); cur == nil || cur.ID != "x1" {
		t.Fatalf("current = %+v, want x1", cur)
	}
}

func TestPlayNowMovesAnUpcomingTrackInsteadOfDuplicating(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}}, 1)
	p.PlayNow(ytmusic.Track{ID: "v4"})

	view, at := p.QueueView()
	got := make([]string, len(view))
	for i, track := range view {
		got[i] = track.ID
	}
	want := []string{"v1", "v2", "v4", "v3"}
	if !slices.Equal(got, want) || at != 2 || p.Current() == nil || p.Current().ID != "v4" {
		t.Fatalf("queue = %v at %d current %+v, want %v at 2 playing v4", got, at, p.Current(), want)
	}
	p.Next()
	if cur := p.Current(); cur == nil || cur.ID != "v3" {
		t.Fatalf("next after the moved song = %+v, want v3", cur)
	}
	p.Prev()
	if cur := p.Current(); cur == nil || cur.ID != "v4" {
		t.Fatalf("previous after the moved song = %+v, want v4", cur)
	}
}

func TestPlayNowMovesAPlayedTrackBackIntoTheQueue(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}}, 1)
	p.PlayNow(ytmusic.Track{ID: "v1"})

	view, at := p.QueueView()
	got := make([]string, len(view))
	for i, track := range view {
		got[i] = track.ID
	}
	want := []string{"v2", "v1", "v3"}
	if !slices.Equal(got, want) || at != 1 || p.Current() == nil || p.Current().ID != "v1" {
		t.Fatalf("queue = %v at %d current %+v, want %v at 1 playing v1", got, at, p.Current(), want)
	}
}

func TestPlayNowDoesNotAddTheCurrentTrackAgain(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}}, 1)
	p.PlayNow(ytmusic.Track{ID: "v2"})

	view, at := p.QueueView()
	if len(view) != 3 || at != 1 || p.Current() == nil || p.Current().ID != "v2" {
		t.Fatalf("queue = %+v at %d current %+v, want the unchanged three at 1", view, at, p.Current())
	}
}

func TestPlayNowCollapsesExistingCopies(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v2"}}, 0)
	p.PlayNow(ytmusic.Track{ID: "v2"})

	view, at := p.QueueView()
	got := make([]string, len(view))
	for i, track := range view {
		got[i] = track.ID
	}
	want := []string{"v1", "v2", "v3"}
	if !slices.Equal(got, want) || at != 1 || p.Current() == nil || p.Current().ID != "v2" {
		t.Fatalf("queue = %v at %d current %+v, want %v at 1 playing v2", got, at, p.Current(), want)
	}
}

func TestSetQueueEmptyClearsPlayback(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v1"}}, 0)
	p.SetQueue(nil, 0)

	if cur := p.Current(); cur != nil {
		t.Fatalf("current = %+v, want nil", cur)
	}
	if len(p.Queue()) != 0 || p.Playing() || p.Loading() || p.Active() {
		t.Fatalf("queue=%v playing=%v loading=%v active=%v", p.Queue(), p.Playing(), p.Loading(), p.Active())
	}
}

func TestAppendToEmptyQueueEstablishesCursor(t *testing.T) {
	p := newTestPlayer(t)
	p.Append(ytmusic.Track{ID: "v1", Title: "Song"})
	if cur := p.Current(); cur != nil {
		t.Fatalf("current = %+v before play, want nil", cur)
	}
	p.Play()
	if _, at := p.QueueView(); at != 0 {
		t.Fatalf("cursor = %d, want 0", at)
	}
	if !p.Loading() && p.Current() == nil {
		t.Fatal("Play after Append did not start the first track")
	}
}

func TestRepeatOneManualNextSkipsTrack(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v1"}, {ID: "v2"}}, 0)
	p.SetRepeat(RepeatOne)
	p.Next()
	if cur := p.Current(); cur == nil || cur.ID != "v2" {
		t.Fatalf("manual next in RepeatOne = %+v, want v2", cur)
	}
}

func TestRestoreKeepsRadioIdentity(t *testing.T) {
	p := newTestPlayer(t)
	p.Restore(Session{
		Queue: []ytmusic.Track{{ID: "v1"}},
		At:    0,
		Radio: "RD-123",
	})
	session, ok := p.Session()
	if !ok || session.Radio != "RD-123" {
		t.Fatalf("restored radio = %q, want RD-123", session.Radio)
	}
}

func TestPlayerResolvedDurationUpdatesQueue(t *testing.T) {
	p := newTestPlayer(t)
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return &ytmusic.StreamInfo{VideoID: track.ID, Format: "mp4", DirectURL: "http://127.0.0.1:1/none", DurationMs: 123000}, nil
	}
	p.SetQueue([]ytmusic.Track{{ID: "v1", Title: "Song"}}, 0)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		queue := p.Queue()
		if len(queue) == 1 && queue[0].DurationMs == 123000 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("queue duration = %+v, want 123000", p.Queue())
}

func TestAttachFeedAppendsNearQueueEnd(t *testing.T) {
	p := newTestPlayer(t)
	t1 := ytmusic.Track{ID: "v1", Title: "Song One", DurationMs: 180000}
	t2 := ytmusic.Track{ID: "v2", Title: "Song Two", DurationMs: 240000}
	t3 := ytmusic.Track{ID: "v3", Title: "Song Three", DurationMs: 200000}
	t4 := ytmusic.Track{ID: "v4", Title: "Song Four", DurationMs: 210000}

	p.SetQueue([]ytmusic.Track{t1, t2, t3}, 2)
	done := make(chan struct{})
	p.AttachFeed(func(got func([]ytmusic.Track)) {
		got([]ytmusic.Track{t4})
		close(done)
	})

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("feed was not called near the queue end")
	}
	if got := len(p.Queue()); got != 4 {
		t.Fatalf("queue length = %d, want 4", got)
	}
}

func TestPlayerQueueAndControls(t *testing.T) {
	p := newTestPlayer(t)

	t1 := ytmusic.Track{ID: "v1", Title: "Song One", DurationMs: 180000}
	t2 := ytmusic.Track{ID: "v2", Title: "Song Two", DurationMs: 240000}
	t3 := ytmusic.Track{ID: "v3", Title: "Song Three", DurationMs: 200000}

	p.SetQueue([]ytmusic.Track{t1, t2, t3}, 0)
	if p.At() != 0 {
		t.Fatalf("expected at 0, got %d", p.At())
	}
	if p.Current() == nil || p.Current().ID != "v1" {
		t.Fatalf("expected current track v1, got %+v", p.Current())
	}

	// Next to 1
	p.Next()
	if p.At() != 1 {
		t.Fatalf("expected at 1, got %d", p.At())
	}
	// Next to 2
	p.Next()
	if p.At() != 2 {
		t.Fatalf("expected at 2, got %d", p.At())
	}
	// Prev back to 1
	p.Prev()
	if p.At() != 1 {
		t.Fatalf("expected at 1 after Prev, got %d", p.At())
	}

	// Volume
	p.SetVolume(0.8)
	if p.Volume() != 0.8 {
		t.Fatalf("expected volume 0.8, got %f", p.Volume())
	}

	// Repeat mode
	p.SetRepeat(RepeatAll)
	if p.Repeat() != RepeatAll {
		t.Fatalf("expected RepeatAll, got %v", p.Repeat())
	}
	p.ToggleRepeat()
	if p.Repeat() != RepeatOne {
		t.Fatalf("expected RepeatOne, got %v", p.Repeat())
	}

	// Session save and restore
	sess, ok := p.Session()
	if !ok || len(sess.Queue) != 3 {
		t.Fatalf("expected valid session, got %+v", sess)
	}

	p2 := newTestPlayer(t)
	p2.Restore(sess)
	if p2.At() != 1 || len(p2.Queue()) != 3 || p2.Volume() != 0.8 {
		t.Fatalf("restore mismatch: at=%d, len=%d, vol=%f", p2.At(), len(p2.Queue()), p2.Volume())
	}
}

func TestPlayerShuffle(t *testing.T) {
	p := newTestPlayer(t)
	var tracks []ytmusic.Track
	for i := 0; i < 20; i++ {
		tracks = append(tracks, ytmusic.Track{ID: "v", Title: "Track"})
	}
	p.SetQueue(tracks, 0)
	p.SetShuffle(true)
	if !p.Shuffle() {
		t.Fatal("expected shuffle true")
	}
	// Current track should stay at index 0
	if p.At() != 0 {
		t.Fatalf("expected at 0 after shuffle, got %d", p.At())
	}
	p.SetShuffle(false)
	if p.Shuffle() {
		t.Fatal("expected shuffle false")
	}
}

func TestPlayerDurationAndSeek(t *testing.T) {
	p := newTestPlayer(t)
	track := ytmusic.Track{ID: "v1", Title: "Song", DurationMs: 120000}
	p.SetQueue([]ytmusic.Track{track}, 0)

	if p.Duration() != 120*time.Second {
		t.Fatalf("expected 120s duration, got %v", p.Duration())
	}

	p.Seek(30 * time.Second)
	pos := p.Position()
	if pos < 29*time.Second || pos > 31*time.Second {
		t.Fatalf("expected ~30s position, got %v", pos)
	}
}

func TestCachePrune(t *testing.T) {
	dir := t.TempDir()
	c := NewCache(dir, 1024*1024)

	info := &ytmusic.StreamInfo{VideoID: "test1", SampleRate: 44100}
	c.Save("test1", info, []byte("fake aac audio data"))

	data, gotInfo, ok := c.Lookup("test1")
	if !ok || string(data) != "fake aac audio data" || gotInfo.VideoID != "test1" {
		t.Fatalf("cache lookup failed")
	}

	c.Clear()
	_, _, ok = c.Lookup("test1")
	if ok {
		t.Fatalf("expected cache empty after Clear")
	}
}

func TestPlayerLoadingState(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	p := newTestPlayer(t)
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		close(started)
		<-release
		return nil, errors.New("test stop")
	}

	p.SetQueue([]ytmusic.Track{{ID: "v1", Title: "Song"}}, 0)
	<-started
	if !p.Loading() || !p.PendingPlay() || !p.Active() || p.Playing() {
		t.Fatalf("loading=%v pending=%v active=%v playing=%v", p.Loading(), p.PendingPlay(), p.Active(), p.Playing())
	}

	p.TogglePlay()
	if p.PendingPlay() || p.Active() {
		t.Fatal("pausing during loading should cancel pending playback")
	}
	if !p.Loading() {
		t.Fatal("pausing should not stop the stream load")
	}

	p.TogglePlay()
	if !p.PendingPlay() || !p.Active() {
		t.Fatal("playing again during loading should restore pending playback")
	}

	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for p.Loading() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if p.Loading() {
		t.Fatal("load did not finish")
	}
	if p.PendingPlay() || p.Active() {
		t.Fatal("a failed load should clear pending playback")
	}
}

func TestAdvanceAfterEnd(t *testing.T) {
	t1 := ytmusic.Track{ID: "v1", Title: "Song One", DurationMs: 180000}
	t2 := ytmusic.Track{ID: "v2", Title: "Song Two", DurationMs: 240000}

	t.Run("next track", func(t *testing.T) {
		p := newTestPlayer(t)
		p.SetQueue([]ytmusic.Track{t1, t2}, 0)
		p.advanceAfterEnd()
		if p.Current() == nil || p.Current().ID != "v2" {
			t.Fatalf("current = %+v, want v2", p.Current())
		}
	})

	t.Run("repeat one", func(t *testing.T) {
		p := newTestPlayer(t)
		p.SetQueue([]ytmusic.Track{t1, t2}, 0)
		p.SetRepeat(RepeatOne)
		p.advanceAfterEnd()
		if p.Current() == nil || p.Current().ID != "v1" {
			t.Fatalf("current = %+v, want v1", p.Current())
		}
	})

	t.Run("repeat all wraps", func(t *testing.T) {
		p := newTestPlayer(t)
		p.SetQueue([]ytmusic.Track{t1, t2}, 1)
		p.SetRepeat(RepeatAll)
		p.advanceAfterEnd()
		if p.Current() == nil || p.Current().ID != "v1" {
			t.Fatalf("current = %+v, want v1", p.Current())
		}
	})

	t.Run("end of queue rewinds", func(t *testing.T) {
		p := newTestPlayer(t)
		p.SetQueue([]ytmusic.Track{t1}, 0)
		p.advanceAfterEnd()
		if p.Playing() {
			t.Fatal("expected playback to stop at the end of the queue")
		}
		if got := p.Position(); got != 0 {
			t.Fatalf("position = %v, want 0", got)
		}
	})
}

func TestPlayerSessionRestore(t *testing.T) {
	p := newTestPlayer(t)
	t1 := ytmusic.Track{ID: "v1", Title: "Song One", DurationMs: 180000}
	t2 := ytmusic.Track{ID: "v2", Title: "Song Two", DurationMs: 240000}
	p.SetQueue([]ytmusic.Track{t1, t2}, 1)
	p.Seek(42 * time.Second)
	p.SetVolume(0.8)
	p.SetShuffle(true)
	p.SetRepeat(RepeatAll)

	sess, ok := p.Session()
	if !ok {
		t.Fatal("expected a session")
	}
	if sess.At != 1 || sess.Position != 42*time.Second {
		t.Fatalf("session at=%d position=%v", sess.At, sess.Position)
	}

	p2 := newTestPlayer(t)
	p2.Restore(sess)
	if p2.Current() == nil || p2.Current().ID != "v2" {
		t.Fatalf("restored current = %+v, want v2", p2.Current())
	}
	if got := p2.Position(); got != 42*time.Second {
		t.Fatalf("restored position = %v, want 42s", got)
	}
	if p2.Volume() != 0.8 || !p2.Shuffle() || p2.Repeat() != RepeatAll {
		t.Fatalf("restored controls volume=%v shuffle=%v repeat=%v", p2.Volume(), p2.Shuffle(), p2.Repeat())
	}
	if len(p2.Queue()) != 2 {
		t.Fatalf("restored queue length = %d", len(p2.Queue()))
	}

	// Play retries loading a restored track and keeps its saved position
	// when the mock resolver fails.
	p2.Play()
	time.Sleep(20 * time.Millisecond)
	if got := p2.Position(); got != 42*time.Second {
		t.Fatalf("position after play attempt = %v, want 42s", got)
	}
}

func TestPlayerSessionKeepsPlayNowQueueOrder(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}}, 0)
	p.PlayNow(ytmusic.Track{ID: "x1"})
	before, beforeAt := p.QueueView()

	session, ok := p.Session()
	if !ok {
		t.Fatal("expected a session")
	}
	p2 := newTestPlayer(t)
	p2.Restore(session)
	after, at := p2.QueueView()

	beforeIDs, afterIDs := make([]string, len(before)), make([]string, len(after))
	for i := range before {
		beforeIDs[i] = before[i].ID
	}
	for i := range after {
		afterIDs[i] = after[i].ID
	}
	want := []string{"v1", "x1", "v2", "v3"}
	if !slices.Equal(beforeIDs, want) || !slices.Equal(afterIDs, want) || at != beforeAt || at != 1 {
		t.Fatalf("restored queue = %v at %d (was %v at %d), want %v at 1", afterIDs, at, beforeIDs, beforeAt, want)
	}
	if cur := p2.Current(); cur == nil || cur.ID != "x1" {
		t.Fatalf("restored current = %+v, want x1", cur)
	}
	p2.Next()
	if cur := p2.Current(); cur == nil || cur.ID != "v2" {
		t.Fatalf("next after restored insert = %+v, want v2", cur)
	}
}

func TestPlayerSessionKeepsShuffleOrder(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}}, 0)
	p.SetShuffle(true)
	p.Next()
	before, beforeAt := p.QueueView()
	session, ok := p.Session()
	if !ok {
		t.Fatal("expected a session")
	}

	p2 := newTestPlayer(t)
	p2.Restore(session)
	after, at := p2.QueueView()
	if len(before) != len(after) || at != beforeAt {
		t.Fatalf("restored queue length %d at %d, want %d at %d", len(after), at, len(before), beforeAt)
	}
	for i := range before {
		if before[i].ID != after[i].ID {
			t.Fatalf("restored shuffled order = %v, want %v", after, before)
		}
	}
	if cur, want := p2.Current(), p.Current(); cur == nil || want == nil || cur.ID != want.ID {
		t.Fatalf("restored current = %+v, want %+v", cur, want)
	}
}

func TestRestoreSessionWithoutSavedOrder(t *testing.T) {
	p := newTestPlayer(t)
	p.Restore(Session{
		Queue: []ytmusic.Track{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}},
		At:    1,
	})

	view, at := p.QueueView()
	if at != 1 || len(view) != 3 || view[0].ID != "v1" || view[1].ID != "v2" || view[2].ID != "v3" {
		t.Fatalf("an old session restored as %v at %d, want v1, v2, v3 at 1", view, at)
	}
	if cur := p.Current(); cur == nil || cur.ID != "v2" {
		t.Fatalf("an old session restored current %+v, want v2", cur)
	}
}

func TestPlayerQueueViewAndPlayAt(t *testing.T) {
	p := newTestPlayer(t)
	t1 := ytmusic.Track{ID: "v1", Title: "Song One", DurationMs: 180000}
	t2 := ytmusic.Track{ID: "v2", Title: "Song Two", DurationMs: 240000}
	t3 := ytmusic.Track{ID: "v3", Title: "Song Three", DurationMs: 200000}
	p.SetQueue([]ytmusic.Track{t1, t2, t3}, 0)

	tracks, at := p.QueueView()
	if len(tracks) != 3 || at != 0 {
		t.Fatalf("QueueView = %d tracks at %d, want 3 at 0", len(tracks), at)
	}
	if tracks[0].ID != "v1" || tracks[2].ID != "v3" {
		t.Fatalf("unexpected queue order: %+v", tracks)
	}

	p.PlayAt(2)
	if p.Current() == nil || p.Current().ID != "v3" {
		t.Fatalf("expected v3 after PlayAt(2), got %+v", p.Current())
	}
	if _, at := p.QueueView(); at != 2 {
		t.Fatalf("QueueView position = %d, want 2", at)
	}
}

func queueIDs(tracks []ytmusic.Track) []string {
	ids := make([]string, len(tracks))
	for i, track := range tracks {
		ids[i] = track.ID
	}
	return ids
}

func TestMoveQueueRowsReordersOnlyUpcomingTracks(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v0"}, {ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}, {ID: "v5"}}, 2)

	if !p.MoveQueueRows([]int{5}, 3) {
		t.Fatal("moving an upcoming row was refused")
	}
	view, at := p.QueueView()
	want := []string{"v0", "v1", "v2", "v5", "v3", "v4"}
	if got := queueIDs(view); !slices.Equal(got, want) || at != 2 {
		t.Fatalf("queue = %v at %d, want %v at 2", got, at, want)
	}
	if cur := p.Current(); cur == nil || cur.ID != "v2" {
		t.Fatalf("current = %+v, want v2", cur)
	}
	p.Next()
	if cur := p.Current(); cur == nil || cur.ID != "v5" {
		t.Fatalf("next after the move = %+v, want v5", cur)
	}
}

func TestMoveQueueRowsDropsAboveCurrentAsNext(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v0"}, {ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}}, 2)

	if !p.MoveQueueRows([]int{4}, 0) {
		t.Fatal("a drop above the current track was refused")
	}
	view, at := p.QueueView()
	want := []string{"v0", "v1", "v2", "v4", "v3"}
	if got := queueIDs(view); !slices.Equal(got, want) || at != 2 {
		t.Fatalf("queue = %v at %d, want %v at 2", got, at, want)
	}
}

func TestMoveQueueRowsKeepsSeveralRowsInOrder(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v0"}, {ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}, {ID: "v5"}}, 2)

	if !p.MoveQueueRows([]int{4, 5}, 3) {
		t.Fatal("moving several upcoming rows was refused")
	}
	view, at := p.QueueView()
	want := []string{"v0", "v1", "v2", "v4", "v5", "v3"}
	if got := queueIDs(view); !slices.Equal(got, want) || at != 2 {
		t.Fatalf("queue = %v at %d, want %v at 2", got, at, want)
	}
}

func TestMoveQueueRowsRejectsInvalidMoves(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v0"}, {ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}}, 2)
	before, beforeAt := p.QueueView()

	tests := []struct {
		name string
		rows []int
		to   int
	}{
		{"history", []int{1}, 3},
		{"current", []int{2}, 3},
		{"negative target", []int{4}, -1},
		{"past the end", []int{4}, 6},
		{"duplicate rows", []int{3, 3}, 4},
		{"row past the end", []int{5}, 3},
		{"dropped where it is", []int{4}, 4},
		{"no rows", nil, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if p.MoveQueueRows(tt.rows, tt.to) {
				t.Fatalf("MoveQueueRows(%v, %d) reported a change", tt.rows, tt.to)
			}
		})
	}

	after, at := p.QueueView()
	if !slices.Equal(queueIDs(after), queueIDs(before)) || at != beforeAt {
		t.Fatalf("invalid moves changed the queue: %v at %d", queueIDs(after), at)
	}
}

func TestRemoveQueueRowRemovesOnlyUpcomingTracks(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v0"}, {ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}, {ID: "v5"}}, 2)

	if !p.RemoveQueueRow(3, "v3") {
		t.Fatal("removing an upcoming row was refused")
	}
	view, at := p.QueueView()
	want := []string{"v0", "v1", "v2", "v4", "v5"}
	if got := queueIDs(view); !slices.Equal(got, want) || at != 2 {
		t.Fatalf("queue = %v at %d, want %v at 2", got, at, want)
	}
	if cur := p.Current(); cur == nil || cur.ID != "v2" {
		t.Fatalf("current = %+v, want v2", cur)
	}

	p.Append(ytmusic.Track{ID: "v6"})
	view, _ = p.QueueView()
	want = []string{"v0", "v1", "v2", "v4", "v5", "v6"}
	if got := queueIDs(view); !slices.Equal(got, want) {
		t.Fatalf("queue after append = %v, want %v", got, want)
	}
	p.Next()
	if cur := p.Current(); cur == nil || cur.ID != "v4" {
		t.Fatalf("next after the removal = %+v, want v4", cur)
	}
}

func TestRemoveQueueRowRejectsCurrentAndHistory(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v0"}, {ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}}, 2)
	before, beforeAt := p.QueueView()

	for _, row := range []int{-1, 0, 1, 2, 5} {
		if p.RemoveQueueRow(row, "v3") {
			t.Fatalf("RemoveQueueRow(%d) reported a removal", row)
		}
	}
	after, at := p.QueueView()
	if !slices.Equal(queueIDs(after), queueIDs(before)) || at != beforeAt {
		t.Fatalf("refused removals changed the queue: %v at %d", queueIDs(after), at)
	}
}

func TestRemoveQueueRowRemovesTheSongWhenRowsMoved(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v0"}, {ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}, {ID: "v5"}}, 2)

	if !p.RemoveQueueRow(3, "v3") {
		t.Fatal("removing v3 was refused")
	}
	// v4 moved up to row 3, but the menu still holds the row it was opened at.
	if !p.RemoveQueueRow(4, "v4") {
		t.Fatal("removing v4 by its ID was refused")
	}
	view, at := p.QueueView()
	want := []string{"v0", "v1", "v2", "v5"}
	if got := queueIDs(view); !slices.Equal(got, want) || at != 2 {
		t.Fatalf("queue = %v at %d, want %v at 2", got, at, want)
	}
	if p.RemoveQueueRow(3, "v4") {
		t.Fatal("removing v4 again reported a removal")
	}
}

func TestRemoveQueueRowKeepsShuffledOrderAndSession(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v0"}, {ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}, {ID: "v5"}}, 2)
	p.SetShuffle(true)
	view, at := p.QueueView()
	if len(view) != 6 {
		t.Fatalf("queue = %v, want 6 tracks", queueIDs(view))
	}
	for len(view) > at+1 {
		last := len(view) - 1
		removed, current := view[last].ID, view[at].ID
		if !p.RemoveQueueRow(last, removed) {
			t.Fatalf("removing upcoming row %d was refused", last)
		}
		next, nextAt := p.QueueView()
		if len(next) != len(view)-1 || nextAt != at {
			t.Fatalf("queue = %v at %d, want %d tracks at %d", queueIDs(next), nextAt, len(view)-1, at)
		}
		if next[at].ID != current {
			t.Fatalf("current = %q, want %q", next[at].ID, current)
		}
		if cur := p.Current(); cur == nil || cur.ID != current {
			t.Fatalf("playing = %+v, want %q", cur, current)
		}
		for _, tr := range next {
			if tr.ID == removed {
				t.Fatalf("removed %q is still queued: %v", removed, queueIDs(next))
			}
		}
		view = next
	}
	if len(view) != at+1 {
		t.Fatalf("queue = %v at %d, want only history and the current track", queueIDs(view), at)
	}

	session, ok := p.Session()
	if !ok {
		t.Fatal("expected a session")
	}
	p2 := newTestPlayer(t)
	p2.Restore(session)
	restored, restoredAt := p2.QueueView()
	if !slices.Equal(queueIDs(restored), queueIDs(view)) || restoredAt != at {
		t.Fatalf("restored queue = %v at %d, want %v at %d", queueIDs(restored), restoredAt, queueIDs(view), at)
	}
}

func TestPlayerSessionKeepsMovedQueueOrder(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "v0"}, {ID: "v1"}, {ID: "v2"}, {ID: "v3"}, {ID: "v4"}, {ID: "v5"}}, 2)
	p.SetShuffle(true)
	before, at := p.QueueView()
	last := len(before) - 1
	moved := before[last].ID
	if !p.MoveQueueRows([]int{last}, at+1) {
		t.Fatal("moving the last row in shuffle order was refused")
	}
	after, afterAt := p.QueueView()
	ids := queueIDs(after)
	if afterAt != at || len(ids) != len(before) || ids[at+1] != moved {
		t.Fatalf("shuffled queue after move = %v at %d, want %q at %d", ids, afterAt, moved, at+1)
	}

	session, ok := p.Session()
	if !ok {
		t.Fatal("expected a session")
	}
	p2 := newTestPlayer(t)
	p2.Restore(session)
	restored, restoredAt := p2.QueueView()
	if !slices.Equal(queueIDs(restored), ids) || restoredAt != at {
		t.Fatalf("restored queue = %v at %d, want %v at %d", queueIDs(restored), restoredAt, ids, at)
	}
	if cur, want := p2.Current(), p.Current(); cur == nil || want == nil || cur.ID != want.ID {
		t.Fatalf("restored current = %+v, want %+v", cur, want)
	}
}

func TestPlayerFillsResolvedDuration(t *testing.T) {
	p := newTestPlayer(t)
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return &ytmusic.StreamInfo{VideoID: track.ID, Format: "mp4", DirectURL: "http://127.0.0.1:1/none", DurationMs: 269000}, nil
	}
	p.SetQueue([]ytmusic.Track{{ID: "v1", Title: "Song"}}, 0)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if p.Duration() == 269*time.Second {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected resolved duration on current track, got %v", p.Duration())
}

func TestPlayerReportsResolvedDuration(t *testing.T) {
	p := newTestPlayer(t)
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return &ytmusic.StreamInfo{VideoID: track.ID, Format: "mp4", DirectURL: "http://127.0.0.1:1/none", DurationMs: 269000}, nil
	}
	got := make(chan int64, 1)
	p.DurationResolved = func(id string, durationMs int64) {
		got <- durationMs
	}

	p.SetQueue([]ytmusic.Track{{ID: "v1", Title: "Song"}}, 0)

	select {
	case ms := <-got:
		if ms != 269000 {
			t.Fatalf("resolved duration = %d, want 269000", ms)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("player did not report its resolved duration")
	}
}

// TestCachedTrackSkipsResolve: a track whose download finished plays from the
// file on disk without asking YouTube to resolve a stream first. That round
// trip, not decoding, is what stood between a click and the sound.
func TestCachedTrackSkipsResolve(t *testing.T) {
	p := newTestPlayer(t)
	data := buildSyntheticDashMP4(t, 1.0, 0)
	if err := os.WriteFile(p.Cache.Path("cached", "mp4"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	var resolved atomic.Int32
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		resolved.Add(1)
		return nil, errors.New("a cached track should not be resolved")
	}
	p.SetQueue([]ytmusic.Track{{ID: "cached", Title: "Song", DurationMs: 1000}}, 0)

	deadline := time.Now().Add(2 * time.Second)
	for !p.Playing() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !p.Playing() {
		t.Fatal("a cached track did not start playing")
	}
	if got := resolved.Load(); got != 0 {
		t.Fatalf("resolver called %d times for a cached track, want 0", got)
	}
	if info := p.StreamInfo(); info == nil || info.LocalPath == "" {
		t.Fatalf("stream info = %+v, want the cached file picked", info)
	}
}

// TestBrokenCachedTrackFallsBackToResolve: a cached file that no longer opens
// is dropped and the track resolved, rather than failing playback.
func TestBrokenCachedTrackFallsBackToResolve(t *testing.T) {
	p := newTestPlayer(t)
	path := p.Cache.Path("broken", "mp4")
	if err := os.WriteFile(path, []byte("not an mp4"), 0o600); err != nil {
		t.Fatal(err)
	}
	var resolved atomic.Int32
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		resolved.Add(1)
		return nil, errors.New("no network in this test")
	}
	p.SetQueue([]ytmusic.Track{{ID: "broken", Title: "Song", DurationMs: 1000}}, 0)

	deadline := time.Now().Add(2 * time.Second)
	for resolved.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if resolved.Load() == 0 {
		t.Fatal("a cached file that does not decode was not handed to the resolver")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stat of the broken cache file = %v, want it removed", err)
	}
}

func TestSetQueueCopiesTracks(t *testing.T) {
	p := newTestPlayer(t)
	tracks := []ytmusic.Track{{ID: "v1", Title: "Original", DurationMs: 180000}}
	p.SetQueue(tracks, 0)
	tracks[0].Title = "Changed"

	if got := p.Queue()[0].Title; got != "Original" {
		t.Fatalf("queue shares caller slice: title = %q", got)
	}
}

// A track YouTube will not serve here — a region lock, a removal — is skipped
// so the queue plays on, while a stream that merely failed to load stops at
// its track for a retry.
func TestUnavailableTrackIsSkipped(t *testing.T) {
	p := newTestPlayer(t)
	asked := make(chan string, 8)
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		asked <- track.ID
		if track.ID == "v1" {
			return nil, fmt.Errorf("tv player: %w", ytmusic.ErrUnavailable)
		}
		return nil, errors.New("network is down")
	}
	errored := make(chan string, 8)
	p.Error = func(id string, err error) { errored <- id }

	p.SetQueue([]ytmusic.Track{{ID: "v1", Title: "Gone"}, {ID: "v2", Title: "Here"}}, 0)

	for want := range 2 {
		select {
		case id := <-errored:
			if want == 0 && id != "v1" {
				t.Fatalf("first failure = %q, want v1", id)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("track %d never reported its failure", want+1)
		}
	}
	if cur := p.Current(); cur == nil || cur.ID != "v2" {
		t.Fatalf("current = %+v, want v2: the unavailable track was not skipped", cur)
	}
	if got := p.Playing() || p.Loading(); got {
		t.Fatalf("playing=%v loading=%v, want playback stopped on the failed v2", p.Playing(), p.Loading())
	}

	var ids []string
	for len(asked) > 0 {
		ids = append(ids, <-asked)
	}
	if want := []string{"v1", "v2"}; !slices.Equal(ids, want) {
		t.Fatalf("resolved %v, want %v: the plain failure must not skip", ids, want)
	}
}

// A queue where every track is unavailable stops after trying each one, even
// with repeat all: it must not spin through them for ever.
func TestQueueOfUnavailableTracksStops(t *testing.T) {
	p := newTestPlayer(t)
	var attempts atomic.Int32
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		attempts.Add(1)
		return nil, ytmusic.ErrUnavailable
	}
	failed := make(chan string, 8)
	p.Error = func(id string, err error) { failed <- id }
	p.SetRepeat(RepeatAll)

	p.SetQueue([]ytmusic.Track{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}}, 0)

	for want := range 3 {
		select {
		case <-failed:
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d of 3 tracks were tried", want)
		}
	}
	// A fourth attempt would mean the queue wrapped around again.
	select {
	case <-failed:
		t.Fatal("the player went through the unavailable queue again")
	case <-time.After(200 * time.Millisecond):
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("resolved %d times, want 3", got)
	}
	if cur := p.Current(); cur == nil || cur.ID != "v3" {
		t.Fatalf("current = %+v, want the last track", cur)
	}
	if p.Active() {
		t.Fatal("playback should be stopped once every track failed")
	}
}

// TestResolveSeesTheTrackKind checks that the resolver gets the entry the
// player plays, so a podcast episode resolves from its show's feed instead
// of failing over every other client first.
func TestResolveSeesTheTrackKind(t *testing.T) {
	p := newTestPlayer(t)
	asked := make(chan ytmusic.Track, 1)
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		asked <- track
		return nil, errors.New("test stop")
	}
	p.SetQueue([]ytmusic.Track{{ID: "ep", Title: "Episode", Podcast: true}}, 0)

	select {
	case track := <-asked:
		if track.ID != "ep" || !track.Podcast {
			t.Fatalf("resolved %+v, want the podcast episode", track)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the resolver did not see the track")
	}
}

func TestUnsupportedCodecTrackIsSkipped(t *testing.T) {
	p := newTestPlayer(t)
	asked := make(chan string, 8)
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		asked <- track.ID
		if track.ID == "he-aac" {
			return nil, fmt.Errorf("podcast: %w", ytmusic.ErrUnsupportedCodec)
		}
		return nil, errors.New("stop at next")
	}
	errored := make(chan string, 8)
	p.Error = func(id string, err error) { errored <- id }

	p.SetQueue([]ytmusic.Track{
		{ID: "he-aac", Title: "HE-AAC Episode", Podcast: true},
		{ID: "next-ep", Title: "Next Episode", Podcast: true},
	}, 0)

	for want := range 2 {
		select {
		case id := <-errored:
			if want == 0 && id != "he-aac" {
				t.Fatalf("first error = %q, want he-aac", id)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("track %d never reported error", want+1)
		}
	}
	if cur := p.Current(); cur == nil || cur.ID != "next-ep" {
		t.Fatalf("current = %+v, want next-ep", cur)
	}
}

// TestUpdateTracksKeepsThePlayingTrackInStep: replacing the queue replaces the
// copy Current shows, so a replaced upload is not played or shown by its old
// id.
func TestUpdateTracksKeepsThePlayingTrackInStep(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{
		{ID: "dead", Title: "粉红色的回忆"},
		{ID: "b", Title: "B"},
	}, 0)
	p.UpdateTracks([]ytmusic.Track{
		{ID: "live", Title: "粉红色的回忆"},
		{ID: "b", Title: "B"},
	})
	cur := p.Current()
	if cur == nil || cur.ID != "live" {
		t.Fatalf("current = %+v, want the queue's live id", cur)
	}
}

// TestSeekClampsANegativePosition: a seek before the start plays from it.
func TestSeekClampsANegativePosition(t *testing.T) {
	p := newTestPlayer(t)
	p.SetQueue([]ytmusic.Track{{ID: "a", Title: "A"}}, 0)
	p.Seek(-5 * time.Second)
	if got := p.Position(); got < 0 {
		t.Fatalf("position = %v after a negative seek", got)
	}
}

// TestStreamBrokenMidTrackIsReported: a stream that stops before its track
// ends is reported, not taken for the end of the song and skipped quietly.
func TestStreamBrokenMidTrackIsReported(t *testing.T) {
	data := silentHeadMP3(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data[:len(data)/2])
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(srv.Close)

	p := newTestPlayer(t)
	p.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return &ytmusic.StreamInfo{VideoID: track.ID, Format: "mp3", DirectURL: srv.URL, DurationMs: track.DurationMs}, nil
	}
	reported := make(chan error, 1)
	p.Error = func(id string, err error) { reported <- err }

	p.SetQueue([]ytmusic.Track{{ID: "t1", Title: "Song", DurationMs: 3000}}, 0)
	p.Play()

	select {
	case err := <-reported:
		if err == nil {
			t.Fatal("reported a nil error")
		}
	case <-time.After(6 * time.Second):
		t.Fatal("the stream broke and nothing said so")
	}
}
