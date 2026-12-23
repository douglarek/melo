package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
	aacpcm "github.com/tphakala/go-aac/pcm"
	"github.com/tphakala/go-m4a/aacm4a"

	"github.com/douglarek/melo/internal/ytmusic"
)

const (
	hlsPrefetchWindow  = 4
	maxHLSSegmentBytes = 16 << 20
	// The googlevideo URLs a client returns are bound to the browser-like
	// User-Agent its downloader uses; yt-dlp succeeds with this one.
	directMediaUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36"
)

// directMediaClient keeps direct media downloads on their own connection pool.
var directMediaClient = &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()}

type stream interface {
	audio.Decoder
	Close() error
	Spectrum() []float32
}

type hlsStream struct {
	// mu protects segment state, counters, and decoder metadata.
	mu sync.Mutex
	// decMu serializes decoder construction and use.
	decMu       sync.Mutex
	info        *ytmusic.StreamInfo
	cache       *Cache
	client      *http.Client
	sampleRate  int
	channels    int
	totalFrames int64
	curFrame    int64

	// Segments state
	segments     []ytmusic.StreamSegment
	segData      [][]byte
	segErr       []error
	segDone      []chan struct{}
	downloading  map[int]bool
	curSeg       int
	prefetchPos  int
	closed       bool
	prefetchCond *sync.Cond
	cancel       context.CancelFunc
	ctx          context.Context
	closeOnce    sync.Once

	// Audio decoder
	cacheHit  bool
	cacheData []byte
	decReader *segmentReader
	decoder   *aacpcm.Decoder
	spectrum  []float32
}

func openHLSStream(ctx context.Context, info *ytmusic.StreamInfo, cache *Cache) (*hlsStream, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	sr := 44100
	if info.SampleRate > 0 {
		sr = info.SampleRate
	}
	ch := 2
	if info.Channels > 0 {
		ch = info.Channels
	}
	totalFrames := info.DurationMs * int64(sr) / 1000

	s := &hlsStream{
		info:        info,
		cache:       cache,
		client:      &http.Client{Timeout: 15 * time.Second},
		sampleRate:  sr,
		channels:    ch,
		totalFrames: totalFrames,
		segments:    info.Segments,
		segData:     make([][]byte, len(info.Segments)),
		segErr:      make([]error, len(info.Segments)),
		segDone:     make([]chan struct{}, len(info.Segments)),
		downloading: make(map[int]bool),
		cancel:      cancel,
		ctx:         streamCtx,
		spectrum:    make([]float32, 16),
	}
	for i := range s.segDone {
		s.segDone[i] = make(chan struct{})
	}
	s.prefetchCond = sync.NewCond(&s.mu)

	// Cached audio is decoded from memory; seeking rebuilds the decoder and
	// discards frames before the target.
	if cache != nil {
		if cachedAudio, cachedInfo, ok := cache.Lookup(info.VideoID); ok && len(cachedAudio) > 0 {
			if dec, err := aacpcm.NewDecoder(bytes.NewReader(cachedAudio)); err == nil {
				s.cacheHit = true
				s.cacheData = cachedAudio
				s.decoder = dec
				s.setDecoderInfo(dec.Info(), cachedInfo)
				return s, nil
			}
		}
	}

	if len(s.segments) == 0 {
		cancel()
		return nil, errors.New("hls stream has no segments")
	}

	// Prepare segment reader
	s.decReader = &segmentReader{s: s}
	// Fetch the first segment before constructing the decoder; fetch the
	// second concurrently.
	if err := s.fetchSegment(0); err != nil {
		cancel()
		return nil, fmt.Errorf("hls first segment: %w", err)
	}
	if len(s.segments) > 1 {
		go func() {
			_ = s.fetchSegment(1)
		}()
	}

	dec, err := aacpcm.NewDecoder(s.decReader)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("hls decoder: %w", err)
	}
	s.decoder = dec
	s.setDecoderInfo(dec.Info(), nil)

	// Start background fetching of remaining segments
	go s.prefetchAll()

	return s, nil
}

