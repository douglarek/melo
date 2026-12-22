package app

import (
	"context"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/backgroundaudio"
	"github.com/egoist/mygo/plugins/permissionflow"
)

// mediaCommands are what the media keys and the system's media controls may
// ask of the app.
const mediaCommands = mygo.MediaPlay | mygo.MediaPause | mygo.MediaStop |
	mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek

// setupMediaKeys has the media keys of keyboards and headsets, and the
// system's own media controls, drive the player.
func (a *app) setupMediaKeys() {
	mygo.NowPlaying.OnCommand(a.handleMediaCommand)
	backgroundaudio.OnEvent(a.handleMediaBackgroundAudioEvent)
}

func (a *app) handleMediaCommand(cmd mygo.MediaCommand, pos time.Duration) {
	switch cmd {
	case mygo.MediaPlay:
		a.pl.Play()
	case mygo.MediaPause, mygo.MediaStop:
		// A stop key stops the sound where it is, keeping the place the
		// listener reached.
		a.pl.Pause()
	case mygo.MediaNext:
		a.pl.Next()
	case mygo.MediaPrevious:
		a.pl.Prev()
	case mygo.MediaSeek:
		a.pl.Seek(pos)
	}
}

// handleMediaBackgroundAudioEvent obeys Android's audio focus changes. A
// transient loss (a call, a picture-in-picture window or a navigation
// prompt) pauses and remembers to resume when focus comes back. A
// permanent loss (another player taking over) leaves the player paused;
// Android never sends the gain that would resume it, as the user has to
// press play.
func (a *app) handleMediaBackgroundAudioEvent(e backgroundaudio.Event) {
	switch e.Kind {
	case backgroundaudio.FocusLost:
		a.resumeAfterFocus = false
		a.pl.Pause()
	case backgroundaudio.Interrupted:
		a.resumeAfterFocus = a.resumeAfterFocus || a.pl.Active()
		a.pl.Pause()
	case backgroundaudio.FocusLostTransient, backgroundaudio.Duck:
		a.resumeAfterFocus = a.resumeAfterFocus || a.pl.Active()
		a.pl.Pause()
	case backgroundaudio.FocusGained:
		if a.resumeAfterFocus {
			a.resumeAfterFocus = false
			a.pl.Play()
		}
	case backgroundaudio.InterruptionEnded:
		resume := a.resumeAfterFocus && e.ResumeAllowed
		a.resumeAfterFocus = false
		if resume {
			a.pl.Play()
		}
	case backgroundaudio.OutputRemoved:
		a.resumeAfterFocus = false
		a.pl.Pause()
	}
}

// askNotificationPermission asks Android to show the media notification.
// The backgroundaudio plugin posts it, but unlike MyGo's ordinary
// notifications it does not ask for POST_NOTIFICATIONS itself.
func (a *app) askNotificationPermission() {
	if runtime.GOOS != "android" || a.askedNotifications {
		return
	}
	a.askedNotifications = true
	go func() {
		st, err := permissionflow.Request(context.Background(), permissionflow.Notifications)
		if err == nil && st == permissionflow.Granted {
			// The plugin posted its notification before permission came;
			// setting the playback state again puts it in the shade.
			a.postQuiet(a.publishNowPlaying)
		}
	}()
}

// publishNowPlaying shows what plays where the system shows media, so its
// controls and the media keys reach the app.
func (a *app) publishNowPlaying() {
	cur := a.pl.Current()
	if cur == nil {
		a.resumeAfterFocus = false
		mygo.NowPlaying.Clear()
		a.mediaTrackID, a.mediaArtwork, a.mediaDuration = "", "", 0
		return
	}
	a.askNotificationPermission()

	pos := a.pl.Position()
	dur := a.pl.Duration()
	if dur <= 0 && cur.DurationMs > 0 {
		dur = time.Duration(cur.DurationMs) * time.Millisecond
	}
	state := mygo.PlaybackPaused
	if a.pl.Playing() {
		state = mygo.PlaybackPlaying
	}
	// Playback is running or about to run again (by the user or a transport
	// control), so a temporary focus interruption has ended.
	if a.pl.Active() {
		a.resumeAfterFocus = false
	}

	art, settled := a.mediaArtworkBytes(cur.Thumbnail)
	artURL := a.mediaArtwork
	if settled {
		artURL = cur.Thumbnail
	}
	if a.mediaTrackID == cur.ID && a.mediaArtwork == artURL && a.mediaDuration == dur {
		mygo.NowPlaying.SetPlayback(state, pos)
		return
	}

	a.mediaTrackID, a.mediaArtwork, a.mediaDuration = cur.ID, artURL, dur
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title:    cur.Title,
		Artist:   cur.ArtistNames(),
		Album:    cur.Album.Name,
		Artwork:  art,
		Duration: dur,
		Position: pos,
		State:    state,
		Commands: mediaCommands,
	})
}

// syncMediaArtwork shows the artwork of what plays once it is loaded, which
// the system's media controls show beside the track.
func (a *app) syncMediaArtwork() {
	cur := a.pl.Current()
	if cur == nil || cur.Thumbnail == "" || a.mediaArtwork == cur.Thumbnail {
		return
	}
	if _, settled := a.mediaArtworkBytes(cur.Thumbnail); settled {
		a.publishNowPlaying()
	}
}

// mediaArtworkBytes returns the cover of a track as the system takes it,
// and whether it is known already: the cover is loaded when it is not.
func (a *app) mediaArtworkBytes(u string) ([]byte, bool) {
	if u == "" || a.art == nil {
		return nil, true
	}
	for _, side := range []int{artLargeSide, artMediumSide, artSmallSide} {
		art := a.art.cached(u, side)
		if art == nil {
			continue
		}
		if len(art.data) > 0 {
			return art.data, true
		}
		if art.failed {
			return nil, true
		}
	}
	a.art.get(u, artLargeSide)
	return nil, false
}
