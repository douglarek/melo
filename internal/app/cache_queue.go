package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/player"
	"github.com/douglarek/melo/internal/ytmusic"
)

// cacheWorkers is how many songs are cached at once. The rest wait their
// turn, and their rows say so.
const cacheWorkers = 4

// cacheQueueFile is the cache queue as it survives a quit. It names the
// waiting and the downloading tracks, so the next launch can offer to pick
// the work up again.
type cacheQueueFile struct {
	Tracks []ytmusic.Track `json:"tracks"`
}

// cacheJob is one song on its way into the cache.
type cacheJob struct {
	track    ytmusic.Track
	cancel   context.CancelFunc
	canceled bool
}

// cacheState is what the cache says about one track, as the song rows show
// it.
type cacheState uint8

const (
	cacheAbsent cacheState = iota
	cacheWaiting
	cacheCaching
	cacheCached
)

var (
	// resolveCacheStream and downloadToCache are the seams a test stubs.
	resolveCacheStream = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return ytmusic.DefaultClient.ResolveStream(ctx, track)
	}
	downloadToCache = player.DownloadToFile
	// playlistTracksPage reads one page of a playlist by its continuation.
	playlistTracksPage = func(ctx context.Context, token string) ([]ytmusic.Track, string, error) {
		return ytmusic.DefaultClient.PlaylistTracks(ctx, token)
	}
)

// cacheStateOf reports what the cache is doing with a track. A file already
// on disk wins over a queued job: the queue skips it when its turn comes.
func (a *app) cacheStateOf(id string) cacheState {
	if id == "" {
		return cacheAbsent
	}
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	switch {
	case a.cacheActive[id] != nil:
		return cacheCaching
	case a.pl != nil && a.pl.Cache.HasAudio(id):
		return cacheCached
	case a.cacheQueued[id]:
		return cacheWaiting
	}
	return cacheAbsent
}

// cacheBadgeStateOf reports a track's cache state for song-row badges without
// issuing os.Stat per row. It keeps a snapshot of cached .mp4 IDs refreshed
// once per cacheSig or Cache.AudioGen change.
func (a *app) cacheBadgeStateOf(id string, sig uint64) cacheState {
	if id == "" {
		return cacheAbsent
	}
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	if a.cacheActive[id] != nil {
		return cacheCaching
	}
	if a.pl != nil && a.pl.Cache != nil {
		gen := a.pl.Cache.AudioGen()
		if a.cacheAudioSet == nil || a.cacheAudioSig != sig || a.cacheAudioGen != gen {
			a.cacheAudioSet = a.pl.Cache.CachedAudioIDs()
			a.cacheAudioSig = sig
			a.cacheAudioGen = gen
		}
		if _, ok := a.cacheAudioSet[id]; ok {
			return cacheCached
		}
	}
	if a.cacheQueued[id] {
		return cacheWaiting
	}
	return cacheAbsent
}

// cacheTracks adds tracks to the cache queue, skipping the ones already
// cached, already queued or downloading. It returns how many were added.
func (a *app) cacheTracks(tracks []ytmusic.Track) int {
	if a.pl == nil || a.pl.Cache == nil || a.pl.Cache.Limit() == 0 {
		a.notice = locales.CacheUnavailable()
		a.touch()
		return 0
	}
	a.cacheMu.Lock()
	added := 0
	for _, t := range tracks {
		if t.ID == "" || a.cacheQueued[t.ID] || a.cacheActive[t.ID] != nil {
			continue
		}
		if a.pl.Cache.HasAudio(t.ID) {
			continue
		}
		a.cacheWait = append(a.cacheWait, t)
		a.cacheQueued[t.ID] = true
		added++
	}
	a.cacheMu.Unlock()
	if added > 0 {
		a.cachePump()
		a.saveCacheQueue()
		a.cacheChanged()
	}
	return added
}

// cachePump starts the next waiting songs, up to cacheWorkers at once. A
// track whose audio arrived meanwhile is dropped rather than downloaded
// again.
func (a *app) cachePump() {
	for {
		a.cacheMu.Lock()
		if a.cacheRunning >= cacheWorkers || len(a.cacheWait) == 0 {
			a.cacheMu.Unlock()
			return
		}
		track := a.cacheWait[0]
		a.cacheWait = slices.Delete(a.cacheWait, 0, 1)
		delete(a.cacheQueued, track.ID)
		if a.pl != nil && a.pl.Cache.HasAudio(track.ID) {
			a.cacheMu.Unlock()
			continue
		}
		parent := a.ctx
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithCancel(parent)
		a.cacheActive[track.ID] = &cacheJob{track: track, cancel: cancel}
		a.cacheRunning++
		a.cacheMu.Unlock()
		go a.cacheDownload(ctx, track)
	}
}

