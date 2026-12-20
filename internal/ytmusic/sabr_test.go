package ytmusic

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// umpEncode writes a UMP varint, the leading bits carrying the width.
func umpEncode(v int) []byte {
	switch {
	case v < 128:
		return []byte{byte(v)}
	case v < 16384:
		return []byte{byte(v&0x3f) | 0x80, byte(v >> 6)}
	case v < 2097152:
		return []byte{byte(v&0x1f) | 0xc0, byte(v >> 5), byte(v >> 13)}
	default:
		panic("test value too large")
	}
}

func TestReadUMPVarintRejectsHugeSize(t *testing.T) {
	huge := []byte{0xf0, 0xff, 0xff, 0xff, 0xff}
	if _, _, ok := readUMPVarint(huge, 0); ok {
		t.Fatal("accepted a varint above MaxInt32")
	}
	if _, err := parseUMP(append([]byte{0}, huge...)); err == nil {
		t.Fatal("parseUMP accepted a huge payload size")
	}
	small := []byte{0xf0, 0x01, 0, 0, 0}
	if v, n, ok := readUMPVarint(small, 0); !ok || v != 1 || n != 5 {
		t.Fatalf("small five-byte varint = %d/%d/%v", v, n, ok)
	}
}

func TestUMPParse(t *testing.T) {
	payload := bytes.Repeat([]byte{7}, 300)
	var body bytes.Buffer
	body.Write(umpEncode(umpMediaHeader))
	body.Write(umpEncode(5))
	body.Write([]byte{1, 2, 3, 4, 5})
	body.Write(umpEncode(umpMedia))
	body.Write(umpEncode(len(payload)))
	body.Write(payload)
	body.Write(umpEncode(umpFormatInit))
	body.Write(umpEncode(2))
	body.Write([]byte{9, 9})

	parts, err := parseUMP(body.Bytes())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parts) != 3 {
		t.Fatalf("parts = %d, want 3", len(parts))
	}
	if parts[0].typ != umpMediaHeader || !bytes.Equal(parts[0].payload, []byte{1, 2, 3, 4, 5}) {
		t.Fatalf("header part = %+v", parts[0])
	}
	if parts[1].typ != umpMedia || !bytes.Equal(parts[1].payload, payload) {
		t.Fatalf("media part len = %d", len(parts[1].payload))
	}
	if parts[2].typ != umpFormatInit || !bytes.Equal(parts[2].payload, []byte{9, 9}) {
		t.Fatalf("format init part = %+v", parts[2])
	}
}

