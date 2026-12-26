package player

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/audio"

	"github.com/douglarek/melo/internal/ytmusic"
)

// RepeatMode sets queue repetition behavior.
type RepeatMode int

const (
	RepeatOff RepeatMode = iota
	RepeatAll
	RepeatOne
)

// Session saves the player's queue and state across application launches.
type Session struct {
	Queue    []ytmusic.Track `json:"queue"`
	At       int             `json:"at"`
	Order    []int           `json:"order,omitempty"`
	Position time.Duration   `json:"position"`
	Shuffle  bool            `json:"shuffle"`
	Repeat   RepeatMode      `json:"repeat"`
	Volume   float64         `json:"volume"`
	Radio    string          `json:"radio,omitempty"`
}

// Player drives music queueing and playback.
type Player struct {
	mu      sync.Mutex
	post    func(func())
	Changed func()
	// Progress reports a change that only moves the sound, as a seek or a
	// volume: nothing the layout shows has changed.
	Progress func()
	// DurationResolved reports a duration learned from the resolved stream
	// when the queue entry did not carry one.
	DurationResolved func(videoID string, durationMs int64)
	// Error reports a stream that could not be resolved, on the UI thread.
	Error   func(videoID string, err error)
	Cache   *Cache
	Resolve func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error)

	ctx     context.Context
	loadWG  sync.WaitGroup
	closed  bool
	queue   []ytmusic.Track
	order   []int
	at      int
	shuffle bool
	repeat  RepeatMode
	volume  float64
	ducked  bool

	// Radio feed
	radio    string
	feed     func(got func([]ytmusic.Track))
	feeding  bool
	radioGen int

	track    *ytmusic.Track
	out      *audio.Player
	stream   stream
	info     *ytmusic.StreamInfo
	fallback bool
	fade     fader
	loading  bool

	gen        int
	cancelLoad context.CancelFunc

	// Position tracking
	playStart   time.Time
	pauseOffset time.Duration
	resumeAt    time.Duration
	resumeID    string
	pendingPlay bool
	playing     bool

	// failStreak counts the tracks skipped in a row because YouTube would
	// not serve them, so a queue of them stops instead of spinning.
	failStreak int
}

// New returns a newly initialized Player.
func New(post func(func())) *Player {
	p := &Player{
		post:    post,
		ctx:     context.Background(),
		volume:  1.0,
		at:      -1,
		shuffle: false,
		repeat:  RepeatOff,
	}
	p.fade.setGain(p.volume)
	return p
}

// SetContext replaces the parent context for future loads.
func (p *Player) SetContext(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	p.mu.Lock()
	p.ctx = ctx
	p.mu.Unlock()
}

// CloseAsync stops playback and cancels active loads without waiting for
// background load goroutines to return. Call Wait after the UI loop exits.
func (p *Player) CloseAsync() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.pauseOffset = p.positionLocked()
	p.closed = true
	p.gen++
	p.loading = false
	p.playing = false
	p.pendingPlay = false
	p.feed = nil
	p.feeding = false
	p.radioGen++
	if p.cancelLoad != nil {
		p.cancelLoad()
		p.cancelLoad = nil
	}
	out := p.out
	st := p.stream
	p.out = nil
	p.stream = nil
	p.info = nil
	p.fade.attach(nil, 1)
	p.mu.Unlock()

	if st != nil {
		_ = st.Close()
	}
	if out != nil {
		out.Pause()
		out.Close()
	}
}

// Wait blocks until background stream load goroutines have finished.
func (p *Player) Wait() {
	p.loadWG.Wait()
}

// Close stops playback and waits for the current load to return.
func (p *Player) Close() error {
	p.CloseAsync()
	p.Wait()
	return nil
}

func (p *Player) changed() {
	if p.Changed != nil {
		p.Changed()
	}
}

// progress reports a change that only moves the sound.
func (p *Player) progress() {
	if p.Progress != nil {
		p.Progress()
	}
}

// Volume returns current output volume [0.0, 1.0].
func (p *Player) Volume() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.volume
}

// SetVolume sets the output volume level.
func (p *Player) SetVolume(v float64) {
	p.mu.Lock()
	p.volume = max(0, min(1, v))
	p.fade.setGain(p.gainLocked())
	p.mu.Unlock()
	p.progress()
}

// SetDucked temporarily lowers output volume (for transient audio focus loss
// such as navigation prompts) without changing the user's saved volume.
func (p *Player) SetDucked(ducked bool) {
	p.mu.Lock()
	if p.ducked == ducked {
		p.mu.Unlock()
		return
	}
	p.ducked = ducked
	p.fade.setGain(p.gainLocked())
	p.mu.Unlock()
}