// setDecoderInfo applies the format reported by the decoder during
// construction.
func (s *hlsStream) setDecoderInfo(info aacpcm.Info, cached *ytmusic.StreamInfo) {
	if info.SampleRate > 0 {
		s.sampleRate = info.SampleRate
	}
	if info.Channels > 0 {
		s.channels = info.Channels
	}
	durationMs := s.info.DurationMs
	if cached != nil && cached.DurationMs > 0 {
		durationMs = cached.DurationMs
	}
	if durationMs > 0 {
		s.totalFrames = durationMs * int64(s.sampleRate) / 1000
	}
}

func (s *hlsStream) fetchSegment(idx int) error {
	var segURI string
	for {
		s.mu.Lock()
		if idx < 0 || idx >= len(s.segments) {
			s.mu.Unlock()
			return nil
		}
		if s.closed || s.ctx.Err() != nil {
			s.mu.Unlock()
			if err := s.ctx.Err(); err != nil {
				return err
			}
			return errors.New("hls: stream closed")
		}
		if s.segData[idx] != nil {
			s.mu.Unlock()
			return nil
		}
		if err := s.segErr[idx]; err != nil {
			s.mu.Unlock()
			return err
		}
		if s.downloading[idx] {
			done := s.segDone[idx]
			s.mu.Unlock()
			if done == nil {
				continue
			}
			select {
			case <-s.ctx.Done():
				return s.ctx.Err()
			case <-done:
				continue
			}
		}
		if s.segDone[idx] == nil {
			s.segDone[idx] = make(chan struct{})
		}
		s.downloading[idx] = true
		segURI = s.segments[idx].URI
		s.mu.Unlock()
		break
	}

	req, err := http.NewRequestWithContext(s.ctx, http.MethodGet, segURI, nil)
	if err != nil {
		s.failSegment(idx, err)
		return err
	}
	req.Header.Set("User-Agent", "com.google.ios.youtube/21.26.4 (iPhone16,2; U; CPU iOS 18_3_2 like Mac OS X;)")

	resp, err := s.client.Do(req)
	if err != nil {
		s.failSegment(idx, err)
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		err := fmt.Errorf("segment %d HTTP %d: %s", idx, resp.StatusCode, string(body))
		s.failSegment(idx, err)
		return err
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxHLSSegmentBytes+1))
	if err != nil {
		s.failSegment(idx, err)
		return err
	}
	if len(data) > maxHLSSegmentBytes {
		err := fmt.Errorf("hls: segment %d exceeds %d bytes", idx, maxHLSSegmentBytes)
		s.failSegment(idx, err)
		return err
	}

	// Strip ID3 tag if present
	cleanData := stripID3(data)

	s.mu.Lock()
	s.segData[idx] = cleanData
	s.segErr[idx] = nil
	s.downloading[idx] = false
	s.finishSegmentLocked(idx)
	s.mu.Unlock()

	return nil
}

func (s *hlsStream) failSegment(idx int, err error) {
	s.mu.Lock()
	s.downloading[idx] = false
	if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		s.segErr[idx] = err
	}
	s.finishSegmentLocked(idx)
	s.mu.Unlock()
}

// finishSegmentLocked wakes the readers waiting for a segment. The caller
// holds s.mu.
func (s *hlsStream) finishSegmentLocked(idx int) {
	if idx < 0 || idx >= len(s.segDone) || s.segDone[idx] == nil {
		return
	}
	close(s.segDone[idx])
	s.segDone[idx] = nil
}

func stripID3(data []byte) []byte {
	if len(data) > 10 && string(data[:3]) == "ID3" {
		id3Len := int(data[6]&0x7F)<<21 | int(data[7]&0x7F)<<14 | int(data[8]&0x7F)<<7 | int(data[9]&0x7F)
		offset := 10 + id3Len
		if offset < len(data) {
			return data[offset:]
		}
	}
	return data
}