func TestSabrRequestFields(t *testing.T) {
	c := &Client{}
	s := &SabrStream{
		Format:          SabrFormat{Itag: 140, LastModified: 123456789},
		UstreamerConfig: []byte{0xde, 0xad},
	}
	body := c.sabrRequest(s, []byte{1, 2, 3}, []byte{9, 8}, 5000, 9000, 3, 21)
	fields, err := protoParse(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	state, err := protoParse(fields[1][0].bytes)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if got := state[28][0].varint; got != 5000 {
		t.Fatalf("playerTimeMs = %d", got)
	}
	if got := state[40][0].varint; got != 1 {
		t.Fatalf("enabledTrackTypesBitfield = %d", got)
	}
	if !bytes.Equal(fields[5][0].bytes, []byte{0xde, 0xad}) {
		t.Fatalf("ustreamer config = %x", fields[5][0].bytes)
	}
	fmtField, err := protoParse(fields[16][0].bytes)
	if err != nil {
		t.Fatalf("format id: %v", err)
	}
	if got := fmtField[1][0].varint; got != 140 {
		t.Fatalf("itag = %d", got)
	}
	if got := fmtField[2][0].varint; got != 123456789 {
		t.Fatalf("lastModified = %d", got)
	}
	ctx, err := protoParse(fields[19][0].bytes)
	if err != nil {
		t.Fatalf("streamer context: %v", err)
	}
	if !bytes.Equal(ctx[2][0].bytes, []byte{1, 2, 3}) {
		t.Fatalf("po token = %x", ctx[2][0].bytes)
	}
	if !bytes.Equal(ctx[3][0].bytes, []byte{9, 8}) {
		t.Fatalf("playback cookie = %x", ctx[3][0].bytes)
	}
	if len(fields[2]) != 1 || len(fields[3]) != 1 || len(fields[4]) != 1 {
		t.Fatalf("selected/buffered/playerTime fields missing: %v", fields)
	}
}

func TestSabrRequestColdStart(t *testing.T) {
	c := &Client{}
	s := &SabrStream{Format: SabrFormat{Itag: 140}, UstreamerConfig: []byte{1}}
	fields, err := protoParse(c.sabrRequest(s, nil, nil, 0, 0, 0, 0))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(fields[3]) != 0 || len(fields[4]) != 0 || len(fields[2]) != 0 {
		t.Fatalf("cold start has buffered fields: %v", fields)
	}
	ctx, _ := protoParse(fields[19][0].bytes)
	if len(ctx[2]) != 0 {
		t.Fatalf("cold start has po token")
	}
}

func TestPickSabrAudio(t *testing.T) {
	sd := map[string]any{
		"adaptiveFormats": []any{
			map[string]any{"itag": float64(251), "mimeType": "audio/webm; codecs=\"opus\"", "contentLength": "100"},
			map[string]any{"itag": float64(140), "mimeType": "audio/mp4; codecs=\"mp4a.40.2\"", "contentLength": "3252803", "lastModified": "42", "audioSampleRate": "44100", "audioChannels": float64(2), "approxDurationMs": "200863"},
			map[string]any{"itag": float64(141), "mimeType": "audio/mp4; codecs=\"mp4a.40.2\"", "contentLength": "6000000"},
		},
	}
	f, ok := pickSabrAudio(sd)
	if !ok {
		t.Fatal("no audio picked")
	}
	if f.Itag != 140 || f.ContentLength != 3252803 || f.SampleRate != 44100 || f.Channels != 2 {
		t.Fatalf("picked %+v", f)
	}
}

func TestDecodeBase64Any(t *testing.T) {
	raw := []byte{0xfa, 0xfb, 0xfc, 0xfd}
	std := base64.StdEncoding.EncodeToString(raw)
	urlNoPad := base64.RawURLEncoding.EncodeToString(raw)
	for _, s := range []string{std, urlNoPad, urlNoPad + "=="} {
		got, err := decodeBase64Any(s)
		if err != nil {
			t.Fatalf("%q: %v", s, err)
		}
		if !bytes.Equal(got, raw) {
			t.Fatalf("%q -> %x", s, got)
		}
	}
}

// staticWebSolver supplies a player script's timestamp and n solution.
type staticWebSolver struct {
	sts    int
	solved string
}

func (s staticWebSolver) SignatureTimestamp(context.Context) (int, error) {
	return s.sts, nil
}

func (s staticWebSolver) SolveN(_ context.Context, n string) (string, error) {
	if s.solved != "" {
		return s.solved, nil
	}
	return "solved-" + n, nil
}

// countingTokens is a POTProvider that counts the tokens it minted.
type countingTokens struct {
	mu          sync.Mutex
	mints       int
	lastBinding string
}

func (c *countingTokens) Token(ctx context.Context, binding string) (string, error) {
	c.mu.Lock()
	c.mints++
	c.lastBinding = binding
	c.mu.Unlock()
	return base64.StdEncoding.EncodeToString([]byte("token")), nil
}

func (c *countingTokens) binding() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastBinding
}

func (c *countingTokens) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mints
}

