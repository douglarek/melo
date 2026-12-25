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
	Liked    bool
	Labels   Labels
}

// Labels carries localized action names for the notification and media controls.
type Labels struct {
	Previous string
	Play     string
	Pause    string
	Next     string
	Like     string
	Unlike   string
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
		"liked":      info.Liked,
	}
	if info.Labels.Previous != "" {
		args["labelPrevious"] = info.Labels.Previous
	}
	if info.Labels.Play != "" {
		args["labelPlay"] = info.Labels.Play
	}
	if info.Labels.Pause != "" {
		args["labelPause"] = info.Labels.Pause
	}
	if info.Labels.Next != "" {
		args["labelNext"] = info.Labels.Next
	}
	if info.Labels.Like != "" {
		args["labelLike"] = info.Labels.Like
	}
	if info.Labels.Unlike != "" {
		args["labelUnlike"] = info.Labels.Unlike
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

// OnDuck reports transient audio focus ducking changes from Android so the
// player can lower output volume without altering the user's saved volume.
func OnDuck(fn func(ducked bool)) (off func()) {
	if !Available() || fn == nil {
		return func() {}
	}
	return mygo.Native(pluginID).On("duck", func(data []byte) {
		var ev struct {
			Ducked bool `json:"ducked"`
		}
		if err := json.Unmarshal(data, &ev); err == nil {
			fn(ev.Ducked)
		}
	})
}

// OnLike handles the custom Like/Unlike action from Android's media controls.
func OnLike(fn func()) (off func()) {
	if !Available() || fn == nil {
		return func() {}
	}
	return mygo.Native(pluginID).On("like", func([]byte) {
		fn()
	})
}

// OnWidgetAction reports that Android started the playback service from a
// home-screen widget with a control queued while the app was not running.
func OnWidgetAction(fn func()) (off func()) {
	if !Available() || fn == nil {
		return func() {}
	}
	return mygo.Native(pluginID).On("widgetAction", func([]byte) {
		fn()
	})
}

// OnTaskRemoved reports that Android ended the app's task and cleared the
// media controls. Playback should pause and stay out of the system UI until
// the next explicit play action.
func OnTaskRemoved(fn func()) (off func()) {
	if !Available() || fn == nil {
		return func() {}
	}
	return mygo.Native(pluginID).On("taskRemoved", func([]byte) {
		fn()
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