func (s *hlsStream) prefetchAll() {
	var tmpFile *os.File
	var tmpPath, audioPath string
	var wroteAny bool
	if s.cache != nil && s.cache.Limit() != 0 {
		if err := os.MkdirAll(s.cache.dir, 0o700); err == nil {
			audioPath = s.cache.Path(s.info.VideoID, "aac")
			if f, err := os.CreateTemp(s.cache.dir, "."+filepath.Base(audioPath)+"-*.tmp"); err == nil {
				tmpFile = f
				tmpPath = f.Name()
			}
		}
	}
	cleanupTmp := func() {
		if tmpFile != nil {
			_ = tmpFile.Close()
			tmpFile = nil
		}
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
			tmpPath = ""
		}
	}

	for i := range s.segments {
		s.mu.Lock()
		for !s.closed && s.ctx.Err() == nil && i > s.curSeg+hlsPrefetchWindow {
			s.prefetchCond.Wait()
		}
		if s.closed || s.ctx.Err() != nil {
			s.mu.Unlock()
			cleanupTmp()
			return
		}
		s.mu.Unlock()

		if err := s.fetchSegment(i); err != nil {
			cleanupTmp()
			return
		}

		s.mu.Lock()
		seg := s.segData[i]
		s.mu.Unlock()

		if tmpFile != nil && len(seg) > 0 {
			if _, err := tmpFile.Write(seg); err != nil {
				cleanupTmp()
			} else {
				wroteAny = true
			}
		}

		s.mu.Lock()
		s.prefetchPos = i + 1
		cur := s.curSeg
		for j := 0; j < cur && j < s.prefetchPos; j++ {
			s.segData[j] = nil
		}
		s.mu.Unlock()
	}

	if tmpFile == nil || !wroteAny {
		cleanupTmp()
		return
	}
	if err := tmpFile.Chmod(0o600); err != nil {
		cleanupTmp()
		return
	}
	if err := tmpFile.Close(); err != nil {
		tmpFile = nil
		cleanupTmp()
		return
	}
	tmpFile = nil

	if metaBytes, err := json.Marshal(s.info); err == nil {
		if err := os.Rename(tmpPath, audioPath); err == nil {
			tmpPath = ""
			if err := writeCacheFile(s.cache.Path(s.info.VideoID, "json"), metaBytes); err == nil {
				s.cache.Prune()
			}
		}
	}
	cleanupTmp()
}

func (s *hlsStream) SampleRate() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sampleRate
}

func (s *hlsStream) Channels() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.channels
}

func (s *hlsStream) Len() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.totalFrames
}

func (s *hlsStream) Read(buf []float32) (int, error) {
	s.decMu.Lock()
	dec := s.decoder
	if dec == nil {
		s.decMu.Unlock()
		return 0, io.EOF
	}

	neededBytes := len(buf) * 2 // 16-bit PCM = 2 bytes per sample
	pcmRaw := make([]byte, neededBytes)
	nBytes, err := dec.Read(pcmRaw)
	s.decMu.Unlock()
	if nBytes <= 0 && err != nil {
		return 0, err
	}

	samplesRead := nBytes / 2
	for i := 0; i < samplesRead; i++ {
		val := int16(binary.LittleEndian.Uint16(pcmRaw[i*2 : i*2+2]))
		f := float32(val) / 32768.0
		buf[i] = f
	}

	s.mu.Lock()
	s.updateSpectrumLocked(buf[:samplesRead])
	s.curFrame += int64(samplesRead) / int64(max(1, s.channels))
	s.mu.Unlock()

	return samplesRead, err
}

func (s *hlsStream) updateSpectrumLocked(samples []float32) {
	if len(samples) == 0 {
		return
	}
	bands := len(s.spectrum)
	chunkSize := max(1, len(samples)/bands)
	for b := range bands {
		var sum float64
		start := b * chunkSize
		end := min(len(samples), start+chunkSize)
		for i := start; i < end; i++ {
			sum += math.Abs(float64(samples[i]))
		}
		avg := float32(sum / float64(max(1, end-start)))
		// Smooth filter
		s.spectrum[b] = s.spectrum[b]*0.6 + avg*0.4
	}
}

func (s *hlsStream) Spectrum() []float32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := make([]float32, len(s.spectrum))
	copy(res, s.spectrum)
	return res
}

func (s *hlsStream) SetPosition(frame int64) error {
	s.decMu.Lock()
	defer s.decMu.Unlock()

	s.mu.Lock()
	sr := s.sampleRate
	channels := s.channels
	total := s.totalFrames
	cacheHit := s.cacheHit
	cacheData := s.cacheData
	segments := slices.Clone(s.segments)
	s.mu.Unlock()

	if frame < 0 {
		frame = 0
	}
	if total > 0 && frame > total {
		frame = total
	}

	if cacheHit {
		return s.seekCached(frame, cacheData, channels)
	}
	return s.seekSegments(frame, sr, segments)
}