// TestDrainedTrackNeedsNoCredential checks that a track whose download
// finished plays from its file, with no visitor asked for, no token minted and
// no request made.
func TestDrainedTrackNeedsNoCredential(t *testing.T) {
	dir := t.TempDir()
	const id = "drained"
	dest := filepath.Join(dir, id+".m4a")
	if err := os.WriteFile(dest, make([]byte, 32), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(dest+".ok", []byte("32"), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	tokens := &countingTokens{}
	c := NewClient()
	c.SetSabr(tokens, dir)

	info, err := c.resolveSabrFile(t.Context(), id)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if info.LocalPath != dest || info.ContentLength != 32 {
		t.Fatalf("info = %+v, want the file at %s", info, dest)
	}
	if got := tokens.count(); got != 0 {
		t.Fatalf("minted %d tokens for a drained track", got)
	}
}

// TestDrainedFileChecksTheMarker checks what makes a file drained.
func TestDrainedFileChecksTheMarker(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "track.m4a")
	if err := os.WriteFile(dest, make([]byte, 10), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, ok := drainedFile("track", dest); ok {
		t.Fatal("a file with no marker played as drained")
	}
	if err := os.WriteFile(dest+".ok", []byte("11"), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}
	if _, ok := drainedFile("track", dest); ok {
		t.Fatal("a file shorter than its marker played as drained")
	}
	if err := os.WriteFile(dest+".ok", []byte("10"), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}
	if _, ok := drainedFile("track", dest); !ok {
		t.Fatal("a file its marker matches did not play as drained")
	}
}

// TestSabrRetrySaysWhatAFailureIsWorth checks which failures mint another
// token, which get one more try as they are, and which end the attempt.
func TestSabrRetrySaysWhatAFailureIsWorth(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"forbidden", &sabrStatusError{code: http.StatusForbidden}, sabrRetryCredential},
		{"bad request", &sabrStatusError{code: http.StatusBadRequest}, sabrRetryCredential},
		{"unauthorized", &sabrStatusError{code: http.StatusUnauthorized}, sabrRetryCredential},
		{"server error", &sabrStatusError{code: http.StatusBadGateway}, sabrRetryNo},
		{"attestation", errSabrAttestation, sabrRetryCredential},
		{"rejected", fmt.Errorf("%w: 0a0b", errSabrRejected), sabrRetryCredential},
		{"no stream", fmt.Errorf("%w: no streamingData", errSabrNoStream), sabrRetryCredential},
		{"playback refused", &sabrPlaybackError{status: "LOGIN_REQUIRED"}, sabrRetryCredential},
		{"unavailable", fmt.Errorf("sabr player: %w", ErrUnavailable), sabrRetryNo},
		{"cancelled", context.Canceled, sabrRetryNo},
		{"timed out", context.DeadlineExceeded, sabrRetryTransient},
		{"network", errors.New("dial tcp: no route to host"), sabrRetryTransient},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sabrRetryFor(tc.err); got != tc.want {
				t.Fatalf("sabrRetryFor(%v) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
}

// TestSabrRefusalWantsAnotherToken checks that a 403 from the SABR endpoint,
// as a stale token gets, is a failure another mint may pass.
func TestSabrRefusalWantsAnotherToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusForbidden)
	}))
	defer srv.Close()

	c := NewClient()
	stream := &SabrStream{VideoID: "track", URL: srv.URL, Format: SabrFormat{ContentLength: 64}}
	token := base64.StdEncoding.EncodeToString([]byte("token"))
	_, err := c.startSabrSession(t.Context(), stream, token, filepath.Join(t.TempDir(), "track.m4a"))
	if err == nil {
		t.Fatal("a refused stream started")
	}
	if got := sabrRetryFor(err); got != sabrRetryCredential {
		t.Fatalf("sabrRetryFor(%v) = %d, want %d", err, got, sabrRetryCredential)
	}
}