func (p *Player) gainLocked() float64 {
	if p.ducked {
		return p.volume * 0.25
	}
	return p.volume
}

// Playing reports whether a track is actively playing.
func (p *Player) Playing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.playing
}

// Loading reports whether a track stream is currently loading.
func (p *Player) Loading() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.loading
}

// StreamFallback reports whether the current stream is a lower quality
// substitute for the preferred stream.
func (p *Player) StreamFallback() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fallback
}

// Current returns a snapshot of the current track.
func (p *Player) Current() *ytmusic.Track {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.track == nil {
		return nil
	}
	track := cloneTrack(*p.track)
	return &track
}

func cloneTrack(track ytmusic.Track) ytmusic.Track {
	track.Artists = slices.Clone(track.Artists)
	track.Thumbnails = slices.Clone(track.Thumbnails)
	return track
}

// Queue returns a copy of the current queue.
func (p *Player) Queue() []ytmusic.Track {
	p.mu.Lock()
	defer p.mu.Unlock()
	res := make([]ytmusic.Track, len(p.queue))
	copy(res, p.queue)
	return res
}

// QueueView returns the queue in playback order and the position of the
// current track in that order.
func (p *Player) QueueView() ([]ytmusic.Track, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	tracks := make([]ytmusic.Track, 0, len(p.order))
	for _, idx := range p.order {
		if idx >= 0 && idx < len(p.queue) {
			tracks = append(tracks, p.queue[idx])
		}
	}
	return tracks, p.at
}

// MoveQueueRows moves the upcoming rows at the given indexes of the playback
// order before index to, as a list's drag reorder does. Only rows after the
// current track move: history and the current track keep their places. A drop
// above the current track lands first in the upcoming part. It reports
// whether the order changed.
func (p *Player) MoveQueueRows(rows []int, to int) bool {
	p.mu.Lock()
	n := len(p.order)
	first := max(p.at+1, 0)
	if n == 0 || len(rows) == 0 || to < 0 || to > n {
		p.mu.Unlock()
		return false
	}
	if to < first {
		to = first
	}
	taken := make([]bool, n)
	for _, r := range rows {
		if r < first || r >= n || taken[r] {
			p.mu.Unlock()
			return false
		}
		taken[r] = true
	}
	moved := make([]int, 0, len(rows))
	rest := make([]int, 0, n)
	for i, idx := range p.order {
		if taken[i] {
			moved = append(moved, idx)
		} else {
			rest = append(rest, idx)
		}
	}
	at := to
	for _, r := range rows {
		if r < to {
			at--
		}
	}
	order := slices.Insert(rest, at, moved...)
	if slices.Equal(order, p.order) {
		p.mu.Unlock()
		return false
	}
	p.order = order
	p.mu.Unlock()
	p.changed()
	return true
}

// RemoveQueueRow removes the upcoming row at the given index of the playback
// order. When the row no longer holds the song with the given ID, as when a
// menu was left open while rows went, it removes the first upcoming copy of
// that song; an empty ID takes the row as it is. Only rows after the current
// track go: the current track and history keep their places. It reports
// whether a row was removed.
func (p *Player) RemoveQueueRow(row int, id string) bool {
	p.mu.Lock()
	first := max(p.at+1, 0)
	if row < first || row >= len(p.order) {
		p.mu.Unlock()
		return false
	}
	if id != "" && p.queue[p.order[row]].ID != id {
		row = -1
		for i := first; i < len(p.order); i++ {
			if p.queue[p.order[i]].ID == id {
				row = i
				break
			}
		}
		if row < 0 {
			p.mu.Unlock()
			return false
		}
	}
	entry := p.order[row]
	p.order = slices.Delete(p.order, row, row+1)
	p.queue = slices.Delete(p.queue, entry, entry+1)
	for i, idx := range p.order {
		if idx > entry {
			p.order[i] = idx - 1
		}
	}
	p.mu.Unlock()
	p.changed()
	return true
}

// PlayAt jumps to the track at index in the playback order.
func (p *Player) PlayAt(index int) {
	p.mu.Lock()
	if index < 0 || index >= len(p.order) {
		p.mu.Unlock()
		return
	}
	p.at = index
	p.mu.Unlock()
	p.playCurrent()
}

// At returns the current track index in queue.
func (p *Player) At() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.at < 0 || p.at >= len(p.order) {
		return -1
	}
	return p.order[p.at]
}