// seekCached rebuilds a decoder over the cached audio and discards decoded
// frames before the target. The caller holds decMu.
func (s *hlsStream) seekCached(frame int64, data []byte, channels int) error {
	dec, err := aacpcm.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return err
	}
	skipBytes := frame * int64(max(1, channels)) * 2
	if skipBytes > 0 {
		if _, err := io.CopyN(io.Discard, dec, skipBytes); err != nil && !errors.Is(err, io.EOF) {
			return err
		}
	}
	s.decoder = dec
	s.decReader = nil
	s.mu.Lock()
	s.curFrame = frame
	s.mu.Unlock()
	return nil
}

// seekSegments restarts the decoder at a segment boundary. The caller holds
// decMu.
func (s *hlsStream) seekSegments(frame int64, sampleRate int, segments []ytmusic.StreamSegment) error {
	if len(segments) == 0 {
		return errors.New("hls stream has no segments")
	}
	if sampleRate <= 0 {
		sampleRate = 44100
	}

	targetMs := frame * 1000 / int64(sampleRate)
	targetSeg := len(segments) - 1
	var accumulatedMs int64
	for i, seg := range segments {
		if accumulatedMs+seg.DurationMs > targetMs {
			targetSeg = i
			break
		}
		accumulatedMs += seg.DurationMs
	}

	s.mu.Lock()
	s.curSeg = targetSeg
	if s.prefetchCond != nil {
		s.prefetchCond.Broadcast()
	}
	s.mu.Unlock()

	sr := &segmentReader{s: s, segIdx: targetSeg}
	dec, err := aacpcm.NewDecoder(sr)
	if err != nil {
		return err
	}
	if skipFrames := hlsSkipFrames(targetMs, accumulatedMs, sampleRate); skipFrames > 0 {
		skipBytes := skipFrames * int64(max(1, s.channels)) * 2
		if _, err := io.CopyN(io.Discard, dec, skipBytes); err != nil && !errors.Is(err, io.EOF) {
			return err
		}
	}
	s.decReader = sr
	s.decoder = dec
	s.mu.Lock()
	s.curFrame = frame
	s.mu.Unlock()
	return nil
}

// hlsSkipFrames is how many frames to discard from a segment that started
// before the target.
func hlsSkipFrames(targetMs, segmentStartMs int64, sampleRate int) int64 {
	if targetMs <= segmentStartMs || sampleRate <= 0 {
		return 0
	}
	return (targetMs - segmentStartMs) * int64(sampleRate) / 1000
}

func (s *hlsStream) Close() error {
	s.closeOnce.Do(func() {
		s.cancel()
		s.mu.Lock()
		s.closed = true
		if s.prefetchCond != nil {
			s.prefetchCond.Broadcast()
		}
		s.mu.Unlock()
	})
	return nil
}

// segmentReader streams through fetched segments sequentially.
type segmentReader struct {
	s      *hlsStream
	segIdx int
	offset int
}

func (sr *segmentReader) Read(p []byte) (int, error) {
	for {
		if err := sr.s.ctx.Err(); err != nil {
			return 0, err
		}

		sr.s.mu.Lock()
		if sr.segIdx >= len(sr.s.segments) {
			sr.s.mu.Unlock()
			return 0, io.EOF
		}
		data := sr.s.segData[sr.segIdx]
		segErr := sr.s.segErr[sr.segIdx]
		sr.s.mu.Unlock()

		if segErr != nil {
			return 0, segErr
		}

		if data == nil {
			if err := sr.s.fetchSegment(sr.segIdx); err != nil {
				return 0, err
			}
			continue
		}

		if sr.offset < len(data) {
			n := copy(p, data[sr.offset:])
			sr.offset += n
			return n, nil
		}

		// Move to next segment
		prevSeg := sr.segIdx
		sr.segIdx++
		sr.offset = 0
		sr.s.mu.Lock()
		if prevSeg >= 0 && prevSeg < sr.s.prefetchPos {
			sr.s.segData[prevSeg] = nil
		}
		if sr.segIdx > sr.s.curSeg {
			sr.s.curSeg = sr.segIdx
		}
		if sr.s.prefetchCond != nil {
			sr.s.prefetchCond.Broadcast()
		}
		sr.s.mu.Unlock()
	}
}

