package app

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

// The cover goes in the notification's Image, which every platform shows:
// the Sender it was in is the avatar of a message, which macOS only shows
// to apps with the communication entitlement, and the other platforms drop.
func TestNotificationCarriesTheCover(t *testing.T) {
	a := newTestApp(t)
	track := &ytmusic.Track{ID: "v1", Title: "爱情抗体", Artists: []ytmusic.ArtistRef{{Name: "许慧欣"}}}
	cover := []byte("\x89PNG\r\n\x1a\n not a real png")

	opts := a.notificationOptions(track, cover)
	if !bytes.Equal(opts.Image, cover) {
		t.Fatalf("Image = %q, want the cover", opts.Image)
	}
	if opts.Sender != nil {
		t.Fatalf("the cover is not a communication sender: %+v", opts.Sender)
	}
	if opts.ID != "melo-track" {
		t.Fatalf("ID = %q, want one id for every track, which replaces the last notification", opts.ID)
	}
	if opts.Title != "爱情抗体" || opts.Body != "许慧欣" {
		t.Fatalf("Title/Body = %q/%q", opts.Title, opts.Body)
	}
	if !opts.Silent {
		t.Fatal("the notification should not ring")
	}
	if len(opts.Actions) != 3 {
		t.Fatalf("notification actions = %+v, want previous, toggle and next", opts.Actions)
	}
	wantIDs := []string{notificationActionPrevious, notificationActionToggle, notificationActionNext}
	for i, action := range opts.Actions {
		if action.ID != wantIDs[i] || action.Title == "" {
			t.Fatalf("action %d = %+v, want id %q with a title", i, action, wantIDs[i])
		}
	}
	if opts.Actions[1].Title != locales.Play() {
		t.Fatalf("toggle title = %q, want %q while paused", opts.Actions[1].Title, locales.Play())
	}
}

// A track without a cover still gets its notification.
func TestNotificationWithoutCover(t *testing.T) {
	a := newTestApp(t)
	track := &ytmusic.Track{ID: "v2", Title: "爱情抗体"}

	opts := a.notificationOptions(track, nil)
	if len(opts.Image) != 0 {
		t.Fatalf("Image = %q, want none", opts.Image)
	}
	var _ mygo.NotificationOptions = opts
}

func TestTrackNotificationActionsDriveThePlayer(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}}, 1)

	a.handleTrackNotificationAction(notificationActionNext)
	if cur := a.pl.Current(); cur == nil || cur.ID != "v3" {
		t.Fatalf("current after notification next = %+v, want v3", cur)
	}
	a.handleTrackNotificationAction(notificationActionPrevious)
	if cur := a.pl.Current(); cur == nil || cur.ID != "v2" {
		t.Fatalf("current after notification previous = %+v, want v2", cur)
	}
}