// Shuffle reports whether shuffle mode is enabled.
func (p *Player) Shuffle() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shuffle
}

func (p *Player) currentQueueIndexLocked() int {
	if p.at >= 0 && p.at < len(p.order) {
		return p.order[p.at]
	}
	return -1
}

// reorderLocked rebuilds the playback order, keeping current (a queue index)
// as the current item. When shuffle is enabled the current item stays first.
func (p *Player) reorderLocked(current int) {
	n := len(p.queue)
	p.order = make([]int, n)
	for i := range p.order {
		p.order[i] = i
	}
	if n == 0 {
		p.at = -1
		return
	}
	if current < 0 || current >= n {
		p.at = -1
		return
	}

	if p.shuffle && n > 1 {
		rand.Shuffle(n, func(i, j int) {
			p.order[i], p.order[j] = p.order[j], p.order[i]
		})
		for i, idx := range p.order {
			if idx == current {
				p.order[0], p.order[i] = p.order[i], p.order[0]
				break
			}
		}
	}
	for i, idx := range p.order {
		if idx == current {
			p.at = i
			return
		}
	}
	p.at = -1
}

// SetShuffle enables or disables queue shuffling.
func (p *Player) SetShuffle(s bool) {
	p.mu.Lock()
	if p.shuffle == s {
		p.mu.Unlock()
		return
	}
	current := p.currentQueueIndexLocked()
	p.shuffle = s
	p.reorderLocked(current)
	p.mu.Unlock()
	p.changed()
}

// Repeat returns the active repeat mode.
func (p *Player) Repeat() RepeatMode {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.repeat
}

// SetRepeat changes repeat mode.
func (p *Player) SetRepeat(r RepeatMode) {
	p.mu.Lock()
	p.repeat = r
	p.mu.Unlock()
	p.changed()
}

// ToggleRepeat cycles through RepeatOff, RepeatAll, RepeatOne.
func (p *Player) ToggleRepeat() {
	p.mu.Lock()
	p.repeat = (p.repeat + 1) % 3
	p.mu.Unlock()
	p.changed()
}

// SetQueue sets a new queue of tracks and immediately starts playback.
func (p *Player) SetQueue(tracks []ytmusic.Track, at int) {
	p.mu.Lock()
	if len(tracks) == 0 {
		p.stop()
		p.gen++
		p.queue = nil
		p.order = nil
		p.at = -1
		p.track = nil
		p.info = nil
		p.loading = false
		p.playing = false
		p.pendingPlay = false
		p.failStreak = 0
		p.feed = nil
		p.feeding = false
		p.radio = ""
		p.radioGen++
		p.mu.Unlock()
		p.changed()
		return
	}

	start := at
	if start < 0 || start >= len(tracks) {
		start = 0
	}
	p.queue = append([]ytmusic.Track(nil), tracks...)
	p.reorderLocked(start)
	p.failStreak = 0
	p.feed = nil
	p.feeding = false
	p.radio = ""
	p.radioGen++
	p.mu.Unlock()
	p.playCurrent()
}

// UpdateTracks replaces the queue's entries without moving the current
// track or stopping playback, for tracks a playlist has refreshed.
func (p *Player) UpdateTracks(tracks []ytmusic.Track) {
	p.mu.Lock()
	if len(tracks) != len(p.queue) {
		p.mu.Unlock()
		return
	}
	p.queue = append([]ytmusic.Track(nil), tracks...)
	// The queue is what plays from here, the current track included: keep the
	// copy the player shows in step with it.
	if p.track != nil && p.at >= 0 && p.at < len(p.order) {
		if i := p.order[p.at]; i >= 0 && i < len(p.queue) {
			track := p.queue[i]
			p.track = &track
		}
	}
	p.mu.Unlock()
	p.changed()
}

// PlayTrack sets a single track as queue and plays it.
func (p *Player) PlayTrack(track ytmusic.Track) {
	p.SetQueue([]ytmusic.Track{track}, 0)
}

