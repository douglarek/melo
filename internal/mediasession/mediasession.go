// Package mediasession publishes what Melo plays to Android's media session
// and receives the media controls' commands.
//
// On a phone the system's media controls, the lock screen and Android's
// background audio policy all look for a MediaSession and a media-playback
// foreground service. MyGo's NowPlaying has neither on Android, so Android
// uses the native plugin in this package. Desktops keep MyGo's own
// NowPlaying.
package mediasession

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

const pluginID = "mediasession"

// Info is what the system's media controls show.
type Info struct {
	Title    string
	Artist   string
	Album    string
	Artwork  []byte
	Duration time.Duration
	Position time.Duration
	Playing  bool
}

// Available reports whether the native media session exists here.
func Available() bool { return runtime.GOOS == "android" }

// Set replaces the track and playback state shown by the system.
func Set(info Info) error {
	if !Available() {
		return nil
	}
	args := map[string]any{
		"title":      info.Title,
		"artist":     info.Artist,
		"album":      info.Album,
		"durationMs": info.Duration.Milliseconds(),
		"positionMs": info.Position.Milliseconds(),
		"playing":    info.Playing,
	}
	if len(info.Artwork) > 0 {
		args["artwork"] = base64.StdEncoding.EncodeToString(info.Artwork)
	}
	return mygo.Native(pluginID).Call(context.Background(), "set", args, nil)
}

// SetPlayback updates where the current track is and whether it plays.
func SetPlayback(playing bool, position time.Duration) error {
	if !Available() {
		return nil
	}
	return mygo.Native(pluginID).Call(context.Background(), "playback", map[string]any{
		"playing":    playing,
		"positionMs": position.Milliseconds(),
	}, nil)
}

// Clear removes the track and stops the media playback service.
func Clear() error {
	if !Available() {
		return nil
	}
	return mygo.Native(pluginID).Call(context.Background(), "clear", nil, nil)
}

// OnCommand has the system's media controls drive the player. The command
// arrives with a position only for [mygo.MediaSeek].
func OnCommand(fn func(mygo.MediaCommand, time.Duration)) (off func()) {
	if !Available() || fn == nil {
		return func() {}
	}
	return mygo.Native(pluginID).On("command", func(data []byte) {
		if cmd, pos, ok := decodeCommand(data); ok {
			fn(cmd, pos)
		}
	})
}

type commandEvent struct {
	Command    string `json:"command"`
	PositionMs int64  `json:"positionMs"`
}

func decodeCommand(data []byte) (mygo.MediaCommand, time.Duration, bool) {
	var ev commandEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		return 0, 0, false
	}
	var cmd mygo.MediaCommand
	switch ev.Command {
	case "play":
		cmd = mygo.MediaPlay
	case "pause":
		cmd = mygo.MediaPause
	case "next":
		cmd = mygo.MediaNext
	case "previous":
		cmd = mygo.MediaPrevious
	case "seek":
		cmd = mygo.MediaSeek
	default:
		return 0, 0, false
	}
	if cmd != mygo.MediaSeek {
		ev.PositionMs = 0
	}
	return cmd, time.Duration(ev.PositionMs) * time.Millisecond, true
}
