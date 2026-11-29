package ytmusic

import "testing"

// TestPickAndroidAudioSkipsHEAACItag18: the muxed stream is often HE-AAC at
// 22.05 kHz, which the decoder here cannot read; another stream is chosen
// instead so the caller can fall back.
func TestPickAndroidAudioSkipsHEAACItag18(t *testing.T) {
	sd := map[string]any{
		"formats": []any{
			map[string]any{"itag": float64(18), "url": "https://rr.googlevideo.com/18", "audioSampleRate": "22050"},
		},
	}
	if f := pickAndroidAudio(sd); f != nil {
		t.Fatalf("picked %v, want none", f)
	}
	sd["formats"] = []any{
		map[string]any{"itag": float64(18), "url": "https://rr.googlevideo.com/18", "audioSampleRate": "44100"},
	}
	if f := pickAndroidAudio(sd); f == nil {
		t.Fatal("refused a muxed stream the decoder reads")
	}
}