// PlayNow plays a track at once, putting it after the current track in the
// playback order and leaving the rest of the queue intact. A track already in
// the queue (played or upcoming) is moved there rather than added twice; the
// track already playing merely continues. With no queue it plays the track as
// the queue, like PlayTrack.
func (p *Player) PlayNow(track ytmusic.Track) {
	p.mu.Lock()
	if len(p.queue) == 0 {
		p.mu.Unlock()
		p.SetQueue([]ytmusic.Track{track}, 0)
		return
	}

	currentIdx := p.currentQueueIndexLocked()
	currentIsTrack := currentIdx >= 0 && p.queue[currentIdx].ID == track.ID

	// Drop every existing copy of the track, except the one that is already
	// current. They are reused by inserting the single new entry below.
	remap := make([]int, len(p.queue))
	queue := make([]ytmusic.Track, 0, len(p.queue))
	for i, queued := range p.queue {
		if queued.ID == track.ID && !(currentIsTrack && i == currentIdx) {
			remap[i] = -1
			continue
		}
		remap[i] = len(queue)
		queue = append(queue, queued)
	}
	order := make([]int, 0, len(p.order))
	at := -1
	for pos, qi := range p.order {
		ni := remap[qi]
		if ni < 0 {
			continue
		}
		if pos == p.at {
			at = len(order)
		}
		order = append(order, ni)
	}
	p.queue, p.order, p.at = queue, order, at

	if currentIsTrack {
		p.mu.Unlock()
		p.Play()
		return
	}

	p.queue = append(p.queue, track)
	insertAt := 0
	if p.at >= 0 && p.at < len(p.order) {
		insertAt = p.at
		if p.track != nil {
			insertAt++
		}
	}
	p.order = slices.Insert(p.order, insertAt, len(p.queue)-1)
	p.at = insertAt
	p.mu.Unlock()
	p.playCurrent()
}

// Append adds tracks to the end of the queue.
func (p *Player) Append(tracks ...ytmusic.Track) {
	p.mu.Lock()
	start := len(p.queue)
	p.queue = append(p.queue, tracks...)
	for i := range tracks {
		p.order = append(p.order, start+i)
	}
	if p.at < 0 && len(p.order) > 0 {
		p.at = 0
	}
	p.mu.Unlock()
	p.changed()
}

// InsertNext inserts tracks right after the current track in playback order.
func (p *Player) InsertNext(tracks ...ytmusic.Track) {
	if len(tracks) == 0 {
		return
	}
	p.mu.Lock()
	if len(p.queue) == 0 {
		p.mu.Unlock()
		p.SetQueue(tracks, 0)
		return
	}
	start := len(p.queue)
	p.queue = append(p.queue, tracks...)

	insertAt := p.at + 1
	if insertAt < 0 {
		insertAt = 0
	}
	if insertAt > len(p.order) {
		insertAt = len(p.order)
	}
	order := make([]int, 0, len(p.order)+len(tracks))
	order = append(order, p.order[:insertAt]...)
	for i := range tracks {
		order = append(order, start+i)
	}
	order = append(order, p.order[insertAt:]...)
	p.order = order
	if p.at < 0 {
		p.at = 0
	}
	p.mu.Unlock()
	p.changed()
}

func (p *Player) stop() {
	if p.cancelLoad != nil {
		p.cancelLoad()
		p.cancelLoad = nil
	}
	if out := p.out; out != nil {
		out.Pause()
		p.out = nil
		time.AfterFunc(80*time.Millisecond, out.Close)
	}
	if st := p.stream; st != nil {
		p.stream = nil
		st.Close()
	}
	p.info = nil
	p.fade.attach(nil, 1)
}

