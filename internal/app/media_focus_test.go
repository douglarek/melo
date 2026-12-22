package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/plugins/backgroundaudio"

	"github.com/douglarek/melo/internal/ytmusic"
)

func TestMediaFocusLossPausesAndResumes(t *testing.T) {
	for _, tt := range []struct {
		name   string
		kind   backgroundaudio.EventKind
		resume bool
	}{
		{"temporary loss", backgroundaudio.FocusLostTransient, true},
		{"duck", backgroundaudio.Duck, true},
		{"permanent loss", backgroundaudio.FocusLost, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := newTestApp(t)
			a.pl.Resolve = func(ctx context.Context, _ ytmusic.Track) (*ytmusic.StreamInfo, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			a.pl.SetQueue([]ytmusic.Track{{ID: "focus", Title: "Focus"}}, 0)
			if !a.pl.Active() {
				t.Fatal("the track should be loading for the test")
			}

			a.handleMediaBackgroundAudioEvent(backgroundaudio.Event{Kind: tt.kind})
			if a.pl.Active() {
				t.Fatal("the focus loss did not pause playback")
			}
			if a.resumeAfterFocus != tt.resume {
				t.Fatalf("resumeAfterFocus = %v, want %v", a.resumeAfterFocus, tt.resume)
			}

			a.handleMediaBackgroundAudioEvent(backgroundaudio.Event{Kind: backgroundaudio.FocusGained})
			if a.pl.Active() != tt.resume {
				t.Fatalf("active after focus gain = %v, want %v", a.pl.Active(), tt.resume)
			}
			if a.resumeAfterFocus {
				t.Fatal("the pending resume was not cleared")
			}
		})
	}
}
