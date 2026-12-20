package ytmusic

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SABR (server-side adaptive bitrate) over UMP, as the web player serves
// it: a POST of a protobuf VideoPlaybackAbrRequest and a stream of framed
// parts back. The field numbers follow the public protocol descriptions the
// community clients use.

type sabrClientInfo struct {
	clientName    string
	clientID      int
	clientVersion string
	userAgent     string
	osName        string
	osVersion     string
	deviceMake    string
	deviceModel   string
	androidSDK    int
}

// webSABRClient is the browser client SABR speaks as. The visionOS and
// mobile clients answer LOGIN_REQUIRED often enough that a web session is the
// reliable one.
var webSABRClient = sabrClientInfo{
	clientName:    "WEB",
	clientID:      1,
	clientVersion: webClientVersion,
	userAgent:     defaultUserAgent,
}

// webClientVersion is the current www.youtube.com web player version; the
// player request and the SABR stream both speak as this client.
const webClientVersion = "2.20261217.11.00"

// SabrFormat is one audio format of a SABR session.
type SabrFormat struct {
	Itag             int
	LastModified     int64
	ContentLength    int64
	ApproxDurationMs int64
	SampleRate       int
	Channels         int
	Bitrate          int64
}

// SabrStream carries what a SABR download needs.
type SabrStream struct {
	VideoID         string
	VisitorData     string
	URL             string
	UstreamerConfig []byte
	Format          SabrFormat
	// client is the client whose player response named the stream, so that
	// the SABR request speaks as the same one.
	client sabrClientInfo
	// started is when the SABR session began, for the ABR state's clocks.
	started time.Time
	// sabrContexts and sabrContextActive are the contexts the server has
	// handed the stream and the ones it wants sent back.
	sabrContexts      map[int][]byte
	sabrContextActive map[int]bool
}

// sabrParts are the UMP part types this client understands.
const (
	umpMediaHeader       = 20
	umpMedia             = 21
	umpNext              = 35
	umpFormatInit        = 42
	umpRedirect          = 43
	umpSabrError         = 44
	umpSabrContextUpdate = 57
	umpProtection        = 58
	umpSabrContextPolicy = 59
)

type umpPart struct {
	typ     int
	payload []byte
}

type sabrMediaHeader struct {
	headerID    int
	seq         int
	init        bool
	content     int64
	startMs     int64
	durMs       int64
	offset      int64
	startOffset int64
	written     int64
}

// protoBuf is a minimal protobuf wire writer.
type protoBuf struct{ bytes.Buffer }

func (p *protoBuf) varint(v uint64) {
	for v >= 0x80 {
		p.WriteByte(byte(v) | 0x80)
		v >>= 7
	}
	p.WriteByte(byte(v))
}

func (p *protoBuf) tag(field, wire int) { p.varint(uint64(field<<3 | wire)) }

func (p *protoBuf) uint(field int, v uint64) {
	p.tag(field, 0)
	p.varint(v)
}

func (p *protoBuf) bytes(field int, b []byte) {
	p.tag(field, 2)
	p.varint(uint64(len(b)))
	p.Write(b)
}

func (p *protoBuf) str(field int, s string) { p.bytes(field, []byte(s)) }

type protoValue struct {
	varint uint64
	bytes  []byte
}

// protoRepeatedInts reads an int32 field that may be repeated or packed.
func protoRepeatedInts(values []protoValue) []int {
	var out []int
	for _, v := range values {
		if v.bytes == nil {
			out = append(out, int(v.varint))
			continue
		}
		for pos := 0; pos < len(v.bytes); {
			n, w := readVarint(v.bytes[pos:])
			if w == 0 {
				break
			}
			out = append(out, int(n))
			pos += w
		}
	}
	return out
}

func protoParse(b []byte) (map[int][]protoValue, error) {
	out := map[int][]protoValue{}
	for pos := 0; pos < len(b); {
		tag, n := readVarint(b[pos:])
		if n == 0 {
			return nil, errors.New("sabr: bad protobuf tag")
		}
		pos += n
		field := int(tag >> 3)
		switch tag & 7 {
		case 0:
			v, n := readVarint(b[pos:])
			if n == 0 {
				return nil, errors.New("sabr: bad protobuf varint")
			}
			pos += n
			out[field] = append(out[field], protoValue{varint: v})
		case 2:
			ln, n := readVarint(b[pos:])
			if n == 0 {
				return nil, errors.New("sabr: bad protobuf bytes")
			}
			pos += n
			if ln > uint64(len(b)-pos) {
				return nil, errors.New("sabr: bad protobuf bytes")
			}
			out[field] = append(out[field], protoValue{bytes: b[pos : pos+int(ln)]})
			pos += int(ln)
		case 1:
			if len(b)-pos < 8 {
				return nil, errors.New("sabr: bad protobuf fixed64")
			}
			pos += 8
		case 5:
			if len(b)-pos < 4 {
				return nil, errors.New("sabr: bad protobuf fixed32")
			}
			pos += 4
		default:
			return nil, fmt.Errorf("sabr: unsupported protobuf wire type %d", tag&7)
		}
	}
	return out, nil
}

func readVarint(b []byte) (uint64, int) {
	var v uint64
	for i := 0; i < len(b) && i < 10; i++ {
		v |= uint64(b[i]&0x7f) << (7 * i)
		if b[i] < 0x80 {
			return v, i + 1
		}
	}
	return 0, 0
}