// mp4Stream decodes an MP4/M4A audio file using aacm4a.NewSeekableDecoder.
type mp4Stream struct {
	mu          sync.Mutex
	file        *os.File
	closer      io.Closer
	dec         *aacm4a.Decoder
	sampleRate  int
	channels    int
	totalFrames int64
	curFrame    int64
	spectrum    []float32
	cancel      context.CancelFunc
}

func openMP4Stream(filePath string) (*mp4Stream, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	return newMP4Stream(f, f)
}

func newMP4Stream(r io.ReadSeeker, closer io.Closer) (*mp4Stream, error) {
	dec, info, err := aacm4a.NewSeekableDecoder(r)
	if err != nil {
		closer.Close()
		return nil, err
	}
	sr := info.SampleRate
	if sr <= 0 {
		sr = 44100
	}
	ch := info.Channels
	if ch <= 0 {
		ch = 2
	}
	totalFrames := int64(info.Duration.Seconds() * float64(sr))

	return &mp4Stream{
		closer:      closer,
		dec:         dec,
		sampleRate:  sr,
		channels:    ch,
		totalFrames: totalFrames,
		spectrum:    make([]float32, 16),
	}, nil
}

func (s *mp4Stream) SampleRate() int {
	return s.sampleRate
}

func (s *mp4Stream) Channels() int {
	return s.channels
}

func (s *mp4Stream) Len() int64 {
	return s.totalFrames
}

func (s *mp4Stream) Read(buf []float32) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dec == nil {
		return 0, io.EOF
	}

	neededBytes := len(buf) * 2 // 16-bit PCM = 2 bytes per sample
	pcmRaw := make([]byte, neededBytes)
	nBytes, err := s.dec.Read(pcmRaw)
	if nBytes <= 0 && err != nil {
		return 0, err
	}

	samplesRead := nBytes / 2
	for i := 0; i < samplesRead; i++ {
		val := int16(binary.LittleEndian.Uint16(pcmRaw[i*2 : i*2+2]))
		f := float32(val) / 32768.0
		buf[i] = f
	}

	s.updateSpectrum(buf[:samplesRead])
	s.curFrame += int64(samplesRead / s.channels)
	return samplesRead, err
}

func (s *mp4Stream) updateSpectrum(samples []float32) {
	if len(samples) == 0 {
		return
	}
	bands := len(s.spectrum)
	chunkSize := max(1, len(samples)/bands)
	for b := 0; b < bands; b++ {
		var sum float64
		start := b * chunkSize
		end := min(len(samples), start+chunkSize)
		for i := start; i < end; i++ {
			sum += math.Abs(float64(samples[i]))
		}
		avg := float32(sum / float64(max(1, end-start)))
		s.spectrum[b] = s.spectrum[b]*0.6 + avg*0.4
	}
}

func (s *mp4Stream) Spectrum() []float32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := make([]float32, len(s.spectrum))
	copy(res, s.spectrum)
	return res
}

func (s *mp4Stream) SetPosition(frame int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := time.Duration(float64(frame) / float64(s.sampleRate) * float64(time.Second))
	err := s.dec.SeekTime(t)
	if err == nil {
		s.curFrame = frame
	}
	return err
}

func (s *mp4Stream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.closer != nil {
		err := s.closer.Close()
		s.closer = nil
		return err
	}
	if s.file != nil {
		err := s.file.Close()
		s.file = nil
		return err
	}
	return nil
}

type download struct {
	mu     sync.Mutex
	cond   sync.Cond
	file   *os.File
	path   string
	part   string
	n      int64
	total  int64
	done   bool
	closed bool
	err    error
	cancel context.CancelFunc
}

// close stops the download and releases its file, removing the partial file
// when asked. A finished download keeps its cached file.
func (d *download) close(remove bool) {
	d.closeWith(remove, false)
}

func (d *download) closeWith(remove bool, removeOnErr bool) {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.closed = true
	d.mu.Unlock()
	if d.cancel != nil {
		d.cancel()
	}
	d.mu.Lock()
	for !d.done {
		d.cond.Wait()
	}
	f := d.file
	d.file = nil
	if removeOnErr && d.err != nil {
		remove = true
	}
	d.mu.Unlock()
	if f != nil {
		_ = f.Close()
	}
	if remove {
		_ = os.Remove(d.part)
	}
}

