package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/douglarek/melo/internal/player"
	"github.com/douglarek/melo/internal/widget"
	"github.com/douglarek/melo/internal/ytmusic"
)

type fakeWidgets struct {
	state   *widget.State
	updates int
	clears  int
	pending string
}

func (f *fakeWidgets) Update(state widget.State) error {
	copy := state
	f.state = &copy
	f.updates++
	return nil
}

func (f *fakeWidgets) Clear() error {
	f.state = nil
	f.clears++
	return nil
}

func (f *fakeWidgets) TakePendingAction() (string, error) {
	action := f.pending
	f.pending = ""
	return action, nil
}

func TestLikeChangedRefreshesWidgetLikedState(t *testing.T) {
	a := newTestApp(t)
	fw := &fakeWidgets{}
	a.widgets = fw
	track := ytmusic.Track{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}}
	a.pl.Restore(player.Session{Queue: []ytmusic.Track{track}, At: 0, Order: []int{0}})
	a.publishNowPlaying()

	a.toggleLike(track)
	a.likeChanged()

	if fw.state == nil || !fw.state.Liked {
		t.Fatalf("widget state after like = %+v, want liked", fw.state)
	}
}

func TestPendingWidgetActionLikesCurrentTrack(t *testing.T) {
	a := newTestApp(t)
	fw := &fakeWidgets{pending: "like"}
	a.widgets = fw
	track := ytmusic.Track{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}}
	a.pl.Restore(player.Session{Queue: []ytmusic.Track{track}, At: 0, Order: []int{0}})

	a.applyPendingWidgetAction()

	if !a.isLiked(track.ID) {
		t.Fatal("pending widget like did not like the current track")
	}
	if fw.pending != "" {
		t.Fatalf("pending widget action was not consumed: %q", fw.pending)
	}
	if fw.state == nil || !fw.state.Liked {
		t.Fatalf("widget state after pending like = %+v, want liked", fw.state)
	}
}

func TestSyncWidgetsDeduplicatesFrequentProgress(t *testing.T) {
	a := newTestApp(t)
	fw := &fakeWidgets{}
	a.widgets = fw
	track := ytmusic.Track{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}}

	a.syncWidgets(&track, nil, "", false, false, 4*time.Minute, 10*time.Second)
	a.syncWidgets(&track, nil, "", false, false, 4*time.Minute, 11*time.Second)
	if fw.updates != 1 {
		t.Fatalf("updates after a one-second progress step = %d, want 1", fw.updates)
	}
	a.syncWidgets(&track, nil, "", false, false, 4*time.Minute, 12*time.Second)
	if fw.updates != 2 {
		t.Fatalf("updates after two seconds of progress = %d, want 2", fw.updates)
	}
}

func TestSuppressedMediaSessionStillUpdatesWidgetsAndResumes(t *testing.T) {
	a := newTestApp(t)
	fw := &fakeWidgets{}
	a.widgets = fw
	track := ytmusic.Track{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}}
	a.pl.Restore(player.Session{Queue: []ytmusic.Track{track}, At: 0, Order: []int{0}})
	a.publishNowPlaying()
	if _, ok := mygo.NowPlaying.Info(); !ok {
		t.Fatal("desktop media info was not published before suppression")
	}

	// Android cleared its session when the task was removed; the Go cache is
	// stale, and a pause must not publish into the cleared system UI.
	mygo.NowPlaying.Clear()
	a.mediaSuppressed = true
	a.widgetTrackID = ""
	a.publishNowPlaying()
	if _, ok := mygo.NowPlaying.Info(); ok {
		t.Fatal("suppressed media session published to the system")
	}
	if fw.state == nil {
		t.Fatal("suppression skipped the widget update")
	}

	if !a.resumeMediaSession() {
		t.Fatal("resumeMediaSession did not report the transition")
	}
	a.publishNowPlaying()
	if _, ok := mygo.NowPlaying.Info(); !ok {
		t.Fatal("media info did not come back after resuming")
	}
}

func TestPlayCommandResumesSuppressedMediaSession(t *testing.T) {
	a := newTestApp(t)
	track := ytmusic.Track{ID: "track1", Title: "晴天"}
	a.pl.Restore(player.Session{Queue: []ytmusic.Track{track}, At: 0, Order: []int{0}})
	a.mediaSuppressed = true
	a.mediaTrackID = track.ID

	a.handleMediaCommand(mygo.MediaPlay, 0)

	if a.mediaSuppressed {
		t.Fatal("play command left the media session suppressed")
	}
	if a.mediaTrackID != "" {
		t.Fatalf("play command kept stale media metadata cache %q", a.mediaTrackID)
	}
}