// readUMPVarint reads UMP's length varint, whose leading bits carry the
// width (unlike protobuf's LEB128).
func readUMPVarint(b []byte, pos int) (v, size int, ok bool) {
	if pos >= len(b) {
		return 0, 0, false
	}
	b0 := b[pos]
	size = 1
	switch {
	case b0 >= 240:
		size = 5
	case b0 >= 224:
		size = 4
	case b0 >= 192:
		size = 3
	case b0 >= 128:
		size = 2
	}
	if pos+size > len(b) {
		return 0, 0, false
	}
	var size64 int64
	switch size {
	case 1:
		size64 = int64(b0)
	case 2:
		size64 = int64(b0&0x3f) + int64(b[pos+1])*64
	case 3:
		size64 = int64(b0&0x1f) + int64(b[pos+1])*32 + int64(b[pos+2])*8192
	case 4:
		size64 = int64(b0&0x0f) + int64(b[pos+1])*16 + int64(b[pos+2])*4096 + int64(b[pos+3])*1048576
	case 5:
		size64 = int64(b[pos+1]) + int64(b[pos+2])*256 + int64(b[pos+3])*65536 + int64(b[pos+4])*16777216
	}
	if size64 > math.MaxInt32 {
		return 0, 0, false
	}
	return int(size64), size, true
}

func parseUMP(b []byte) ([]umpPart, error) {
	var parts []umpPart
	for pos := 0; pos < len(b); {
		typ, n, ok := readUMPVarint(b, pos)
		if !ok {
			return nil, errors.New("sabr: truncated UMP header")
		}
		pos += n
		size, n, ok := readUMPVarint(b, pos)
		if !ok || size < 0 || pos+n+size > len(b) {
			return nil, errors.New("sabr: truncated UMP payload")
		}
		pos += n
		parts = append(parts, umpPart{typ: typ, payload: b[pos : pos+size]})
		pos += size
	}
	return parts, nil
}

func decodeBase64Any(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "=")); err == nil {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "=")); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}

func decodePoToken(token string) ([]byte, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, errors.New("sabr: empty po token")
	}
	return decodeBase64Any(token)
}

// freshVisitorData asks the music web client for a visitor id. A guest
// visitor is fetched without the signed-in session; a signed-in session uses
// its own.
func (c *Client) freshVisitorData(ctx context.Context, videoID string, guest bool) (string, error) {
	var (
		data []byte
		err  error
	)
	if guest {
		data, err = c.guestPost(ctx, "next", map[string]any{"videoId": videoID})
	} else {
		data, err = c.post(ctx, "next", map[string]any{"videoId": videoID}, nil)
	}
	if err != nil {
		return "", err
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return "", err
	}
	rc, _ := root["responseContext"].(map[string]any)
	visitor, _ := rc["visitorData"].(string)
	if visitor == "" {
		return "", errors.New("sabr: no visitorData in response")
	}
	return visitor, nil
}

func pickSabrAudio(sd map[string]any) (SabrFormat, bool) {
	items, _ := sd["adaptiveFormats"].([]any)
	var best SabrFormat
	found := false
	for _, raw := range items {
		f, _ := raw.(map[string]any)
		mime, _ := f["mimeType"].(string)
		if !strings.HasPrefix(mime, "audio/mp4") {
			continue
		}
		itag, _ := f["itag"].(float64)
		if int(itag) != 140 {
			continue
		}
		best.Itag = int(itag)
		if lm, ok := f["lastModified"].(string); ok {
			best.LastModified, _ = strconv.ParseInt(lm, 10, 64)
		}
		if cl, ok := f["contentLength"].(string); ok {
			best.ContentLength, _ = strconv.ParseInt(cl, 10, 64)
		}
		if d, ok := f["approxDurationMs"].(string); ok {
			best.ApproxDurationMs, _ = strconv.ParseInt(d, 10, 64)
		}
		if sr, ok := f["audioSampleRate"].(string); ok {
			best.SampleRate, _ = strconv.Atoi(sr)
		}
		if ch, ok := f["audioChannels"].(float64); ok {
			best.Channels = int(ch)
		}
		if br, ok := f["bitrate"].(float64); ok {
			best.Bitrate = int64(br)
		}
		found = true
	}
	if !found {
		return SabrFormat{}, false
	}
	if best.SampleRate == 0 {
		best.SampleRate = 44100
	}
	if best.Channels == 0 {
		best.Channels = 2
	}
	return best, true
}

