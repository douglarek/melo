package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/player"
	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

// cachePostQueue stands in for the window's thread: the callbacks the cache
// workers post are run by the test, one at a time, as the window runs them.
type cachePostQueue struct {
	ch chan func()
}

func (q *cachePostQueue) post(fn func()) { q.ch <- fn }

func (q *cachePostQueue) drain() {
	for {
		select {
		case fn := <-q.ch:
			fn()
		default:
			return
		}
	}
}

// newCacheQueueApp makes an app whose cache queue can be driven from a test.
func newCacheQueueApp(t *testing.T, dataDir string) (*app, *cachePostQueue) {
	t.Helper()
	a := newTestAppAt(t, dataDir)
	ctx, cancel := context.WithCancel(context.Background())
	a.ctx, a.cancel = ctx, cancel
	a.pl.Cache = player.NewCache(filepath.Join(dataDir, "cache"), 1<<30)
	q := &cachePostQueue{ch: make(chan func(), 1024)}
	a.postFn = q.post
	t.Cleanup(cancel)
	return a, q
}

func stubCacheResolve(t *testing.T, fn func(context.Context, ytmusic.Track) (*ytmusic.StreamInfo, error)) {
	t.Helper()
	old := resolveCacheStream
	resolveCacheStream = fn
	t.Cleanup(func() { resolveCacheStream = old })
}

func stubCacheDownload(t *testing.T, fn func(context.Context, string, string, int64, func(int64)) error) {
	t.Helper()
	old := downloadToCache
	downloadToCache = fn
	t.Cleanup(func() { downloadToCache = old })
}

// waitCacheIdle drains what the workers posted until no work is left.
func waitCacheIdle(t *testing.T, a *app, q *cachePostQueue) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		q.drain()
		if a.cacheIdle() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("cache queue did not become idle")
}

func TestCacheRunsFourAtOnceAndWaitsTheRest(t *testing.T) {
	a, q := newCacheQueueApp(t, t.TempDir())
	stubCacheResolve(t, func(context.Context, ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return &ytmusic.StreamInfo{Format: "mp4", DirectURL: "https://example.test/audio"}, nil
	})
	started := make(chan string, 16)
	release := make(chan struct{}, 16)
	stubCacheDownload(t, func(ctx context.Context, _, dest string, _ int64, _ func(int64)) error {
		started <- strings.TrimSuffix(filepath.Base(dest), ".mp4")
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
		return os.WriteFile(dest, []byte("audio"), 0o600)
	})

	var tracks []ytmusic.Track
	for i := range 6 {
		tracks = append(tracks, ytmusic.Track{ID: "cache-" + string(rune('a'+i)), Title: "歌 " + string(rune('A'+i))})
	}
	if got := a.cacheTracks(tracks); got != 6 {
		t.Fatalf("cacheTracks added %d, want 6", got)
	}

	seen := map[string]bool{}
	timeout := time.After(2 * time.Second)
	for len(seen) < 4 {
		select {
		case id := <-started:
			seen[id] = true
		case <-timeout:
			t.Fatalf("only %d of 4 cache workers started", len(seen))
		}
	}
	select {
	case id := <-started:
		t.Fatalf("a fifth song %q started while four were downloading", id)
	case <-time.After(50 * time.Millisecond):
	}

	for i, tr := range tracks {
		want := cacheWaiting
		if i < 4 {
			want = cacheCaching
		}
		if got := a.cacheStateOf(tr.ID); got != want {
			t.Fatalf("state of %s = %v, want %v", tr.ID, got, want)
		}
	}
	title, body := a.cacheNotificationText()
	if !strings.Contains(title, "6") || !strings.Contains(body, "2") || !strings.Contains(body, "歌 A") {
		t.Fatalf("notification = %q / %q, want 6 songs with 2 waiting and their names", title, body)
	}

	release <- struct{}{}
	deadline := time.Now().Add(2 * time.Second)
	cached := 0
	for time.Now().Before(deadline) {
		q.drain()
		cached = 0
		for _, tr := range tracks {
			if a.cacheStateOf(tr.ID) == cacheCached {
				cached++
			}
		}
		if cached == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	// One finished, one of the waiting took its place: still four running.
	if got := a.cacheActiveCount(); got != 4 {
		t.Fatalf("running after one finished = %d, want 4", got)
	}
	if cached != 1 {
		t.Fatalf("cached after one finished = %d, want 1", cached)
	}

	a.cancel()
	waitCacheStopped(t, a, q)
}

// waitCacheStopped drains the callbacks of canceled jobs until no download
// is running any more. A shutdown leaves the waiting queue alone, as the
// app's quit does, so only running jobs count here.
func waitCacheStopped(t *testing.T, a *app, q *cachePostQueue) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		q.drain()
		if a.cacheActiveCount() == 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("canceled cache jobs did not stop")
}

