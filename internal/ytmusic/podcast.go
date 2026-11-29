package ytmusic

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Podcast episodes are RSS hosted, and YouTube Music plays them from the
// show's own feed rather than its CDN: the web player answers with the
// episode's enclosure as an itag 15 format. Only the signed-in web client
// gets that answer, which is also why the other clients call the episode
// unavailable.
func (c *Client) resolvePodcast(ctx context.Context, videoID string) (*StreamInfo, error) {
	data, err := c.post(ctx, "player", map[string]any{
		"videoId":        videoID,
		"contentCheckOk": true,
		"racyCheckOk":    true,
	}, nil)
	if err != nil {
		return nil, err
	}
	var resp map[string]any
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, err
	}
	return podcastStream(videoID, resp)
}

// podcastStream returns the enclosure a player response names, which is a
// direct URL on the show's host rather than a YouTube one.
func podcastStream(videoID string, resp map[string]any) (*StreamInfo, error) {
	status, _ := navMap(resp, "playabilityStatus")["status"].(string)
	if status != "OK" {
		return nil, ErrUnavailable
	}
	sd, _ := resp["streamingData"].(map[string]any)
	if sd == nil {
		return nil, ErrUnavailable
	}
	var sawHEAAC, sawUnsupported bool
	for _, key := range []string{"formats", "adaptiveFormats"} {
		formats, _ := sd[key].([]any)
		for _, raw := range formats {
			f, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			u, _ := f["url"].(string)
			mime, _ := f["mimeType"].(string)
			mime = strings.ToLower(mime)
			if u == "" || !strings.HasPrefix(mime, "audio/") || !isEnclosureURL(u) {
				continue
			}
			if isHEAACMime(mime) {
				sawHEAAC = true
				continue
			}
			format := ""
			switch {
			case strings.Contains(mime, "mpeg") || strings.Contains(mime, "mp3"):
				format = "mp3"
			case strings.Contains(mime, "mp4") || strings.Contains(mime, "m4a"):
				format = "mp4"
			}
			if format == "" {
				// ADTS AAC, Ogg or Opus: this player decodes none of them,
				// and reading one as MP3 would only be noise.
				sawUnsupported = true
				continue
			}
			info := &StreamInfo{
				VideoID:   videoID,
				DirectURL: u,
				Format:    format,
			}
			if dur, ok := f["approxDurationMs"].(string); ok {
				info.DurationMs, _ = strconv.ParseInt(dur, 10, 64)
			}
			if cl, ok := f["contentLength"].(string); ok {
				info.ContentLength, _ = strconv.ParseInt(cl, 10, 64)
			}
			return info, nil
		}
	}
	if sawHEAAC {
		return nil, fmt.Errorf("%w: podcast enclosure uses HE-AAC", ErrUnsupportedCodec)
	}
	if sawUnsupported {
		return nil, fmt.Errorf("%w: podcast enclosure is not MP3 or M4A", ErrUnsupportedCodec)
	}
	return nil, ErrUnavailable
}

// isEnclosureURL reports whether the URL is the show's own file rather than
// a YouTube one, which is what tells a podcast episode's answer from a
// track's.
func isEnclosureURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false
	}
	for _, domain := range []string{"googlevideo.com", "youtube.com", "ytimg.com"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return false
		}
	}
	return true
}