func (p *Player) playCurrent() {
	resolver := p.Resolve
	if resolver == nil {
		resolver = ytmusic.DefaultClient.ResolveStream
	}

	p.mu.Lock()
	if p.closed || p.at < 0 || p.at >= len(p.order) {
		p.mu.Unlock()
		return
	}
	track := p.queue[p.order[p.at]]
	resumeAt := time.Duration(0)
	if p.resumeID != "" && p.resumeID == track.ID {
		resumeAt = p.resumeAt
	}
	p.resumeAt, p.resumeID = 0, ""
	p.track = &track
	p.fallback = false
	p.loading = true
	p.playing = false
	p.pendingPlay = true
	p.pauseOffset = resumeAt
	p.playStart = time.Now()

	p.stop()
	p.gen++
	gen := p.gen

	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelLoad = cancel

	// Load the stream asynchronously.
	p.loadWG.Go(func() {
		st, info := p.cachedStream(track)
		if st == nil {
			var err error
			info, err = resolver(ctx, track)
			if err != nil {
				p.post(func() {
					p.failLoad(gen, track, err)
				})
				return
			}

			p.mu.Lock()
			if gen == p.gen {
				p.fallback = info.Fallback
			}
			p.mu.Unlock()
		} else if info.DurationMs <= 0 {
			// The cached file knows its length though the track did not.
			if sr := st.SampleRate(); sr > 0 && st.Len() > 0 {
				info.DurationMs = st.Len() * 1000 / int64(sr)
			}
		}

		// Keep the queue entry complete when the source track had no duration.
		resolved := int64(0)
		if info.DurationMs > 0 {
			p.mu.Lock()
			if track.DurationMs <= 0 {
				track.DurationMs = info.DurationMs
				if p.at >= 0 && p.at < len(p.order) {
					idx := p.order[p.at]
					if idx >= 0 && idx < len(p.queue) && p.queue[idx].ID == track.ID && p.queue[idx].DurationMs <= 0 {
						p.queue[idx].DurationMs = info.DurationMs
					}
				}
				resolved = info.DurationMs
			}
			p.mu.Unlock()
		}
		if resolved > 0 && p.DurationResolved != nil {
			p.DurationResolved(track.ID, resolved)
		}

		if st == nil {
			var err error
			switch {
			case info.LocalPath != "":
				st, err = openMP4Stream(info.LocalPath)
			case info.Format == "mp3" && info.DirectURL != "":
				mp3Info := *info
				if mp3Info.DurationMs <= 0 && track.DurationMs > 0 {
					mp3Info.DurationMs = track.DurationMs
				}
				st, err = openMP3Stream(ctx, &mp3Info)
			case info.Format == "mp4" && info.DirectURL != "":
				cachePath := p.Cache.Path(info.VideoID, "mp4")
				durMs := track.DurationMs
				if durMs <= 0 {
					durMs = info.DurationMs
				}
				st, err = openStreamingMP4(ctx, info.DirectURL, cachePath, durMs, info.ContentLength, resumeAt)
			default:
				st, err = openHLSStream(ctx, info, p.Cache)
			}

			if err != nil {
				p.post(func() {
					p.failLoad(gen, track, err)
				})
				return
			}
		}

		p.mu.Lock()
		if p.closed || gen != p.gen {
			p.mu.Unlock()
			st.Close()
			return
		}
		p.mu.Unlock()

		var out *audio.Player
		var dec *seekGuardDecoder
		dec = newSeekGuardDecoder(st, func(curFrame int64) {
			p.post(func() {
				p.mu.Lock()
				if p.closed || gen != p.gen || p.out != out || dec.snapFrame.Load() != curFrame {
					p.mu.Unlock()
					return
				}
				var actualPos time.Duration
				if sr := st.SampleRate(); sr > 0 {
					actualPos = time.Duration(math.Round(float64(curFrame) / float64(sr) * float64(time.Second)))
				}
				p.pauseOffset = actualPos
				p.playStart = time.Now()
				p.out.Seek(actualPos)
				p.mu.Unlock()
				p.changed()
			})
		})
		out = audio.NewPlayer(dec)
		out.OnEnd(func() {
			// A stream that breaks ends as a track that played out does:
			// tell the difference before the queue moves on.
			err := out.Err()
			p.post(func() {
				if err != nil && p.cutShort(out) && p.Error != nil {
					p.Error(track.ID, err)
				}
				p.onTrackEnd(out)
			})
		})

		p.post(func() {
			p.mu.Lock()
			if p.closed || gen != p.gen {
				p.mu.Unlock()
				st.Close()
				out.Close()
				return
			}
			p.stream = st
			p.out = out
			p.info = info
			p.loading = false
			p.failStreak = 0
			if pos, ok := p.takePendingSeekLocked(track.ID); ok {
				if pos == 0 || streamCanSeek(st) {
					out.Seek(pos)
					p.pauseOffset = pos
				} else {
					p.pauseOffset = 0
				}
			} else if resumeAt > 0 {
				if streamCanSeek(st) {
					out.Seek(resumeAt)
				} else {
					p.pauseOffset = 0
				}
			}
			playNow := p.pendingPlay
			p.pendingPlay = false
			p.playing = playNow
			p.fade.attach(p.out, 1.0)
			if playNow {
				p.playStart = time.Now()
				p.out.Play()
			}
			p.mu.Unlock()
			p.changed()

			// Check if approaching queue end to ask radio
			p.checkRadioFeed()
		})
	})
	p.mu.Unlock()
	p.changed()
}

// cachedStream opens a track whose audio is already downloaded in full. It
// needs no stream resolved: asking YouTube for a fresh URL is a page fetch
// and a player challenge, far slower than opening the file the download
// already left on disk.
func (p *Player) cachedStream(track ytmusic.Track) (stream, *ytmusic.StreamInfo) {
	path := p.Cache.Path(track.ID, "mp4")
	if fi, err := os.Stat(path); err != nil || fi.Size() == 0 {
		return nil, nil
	}
	st, err := openMP4Stream(path)
	if err != nil {
		// A file that no longer decodes is no cache hit: drop it and let the
		// resolver download the track again.
		_ = os.Remove(path)
		return nil, nil
	}
	return st, &ytmusic.StreamInfo{
		VideoID:    track.ID,
		Format:     "file",
		LocalPath:  path,
		DurationMs: track.DurationMs,
	}
}