// cacheActiveCount is read through the state query: the test owns no lock.
func (a *app) cacheActiveCount() int {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	return a.cacheRunning
}

func TestCacheQueueSurvivesRestartAndCanBeResumed(t *testing.T) {
	dataDir := t.TempDir()
	a1, q1 := newCacheQueueApp(t, dataDir)
	stubCacheResolve(t, func(context.Context, ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return &ytmusic.StreamInfo{Format: "mp4", DirectURL: "https://example.test/audio"}, nil
	})
	blocked := make(chan string, 4)
	stubCacheDownload(t, func(ctx context.Context, _, dest string, _ int64, _ func(int64)) error {
		blocked <- dest
		<-ctx.Done()
		return ctx.Err()
	})

	tracks := []ytmusic.Track{{ID: "cache-a", Title: "甲"}, {ID: "cache-b", Title: "乙"}}
	a1.cacheTracks(tracks)
	for range 2 {
		select {
		case <-blocked:
		case <-time.After(2 * time.Second):
			t.Fatal("the first run did not start downloading")
		}
	}
	queueFile := filepath.Join(dataDir, "cache_queue.json")
	if _, err := os.Stat(queueFile); err != nil {
		t.Fatalf("the queue was not saved: %v", err)
	}
	// Quit while both downloads are still running; the callbacks the
	// quitting window still runs must not clear the saved queue.
	a1.cancel()
	deadline := time.Now().Add(2 * time.Second)
	for a1.cacheActiveCount() > 0 && time.Now().Before(deadline) {
		q1.drain()
		time.Sleep(time.Millisecond)
	}
	if _, err := os.Stat(queueFile); err != nil {
		t.Fatalf("quitting dropped the saved queue: %v", err)
	}

	// A new run over the same data finds the queue and asks first.
	a2, q2 := newCacheQueueApp(t, dataDir)
	a2.restoreCacheQueue()
	if !a2.cacheResume {
		t.Fatal("a pending queue did not open the resume prompt")
	}
	for _, tr := range tracks {
		if got := a2.cacheStateOf(tr.ID); got != cacheWaiting {
			t.Fatalf("restored state of %s = %v, want waiting", tr.ID, got)
		}
	}
	if a2.cacheRunning != 0 {
		t.Fatal("the restored queue started before the user said to continue")
	}

	stubCacheDownload(t, func(ctx context.Context, _, dest string, _ int64, _ func(int64)) error {
		return os.WriteFile(dest, []byte("audio"), 0o600)
	})
	a2.acceptCacheResume()
	waitCacheIdle(t, a2, q2)
	for _, tr := range tracks {
		if got := a2.cacheStateOf(tr.ID); got != cacheCached {
			t.Fatalf("state after resuming %s = %v, want cached", tr.ID, got)
		}
	}
	if a2.cacheResume {
		t.Fatal("the resume prompt stayed after its queue finished")
	}
	if _, err := os.Stat(queueFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("finished queue file still there: %v", err)
	}
}

