package ytmusic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const (
	tvClientName    = "TVHTML5"
	tvClientVersion = "5.20260707"
	tvClientID      = 7
	tvUserAgent     = "Mozilla/5.0 (ChromiumStylePlatform) Cobalt/Version"
)

// TVPlayerSolver solves the TVHTML5 player script's signature timestamp, n
// challenge, and signatureCipher with the TCL player script the client uses.
type TVPlayerSolver interface {
	TVSignatureTimestamp(ctx context.Context, playerID string) (int, error)
	SolveTVSignature(ctx context.Context, s, playerID string) (string, error)
	SolveTVN(ctx context.Context, n, playerID string) (string, error)
}

// SetTVPlayerSolver sets the WebView solver for the TVHTML5 player script.
func (c *Client) SetTVPlayerSolver(solver TVPlayerSolver) {
	c.mu.Lock()
	c.tvPlayerSolver = solver
	c.mu.Unlock()
}

type tvPlayerResult struct {
	response map[string]any
	playerID string
}

// resolveTV gets the audio as the TVHTML5 client that yt-dlp uses for a
// signed-in account. Its formats are ordinary direct media URLs; their
// signatures and n challenges are deciphered with the TV client's TCL player
// script.
func (c *Client) resolveTV(ctx context.Context, videoID string) (*StreamInfo, error) {
	c.mu.RLock()
	solver := c.tvPlayerSolver
	c.mu.RUnlock()
	if solver == nil {
		return nil, errors.New("tv player: no TV player solver")
	}
	res, err := c.tvPlayer(ctx, videoID, solver)
	if err != nil {
		return nil, err
	}
	resp := res.response
	sd, _ := resp["streamingData"].(map[string]any)
	if sd == nil {
		return nil, errors.New("tv player: no streamingData")
	}
	formats, _ := sd["adaptiveFormats"].([]any)
	for _, raw := range formats {
		f, _ := raw.(map[string]any)
		mime, _ := f["mimeType"].(string)
		itag, _ := f["itag"].(float64)
		if int(itag) != 140 || !strings.HasPrefix(mime, "audio/mp4") {
			continue
		}
		u, err := c.tvFormatURL(ctx, solver, f, res.playerID)
		if err != nil {
			return nil, err
		}
		f["url"] = u
		info := androidStreamInfo(videoID, f)
		if info == nil {
			return nil, errors.New("tv player: audio format has no URL")
		}
		return info, nil
	}
	return nil, errors.New("tv player: no AAC audio format")
}

var (
	tvVisitorRE  = regexp.MustCompile(`"visitorData":"([^"]+)"`)
	tvAPIKeyRE   = regexp.MustCompile(`INNERTUBE_API_KEY\\?"\s*:\s*\\?"([^"\\]+)`)
	tvPlayerIDRE = regexp.MustCompile(`/s/player/([a-f0-9]{8,})/`)
)