// takePendingSeekLocked returns a seek made while the stream loaded, and
// clears it. The caller holds p.mu.
func (p *Player) takePendingSeekLocked(trackID string) (time.Duration, bool) {
	if p.resumeID != trackID {
		return 0, false
	}
	pos := p.resumeAt
	p.resumeAt, p.resumeID = 0, ""
	return pos, true
}

// failLoad reports a track whose stream did not resolve. A track YouTube will
// not serve here — a region lock, a removal — is skipped so the queue plays
// on, rather than stopping the album on the one song. A streak of them stops:
// once every track of the queue has failed in turn there is nothing to skip
// to, and a repeat mode must not send the player through them again.
func (p *Player) failLoad(gen int, track ytmusic.Track, err error) {
	p.mu.Lock()
	if gen != p.gen {
		p.mu.Unlock()
		return
	}
	skip := false
	if (errors.Is(err, ytmusic.ErrUnavailable) || errors.Is(err, ytmusic.ErrUnsupportedCodec)) && p.pendingPlay {
		p.failStreak++
		if p.failStreak < len(p.order) && (p.at+1 < len(p.order) || p.repeat == RepeatAll) {
			skip = true
			p.at++
			if p.at >= len(p.order) {
				p.at = 0
			}
			p.resumeAt, p.resumeID = 0, ""
		}
	}
	if !skip {
		p.loading = false
		p.playing = false
		p.pendingPlay = false
		p.resumeAt = p.pauseOffset
		p.resumeID = track.ID
	}
	p.mu.Unlock()

	if p.Error != nil {
		p.Error(track.ID, err)
	}
	if skip {
		p.playCurrent()
		return
	}
	p.changed()
}

func (p *Player) checkRadioFeed() {
	p.mu.Lock()
	if p.feed == nil || p.feeding || len(p.queue)-p.at > 3 {
		p.mu.Unlock()
		return
	}
	p.feeding = true
	feed := p.feed
	gen := p.radioGen
	p.mu.Unlock()

	go feed(func(more []ytmusic.Track) {
		p.post(func() {
			p.mu.Lock()
			if p.radioGen != gen {
				p.mu.Unlock()
				return
			}
			p.feeding = false
			if len(more) == 0 {
				p.mu.Unlock()
				return
			}
			start := len(p.queue)
			p.queue = append(p.queue, more...)
			for i := range more {
				p.order = append(p.order, start+i)
			}
			p.mu.Unlock()
			p.changed()
		})
	})
}

// AttachFeed configures auto-continuation for a queue that loads its next
// page as playback approaches the end.
func (p *Player) AttachFeed(feed func(got func([]ytmusic.Track))) {
	p.mu.Lock()
	p.feed = feed
	p.feeding = false
	p.radioGen++
	p.mu.Unlock()
	p.checkRadioFeed()
}

// DetachFeed disconnects auto-continuation.
func (p *Player) DetachFeed() {
	p.mu.Lock()
	p.feed = nil
	p.feeding = false
	p.radioGen++
	p.mu.Unlock()
}

// cutShort reports whether an output stopped before its track did, so a
// stream that broke in the middle is not taken for the end of the song.
func (p *Player) cutShort(out *audio.Player) bool {
	dur := p.Duration()
	return dur <= 0 || out.Position() < dur-2*time.Second
}

