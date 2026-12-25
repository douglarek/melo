package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

const (
	notificationActionPrevious = "previous"
	notificationActionToggle   = "toggle"
	notificationActionNext     = "next"
)

func (a *app) maybeNotifyTrack(t *ytmusic.Track) {
	if runtime.GOOS == "android" {
		// Android's media notification follows the song already; a second
		// notification on every track would only double it.
		return
	}
	if t == nil {
		a.notifyTrackID = ""
		return
	}
	if t.ID == a.notifyTrackID {
		return
	}
	a.notifyTrackID = t.ID
	if !a.settings.TrackNotifications || a.win == nil || a.win.IsFocused() {
		return
	}
	if !a.pl.Playing() && !a.pl.PendingPlay() {
		return
	}
	seq := a.notifySeq.Add(1)
	go a.notifyTrack(t, seq)
}

func (a *app) notifyTrack(t *ytmusic.Track, seq int64) {
	icon := a.notificationIcon(t)
	if seq != a.notifySeq.Load() {
		return
	}
	n := mygo.NewNotification(a.notificationOptions(t, icon))
	n.OnClick(func() {
		a.showFromNotification()
		n.Close()
	})
	n.OnAction(func(action string) {
		a.post(func() { a.handleTrackNotificationAction(action) })
	})
	_ = n.Show()
}

// notificationOptions describes the notification of a track, whose cover is
// its Image: an attachment on macOS, the image hint on Linux and the
// balloon's large icon on Windows.
//
// It is not a Sender: that is the avatar of a person's message, which macOS
// shows only for a signed app with the communication entitlement, and which
// the other platforms ignore.
func (a *app) notificationOptions(t *ytmusic.Track, cover []byte) mygo.NotificationOptions {
	return mygo.NotificationOptions{
		// One id, so that the next track replaces the notification of the
		// one before rather than stacking beside it.
		ID:     "melo-track",
		Title:  t.Title,
		Body:   t.ArtistNames(),
		Image:  cover,
		Silent: true,
		Actions: []mygo.NotificationAction{
			{ID: notificationActionPrevious, Title: locales.Previous()},
			{ID: notificationActionToggle, Title: a.notificationToggleLabel()},
			{ID: notificationActionNext, Title: locales.Next()},
		},
	}
}

func (a *app) notificationToggleLabel() string {
	if a.pl != nil && (a.pl.Playing() || a.pl.PendingPlay()) {
		return locales.Pause()
	}
	return locales.Play()
}

func (a *app) handleTrackNotificationAction(action string) {
	switch action {
	case notificationActionPrevious:
		a.playerPrev()
	case notificationActionToggle:
		a.togglePlayback()
	case notificationActionNext:
		a.playerNext()
	default:
		return
	}
	// Tapping an action removes its notification. If playback is still on,
	// bring one back for the new track (or the state after a replay), without
	// waiting for the next track change.
	a.notifyTrackID = ""
	if cur := a.pl.Current(); cur != nil {
		a.maybeNotifyTrack(cur)
	}
}

func (a *app) showFromNotification() {
	a.post(func() {
		if a.win == nil {
			return
		}
		a.win.Show()
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Focus()
		mygo.App.Focus()
	})
}

// notificationIcon waits briefly for the artwork cache to decode the cover.
func (a *app) notificationIcon(t *ytmusic.Track) []byte {
	if t.Thumbnail == "" {
		return nil
	}
	for i := 0; i < 20; i++ {
		art := a.art.get(t.Thumbnail, artNotification)
		if art != nil {
			if art.failed || len(art.data) == 0 {
				return nil
			}
			return append([]byte(nil), art.data...)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil
}