// webPlayer asks the WEB client on youtube.com to play the track, as the page
// does: with the player script's signature timestamp, a visitor, and the
// signed-in session when there is one.
func (c *Client) webPlayer(ctx context.Context, videoID, visitor string) (map[string]any, error) {
	c.mu.RLock()
	solver := c.webSolver
	lang, region := c.language, c.region
	c.mu.RUnlock()
	if solver == nil {
		return nil, errors.New("web player: no player script solver")
	}
	sts, err := solver.SignatureTimestamp(ctx)
	if err != nil {
		return nil, fmt.Errorf("web player: signature timestamp: %w", err)
	}
	payload := map[string]any{
		"context": map[string]any{"client": map[string]any{
			"clientName":    webSABRClient.clientName,
			"clientVersion": webSABRClient.clientVersion,
			"hl":            lang,
			"gl":            region,
			"visitorData":   visitor,
		}},
		"videoId":        videoID,
		"contentCheckOk": true,
		"racyCheckOk":    true,
		"playbackContext": map[string]any{"contentPlaybackContext": map[string]any{
			"signatureTimestamp": sts,
		}},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, youtubeBaseURL+"player?alt=json", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("X-YouTube-Client-Name", strconv.Itoa(webSABRClient.clientID))
	req.Header.Set("X-YouTube-Client-Version", webSABRClient.clientVersion)
	req.Header.Set("X-Goog-Visitor-Id", visitor)
	req.Header.Set("Origin", "https://www.youtube.com")
	req.Header.Set("Referer", "https://www.youtube.com/")
	c.setPlayerAuthOrigin(req, "https://www.youtube.com")
	resp, err := c.httpDo(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("web player: HTTP %d", resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) resolveSabr(ctx context.Context, videoID, visitor string) (*SabrStream, error) {
	resp, err := c.webPlayer(ctx, videoID, visitor)
	client := webSABRClient
	if err != nil {
		return nil, err
	}
	ps, _ := resp["playabilityStatus"].(map[string]any)
	if status, _ := ps["status"].(string); status != "OK" {
		if status == "UNPLAYABLE" {
			return nil, fmt.Errorf("sabr player: %w", ErrUnavailable)
		}
		return nil, &sabrPlaybackError{status: status}
	}
	sd, _ := resp["streamingData"].(map[string]any)
	if sd == nil {
		return nil, fmt.Errorf("%w: no streamingData", errSabrNoStream)
	}
	sabrURL, _ := sd["serverAbrStreamingUrl"].(string)
	if sabrURL == "" {
		return nil, fmt.Errorf("%w: no serverAbrStreamingUrl", errSabrNoStream)
	}
	sabrURL, err = c.solveNURL(ctx, sabrURL)
	if err != nil {
		return nil, err
	}
	format, ok := pickSabrAudio(sd)
	if !ok {
		return nil, fmt.Errorf("%w: no AAC audio format", errSabrNoStream)
	}
	ust := ""
	if pc, ok := resp["playerConfig"].(map[string]any); ok {
		if mc, ok := pc["mediaCommonConfig"].(map[string]any); ok {
			if mu, ok := mc["mediaUstreamerRequestConfig"].(map[string]any); ok {
				ust, _ = mu["videoPlaybackUstreamerConfig"].(string)
			}
		}
	}
	if ust == "" {
		return nil, fmt.Errorf("%w: no ustreamer config", errSabrNoStream)
	}
	ustBytes, err := decodeBase64Any(ust)
	if err != nil {
		return nil, err
	}
	return &SabrStream{
		VideoID:         videoID,
		VisitorData:     visitor,
		URL:             sabrURL,
		UstreamerConfig: ustBytes,
		Format:          format,
		client:          client,
		started:         time.Now(),
	}, nil
}

func (c *Client) sabrRequest(s *SabrStream, pot []byte, cookie []byte, playerTimeMs, bufEndMs int64, lastSeq, endSeg int) []byte {
	var req protoBuf
	var cas protoBuf
	cas.uint(28, uint64(playerTimeMs))
	cas.uint(40, 1)
	elapsedMs := int64(0)
	if !s.started.IsZero() {
		elapsedMs = time.Since(s.started).Milliseconds()
	}
	cas.uint(23, 2000000) // bandwidthEstimateBytesPerSec
	var mc, afc protoBuf
	afc.uint(1, 1) // AAC
	if s.Format.Channels > 0 {
		afc.uint(2, uint64(s.Format.Channels))
	}
	mc.bytes(2, afc.Bytes())
	mc.uint(4, 3) // hdrModeBitmask
	cas.bytes(38, mc.Bytes())
	cas.uint(29, uint64(elapsedMs))
	cas.uint(36, uint64(elapsedMs))
	cas.uint(39, uint64(elapsedMs))
	cas.uint(34, 2) // visibility: fullscreen
	cas.uint(71, 1) // enableSabrHostFallback
	req.bytes(1, cas.Bytes())

	var fid protoBuf
	fid.uint(1, uint64(s.Format.Itag))
	if s.Format.LastModified > 0 {
		fid.uint(2, uint64(s.Format.LastModified))
	}
	if lastSeq > 0 {
		req.bytes(2, fid.Bytes())
		var br protoBuf
		br.bytes(1, fid.Bytes())
		br.uint(2, 0)
		br.uint(3, uint64(bufEndMs))
		br.uint(4, 1)
		br.uint(5, uint64(lastSeq))
		var tr protoBuf
		tr.uint(1, 0)
		tr.uint(2, uint64(bufEndMs))
		tr.uint(3, 1000)
		br.bytes(6, tr.Bytes())
		req.bytes(3, br.Bytes())
		req.uint(4, uint64(playerTimeMs))
	}
	req.bytes(5, s.UstreamerConfig)
	req.bytes(16, fid.Bytes())

	client := s.client
	if client.clientID == 0 {
		client = webSABRClient
	}
	var ci protoBuf
	if client.deviceMake != "" {
		ci.str(12, client.deviceMake)
	}
	if client.deviceModel != "" {
		ci.str(13, client.deviceModel)
	}
	ci.uint(16, uint64(client.clientID))
	ci.str(17, client.clientVersion)
	if client.osName != "" {
		ci.str(18, client.osName)
	}
	if client.osVersion != "" {
		ci.str(19, client.osVersion)
	}
	var sc protoBuf
	sc.bytes(1, ci.Bytes())
	if len(pot) > 0 {
		sc.bytes(2, pot)
	}
	if len(cookie) > 0 {
		sc.bytes(3, cookie)
	}
	if len(s.sabrContexts) > 0 {
		types := make([]int, 0, len(s.sabrContexts))
		for typ := range s.sabrContexts {
			types = append(types, typ)
		}
		slices.Sort(types)
		for _, typ := range types {
			var ctx protoBuf
			ctx.uint(1, uint64(typ))
			ctx.bytes(2, s.sabrContexts[typ])
			if s.sabrContextActive[typ] {
				sc.bytes(5, ctx.Bytes())
			} else {
				sc.uint(6, uint64(typ))
			}
		}
	}
	req.bytes(19, sc.Bytes())
	return req.Bytes()
}

// SabrSession is a SABR download in progress, read as a growing file: a
// reader waits for the bytes it needs while the loop fills them in.
type SabrSession struct {
	mu        sync.Mutex
	cond      *sync.Cond
	fileMu    sync.RWMutex
	file      *os.File
	path      string
	tempPath  string
	published bool
	total     int64
	pos       int64
	covered   []sabrInterval
	index     []sabrSegment
	initOff   int64
	initLen   int64
	ready     chan struct{}
	readyOnce sync.Once
	doneCh    chan struct{}
	done      bool
	err       error
	cacheErr  error
	cancel    context.CancelFunc
	closed    bool
}

type sabrInterval struct{ start, end int64 }

type sabrSegment struct {
	startMs, durMs, offset, length int64
}

func newSabrSession(dest string, total int64) (*SabrSession, error) {
	if total <= 0 {
		return nil, errors.New("sabr: invalid content length")
	}
	dir := filepath.Dir(dest)
	base := filepath.Base(dest)
	f, err := os.CreateTemp(dir, base+".*.tmp")
	if err != nil {
		return nil, err
	}
	tempPath := f.Name()
	if err := f.Truncate(total); err != nil {
		_ = f.Close()
		_ = os.Remove(tempPath)
		return nil, err
	}
	s := &SabrSession{
		file:     f,
		path:     dest,
		tempPath: tempPath,
		total:    total,
		ready:    make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
	s.cond = sync.NewCond(&s.mu)
	return s, nil
}

func (s *SabrSession) signalReady() { s.readyOnce.Do(func() { close(s.ready) }) }

func (s *SabrSession) mark(off, n int64) bool {
	if n <= 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	before := s.coveredBytesLocked()
	s.covered = append(s.covered, sabrInterval{start: off, end: off + n})
	slices.SortFunc(s.covered, func(a, b sabrInterval) int {
		if c := cmp.Compare(a.start, b.start); c != 0 {
			return c
		}
		return cmp.Compare(a.end, b.end)
	})
	merged := s.covered[:0]
	for _, iv := range s.covered {
		if len(merged) == 0 || iv.start > merged[len(merged)-1].end {
			merged = append(merged, iv)
			continue
		}
		if iv.end > merged[len(merged)-1].end {
			merged[len(merged)-1].end = iv.end
		}
	}
	s.covered = merged
	after := s.coveredBytesLocked()
	s.cond.Broadcast()
	return after > before
}

func (s *SabrSession) coveredBytesLocked() int64 {
	var n int64
	for _, iv := range s.covered {
		n += iv.end - iv.start
	}
	return n
}

func (s *SabrSession) coveredLocked(off, n int64) bool {
	if off < 0 || n <= 0 || off > s.total || n > s.total-off {
		return false
	}
	end := off + n
	for _, iv := range s.covered {
		if iv.start <= off && iv.end >= end {
			return true
		}
		if iv.start > off {
			return false
		}
	}
	return false
}

func (s *SabrSession) isRangeCovered(off, n int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.coveredLocked(off, n)
}

func (s *SabrSession) isComplete() bool {
	return s.total > 0 && s.isRangeCovered(0, s.total)
}

func (s *SabrSession) wait(off, n int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		if s.err != nil {
			return s.err
		}
		if s.coveredLocked(off, n) {
			return nil
		}
		if s.done {
			return io.ErrUnexpectedEOF
		}
		s.cond.Wait()
	}
}

func (s *SabrSession) writeAt(p []byte, off int64) (bool, error) {
	if off < 0 || off > s.total || int64(len(p)) > s.total-off {
		return false, errors.New("sabr: write out of bounds")
	}
	if len(p) == 0 {
		return false, nil
	}
	s.fileMu.RLock()
	f := s.file
	if f == nil {
		s.fileMu.RUnlock()
		return false, errors.New("sabr: session closed")
	}
	_, err := f.WriteAt(p, off)
	s.fileMu.RUnlock()
	if err != nil {
		return false, err
	}
	return s.mark(off, int64(len(p))), nil
}

func (s *SabrSession) addSegment(startMs, durMs, offset, length int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, seg := range s.index {
		if seg.offset == offset {
			return
		}
	}
	s.index = append(s.index, sabrSegment{startMs: startMs, durMs: durMs, offset: offset, length: length})
	slices.SortFunc(s.index, func(a, b sabrSegment) int {
		return cmp.Compare(a.startMs, b.startMs)
	})
}

func (s *SabrSession) setInit(offset, length int64) {
	if length <= 0 {
		return
	}
	s.mu.Lock()
	s.initOff, s.initLen = offset, length
	s.mu.Unlock()
}

// SeekPoint returns the segment covering ms.
func (s *SabrSession) SeekPoint(ms int64) (offset, startMs int64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.index) == 0 {
		return 0, 0, false
	}
	seg := s.index[0]
	for _, candidate := range s.index {
		if candidate.startMs > ms {
			break
		}
		seg = candidate
	}
	return seg.offset, seg.startMs, true
}

func (s *SabrSession) InitRange() (offset, length int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.initOff, s.initLen
}

func (s *SabrSession) Total() int64 { return s.total }

// ReadAt waits for the requested range to arrive, then reads it.
func (s *SabrSession) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= s.total {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > s.total-off {
		n = s.total - off
	}
	if n == 0 {
		return 0, nil
	}
	if err := s.wait(off, n); err != nil {
		return 0, err
	}
	s.fileMu.RLock()
	defer s.fileMu.RUnlock()
	if s.file == nil {
		return 0, errors.New("sabr: session closed")
	}
	return s.file.ReadAt(p[:n], off)
}

func (s *SabrSession) Read(p []byte) (int, error) {
	s.mu.Lock()
	pos := s.pos
	s.mu.Unlock()
	n, err := s.ReadAt(p, pos)
	s.mu.Lock()
	s.pos += int64(n)
	s.mu.Unlock()
	return n, err
}

func (s *SabrSession) Seek(offset int64, whence int) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var pos int64
	switch whence {
	case io.SeekStart:
		pos = offset
	case io.SeekCurrent:
		pos = s.pos + offset
	case io.SeekEnd:
		pos = s.total + offset
	default:
		return 0, errors.New("sabr: invalid seek")
	}
	if pos < 0 {
		return 0, errors.New("sabr: negative seek")
	}
	s.pos = pos
	return pos, nil
}

func (s *SabrSession) finish(err error) {
	s.mu.Lock()
	s.done = true
	s.err = err
	s.mu.Unlock()
	s.cond.Broadcast()
	s.signalReady()
	close(s.doneCh)
}

// Wait blocks until the download finishes or ctx is done.
func (s *SabrSession) Wait(ctx context.Context) error {
	select {
	case <-s.doneCh:
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.done {
			return errors.New("sabr: session closed")
		}
		return s.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// publish atomically moves the completed temporary file into dest, writes the
// completion marker, and reopens dest while synchronizing with active readers
// so Windows renames succeed without breaking concurrent reads.
func (s *SabrSession) publish(sizeStr string) error {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()

	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return errors.New("sabr: session closed")
	}

	if s.file != nil {
		_ = s.file.Close()
		s.file = nil
	}

	if err := os.Rename(s.tempPath, s.path); err != nil {
		// If caching fails (e.g. target open elsewhere on Windows or temp file
		// removed), keep the session readable from its temp file when possible.
		if f, openErr := os.Open(s.tempPath); openErr == nil {
			s.file = f
			s.mu.Lock()
			s.cacheErr = fmt.Errorf("sabr: publish failed: %w", err)
			s.mu.Unlock()
			log.Printf("sabr: cache publish failed (%v); keeping temporary stream file", err)
			return nil
		}
		if _, ok := drainedFile("", s.path); ok {
			if f, openErr := os.Open(s.path); openErr == nil {
				s.file = f
				s.published = true
				return nil
			}
		}
		return fmt.Errorf("sabr: publish failed: %w", err)
	}

	s.published = true
	if okTmp, err := os.CreateTemp(filepath.Dir(s.path), filepath.Base(s.path)+".ok.*.tmp"); err == nil {
		okTmpName := okTmp.Name()
		_, werr := okTmp.WriteString(sizeStr)
		cerr := okTmp.Close()
		if werr == nil && cerr == nil {
			if rerr := os.Rename(okTmpName, s.path+".ok"); rerr != nil {
				_ = os.Remove(okTmpName)
				_ = os.WriteFile(s.path+".ok", []byte(sizeStr), 0o644)
			}
		} else {
			_ = os.Remove(okTmpName)
		}
	} else {
		_ = os.WriteFile(s.path+".ok", []byte(sizeStr), 0o644)
	}

	f, err := os.Open(s.path)
	if err != nil {
		return fmt.Errorf("sabr: reopen published file: %w", err)
	}
	s.file = f
	return nil
}

// Close stops the download and drops its temporary file if unpublished.
func (s *SabrSession) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	if s.err == nil {
		s.err = errors.New("sabr: session closed")
	}
	cancel := s.cancel
	s.cond.Broadcast()
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.fileMu.Lock()
	f := s.file
	s.file = nil
	published := s.published
	tempPath := s.tempPath
	s.fileMu.Unlock()
	var err error
	if f != nil {
		err = f.Close()
	}
	if !published && tempPath != "" {
		_ = os.Remove(tempPath)
	}
	return err
}

// startSabrSession starts draining and returns once the first segment is in.
func (c *Client) startSabrSession(ctx context.Context, stream *SabrStream, token, dest string) (*SabrSession, error) {
	if stream.Format.ContentLength <= 0 {
		return nil, errors.New("sabr: unknown content length")
	}
	sess, err := newSabrSession(dest, stream.Format.ContentLength)
	if err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	sess.cancel = cancel
	size := strconv.FormatInt(stream.Format.ContentLength, 10)
	go func() {
		err := c.runSabr(runCtx, stream, token, sess)
		if err == nil {
			err = sess.publish(size)
		}
		sess.finish(err)
	}()
	select {
	case <-sess.ready:
		sess.mu.Lock()
		err := sess.err
		sess.mu.Unlock()
		if err != nil {
			sess.Close()
			return nil, err
		}
		return sess, nil
	case <-runCtx.Done():
		sess.Close()
		return nil, runCtx.Err()
	case <-time.After(20 * time.Second):
		sess.Close()
		return nil, errors.New("sabr: first segment timed out")
	}
}

// DownloadSabr drains a SABR session into dest, for callers that want the
// whole file first.
func (c *Client) DownloadSabr(ctx context.Context, s *SabrStream, token string, dest string) error {
	sess, err := c.startSabrSession(ctx, s, token, dest)
	if err != nil {
		return err
	}
	defer sess.Close()
	sess.mu.Lock()
	for !sess.done {
		sess.cond.Wait()
	}
	err = errors.Join(sess.err, sess.cacheErr)
	sess.mu.Unlock()
	return err
}

func (c *Client) runSabr(ctx context.Context, s *SabrStream, token string, sess *SabrSession) error {
	var (
		pot []byte
		err error
	)
	if token != "" {
		pot, err = decodePoToken(token)
		if err != nil {
			return err
		}
	}
	client := &http.Client{Timeout: 60 * time.Second, Transport: c.httpTransport()}
	type sabrSegMeta struct {
		offset  int64
		length  int64
		startMs int64
		durMs   int64
	}
	segMeta := map[int]sabrSegMeta{}
	var initMeta struct {
		known  bool
		offset int64
		length int64
	}
	playerTimeMs, bufEndMs := int64(0), int64(0)
	lastSeq, endSeg := 0, 0
	var playbackCookie []byte
	rawURL := s.URL
	dry := 0
	backoff := time.Duration(0)
	requestNumber := 0
	reMinted := false
	if s.sabrContexts == nil {
		s.sabrContexts = map[int][]byte{}
	}
	if s.sabrContextActive == nil {
		s.sabrContextActive = map[int]bool{}
	}
	for iter := 0; iter < 400 && dry < 10; iter++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if backoff > 0 {
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
			backoff = 0
		}
		body := c.sabrRequest(s, pot, playbackCookie, playerTimeMs, bufEndMs, lastSeq, endSeg)
		reqURL := rawURL
		if u, err := url.Parse(reqURL); err == nil {
			q := u.Query()
			q.Set("rn", strconv.Itoa(requestNumber))
			u.RawQuery = q.Encode()
			reqURL = u.String()
		}
		requestNumber++
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/x-protobuf")
		req.Header.Set("Accept", "application/vnd.yt-ump")
		req.Header.Set("Accept-Encoding", "identity")
		ua := s.client.userAgent
		if ua == "" {
			ua = webSABRClient.userAgent
		}
		req.Header.Set("User-Agent", ua)
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		data, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return readErr
		}
		if resp.StatusCode >= 400 {
			return &sabrStatusError{code: resp.StatusCode}
		}
		parts, err := parseUMP(data)
		if err != nil {
			return err
		}
		headers := map[int]*sabrMediaHeader{}
		redirect := ""
		progress := false
		for _, p := range parts {
			switch p.typ {
			case umpMediaHeader:
				fields, err := protoParse(p.payload)
				if err != nil {
					return err
				}
				h := &sabrMediaHeader{}
				if v := fields[1]; len(v) > 0 {
					h.headerID = int(v[0].varint)
				}
				if v := fields[9]; len(v) > 0 {
					if v[0].varint > math.MaxInt {
						return errors.New("sabr: invalid segment sequence")
					}
					h.seq = int(v[0].varint)
				}
				if v := fields[8]; len(v) > 0 {
					h.init = v[0].varint != 0
				}
				if v := fields[14]; len(v) > 0 {
					if v[0].varint > math.MaxInt64 {
						return errors.New("sabr: invalid media content length")
					}
					h.content = int64(v[0].varint)
				}
				if v := fields[6]; len(v) > 0 {
					if v[0].varint > math.MaxInt64 {
						return errors.New("sabr: invalid media offset")
					}
					h.offset = int64(v[0].varint)
				}
				if h.offset < 0 || h.content < 0 || h.offset > sess.total || h.content > sess.total-h.offset {
					return errors.New("sabr: media header out of bounds")
				}
				h.startOffset = h.offset
				if tr := fields[15]; len(tr) > 0 {
					tf, err := protoParse(tr[0].bytes)
					if err == nil {
						ts := int64(1000)
						if v := tf[3]; len(v) > 0 && v[0].varint > 0 && v[0].varint <= math.MaxInt64 {
							ts = int64(v[0].varint)
						}
						if v := tf[1]; len(v) > 0 && v[0].varint <= math.MaxInt64/1000 {
							h.startMs = int64(v[0].varint) * 1000 / ts
						}
						if v := tf[2]; len(v) > 0 && v[0].varint <= math.MaxInt64/1000 {
							h.durMs = int64(v[0].varint) * 1000 / ts
						}
					}
				}
				if h.init {
					if !initMeta.known && h.content > 0 {
						initMeta.known = true
						initMeta.offset = h.offset
						initMeta.length = h.content
					}
				} else {
					if h.seq <= 0 {
						return errors.New("sabr: invalid segment sequence")
					}
					sess.addSegment(h.startMs, h.durMs, h.offset, h.content)
					if _, exists := segMeta[h.seq]; !exists {
						segMeta[h.seq] = sabrSegMeta{
							offset:  h.offset,
							length:  h.content,
							startMs: h.startMs,
							durMs:   h.durMs,
						}
					}
				}
				headers[h.headerID] = h
			case umpMedia:
				id, n, ok := readUMPVarint(p.payload, 0)
				if !ok {
					continue
				}
				h := headers[id]
				if h == nil {
					continue
				}
				chunk := p.payload[n:]
				if h.content > 0 && int64(len(chunk)) > h.content-h.written {
					return errors.New("sabr: media chunk exceeds header length")
				}
				if h.init {
					if initMeta.known && sess.isRangeCovered(initMeta.offset, initMeta.length) {
						continue
					}
					grew, err := sess.writeAt(chunk, h.offset)
					if err != nil {
						return err
					}
					if grew {
						progress = true
					}
					h.offset += int64(len(chunk))
					h.written += int64(len(chunk))
					if initMeta.known {
						if sess.isRangeCovered(initMeta.offset, initMeta.length) {
							sess.setInit(initMeta.offset, initMeta.length)
						}
					} else if h.written > 0 {
						sess.setInit(h.startOffset, h.written)
					}
					continue
				}
				if seg, exists := segMeta[h.seq]; exists && seg.length > 0 && sess.isRangeCovered(seg.offset, seg.length) {
					continue
				}
				grew, err := sess.writeAt(chunk, h.offset)
				if err != nil {
					return err
				}
				if grew {
					progress = true
				}
				h.offset += int64(len(chunk))
				h.written += int64(len(chunk))
			case umpFormatInit:
				if fields, err := protoParse(p.payload); err == nil {
					if v := fields[4]; len(v) > 0 {
						if v[0].varint > math.MaxInt {
							return errors.New("sabr: invalid end segment")
						}
						endSeg = int(v[0].varint)
					}
				}
			case umpNext:
				if fields, err := protoParse(p.payload); err == nil {
					if v := fields[4]; len(v) > 0 {
						backoff = time.Duration(v[0].varint) * time.Millisecond
					}
					if v := fields[7]; len(v) > 0 {
						playbackCookie = v[0].bytes
					}
				}
			case umpRedirect:
				if _, n, ok := readUMPVarint(p.payload, 1); ok {
					redirect = string(p.payload[1+n:])
				}
			case umpProtection:
				if fields, err := protoParse(p.payload); err == nil {
					if v := fields[1]; len(v) > 0 {
						if v[0].varint >= 2 && !reMinted {
							reMinted = true
							c.mu.RLock()
							tokens := c.sabrTokens
							c.mu.RUnlock()
							if tokens != nil {
								token, err := tokens.Token(ctx, s.VideoID)
								if err != nil {
									return err
								}
								pot, err = decodePoToken(token)
								if err != nil {
									return err
								}
							}
						}
						if v[0].varint >= 3 {
							return errSabrAttestation
						}
					}
				}
			case umpSabrError:
				return fmt.Errorf("%w: %x", errSabrRejected, p.payload)
			case umpSabrContextUpdate:
				if fields, err := protoParse(p.payload); err == nil {
					typ := 0
					if v := fields[1]; len(v) > 0 {
						typ = int(v[0].varint)
					}
					var value []byte
					if v := fields[3]; len(v) > 0 {
						value = v[0].bytes
					}
					sendByDefault := false
					if v := fields[4]; len(v) > 0 && v[0].varint != 0 {
						sendByDefault = true
					}
					writePolicy := 0
					if v := fields[5]; len(v) > 0 {
						writePolicy = int(v[0].varint)
					}
					if typ > 0 && len(value) > 0 && !(writePolicy == 2 && s.sabrContexts[typ] != nil) {
						s.sabrContexts[typ] = value
						if sendByDefault {
							s.sabrContextActive[typ] = true
						}
					}
				}
			case umpSabrContextPolicy:
				if fields, err := protoParse(p.payload); err == nil {
					for _, typ := range protoRepeatedInts(fields[1]) {
						s.sabrContextActive[typ] = true
					}
					for _, typ := range protoRepeatedInts(fields[2]) {
						delete(s.sabrContextActive, typ)
					}
					for _, typ := range protoRepeatedInts(fields[3]) {
						delete(s.sabrContexts, typ)
						delete(s.sabrContextActive, typ)
					}
				}
			}
		}
		for {
			seg, ok := segMeta[lastSeq+1]
			if !ok || seg.length <= 0 || !sess.isRangeCovered(seg.offset, seg.length) {
				break
			}
			lastSeq++
			if end := seg.startMs + seg.durMs; end > bufEndMs {
				bufEndMs = end
			}
			progress = true
		}
		initReady := !initMeta.known || sess.isRangeCovered(initMeta.offset, initMeta.length)
		if lastSeq >= 1 && initReady {
			sess.signalReady()
		}
		if redirect != "" && !progress {
			if solved, err := c.solveNURL(ctx, redirect); err != nil {
				return err
			} else {
				rawURL = solved
			}
			continue
		}
		if progress {
			dry = 0
		} else {
			dry++
		}
		// Report the end of the buffer as the player's position: the server
		// otherwise paces media by its readahead target and a cache download
		// would stop at that target instead of draining the track.
		playerTimeMs = bufEndMs
		if endSeg > 0 && lastSeq >= endSeg && sess.isComplete() {
			break
		}
	}
	if endSeg <= 0 || lastSeq < endSeg || !sess.isComplete() {
		return fmt.Errorf("sabr: incomplete (%d/%d segments)", lastSeq, endSeg)
	}
	return nil
}