func (c *Client) tvPlayer(ctx context.Context, videoID string, solver TVPlayerSolver) (*tvPlayerResult, error) {
	html, err := c.tvPageText(ctx, "https://www.youtube.com/tv")
	if err != nil {
		return nil, err
	}
	visitor, err := match1(tvVisitorRE, html)
	if err != nil {
		return nil, fmt.Errorf("tv player: %w", err)
	}
	if visitor, err = strconv.Unquote(`"` + visitor + `"`); err != nil {
		return nil, fmt.Errorf("tv player: visitor: %w", err)
	}
	apiKey, err := match1(tvAPIKeyRE, html)
	if err != nil {
		return nil, fmt.Errorf("tv player: API key: %w", err)
	}
	playerID, err := match1(tvPlayerIDRE, html)
	if err != nil {
		return nil, fmt.Errorf("tv player: player id: %w", err)
	}
	sts, err := solver.TVSignatureTimestamp(ctx, playerID)
	if err != nil {
		return nil, fmt.Errorf("tv player: signature timestamp: %w", err)
	}
	payload := map[string]any{
		"context": map[string]any{"client": map[string]any{
			"clientName":    tvClientName,
			"clientVersion": tvClientVersion,
			"hl":            "en",
			"gl":            "US",
			"visitorData":   visitor,
		}},
		"videoId":        videoID,
		"contentCheckOk": true,
		"racyCheckOk":    true,
		"playbackContext": map[string]any{"contentPlaybackContext": map[string]any{
			"html5Preference":    "HTML5_PREF_WANTS",
			"signatureTimestamp": sts,
		}},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		youtubeBaseURL+"player?key="+url.QueryEscape(apiKey)+"&prettyPrint=false", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", tvUserAgent)
	req.Header.Set("X-YouTube-Client-Name", strconv.Itoa(tvClientID))
	req.Header.Set("X-YouTube-Client-Version", tvClientVersion)
	req.Header.Set("Origin", "https://www.youtube.com")
	req.Header.Set("X-Goog-Visitor-Id", visitor)
	c.setPlayerAuthOrigin(req, "https://www.youtube.com")
	resp, err := c.httpDo(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tv player: HTTP %d", resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	ps, _ := out["playabilityStatus"].(map[string]any)
	if status, _ := ps["status"].(string); status != "OK" {
		reason, _ := ps["reason"].(string)
		return nil, fmt.Errorf("tv player: %s: %s", status, reason)
	}
	return &tvPlayerResult{response: out, playerID: playerID}, nil
}

func (c *Client) tvPageText(ctx context.Context, pageURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", tvUserAgent)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if cookie := c.Cookie(); cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := c.httpDo(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: HTTP %d", pageURL, resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func match1(re *regexp.Regexp, s string) (string, error) {
	m := re.FindStringSubmatch(s)
	if m == nil || m[1] == "" {
		return "", errors.New("pattern not found")
	}
	return m[1], nil
}

func (c *Client) tvFormatURL(ctx context.Context, solver TVPlayerSolver, f map[string]any, playerID string) (string, error) {
	rawURL, _ := f["url"].(string)
	if rawURL == "" {
		cipher, _ := f["signatureCipher"].(string)
		if cipher == "" {
			return "", errors.New("tv player: format has neither url nor signatureCipher")
		}
		values, err := url.ParseQuery(cipher)
		if err != nil {
			return "", err
		}
		rawURL = values.Get("url")
		if rawURL == "" {
			return "", errors.New("tv player: signatureCipher has no URL")
		}
		s := values.Get("s")
		if s == "" {
			return "", errors.New("tv player: signatureCipher has no signature")
		}
		solved, err := solver.SolveTVSignature(ctx, s, playerID)
		if err != nil {
			return "", err
		}
		name := values.Get("sp")
		if name == "" {
			name = "sig"
		}
		rawURL += "&" + name + "=" + url.QueryEscape(solved)
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	if n := q.Get("n"); n != "" {
		solved, err := solver.SolveTVN(ctx, n, playerID)
		if err != nil {
			return "", err
		}
		u.RawQuery, err = replaceRawQueryValue(u.RawQuery, "n", solved)
		if err != nil {
			return "", err
		}
	}
	return u.String(), nil
}

// replaceRawQueryValue replaces one query parameter without reordering the
// rest: a signatureCipher URL's signature covers its original query order.
func replaceRawQueryValue(rawQuery, key, value string) (string, error) {
	parts := strings.Split(rawQuery, "&")
	found := false
	for i, part := range parts {
		name, _, _ := strings.Cut(part, "=")
		decoded, err := url.QueryUnescape(name)
		if err != nil {
			return "", err
		}
		if decoded == key {
			parts[i] = name + "=" + url.QueryEscape(value)
			found = true
		}
	}
	if !found {
		return "", fmt.Errorf("query parameter %q not found", key)
	}
	return strings.Join(parts, "&"), nil
}
