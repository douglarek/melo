package app

import (
	"errors"
	"log/slog"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/mediasession"
	"github.com/douglarek/melo/internal/widget"
	"github.com/douglarek/melo/internal/ytmusic"
)

// mediaCommands are what the media keys and the system's media controls may
// ask of the app.
const mediaCommands = mygo.MediaPlay | mygo.MediaPause | mygo.MediaStop |
	mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek

// setupMediaKeys has the media keys of keyboards and headsets, and the
// system's own media controls, drive the player.
func (a *app) setupMediaKeys() {
	if mediasession.Available() {
		mediasession.OnCommand(a.handleMediaCommand)
		mediasession.OnDuck(a.pl.SetDucked)
		mediasession.OnLike(func() {
			a.post(func() {
				if cur := a.pl.Current(); cur != nil {
					a.toggleLike(*cur)
					a.likeChanged()
				}
			})
		})
		mediasession.OnWidgetAction(func() {
			a.post(func() {
				if a.widgetsReady {
					a.applyPendingWidgetAction()
				}
			})
		})
		mediasession.OnTaskRemoved(func() {
			a.post(func() {
				a.mediaSuppressed = true
				if a.pl != nil {
					a.pl.Pause()
				}
			})
		})
	} else {
		mygo.NowPlaying.OnCommand(a.handleMediaCommand)
	}
	a.initWidgets()
}

func (a *app) initWidgets() {
	if a.widgetInitDone || runtime.GOOS != "android" {
		return
	}
	a.widgetInitDone = true
	w, err := widget.NewWidgets()
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) {
			slog.Warn("widget init failed", "error", err)
		}
		return
	}
	a.widgets = w
}

func (a *app) syncWidgets(cur *ytmusic.Track, art []byte, artURL string, playing, liked bool, dur, pos time.Duration) {
	if a.widgets == nil {
		return
	}
	if cur == nil {
		if a.widgetTrackID != "" {
			a.widgetTrackID, a.widgetArtwork, a.widgetPlaying, a.widgetLiked = "", "", false, false
			a.widgetDurMs, a.widgetPosMs = 0, 0
			_ = a.widgets.Clear()
		}
		return
	}
	durMs := dur.Milliseconds()
	posMs := pos.Milliseconds()
	posDiff := posMs - a.widgetPosMs
	if posDiff < 0 {
		posDiff = -posDiff
	}
	if a.widgetTrackID == cur.ID &&
		a.widgetArtwork == artURL &&
		a.widgetPlaying == playing &&
		a.widgetLiked == liked &&
		a.widgetDurMs == durMs &&
		posDiff < 2000 {
		return
	}
	a.widgetTrackID = cur.ID
	a.widgetArtwork = artURL
	a.widgetPlaying = playing
	a.widgetLiked = liked
	a.widgetDurMs = durMs
	a.widgetPosMs = posMs
	_ = a.widgets.Update(widget.State{
		Title:      cur.Title,
		Artist:     cur.ArtistNames(),
		Artwork:    art,
		Playing:    playing,
		Liked:      liked,
		DurationMs: durMs,
		PositionMs: posMs,
	})
}

// applyPendingWidgetAction runs the control a home-screen widget tapped
// while Melo was not running. The widget restores the player session first,
// and boot waits for the saved account session so playback can resolve.
func (a *app) applyPendingWidgetAction() {
	if a.widgets == nil || a.pl == nil {
		return
	}
	action, err := a.widgets.TakePendingAction()
	if err != nil || action == "" {
		return
	}
	a.resumeMediaSession()
	switch action {
	case "play":
		a.pl.Play()
	case "pause":
		a.pl.Pause()
	case "next":
		a.pl.Next()
	case "previous":
		a.pl.Prev()
	case "like":
		if cur := a.pl.Current(); cur != nil {
			a.toggleLike(*cur)
			a.likeChanged()
		}
	}
}

// resumeMediaSession lets the system's media controls come back after a task
// removal cleared them, and forces the next publish to carry full metadata
// again: the native session no longer has any.
func (a *app) resumeMediaSession() bool {
	if !a.mediaSuppressed {
		return false
	}
	a.mediaSuppressed = false
	a.mediaTrackID, a.mediaArtwork, a.mediaDuration, a.mediaLiked = "", "", 0, false
	return true
}

func (a *app) handleMediaCommand(cmd mygo.MediaCommand, pos time.Duration) {
	switch cmd {
	case mygo.MediaPlay, mygo.MediaNext, mygo.MediaPrevious:
		a.resumeMediaSession()
	}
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

// publishNowPlaying shows what plays where the system shows media, so its
// controls and the media keys reach the app.
func (a *app) publishNowPlaying() {
	cur := a.pl.Current()
	if cur == nil {
		a.mediaTrackID, a.mediaArtwork, a.mediaDuration = "", "", 0
		a.mediaLiked = false
		a.syncWidgets(nil, nil, "", false, false, 0, 0)
		if a.mediaSuppressed {
			return
		}
		if mediasession.Available() {
			_ = mediasession.Clear()
		} else {
			mygo.NowPlaying.Clear()
		}
		return
	}

	pos := a.pl.Position()
	dur := a.pl.Duration()
	if dur <= 0 && cur.DurationMs > 0 {
		dur = time.Duration(cur.DurationMs) * time.Millisecond
	}
	state := mygo.PlaybackPaused
	if a.pl.Playing() {
		state = mygo.PlaybackPlaying
	}

	art, settled := a.mediaArtworkBytes(cur.Thumbnail)
	artURL := a.mediaArtwork
	if settled {
		artURL = cur.Thumbnail
	}
	liked := a.isLiked(cur.ID)
	a.syncWidgets(cur, art, artURL, a.pl.Playing(), liked, dur, pos)
	if a.mediaSuppressed {
		return
	}
	if a.mediaTrackID == cur.ID && a.mediaArtwork == artURL && a.mediaDuration == dur && a.mediaLiked == liked {
		if mediasession.Available() {
			_ = mediasession.SetPlayback(a.pl.Playing(), pos)
		} else {
			mygo.NowPlaying.SetPlayback(state, pos)
		}
		return
	}

	a.mediaTrackID, a.mediaArtwork, a.mediaDuration, a.mediaLiked = cur.ID, artURL, dur, liked
	if mediasession.Available() {
		_ = mediasession.Set(mediasession.Info{
			Title:    cur.Title,
			Artist:   cur.ArtistNames(),
			Album:    cur.Album.Name,
			Artwork:  art,
			Duration: dur,
			Position: pos,
			Playing:  a.pl.Playing(),
			Liked:    liked,
			Labels: mediasession.Labels{
				Previous: locales.Previous(),
				Play:     locales.Play(),
				Pause:    locales.Pause(),
				Next:     locales.Next(),
				Like:     strings.TrimSpace(locales.LikePrefix()),
				Unlike:   strings.TrimSpace(locales.UnlikePrefix()),
			},
		})
	} else {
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