// TestSabrCredentialServesManyTracks checks that a fresh visitor is reused,
// and that only the visitor a refusal used is dropped.
func TestSabrCredentialServesManyTracks(t *testing.T) {
	tokens := &countingTokens{}
	c := NewClient()
	c.SetSabr(tokens, t.TempDir())
	c.sabrCred = &sabrCredential{visitor: "visitor", minted: time.Now(), gen: 7}

	for _, id := range []string{"first", "second"} {
		cred, err := c.sabrCredential(t.Context(), id)
		if err != nil {
			t.Fatalf("credential for %s: %v", id, err)
		}
		if cred.visitor != "visitor" || cred.gen != 7 {
			t.Fatalf("credential for %s = %+v, want the one at hand", id, cred)
		}
	}
	if got := tokens.count(); got != 0 {
		t.Fatalf("minted %d tokens with a fresh visitor at hand", got)
	}

	c.dropSabrCredential(6)
	if c.sabrCred == nil {
		t.Fatal("dropped a pair another attempt was using")
	}
	c.dropSabrCredential(7)
	if c.sabrCred != nil {
		t.Fatal("the pair a refusal used stayed")
	}
}

func makeSabrContextUpdatePart(typ int, value []byte, sendByDefault bool, writePolicy int) []byte {
	payload := protoTestMsg(func(p *protoBuf) {
		p.uint(1, uint64(typ))
		p.bytes(3, value)
		if sendByDefault {
			p.uint(4, 1)
		}
		if writePolicy != 0 {
			p.uint(5, uint64(writePolicy))
		}
	})
	return umpPartBytes(umpSabrContextUpdate, payload)
}

func makeSabrContextPolicyPart(start, stop, discard []int) []byte {
	payload := protoTestMsg(func(p *protoBuf) {
		for _, typ := range start {
			p.uint(1, uint64(typ))
		}
		for _, typ := range stop {
			p.uint(2, uint64(typ))
		}
		for _, typ := range discard {
			p.uint(3, uint64(typ))
		}
	})
	return umpPartBytes(umpSabrContextPolicy, payload)
}

func makeSabrProtectionPart(status int) []byte {
	payload := protoTestMsg(func(p *protoBuf) { p.uint(1, uint64(status)) })
	return umpPartBytes(umpProtection, payload)
}