func TestCacheResumeCanBeDeclined(t *testing.T) {
	dataDir := t.TempDir()
	a, q := newCacheQueueApp(t, dataDir)
	stubCacheResolve(t, func(context.Context, ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return &ytmusic.StreamInfo{Format: "mp4", DirectURL: "https://example.test/audio"}, nil
	})
	blocked := make(chan struct{}, 4)
	stubCacheDownload(t, func(ctx context.Context, _, _ string, _ int64, _ func(int64)) error {
		blocked <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	})
	a.cacheTracks([]ytmusic.Track{{ID: "cache-x", Title: "丙"}})
	<-blocked
	a.cancel()
	q.drain()

	b, qb := newCacheQueueApp(t, dataDir)
	_ = qb
	b.restoreCacheQueue()
	if !b.cacheResume {
		t.Fatal("no resume prompt for the saved queue")
	}
	b.declineCacheResume()
	if b.cacheResume {
		t.Fatal("the prompt did not close")
	}
	if got := b.cacheStateOf("cache-x"); got != cacheAbsent {
		t.Fatalf("state after declining = %v, want absent", got)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "cache_queue.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the declined queue file is still there: %v", err)
	}
}

func TestSongAndPlaylistMenusOfferCaching(t *testing.T) {
	a := newTestApp(t)
	a.open(route{page: pagePlaylist, id: "pl1"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	row, ok := tt.Find("晴天")
	if !ok {
		t.Fatal("the song row was not found")
	}
	tt.RightClickAt(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	if menu := tt.Menu(); !slices.Contains(menu, locales.CacheSong()) {
		t.Fatalf("song menu = %v, want %q", menu, locales.CacheSong())
	}
	tt.Key(0, ui.KeyEscape)

	b := newTestApp(t)
	tt2 := ui.NewTester(b.view, 1200, 800)
	tt2.Frame()
	card, ok := tt2.Find("华语流行精选")
	if !ok {
		t.Fatal("the playlist card was not found")
	}
	tt2.RightClickAt(ui.Point{X: card.X + card.W/2, Y: card.Y + card.H/2})
	if menu := tt2.Menu(); !slices.Contains(menu, locales.CachePlaylist()) {
		t.Fatalf("playlist menu = %v, want %q", menu, locales.CachePlaylist())
	}
	tt2.Key(0, ui.KeyEscape)
}

// TestSongRowsShowTheCacheState: a song whose audio is on disk carries the
// cached mark; one the queue is holding says it waits.
func TestSongRowsShowTheCacheState(t *testing.T) {
	a := newTestApp(t)
	a.pl.Cache = player.NewCache(t.TempDir(), 1<<30)
	if err := os.WriteFile(a.pl.Cache.Path("track1", "mp4"), []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.cacheMu.Lock()
	a.cacheWait = []ytmusic.Track{{ID: "track2", Title: "七里香"}}
	a.cacheQueued = map[string]bool{"track2": true}
	a.cacheMu.Unlock()

	a.open(route{page: pagePlaylist, id: "pl1"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.AccessNamed(locales.Cached()); !ok {
		t.Fatalf("no %q mark on the cached song", locales.Cached())
	}
	if !tt.HasText(locales.CacheWaiting()) {
		t.Fatalf("no %q label on the waiting song", locales.CacheWaiting())
	}
	// The cache mark takes its own column after the like buttons, and
	// whether a row has one does not move the like button.
	like1, ok1 := tt.AccessNamed(locales.LikePrefix() + "晴天")
	like2, ok2 := tt.AccessNamed(locales.LikePrefix() + "七里香")
	like3, ok3 := tt.AccessNamed(locales.LikePrefix() + "搁浅")
	if !ok1 || !ok2 || !ok3 {
		t.Fatal("the like buttons of the rows were not found")
	}
	if like1.Bounds.X != like2.Bounds.X || like1.Bounds.X != like3.Bounds.X {
		t.Fatalf("like buttons are out of line: %v, %v, %v", like1.Bounds.X, like2.Bounds.X, like3.Bounds.X)
	}
	mark, ok := tt.AccessNamed(locales.Cached())
	if !ok {
		t.Fatalf("no %q mark to compare with the like column", locales.Cached())
	}
	if mark.Bounds.X < like1.Bounds.X+like1.Bounds.W {
		t.Fatalf("the cache mark at %v is not after the like column ending at %v", mark.Bounds, like1.Bounds.X+like1.Bounds.W)
	}
	row, ok := tt.Find("晴天")
	if !ok {
		t.Fatal("the cached song's row was not found")
	}
	tt.RightClickAt(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	if menu := tt.Menu(); !slices.Contains(menu, locales.UncacheSong()) {
		t.Fatalf("cached song menu = %v, want %q", menu, locales.UncacheSong())
	}
	tt.CloseMenu()
}

func TestUncacheStopsWaitingActiveAndCachedSongs(t *testing.T) {
	a, q := newCacheQueueApp(t, t.TempDir())
	stubCacheResolve(t, func(context.Context, ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return &ytmusic.StreamInfo{Format: "mp4", DirectURL: "https://example.test/audio"}, nil
	})
	started := make(chan struct{}, 8)
	stubCacheDownload(t, func(ctx context.Context, _, dest string, _ int64, _ func(int64)) error {
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	})

	if err := os.WriteFile(a.pl.Cache.Path("done", "mp4"), []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.uncacheTrack("done")
	if got := a.cacheStateOf("done"); got != cacheAbsent {
		t.Fatalf("state of the removed cached song = %v, want absent", got)
	}

	tracks := []ytmusic.Track{{ID: "q1"}, {ID: "q2"}, {ID: "q3"}, {ID: "q4"}, {ID: "q5"}}
	a.cacheTracks(tracks)
	for range 4 {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("four downloads did not start")
		}
	}
	if got := a.cacheStateOf("q5"); got != cacheWaiting {
		t.Fatalf("state of the waiting song = %v, want waiting", got)
	}
	a.uncacheTrack("q5")
	if got := a.cacheStateOf("q5"); got != cacheAbsent {
		t.Fatalf("state of the removed waiting song = %v, want absent", got)
	}

	a.uncacheTrack("q1")
	deadline := time.Now().Add(2 * time.Second)
	for a.cacheStateOf("q1") != cacheAbsent && time.Now().Before(deadline) {
		q.drain()
		time.Sleep(time.Millisecond)
	}
	if got := a.cacheStateOf("q1"); got != cacheAbsent {
		t.Fatalf("state of the canceled download = %v, want absent", got)
	}
	a.cancel()
	waitCacheIdle(t, a, q)
}

func TestCacheResumePromptContinuesFromTheButton(t *testing.T) {
	dataDir := t.TempDir()
	a, q := newCacheQueueApp(t, dataDir)
	stubCacheResolve(t, func(context.Context, ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return &ytmusic.StreamInfo{Format: "mp4", DirectURL: "https://example.test/audio"}, nil
	})
	stubCacheDownload(t, func(ctx context.Context, _, dest string, _ int64, _ func(int64)) error {
		return os.WriteFile(dest, []byte("audio"), 0o600)
	})

	file, err := json.Marshal(cacheQueueFile{Tracks: []ytmusic.Track{{ID: "cache-prompt", Title: "等待继续"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(filepath.Join(dataDir, "cache_queue.json"), file); err != nil {
		t.Fatal(err)
	}
	a.restoreCacheQueue()
	if !a.cacheResume {
		t.Fatal("a saved queue did not open the prompt")
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText(locales.CacheResumeTitle()) {
		t.Fatal("the resume prompt is not showing")
	}
	if !tt.HasText(fmt.Sprintf(locales.CacheResumeBody(), 1)) {
		t.Fatal("the resume prompt does not say how many songs wait")
	}
	if err := tt.Click(locales.CacheResumeContinue()); err != nil {
		t.Fatalf("click %q: %v", locales.CacheResumeContinue(), err)
	}
	waitCacheIdle(t, a, q)
	tt.Frame()
	if got := a.cacheStateOf("cache-prompt"); got != cacheCached {
		t.Fatalf("state after continuing = %v, want cached", got)
	}
	if tt.HasText(locales.CacheResumeTitle()) {
		t.Fatal("the resume prompt stayed after continuing")
	}
}