// onTrackEnd advances the queue when the current output reaches its end.
func (p *Player) onTrackEnd(out *audio.Player) {
	p.mu.Lock()
	if p.out != out {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()
	p.advanceAfterEnd()
}

func (p *Player) advanceAfterEnd() {
	p.mu.Lock()
	if p.at < 0 || p.at >= len(p.order) {
		p.playing = false
		p.mu.Unlock()
		p.changed()
		return
	}
	repeatOne := p.repeat == RepeatOne
	hasNext := p.repeat == RepeatAll || p.at+1 < len(p.order)
	p.playing = false
	p.mu.Unlock()

	if repeatOne {
		p.Seek(0)
		p.Play()
		return
	}
	if hasNext {
		p.Next()
	} else {
		// End of the queue: rewind so the play button restarts the track.
		p.Seek(0)
	}
	p.changed()
}

// Play starts or resumes playback.
func (p *Player) Play() {
	p.mu.Lock()
	if p.playing {
		p.mu.Unlock()
		return
	}
	if len(p.queue) == 0 || p.at < 0 {
		p.mu.Unlock()
		return
	}
	if p.loading {
		p.pendingPlay = true
		p.mu.Unlock()
		p.changed()
		return
	}
	if p.track == nil && len(p.queue) > 0 {
		p.mu.Unlock()
		p.playCurrent()
		return
	}
	if p.track != nil && p.out == nil && p.stream == nil {
		p.mu.Unlock()
		p.playCurrent()
		return
	}
	p.playing = true
	p.playStart = time.Now()
	if p.out != nil {
		p.out.Play()
		p.fade.fade(1.0, fadeIn, nil)
	}
	p.mu.Unlock()
	p.changed()
}

// Pause pauses playback with a quick fade-out.
func (p *Player) Pause() {
	p.mu.Lock()
	if !p.playing && !p.loading {
		p.mu.Unlock()
		return
	}
	loading := p.loading
	if !loading {
		p.pauseOffset += time.Since(p.playStart)
	}
	p.playing = false
	p.pendingPlay = false
	if p.out != nil && !loading {
		p.fade.fade(0.0, fadeOut, func() {
			p.mu.Lock()
			if !p.playing && p.out != nil {
				p.out.Pause()
			}
			p.mu.Unlock()
		})
	}
	p.mu.Unlock()
	p.changed()
}

// PendingPlay reports whether a loading track will start when it is ready.
func (p *Player) PendingPlay() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pendingPlay
}

// Fed reports whether the queue takes more tracks from a feed as it nears its
// end, as the episodes of a show do.
func (p *Player) Fed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.feed != nil
}

// Active reports whether playback is running or a track is loading to play.
func (p *Player) Active() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.playing || (p.loading && p.pendingPlay)
}

// TogglePlay switches between playing and paused.
func (p *Player) TogglePlay() {
	if p.Active() {
		p.Pause()
	} else {
		p.Play()
	}
}

// Next skips to the next track.
func (p *Player) Next() {
	p.mu.Lock()
	if len(p.queue) == 0 {
		p.mu.Unlock()
		return
	}
	nextAt := p.at + 1
	if nextAt >= len(p.order) {
		if p.repeat == RepeatAll {
			nextAt = 0
		} else {
			p.mu.Unlock()
			return
		}
	}
	p.at = nextAt
	p.mu.Unlock()
	p.playCurrent()
}

// Prev skips to previous track or restarts the current one if past 3 seconds.
func (p *Player) Prev() {
	p.mu.Lock()
	if len(p.queue) == 0 {
		p.mu.Unlock()
		return
	}
	if p.positionLocked() > 3*time.Second {
		p.pauseOffset = 0
		p.playStart = time.Now()
		if p.out != nil {
			p.out.Seek(0)
		}
		p.mu.Unlock()
		p.changed()
		return
	}
	prevAt := p.at - 1
	if prevAt < 0 {
		prevAt = 0
	}
	p.at = prevAt
	p.mu.Unlock()
	p.playCurrent()
}

func (p *Player) positionLocked() time.Duration {
	if p.out != nil {
		return p.out.Position()
	}
	if !p.playing {
		return p.pauseOffset
	}
	return p.pauseOffset + time.Since(p.playStart)
}

// StreamInfo returns the resolved stream currently playing, if any.
func (p *Player) StreamInfo() *ytmusic.StreamInfo {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.info
}

// Position returns current playback position.
func (p *Player) Position() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.positionLocked()
}

// Duration returns the total duration of the current track.
func (p *Player) Duration() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.track != nil && p.track.DurationMs > 0 {
		return time.Duration(p.track.DurationMs) * time.Millisecond
	}
	if p.stream != nil && p.stream.Len() > 0 && p.stream.SampleRate() > 0 {
		return time.Duration(float64(p.stream.Len()) / float64(p.stream.SampleRate()) * float64(time.Second))
	}
	return 0
}

// CanSeek reports whether the active stream supports non-zero seeking.
func (p *Player) CanSeek() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return streamCanSeek(p.stream)
}