// TestSabrRequestWebState checks what the web SABR request carries: the ABR
// state the player reports, the buffered range's time range, and the SABR
// contexts the server asked to have echoed.
func TestSabrRequestWebState(t *testing.T) {
	c := &Client{}
	s := &SabrStream{
		Format:            SabrFormat{Itag: 140, Channels: 2},
		UstreamerConfig:   []byte{1},
		client:            webSABRClient,
		started:           time.Now().Add(-3 * time.Second),
		sabrContexts:      map[int][]byte{5: []byte("ctx5"), 6: []byte("ctx6")},
		sabrContextActive: map[int]bool{5: true},
	}
	body := c.sabrRequest(s, nil, nil, 1000, 2000, 2, 3)
	fields, err := protoParse(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	state, err := protoParse(fields[1][0].bytes)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if got := state[28][0].varint; got != 1000 {
		t.Fatalf("playerTimeMs = %d, want 1000", got)
	}
	for _, field := range []int{23, 34, 36, 38, 40, 71} {
		if len(state[field]) == 0 {
			t.Fatalf("clientAbrState field %d is missing", field)
		}
	}
	if got := state[34][0].varint; got != 2 {
		t.Fatalf("visibility = %d, want 2", got)
	}
	br, err := protoParse(fields[3][0].bytes)
	if err != nil {
		t.Fatalf("buffered range: %v", err)
	}
	if len(br[6]) == 0 {
		t.Fatal("buffered range has no timeRange")
	}
	ctx, err := protoParse(fields[19][0].bytes)
	if err != nil {
		t.Fatalf("streamer context: %v", err)
	}
	ci, err := protoParse(ctx[1][0].bytes)
	if err != nil {
		t.Fatalf("client info: %v", err)
	}
	if got := ci[16][0].varint; got != 1 {
		t.Fatalf("clientName = %d, want WEB (1)", got)
	}
	if len(ctx[5]) != 1 || len(ctx[6]) != 1 {
		t.Fatalf("active/unsent contexts = %d/%d, want 1/1", len(ctx[5]), len(ctx[6]))
	}
	active, _ := protoParse(ctx[5][0].bytes)
	if got := active[1][0].varint; got != 5 || !bytes.Equal(active[2][0].bytes, []byte("ctx5")) {
		t.Fatalf("active context = %v", active)
	}
	if got := ctx[6][0].varint; got != 6 {
		t.Fatalf("unsent context = %d, want 6", got)
	}
}

// TestSabrEchoesContextsAndFollowsBuffer drives a SABR stream through the
// server's context updates and sending policy. It also checks that the token
// minted after a protection status 2 is sent on the next request and that the
// player time follows the end of the buffer, so the cache can drain the track.
func TestSabrEchoesContextsAndFollowsBuffer(t *testing.T) {
	type requestInfo struct {
		active       map[int][]byte
		unsent       map[int]bool
		playerTimeMs uint64
		poToken      []byte
	}
	var (
		mu    sync.Mutex
		reqs  []requestInfo
		calls int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fields, _ := protoParse(body)
		var info requestInfo
		if len(fields[1]) > 0 {
			state, _ := protoParse(fields[1][0].bytes)
			if len(state[28]) > 0 {
				info.playerTimeMs = state[28][0].varint
			}
		}
		if len(fields[19]) > 0 {
			sc, _ := protoParse(fields[19][0].bytes)
			if len(sc[2]) > 0 {
				info.poToken = sc[2][0].bytes
			}
			info.active = map[int][]byte{}
			for _, c := range sc[5] {
				one, _ := protoParse(c.bytes)
				typ := 0
				if len(one[1]) > 0 {
					typ = int(one[1][0].varint)
				}
				var value []byte
				if len(one[2]) > 0 {
					value = one[2][0].bytes
				}
				info.active[typ] = value
			}
			info.unsent = map[int]bool{}
			for _, v := range sc[6] {
				info.unsent[int(v.varint)] = true
			}
		}
		mu.Lock()
		calls++
		call := calls
		reqs = append(reqs, info)
		mu.Unlock()

		var out bytes.Buffer
		out.Write(makeSabrFormatInitPart(3))
		switch call {
		case 1:
			out.Write(makeSabrContextUpdatePart(5, []byte("ctx5"), true, 2))
			out.Write(makeSabrContextUpdatePart(6, []byte("ctx6"), false, 0))
			out.Write(makeSabrContextUpdatePart(7, []byte("ctx7"), false, 0))
			out.Write(makeSabrProtectionPart(2))
			out.Write(makeSabrHeaderPart(1, 0, true, 0, 4))
			out.Write(makeSabrMediaPart(1, []byte("INIT")))
			out.Write(makeSabrHeaderPart(2, 1, false, 4, 4))
			out.Write(makeSabrMediaPart(2, []byte("SEG1")))
		case 2:
			out.Write(makeSabrContextPolicyPart([]int{6}, []int{5}, []int{7}))
			out.Write(makeSabrHeaderPart(3, 2, false, 8, 4))
			out.Write(makeSabrMediaPart(3, []byte("SEG2")))
		default:
			out.Write(makeSabrHeaderPart(4, 3, false, 12, 4))
			out.Write(makeSabrMediaPart(4, []byte("SEG3")))
		}
		_, _ = w.Write(out.Bytes())
	}))
	defer srv.Close()

	dir := t.TempDir()
	tokens := &countingTokens{}
	c := NewClient()
	c.SetSabr(tokens, dir)
	stream := &SabrStream{
		VideoID: "ctx",
		URL:     srv.URL,
		Format:  SabrFormat{Itag: 140, ContentLength: 16, Channels: 2},
		client:  webSABRClient,
		started: time.Now(),
	}
	dest := filepath.Join(dir, "ctx.m4a")
	if err := c.DownloadSabr(t.Context(), stream, "", dest); err != nil {
		t.Fatalf("DownloadSabr: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != "INITSEG1SEG2SEG3" {
		t.Fatalf("dest = %q (%v), want INITSEG1SEG2SEG3", got, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(reqs) != 3 {
		t.Fatalf("requests = %d, want 3", len(reqs))
	}
	if reqs[0].playerTimeMs != 0 || len(reqs[0].active) != 0 || len(reqs[0].unsent) != 0 || len(reqs[0].poToken) != 0 {
		t.Fatalf("first request = %+v", reqs[0])
	}
	if reqs[1].playerTimeMs != 1000 {
		t.Fatalf("second request playerTimeMs = %d, want 1000", reqs[1].playerTimeMs)
	}
	if string(reqs[1].active[5]) != "ctx5" || !reqs[1].unsent[6] || !reqs[1].unsent[7] {
		t.Fatalf("second request contexts = %+v", reqs[1])
	}
	if string(reqs[1].poToken) != "token" {
		t.Fatalf("second request po token = %q, want token", reqs[1].poToken)
	}
	if reqs[2].playerTimeMs != 2000 {
		t.Fatalf("third request playerTimeMs = %d, want 2000", reqs[2].playerTimeMs)
	}
	if string(reqs[2].active[6]) != "ctx6" || !reqs[2].unsent[5] || reqs[2].unsent[7] {
		t.Fatalf("third request contexts = %+v", reqs[2])
	}
	if tokens.count() != 1 || tokens.binding() != "ctx" {
		t.Fatalf("tokens = %d for %q, want one for the video id", tokens.count(), tokens.binding())
	}
}

// TestWebPlayerSignsThePlaybackRequest checks that a web player request uses
// the current WEB client, a visitor, and the player script's signature
// timestamp.
func TestWebPlayerSignsThePlaybackRequest(t *testing.T) {
	var gotReq *http.Request
	var gotBody map[string]any
	c := NewClient()
	c.SetWebPlayerSolver(staticWebSolver{sts: 20802})
	c.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		gotReq = req
		_ = json.NewDecoder(req.Body).Decode(&gotBody)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"playabilityStatus":{"status":"OK"}}`)), Request: req}, nil
	})}
	if _, err := c.webPlayer(t.Context(), "vid", "vis"); err != nil {
		t.Fatalf("webPlayer: %v", err)
	}
	if gotReq.URL.Host != "www.youtube.com" || gotReq.URL.Path != "/youtubei/v1/player" {
		t.Fatalf("URL = %s", gotReq.URL)
	}
	if got := gotReq.Header.Get("X-YouTube-Client-Name"); got != "1" {
		t.Fatalf("X-YouTube-Client-Name = %q, want 1", got)
	}
	if got := gotReq.Header.Get("X-YouTube-Client-Version"); got != webClientVersion {
		t.Fatalf("X-YouTube-Client-Version = %q, want %q", got, webClientVersion)
	}
	if got := gotReq.Header.Get("X-Goog-Visitor-Id"); got != "vis" {
		t.Fatalf("X-Goog-Visitor-Id = %q", got)
	}
	client := navMap(gotBody, "context", "client")
	if client["clientName"] != "WEB" || client["clientVersion"] != webClientVersion || client["visitorData"] != "vis" {
		t.Fatalf("context.client = %v", client)
	}
	sts := navMap(gotBody, "playbackContext", "contentPlaybackContext")["signatureTimestamp"]
	if sts != float64(20802) {
		t.Fatalf("signatureTimestamp = %v", sts)
	}
	if gotBody["videoId"] != "vid" {
		t.Fatalf("videoId = %v", gotBody["videoId"])
	}
}

// TestSolveNURLReplacesOnlyN checks the n challenge is replaced in place.
func TestSolveNURLReplacesOnlyN(t *testing.T) {
	c := NewClient()
	c.SetWebPlayerSolver(staticWebSolver{solved: "solved"})
	got, err := c.solveNURL(t.Context(), "https://rr.googlevideo.com/videoplayback?n=old&pot=keep")
	if err != nil {
		t.Fatalf("solveNURL: %v", err)
	}
	if !strings.Contains(got, "n=solved") || !strings.Contains(got, "pot=keep") {
		t.Fatalf("solved URL = %s", got)
	}
}