func (a *app) cacheDownload(ctx context.Context, track ytmusic.Track) {
	err := a.fetchToCache(ctx, track)
	a.postQuiet(func() {
		a.cacheJobDone(track, err)
	})
}

// fetchToCache resolves the track's audio and downloads it into the cache.
// Only a direct MP4 stream can be cached: it is the one the player opens
// from disk without asking YouTube again.
func (a *app) fetchToCache(ctx context.Context, track ytmusic.Track) error {
	if a.pl == nil || a.pl.Cache == nil {
		return errors.New("no cache")
	}
	if a.pl.Cache.HasAudio(track.ID) {
		return nil
	}
	info, err := resolveCacheStream(ctx, track)
	if err != nil {
		return err
	}
	if info == nil || info.Format != "mp4" || info.DirectURL == "" {
		return errors.New("audio is not a direct AAC stream")
	}
	path := a.pl.Cache.Path(track.ID, "mp4")
	// A streaming download of the same track may be writing a file reached
	// through its own .part name; DownloadToFile uses a distinct temporary
	// name, so the two never write into one file.
	return downloadToCache(ctx, info.DirectURL, path, info.ContentLength, nil)
}

// cacheJobDone records a finished download. It runs on the window's thread.
func (a *app) cacheJobDone(track ytmusic.Track, err error) {
	a.cacheMu.Lock()
	job := a.cacheActive[track.ID]
	if job == nil {
		a.cacheMu.Unlock()
		return
	}
	canceled := job.canceled
	delete(a.cacheActive, track.ID)
	a.cacheRunning--
	a.cacheMu.Unlock()

	if !canceled && errors.Is(err, context.Canceled) && a.ctx != nil && a.ctx.Err() != nil {
		// The app is quitting. The queue file written before the quit still
		// names this work, so the next launch can offer to continue it.
		return
	}

	switch {
	case canceled:
		// The song may have finished between the cancel and this coming
		// back: a canceled song leaves nothing behind.
		if a.pl != nil {
			a.pl.Cache.RemoveAudio(track.ID)
		}
	case err != nil:
		if !errors.Is(err, context.Canceled) {
			slog.Debug("cache track failed", "track", track.ID, "error", err)
			a.notice = fmt.Sprintf(locales.CacheFailed(), track.Title)
			a.touch()
		}
	}
	a.cachePump()
	a.saveCacheQueue()
	a.cacheChanged()
	if !canceled && err == nil && a.cacheIdle() {
		a.notice = locales.CacheFinished()
		a.touch()
	}
}

func (a *app) cacheIdle() bool {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	return a.cacheRunning == 0 && len(a.cacheWait) == 0
}

// uncacheTrack stops a track's job if it has one, drops it from the queue
// and removes its audio. Both the menu and a canceled job use it.
func (a *app) uncacheTrack(id string) {
	a.cacheMu.Lock()
	if job := a.cacheActive[id]; job != nil {
		job.canceled = true
		job.cancel()
	}
	if a.cacheQueued[id] {
		if i := slices.IndexFunc(a.cacheWait, func(t ytmusic.Track) bool { return t.ID == id }); i >= 0 {
			a.cacheWait = slices.Delete(a.cacheWait, i, i+1)
		}
		delete(a.cacheQueued, id)
	}
	a.cacheMu.Unlock()

	if a.pl != nil {
		a.pl.Cache.RemoveAudio(id)
	}
	a.saveCacheQueue()
	a.cacheChanged()
	a.touch()
}

// saveCacheQueue writes the waiting and downloading tracks to the user's
// data so the next launch can ask whether to continue. With nothing left it
// removes the file instead.
func (a *app) saveCacheQueue() {
	a.cacheSaveMu.Lock()
	defer a.cacheSaveMu.Unlock()

	a.cacheMu.Lock()
	tracks := slices.Clone(a.cacheWait)
	for _, job := range a.cacheActive {
		// A canceled job is leaving; it must not ask to be resumed.
		if !job.canceled {
			tracks = append(tracks, job.track)
		}
	}
	a.cacheMu.Unlock()

	path, err := userDataFile("cache_queue.json")
	if err != nil {
		return
	}
	if len(tracks) == 0 {
		_ = os.Remove(path)
		return
	}
	data, err := json.Marshal(cacheQueueFile{Tracks: tracks})
	if err != nil {
		return
	}
	_ = writeFileAtomic(path, data)
}