type downloadCloser struct{ d *download }

func (c *downloadCloser) Close() error {
	c.d.closeWith(false, true)
	return nil
}

func startDownload(ctx context.Context, u string, destPath string, contentLength int64) (*download, error) {
	return startDownloadAt(ctx, u, destPath, destPath+".part", contentLength)
}

// startDownloadAt starts a download writing to partPath and publishing
// destPath when the whole body arrived. The part path is separate so that a
// cached download and a streaming one of the same track never write the same
// file.
func startDownloadAt(ctx context.Context, u, destPath, partPath string, contentLength int64) (*download, error) {
	f, err := os.Create(partPath)
	if err != nil {
		return nil, err
	}

	dlCtx, cancel := context.WithCancel(ctx)
	d := &download{
		file:   f,
		path:   destPath,
		part:   partPath,
		total:  contentLength,
		cancel: cancel,
	}
	d.cond.L = &d.mu

	go func() {
		defer func() {
			d.mu.Lock()
			d.done = true
			d.cond.Broadcast()
			d.mu.Unlock()
		}()

		var dlErr error
		if contentLength > 0 {
			dlErr = d.downloadChunks(dlCtx, u, contentLength)
		} else {
			dlErr = d.downloadAll(dlCtx, u)
		}

		d.mu.Lock()
		if dlErr != nil {
			d.err = dlErr
		} else {
			_ = os.Rename(partPath, destPath)
		}
		d.mu.Unlock()
	}()

	return d, nil
}

func (d *download) downloadAll(ctx context.Context, u string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", directMediaUserAgent)

	resp, err := directMediaClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("stream request HTTP %d", resp.StatusCode)
	}
	return d.copyBody(resp.Body)
}

func (d *download) downloadChunks(ctx context.Context, u string, total int64) error {
	const chunkSize = 256 * 1024
	for start := int64(0); start < total; start += chunkSize {
		end := start + chunkSize - 1
		if end >= total {
			end = total - 1
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", directMediaUserAgent)
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))

		var resp *http.Response
		for attempt := 0; ; attempt++ {
			resp, err = directMediaClient.Do(req)
			if err != nil {
				return err
			}
			if resp.StatusCode == http.StatusPartialContent {
				break
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
			resp.Body.Close()
			// A freshly issued TVHTML5 media URL can answer its first
			// requests with 403 for several seconds before the same range
			// is accepted. Back off long enough to ride out that period.
			if resp.StatusCode == http.StatusForbidden && attempt < maxStream403Retries {
				delay := stream403RetryDelay(attempt)
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return ctx.Err()
				case <-timer.C:
				}
				continue
			}
			if resp.StatusCode == http.StatusOK {
				return fmt.Errorf("server ignored range request")
			}
			return fmt.Errorf("stream request HTTP %d", resp.StatusCode)
		}
		if cr := resp.Header.Get("Content-Range"); cr != "" {
			if cs, _, _, ok := parseContentRange(cr); !ok || cs != start {
				resp.Body.Close()
				return fmt.Errorf("stream chunk %d: Content-Range %q", start, cr)
			}
		}
		before := d.written()
		err = d.copyBody(resp.Body)
		resp.Body.Close()
		if err != nil {
			return err
		}
		if got := d.written() - before; got != end-start+1 {
			return fmt.Errorf("stream chunk %d-%d: %d bytes", start, end, got)
		}
	}
	return nil
}

const maxStream403Retries = 6

// stream403RetryDelay doubles to 8 seconds and stops there: 1+2+4+8+8+8
// seconds is enough for a freshly issued media URL to start answering.
var stream403RetryDelay = func(attempt int) time.Duration {
	return time.Second << min(attempt, 3)
}

// written is the bytes the download has stored so far.
func (d *download) written() int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.n
}

func (d *download) copyBody(r io.Reader) error {
	buf := make([]byte, 64*1024)
	for {
		nr, er := r.Read(buf)
		if nr > 0 {
			nw, ew := d.file.Write(buf[:nr])
			d.mu.Lock()
			d.n += int64(nw)
			d.cond.Broadcast()
			d.mu.Unlock()
			if ew != nil {
				return ew
			}
		}
		if er == io.EOF {
			return nil
		}
		if er != nil {
			return er
		}
	}
}