// POTProvider mints PO tokens bound to a visitor data or a video id.
type POTProvider interface {
	Token(ctx context.Context, binding string) (string, error)
}

// SetSabr enables the SABR path: tokens supplies content-bound PO tokens when
// a stream asks for one, and dir holds the drained files.
func (c *Client) SetSabr(tokens POTProvider, dir string) {
	c.mu.Lock()
	c.sabrTokens = tokens
	c.sabrDir = dir
	c.mu.Unlock()
}

// WebPlayerSolver supplies what the web player needs from its current player
// script: the signature timestamp for player requests, and the solution of the
// n challenge in the player URLs it returns.
type WebPlayerSolver interface {
	// SignatureTimestamp returns the timestamp the player script signs
	// playback requests with.
	SignatureTimestamp(ctx context.Context) (int, error)
	// SolveN returns the value that replaces n in a player URL.
	SolveN(ctx context.Context, n string) (string, error)
}

// SetWebPlayerSolver sets the solver for the web player's player script.
// Without one, a signed-in session cannot use the web player's SABR stream.
func (c *Client) SetWebPlayerSolver(solver WebPlayerSolver) {
	c.mu.Lock()
	c.webSolver = solver
	c.mu.Unlock()
}

// solveNURL replaces the n challenge of a web player URL with its solution.
// A URL without an n is returned as it is.
func (c *Client) solveNURL(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	q := u.Query()
	n := q.Get("n")
	if n == "" {
		return raw, nil
	}
	c.mu.RLock()
	solver := c.webSolver
	c.mu.RUnlock()
	if solver == nil {
		return "", errors.New("sabr: web player URL needs an n solver")
	}
	solved, err := solver.SolveN(ctx, n)
	if err != nil {
		return "", fmt.Errorf("sabr: solve n: %w", err)
	}
	if solved == "" {
		return "", errors.New("sabr: empty n solution")
	}
	q.Set("n", solved)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// sabrStatusError is a SABR request the server answered with a status of its
// own: 403 says the token or the visitor was refused, 5xx says nothing of it.
type sabrStatusError struct{ code int }

func (e *sabrStatusError) Error() string { return "sabr: HTTP " + strconv.Itoa(e.code) }

// sabrPlaybackError is a player response that did not say OK.
type sabrPlaybackError struct{ status string }

func (e *sabrPlaybackError) Error() string { return "sabr player: " + e.status }

var (
	// errSabrAttestation says the stream wants attestation the request lacked.
	errSabrAttestation = errors.New("sabr: stream needs attestation")
	// errSabrRejected says the server refused the request itself.
	errSabrRejected = errors.New("sabr: the server rejected the request")
	// errSabrNoStream says the player response carried no stream to play.
	errSabrNoStream = errors.New("sabr player: no stream")
)

// What a failed attempt is worth.
const (
	// sabrRetryNo is for what another attempt cannot mend: a track that is not
	// there, a call the app cancelled, a server error no visitor changes.
	sabrRetryNo = iota
	// sabrRetryCredential is for a visitor or playback refused, which a fresh
	// visitor may pass where the one at hand did not.
	sabrRetryCredential
	// sabrRetryTransient is for a stream that did not come through while the
	// server did not refuse it: worth one more try as it is.
	sabrRetryTransient
)

// sabrRetryFor says what a failed attempt is worth.
func sabrRetryFor(err error) int {
	if errors.Is(err, ErrUnavailable) || errors.Is(err, context.Canceled) {
		return sabrRetryNo
	}
	var status *sabrStatusError
	if errors.As(err, &status) {
		switch status.code {
		case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
			return sabrRetryCredential
		}
		return sabrRetryNo
	}
	var playback *sabrPlaybackError
	if errors.As(err, &playback) {
		return sabrRetryCredential
	}
	if errors.Is(err, errSabrAttestation) || errors.Is(err, errSabrRejected) || errors.Is(err, errSabrNoStream) {
		return sabrRetryCredential
	}
	return sabrRetryTransient
}

// sabrVisitorTTL is how long a visitor serves the tracks of a session:
// visitors last hours, and a stream refused sooner asks for another.
const sabrVisitorTTL = 6 * time.Hour

// sabrCredential is the visitor the SABR path speaks as. One visitor serves
// the tracks of a session, where asking for one per track cost a request and
// a moment of the next track's start.
type sabrCredential struct {
	visitor string
	minted  time.Time
	gen     uint64
}

// sabrCredential returns the visitor to play with, asking for one when none
// is at hand or the one at hand has expired.
func (c *Client) sabrCredential(ctx context.Context, videoID string) (sabrCredential, error) {
	c.mu.RLock()
	provider, cred := c.sabrTokens, c.sabrCred
	c.mu.RUnlock()
	if provider == nil {
		return sabrCredential{}, errors.New("sabr: not configured")
	}
	if cred != nil && time.Since(cred.minted) < sabrVisitorTTL {
		return *cred, nil
	}

	// One lookup at a time: a second resolve waits for the visitor rather
	// than starting a window of its own.
	c.sabrCredMu.Lock()
	defer c.sabrCredMu.Unlock()
	c.mu.RLock()
	cred = c.sabrCred
	c.mu.RUnlock()
	if cred != nil && time.Since(cred.minted) < sabrVisitorTTL {
		return *cred, nil
	}

	visitor, err := c.freshVisitorData(ctx, videoID, c.Cookie() == "")
	if err != nil {
		return sabrCredential{}, err
	}
	// The web stream mints its content-bound PO token when the server asks
	// for attestation; no token is cached with the visitor.
	c.mu.Lock()
	c.sabrCredGen++
	cred = &sabrCredential{visitor: visitor, minted: time.Now(), gen: c.sabrCredGen}
	c.sabrCred = cred
	c.mu.Unlock()
	return *cred, nil
}

// dropSabrCredential forgets the visitor a refused stream used, unless another
// lookup replaced it meanwhile.
func (c *Client) dropSabrCredential(gen uint64) {
	c.mu.Lock()
	if c.sabrCred != nil && c.sabrCred.gen == gen {
		c.sabrCred = nil
	}
	c.mu.Unlock()
}

func (c *Client) sabrInfo(videoID, dest string, s *SabrStream) *StreamInfo {
	return &StreamInfo{
		VideoID:       videoID,
		Format:        "file",
		LocalPath:     dest,
		SampleRate:    s.Format.SampleRate,
		Channels:      s.Format.Channels,
		DurationMs:    s.Format.ApproxDurationMs,
		ContentLength: s.Format.ContentLength,
	}
}

func (c *Client) resolveSabrFile(ctx context.Context, videoID string) (*StreamInfo, error) {
	c.mu.RLock()
	tokens := c.sabrTokens
	dir := c.sabrDir
	c.mu.RUnlock()
	if tokens == nil || dir == "" {
		return nil, errors.New("sabr: not configured")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	// The id names a file: a crafted or corrupt one must not leave the cache.
	if videoID == "" || videoID != filepath.Base(videoID) || videoID == "." || videoID == ".." {
		return nil, fmt.Errorf("sabr: invalid video id %q", videoID)
	}
	dest := filepath.Join(dir, videoID+".m4a")

	// A track drained already plays from the file: no visitor, no token.
	if info, ok := drainedFile(videoID, dest); ok {
		now := time.Now()
		_ = os.Chtimes(dest, now, now)
		return info, nil
	}

	// One refusal with a visitor that answered before is the visitor's, and
	// the next attempt asks for another; anything else gets one more try with
	// the visitor at hand.
	var lastErr error
	for attempt := range 2 {
		cred, err := c.sabrCredential(ctx, videoID)
		if err != nil {
			return nil, err
		}
		info, err := c.resolvedSabrFile(ctx, videoID, dest, cred)
		if err == nil {
			return info, nil
		}
		lastErr = err
		switch sabrRetryFor(err) {
		case sabrRetryCredential:
			log.Printf("sabr: %v with the visitor at hand, asking for another", err)
			c.dropSabrCredential(cred.gen)
		case sabrRetryTransient:
			if attempt == 0 {
				continue
			}
			return nil, err
		default:
			return nil, err
		}
	}
	return nil, lastErr
}

// resolvedSabrFile drains videoID into dest with cred, and returns the stream
// to play.
func (c *Client) resolvedSabrFile(ctx context.Context, videoID, dest string, cred sabrCredential) (*StreamInfo, error) {
	s, err := c.resolveSabr(ctx, videoID, cred.visitor)
	if err != nil {
		return nil, err
	}
	sess, err := c.startSabrSession(ctx, s, "", dest)
	if err != nil {
		return nil, err
	}
	info := c.sabrInfo(videoID, dest, s)
	info.Sabr = sess
	return info, nil
}

// drainedFile returns the stream of a track whose download finished, as the
// marker that finished it records, without asking the server: what the file
// needs of it, the decoder reads from the file.
func drainedFile(videoID, dest string) (*StreamInfo, bool) {
	marker, err := os.ReadFile(dest + ".ok")
	if err != nil {
		return nil, false
	}
	want, err := strconv.ParseInt(strings.TrimSpace(string(marker)), 10, 64)
	if err != nil || want <= 0 {
		return nil, false
	}
	st, err := os.Stat(dest)
	if err != nil || st.Size() != want {
		return nil, false
	}
	return &StreamInfo{
		VideoID:       videoID,
		Format:        "file",
		LocalPath:     dest,
		ContentLength: want,
	}, true
}