// restoreCacheQueue reads a queue an earlier run did not finish and asks
// whether to continue it. Tracks whose audio is now cached are dropped.
func (a *app) restoreCacheQueue() {
	path, err := userDataFile("cache_queue.json")
	if err != nil {
		return
	}
	if a.pl == nil || a.pl.Cache == nil || a.pl.Cache.Limit() == 0 {
		_ = os.Remove(path)
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var file cacheQueueFile
	if err := json.Unmarshal(data, &file); err != nil {
		_ = os.Remove(path)
		return
	}
	var pending []ytmusic.Track
	seen := map[string]bool{}
	for _, t := range file.Tracks {
		if t.ID == "" || seen[t.ID] {
			continue
		}
		seen[t.ID] = true
		if a.pl != nil && a.pl.Cache.HasAudio(t.ID) {
			continue
		}
		pending = append(pending, t)
	}
	if len(pending) == 0 {
		_ = os.Remove(path)
		return
	}
	a.cacheMu.Lock()
	a.cacheWait = append(a.cacheWait, pending...)
	if a.cacheQueued == nil {
		a.cacheQueued = map[string]bool{}
	}
	for _, t := range pending {
		a.cacheQueued[t.ID] = true
	}
	a.cacheMu.Unlock()
	a.cacheResume = true
	// The window may already have built once before this queue was read.
	a.touch()
}

// acceptCacheResume starts the queue the prompt offered to continue.
func (a *app) acceptCacheResume() {
	a.cacheResume = false
	a.cachePump()
	a.saveCacheQueue()
	a.cacheChanged()
	a.touch()
}

// declineCacheResume drops the queue the prompt asked about, and with it the
// unfinished files of its tracks.
func (a *app) declineCacheResume() {
	a.cacheResume = false
	a.cacheMu.Lock()
	tracks := a.cacheWait
	a.cacheWait = nil
	for _, t := range tracks {
		delete(a.cacheQueued, t.ID)
	}
	a.cacheMu.Unlock()
	for _, t := range tracks {
		if a.pl != nil {
			a.pl.Cache.RemoveAudio(t.ID)
		}
	}
	a.saveCacheQueue()
	a.cacheChanged()
	a.touch()
}

// cancelCacheQueue stops the jobs of the queue and drops what waits in it,
// as when caching is turned off or the cache is cleared. A job that has
// already started takes a moment to wind down; it leaves no file behind.
func (a *app) cancelCacheQueue() {
	a.cacheMu.Lock()
	for _, job := range a.cacheActive {
		job.canceled = true
		job.cancel()
	}
	a.cacheWait = nil
	clear(a.cacheQueued)
	a.cacheResume = false
	a.cacheMu.Unlock()
	a.saveCacheQueue()
	a.cacheChanged()
	a.touch()
}

// cacheChanged tells every song row the cache state moved, and updates the
// system notification that names the songs being cached.
func (a *app) cacheChanged() {
	a.cacheMu.Lock()
	a.cacheAudioSet = nil
	a.cacheMu.Unlock()
	if a.cacheSig != nil {
		a.cacheSig.Update(func(n uint64) uint64 { return n + 1 })
	}
	a.syncCacheNotification()
}

// cacheNotificationText is what the system notification says about the
// caching work: the songs now downloading, and how many wait behind them.
func (a *app) cacheNotificationText() (title, body string) {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	total := a.cacheRunning + len(a.cacheWait)
	if total == 0 {
		return "", ""
	}
	names := make([]string, 0, len(a.cacheActive))
	for _, job := range a.cacheActive {
		names = append(names, job.track.Title)
	}
	slices.Sort(names)
	title = fmt.Sprintf(locales.CacheNotifyTitle(), total)
	if len(names) == 0 {
		body = fmt.Sprintf(locales.CacheNotifyWaiting(), len(a.cacheWait))
		return title, body
	}
	body = strings.Join(names, "、")
	if len(a.cacheWait) > 0 {
		body += "；" + fmt.Sprintf(locales.CacheNotifyWaiting(), len(a.cacheWait))
	}
	return title, body
}

// syncCacheNotification shows one notification for the caching session,
// replacing it as the songs move through the queue, and removes it when
// nothing is left. It runs on the window's thread.
func (a *app) syncCacheNotification() {
	if a.win == nil {
		// Nothing the system can show from here, as in a UI test.
		return
	}
	title, body := a.cacheNotificationText()
	if title == "" {
		if a.cacheNote != nil {
			note := a.cacheNote
			a.cacheNote = nil
			a.cacheNoteKey = ""
			go note.Close()
		}
		return
	}
	key := title + "\x00" + body
	if key == a.cacheNoteKey {
		return
	}
	a.cacheNoteKey = key
	note := mygo.NewNotification(mygo.NotificationOptions{
		ID:     "melo-cache",
		Title:  title,
		Body:   body,
		Silent: true,
	})
	a.cacheNote = note
	go func() {
		_ = note.Show()
	}()
}

// refreshCacheMarks repaints the cache marks, for audio that a playback
// download finished behind the queue's back.
func (a *app) refreshCacheMarks() {
	a.cacheMu.Lock()
	a.cacheAudioSet = nil
	a.cacheMu.Unlock()
	if a.cacheSig != nil {
		a.cacheSig.Update(func(n uint64) uint64 { return n + 1 })
	}
}

// fetchAllPlaylistTracks reads every page of a playlist, for caching it
// whole from a card or the sidebar that may know only its first page.
func fetchAllPlaylistTracks(ctx context.Context, id string) ([]ytmusic.Track, error) {
	var pl *ytmusic.Playlist
	var err error
	if isLikedPlaylistID(id) {
		pl, err = browseLikedPlaylist(ctx)
	} else {
		pl, err = browsePlaylistCard(ctx, id)
	}
	if err != nil {
		return nil, err
	}
	if pl == nil {
		return nil, errors.New("no playlist")
	}
	var tracks []ytmusic.Track
	seen := map[string]bool{}
	add := func(ts []ytmusic.Track) {
		for _, t := range ts {
			if t.ID == "" || seen[t.ID] {
				continue
			}
			seen[t.ID] = true
			tracks = append(tracks, t)
		}
	}
	add(pl.Tracks)
	seenTokens := map[string]bool{}
	for token := pl.Continuation; token != "" && !seenTokens[token]; {
		seenTokens[token] = true
		more, next, err := playlistTracksPage(ctx, token)
		if err != nil {
			return nil, err
		}
		add(more)
		token = next
	}
	return tracks, nil
}

// cachePlaylistByID queues every song of a playlist. The fetching runs in
// the background; the page the user tapped may not even be open.
func (a *app) cachePlaylistByID(id string) {
	if a.pl == nil || a.pl.Cache == nil || a.pl.Cache.Limit() == 0 {
		a.notice = locales.CacheUnavailable()
		a.touch()
		return
	}
	gen, acctCtx := a.currentAccount()
	go func() {
		ctx, cancel := context.WithTimeout(acctCtx, 5*time.Minute)
		defer cancel()
		tracks, err := fetchAllPlaylistTracks(ctx, id)
		a.post(func() {
			if !a.isAccountCurrent(gen) {
				return
			}
			if err != nil {
				a.notice = locales.CouldNotLoadPlaylist()
				return
			}
			a.cacheTracksWithNotice(tracks)
		})
	}()
}

// cacheAlbumByID queues every song of an album.
func (a *app) cacheAlbumByID(id string) {
	if a.pl == nil || a.pl.Cache == nil || a.pl.Cache.Limit() == 0 {
		a.notice = locales.CacheUnavailable()
		a.touch()
		return
	}
	gen, acctCtx := a.currentAccount()
	go func() {
		ctx, cancel := context.WithTimeout(acctCtx, time.Minute)
		defer cancel()
		al, err := browseAlbumCard(ctx, id)
		a.post(func() {
			if !a.isAccountCurrent(gen) {
				return
			}
			if err != nil || al == nil {
				a.notice = locales.CouldNotLoadAlbum()
				return
			}
			a.cacheTracksWithNotice(al.Tracks)
		})
	}()
}

// cacheTracksWithNotice queues tracks and tells the user how many joined
// the queue, or that nothing needed to.
func (a *app) cacheTracksWithNotice(tracks []ytmusic.Track) {
	n := a.cacheTracks(tracks)
	if n > 0 {
		a.notice = fmt.Sprintf(locales.CacheQueuedNotice(), n)
	} else {
		a.notice = locales.CacheNothingToDo()
	}
	a.touch()
}