func (d *download) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("negative read offset")
	}
	if len(p) == 0 {
		return 0, nil
	}
	end := off + int64(len(p))
	d.mu.Lock()
	for d.n < end && !d.done {
		d.cond.Wait()
	}
	avail := d.n - off
	err := d.err
	d.mu.Unlock()

	if avail <= 0 {
		if err != nil {
			return 0, err
		}
		return 0, io.EOF
	}
	toRead := int64(len(p))
	if toRead > avail {
		toRead = avail
	}
	n, rerr := d.file.ReadAt(p[:toRead], off)
	if n < len(p) && rerr == nil {
		if err != nil {
			return n, err
		}
		return n, io.EOF
	}
	return n, rerr
}

type downloadReader struct {
	d   *download
	pos int64
}

func (r *downloadReader) Read(p []byte) (int, error) {
	d := r.d
	d.mu.Lock()
	for d.n <= r.pos && !d.done {
		d.cond.Wait()
	}
	if d.n <= r.pos {
		err := d.err
		d.mu.Unlock()
		if err != nil {
			return 0, err
		}
		return 0, io.EOF
	}
	avail := d.n - r.pos
	d.mu.Unlock()

	toRead := int64(len(p))
	if toRead > avail {
		toRead = avail
	}
	n, err := d.file.ReadAt(p[:toRead], r.pos)
	r.pos += int64(n)
	return n, err
}

func (r *downloadReader) Seek(offset int64, whence int) (int64, error) {
	d := r.d
	d.mu.Lock()
	defer d.mu.Unlock()
	var newPos int64
	switch whence {
	case io.SeekStart:
		newPos = offset
	case io.SeekCurrent:
		newPos = r.pos + offset
	case io.SeekEnd:
		if d.total > 0 {
			newPos = d.total + offset
			break
		}
		for !d.done {
			d.cond.Wait()
		}
		newPos = d.n + offset
	}
	if newPos < 0 {
		return 0, fmt.Errorf("negative seek offset")
	}
	r.pos = newPos
	return newPos, nil
}

func detectFragmentedMP4Init(src io.ReaderAt, avail int64) (int64, bool) {
	var hdr [16]byte
	off := int64(0)
	for range 32 {
		if off+8 > avail {
			return 0, false
		}
		n, err := src.ReadAt(hdr[:min(int64(len(hdr)), avail-off)], off)
		if err != nil && n < 8 {
			return 0, false
		}
		size := int64(binary.BigEndian.Uint32(hdr[0:4]))
		typ := string(hdr[4:8])
		boxHdr := int64(8)
		if size == 1 {
			if n < 16 {
				return 0, false
			}
			raw := binary.BigEndian.Uint64(hdr[8:16])
			if raw > math.MaxInt64 {
				return 0, false
			}
			size = int64(raw)
			boxHdr = 16
		}
		if size < boxHdr || size > maxFMP4MoofSize || off+size > avail {
			return 0, false
		}
		switch typ {
		case "moov":
			body := make([]byte, size-boxHdr)
			if _, err := src.ReadAt(body, off+boxHdr); err != nil {
				return 0, false
			}
			hasMvex := false
			_ = walkBoxes(body, 0, len(body), func(child string, _, _ int) error {
				if child == "mvex" {
					hasMvex = true
				}
				return nil
			})
			if hasMvex {
				return off + size, true
			}
			return 0, false
		case "moof":
			return 0, false
		}
		off += size
	}
	return 0, false
}

func openStreamingFMP4(dl *download, contentLength, initLen, durationMs int64) (*fmp4Stream, error) {
	rd, err := newFMP4Reader(dl, contentLength, 0, initLen, nil)
	if err != nil {
		return nil, err
	}
	dec, err := aacpcm.NewDecoder(rd, aacpcm.WithRawStream(rd.ASC()))
	if err != nil {
		return nil, err
	}
	sr := rd.init.sampleRate
	if sr <= 0 {
		sr = 44100
	}
	ch := rd.init.channels
	if ch <= 0 {
		ch = 2
	}
	var totalFrames int64
	if durationMs > 0 {
		totalFrames = durationMs * int64(sr) / 1000
	}
	return &fmp4Stream{
		closer:      &downloadCloser{d: dl},
		rd:          rd,
		dec:         dec,
		sampleRate:  sr,
		channels:    ch,
		totalFrames: totalFrames,
		spectrum:    make([]float32, 16),
	}, nil
}

