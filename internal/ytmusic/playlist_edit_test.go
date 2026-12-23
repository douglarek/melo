package ytmusic

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func writeResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestAddToPlaylistPayload(t *testing.T) {
	c := NewClient()
	var path string
	var body map[string]any
	old := c.SetTestTransport(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		path = req.URL.Path
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		return writeResponse(`{"status":"STATUS_SUCCEEDED"}`), nil
	}))
	defer old()

	if err := c.AddToPlaylist(t.Context(), "VLPL123", "vid1"); err != nil {
		t.Fatalf("AddToPlaylist: %v", err)
	}
	if !strings.HasSuffix(path, "/browse/edit_playlist") {
		t.Fatalf("path = %q, want browse/edit_playlist", path)
	}
	if body["playlistId"] != "PL123" {
		t.Fatalf("playlistId = %v, want the unprefixed PL123", body["playlistId"])
	}
	actions, ok := body["actions"].([]any)
	if !ok || len(actions) != 1 {
		t.Fatalf("actions = %#v, want one action", body["actions"])
	}
	action, _ := actions[0].(map[string]any)
	if action["action"] != "ACTION_ADD_VIDEO" || action["addedVideoId"] != "vid1" {
		t.Fatalf("action = %#v, want ACTION_ADD_VIDEO vid1", action)
	}
}

func TestAddToPlaylistFailure(t *testing.T) {
	c := NewClient()
	old := c.SetTestTransport(roundTripFunc(func(*http.Request) (*http.Response, error) {
		return writeResponse(`{"status":"STATUS_FAILED"}`), nil
	}))
	defer old()

	err := c.AddToPlaylist(t.Context(), "PL123", "vid1")
	if err == nil || !strings.Contains(err.Error(), "STATUS_FAILED") {
		t.Fatalf("AddToPlaylist error = %v, want STATUS_FAILED", err)
	}
}

func TestCreatePlaylistPayload(t *testing.T) {
	c := NewClient()
	var path string
	var body map[string]any
	old := c.SetTestTransport(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		path = req.URL.Path
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		return writeResponse(`{"playlistId":"PLnew"}`), nil
	}))
	defer old()

	id, err := c.CreatePlaylist(t.Context(), " 夜跑歌单 ", "vid1")
	if err != nil {
		t.Fatalf("CreatePlaylist: %v", err)
	}
	if id != "PLnew" {
		t.Fatalf("playlist id = %q, want PLnew", id)
	}
	if !strings.HasSuffix(path, "/playlist/create") {
		t.Fatalf("path = %q, want playlist/create", path)
	}
	if body["title"] != "夜跑歌单" || body["privacyStatus"] != "PRIVATE" {
		t.Fatalf("body = %#v, want the trimmed title and private visibility", body)
	}
	videos, ok := body["videoIds"].([]any)
	if !ok || len(videos) != 1 || videos[0] != "vid1" {
		t.Fatalf("videoIds = %#v, want vid1", body["videoIds"])
	}
}

func TestRemoveFromPlaylistPayload(t *testing.T) {
	for _, tc := range []struct {
		name     string
		setID    string
		action   string
		wantSet  string
		hasSetID bool
	}{
		{name: "entry setVideoId", setID: "set1", action: "ACTION_REMOVE_VIDEO", wantSet: "set1", hasSetID: true},
		{name: "by video id", action: "ACTION_REMOVE_VIDEO_BY_VIDEO_ID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := NewClient()
			var body map[string]any
			old := c.SetTestTransport(roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if !strings.HasSuffix(req.URL.Path, "/browse/edit_playlist") {
					t.Errorf("path = %q, want browse/edit_playlist", req.URL.Path)
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Errorf("decode request: %v", err)
				}
				return writeResponse(`{"status":"STATUS_SUCCEEDED"}`), nil
			}))
			defer old()

			if err := c.RemoveFromPlaylist(t.Context(), "VLPL123", "vid1", tc.setID); err != nil {
				t.Fatalf("RemoveFromPlaylist: %v", err)
			}
			if body["playlistId"] != "PL123" {
				t.Fatalf("playlistId = %v, want the unprefixed PL123", body["playlistId"])
			}
			actions, ok := body["actions"].([]any)
			if !ok || len(actions) != 1 {
				t.Fatalf("actions = %#v, want one action", body["actions"])
			}
			action, _ := actions[0].(map[string]any)
			if action["action"] != tc.action || action["removedVideoId"] != "vid1" {
				t.Fatalf("action = %#v, want %s vid1", action, tc.action)
			}
			gotSet, hasSet := action["setVideoId"]
			if hasSet != tc.hasSetID || (tc.hasSetID && gotSet != tc.wantSet) {
				t.Fatalf("setVideoId = %v (present %v), want %q (present %v)", gotSet, hasSet, tc.wantSet, tc.hasSetID)
			}
		})
	}
}
