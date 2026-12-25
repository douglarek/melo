package mediasession

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestAndroidPlaybackServiceReceivesTaskRemoval(t *testing.T) {
	data, err := os.ReadFile("mygo-plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Mobile struct {
			Android struct {
				Application []string `json:"application"`
			} `json:"android"`
		} `json:"mobile"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, entry := range manifest.Mobile.Android.Application {
		if !strings.Contains(entry, `android:name="dev.mygo.MediaPlaybackService"`) {
			continue
		}
		if strings.Contains(entry, `android:stopWithTask="true"`) {
			t.Fatalf("the media playback service must receive onTaskRemoved to release its notification and session: %s", entry)
		}
		if !strings.Contains(entry, `android:stopWithTask="false"`) {
			t.Fatalf("the media playback service should keep its task-removal callback: %s", entry)
		}
		return
	}
	t.Fatal("the media playback service is not declared in mygo-plugin.json")
}

func TestAndroidDoesNotAdvertiseMediaBrowserResumption(t *testing.T) {
	data, err := os.ReadFile("mygo-plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	// A MediaBrowserService lets SystemUI keep a playback-resumption card for
	// Melo after its task is swiped away, which is not what Melo wants.
	if strings.Contains(string(data), "android.media.browse.MediaBrowserService") {
		t.Fatal("mygo-plugin.json advertises a MediaBrowserService, which re-enables SystemUI media resumption")
	}
}

func TestDecodeCommand(t *testing.T) {
	tests := []struct {
		name string
		data string
		cmd  mygo.MediaCommand
		pos  time.Duration
		ok   bool
	}{
		{name: "play", data: `{"command":"play"}`, cmd: mygo.MediaPlay, ok: true},
		{name: "pause", data: `{"command":"pause"}`, cmd: mygo.MediaPause, ok: true},
		{name: "next", data: `{"command":"next"}`, cmd: mygo.MediaNext, ok: true},
		{name: "previous", data: `{"command":"previous"}`, cmd: mygo.MediaPrevious, ok: true},
		{name: "seek", data: `{"command":"seek","positionMs":1250}`, cmd: mygo.MediaSeek, pos: 1250 * time.Millisecond, ok: true},
		{name: "unknown", data: `{"command":"rewind"}`, ok: false},
		{name: "malformed", data: `not json`, ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, pos, ok := decodeCommand([]byte(tt.data))
			if ok != tt.ok || cmd != tt.cmd || pos != tt.pos {
				t.Fatalf("decodeCommand(%q) = (%v, %v, %v), want (%v, %v, %v)", tt.data, cmd, pos, ok, tt.cmd, tt.pos, tt.ok)
			}
		})
	}
}