func openStreamingMP4(ctx context.Context, u string, cachePath string, durationMs int64, contentLength int64, resumeAt time.Duration) (stream, error) {
	// If already fully cached on disk:
	if info, err := os.Stat(cachePath); err == nil && info.Size() > 0 {
		if st, err := openMP4Stream(cachePath); err == nil {
			return st, nil
		}
		_ = os.Remove(cachePath)
	}

	dl, err := startDownload(ctx, u, cachePath, contentLength)
	if err != nil {
		return nil, err
	}

	// Seeking a fragmented MP4 requires the complete file, so a resumed
	// uncached track waits for its download before opening the decoder.
	if resumeAt > 0 {
		dl.mu.Lock()
		for !dl.done {
			dl.cond.Wait()
		}
		err = dl.err
		dl.mu.Unlock()
		if err != nil {
			dl.close(true)
			return nil, err
		}
		dl.close(false)
		return openMP4Stream(cachePath)
	}

	// Wait for the first 160 KB (contains ftyp and moov box at offset 24)
	dl.mu.Lock()
	for dl.n < 160*1024 && !dl.done {
		dl.cond.Wait()
	}
	if dl.err != nil {
		err := dl.err
		dl.mu.Unlock()
		dl.close(true)
		return nil, err
	}
	avail := dl.n
	dl.mu.Unlock()

	if contentLength > 0 {
		if _, ok := detectFragmentedMP4Init(dl.file, avail); ok {
			// A fragmented MP4 only seeks over the complete file. Wait for
			// the direct download to finish, then open the seekable decoder:
			// lyrics clicks and the progress bar need CanSeek to be true.
			dl.mu.Lock()
			for !dl.done {
				dl.cond.Wait()
			}
			err = dl.err
			dl.mu.Unlock()
			if err != nil {
				dl.close(true)
				return nil, err
			}
			dl.close(false)
			return openMP4Stream(cachePath)
		}
	}

	r := &downloadReader{d: dl}
	dec, info, err := aacm4a.NewSeekableDecoder(r)
	if err != nil {
		// Wait for up to 350 KB if header was slightly larger
		dl.mu.Lock()
		dlErr := dl.err
		if dlErr == nil {
			for dl.n < 350*1024 && !dl.done {
				dl.cond.Wait()
			}
			dlErr = dl.err
		}
		dl.mu.Unlock()
		if dlErr != nil {
			dl.close(true)
			return nil, dlErr
		}
		r.pos = 0
		dec, info, err = aacm4a.NewSeekableDecoder(r)
		if err != nil {
			dl.close(true)
			return nil, err
		}
	}

	sr := info.SampleRate
	if sr <= 0 {
		sr = 44100
	}
	ch := info.Channels
	if ch <= 0 {
		ch = 2
	}
	totalFrames := int64(info.Duration.Seconds() * float64(sr))
	if totalFrames <= 0 && durationMs > 0 {
		totalFrames = durationMs * int64(sr) / 1000
	}

	return &mp4Stream{
		closer:      &downloadCloser{d: dl},
		dec:         dec,
		sampleRate:  sr,
		channels:    ch,
		totalFrames: totalFrames,
		spectrum:    make([]float32, 16),
		cancel:      dl.cancel,
	}, nil
}

// DownloadToFile downloads the audio at u to destPath through a temporary
// sibling, calling progress with the bytes written so far. The file appears
// at destPath only once the whole body arrived. The download reuses the
// chunked path of a streamed track, so a fresh media URL that refuses its
// first ranges is retried rather than lost.
func DownloadToFile(ctx context.Context, u, destPath string, contentLength int64, progress func(int64)) error {
	dl, err := startDownloadAt(ctx, u, destPath, destPath+".cache.part", contentLength)
	if err != nil {
		return err
	}
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		dl.mu.Lock()
		n, done, dlErr := dl.n, dl.done, dl.err
		dl.mu.Unlock()
		if progress != nil {
			progress(n)
		}
		if done {
			if dlErr != nil {
				dl.close(true)
				return dlErr
			}
			dl.close(false)
			return nil
		}
		select {
		case <-ctx.Done():
			dl.close(true)
			return ctx.Err()
		case <-tick.C:
		}
	}
}