// Seek seeks to pos.
func (p *Player) Seek(pos time.Duration) {
	if pos < 0 {
		pos = 0
	}
	p.mu.Lock()
	if pos > 0 && p.stream != nil && !streamCanSeek(p.stream) {
		p.mu.Unlock()
		return
	}
	p.pauseOffset = pos
	p.playStart = time.Now()
	if p.out != nil {
		p.out.Seek(pos)
	} else if p.stream != nil {
		sr := p.stream.SampleRate()
		if sr > 0 {
			frame := int64(pos.Seconds() * float64(sr))
			_ = p.stream.SetPosition(frame)
		}
	} else if p.track != nil {
		// Store the target until output installation or retry.
		p.resumeAt = pos
		p.resumeID = p.track.ID
	}
	p.mu.Unlock()
	p.progress()
}

type seekableStream interface {
	stream
	Seekable() bool
}

func streamCanSeek(st stream) bool {
	if ss, ok := st.(seekableStream); ok {
		return ss.Seekable()
	}
	return true
}

// seekGuardDecoder wraps a stream for audio.Player so an unsupported non-zero
// seek preserves playback instead of letting audio.Player treat the SetPosition
// error as EOF.
type seekGuardDecoder struct {
	stream
	onReject  func(frame int64)
	rejected  atomic.Bool
	snapFrame atomic.Int64
}

func newSeekGuardDecoder(st stream, onReject func(frame int64)) *seekGuardDecoder {
	g := &seekGuardDecoder{stream: st, onReject: onReject}
	g.snapFrame.Store(-1)
	return g
}

func (g *seekGuardDecoder) SetPosition(frame int64) error {
	if frame >= 0 && g.snapFrame.CompareAndSwap(frame, -1) {
		return nil
	}
	if frame > 0 {
		if g.rejected.Load() || !streamCanSeek(g.stream) {
			g.rejected.Store(true)
			g.notifyReject()
			return nil
		}
	}
	err := g.stream.SetPosition(frame)
	if err != nil && frame > 0 && (errors.Is(err, errMP3RangeUnsupported) || errors.Is(err, errMP3InvalidRange)) {
		g.rejected.Store(true)
		g.notifyReject()
		return nil
	}
	return err
}

func (g *seekGuardDecoder) notifyReject() {
	cur := int64(0)
	if mp, ok := g.stream.(*mp3Stream); ok {
		cur = mp.currentFrame()
	}
	if l := g.stream.Len(); l >= 0 && cur > l {
		cur = l
	}
	g.snapFrame.Store(cur)
	if g.onReject != nil {
		g.onReject(cur)
	}
}

// Session returns snapshot for persistence.
func (p *Player) Session() (Session, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.queue) == 0 {
		return Session{}, false
	}
	atIdx := -1
	if p.at >= 0 && p.at < len(p.order) {
		atIdx = p.order[p.at]
	}
	return Session{
		Queue:    append([]ytmusic.Track(nil), p.queue...),
		At:       atIdx,
		Order:    slices.Clone(p.order),
		Position: p.positionLocked(),
		Shuffle:  p.shuffle,
		Repeat:   p.repeat,
		Volume:   p.volume,
		Radio:    p.radio,
	}, true
}

// Restore restores playback from a saved session.
func (p *Player) Restore(s Session) {
	p.mu.Lock()
	p.queue = append([]ytmusic.Track(nil), s.Queue...)
	p.shuffle = s.Shuffle
	p.repeat = s.Repeat
	p.volume = s.Volume
	p.radio = s.Radio
	p.playing = false
	p.loading = false

	order, validOrder := sessionOrder(s.Order, len(p.queue))
	if validOrder {
		p.order = order
		p.at = slices.Index(p.order, s.At)
	} else {
		at := s.At
		if at < 0 || at >= len(p.queue) {
			at = -1
		}
		p.reorderLocked(at)
	}
	if p.at >= 0 && p.at < len(p.order) {
		track := p.queue[p.order[p.at]]
		p.track = &track
		p.pauseOffset = s.Position
		p.resumeAt = s.Position
		p.resumeID = track.ID
		p.playStart = time.Now()
	} else {
		p.at = -1
		p.track = nil
		p.pauseOffset = 0
		p.resumeAt = 0
		p.resumeID = ""
	}
	p.fade.setGain(p.gainLocked())
	p.mu.Unlock()
	p.changed()
}

// sessionOrder checks a saved playback order, a permutation of the queue's
// indices. Sessions saved before the order was recorded have none and take
// the old reorder path.
func sessionOrder(order []int, n int) ([]int, bool) {
	if len(order) != n {
		return nil, false
	}
	seen := make([]bool, n)
	for _, idx := range order {
		if idx < 0 || idx >= n || seen[idx] {
			return nil, false
		}
		seen[idx] = true
	}
	return slices.Clone(order), true
}
