package app

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

func TestMobileNavigationDrawer(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	if _, ok := tt.Find(locales.SignInWithGoogle()); ok {
		t.Fatal("the desktop sidebar is showing on a phone")
	}
	if err := tt.Click(locales.Navigation()); err != nil {
		t.Fatalf("open the navigation drawer: %v", err)
	}
	tt.Advance(500 * time.Millisecond)
	if _, ok := tt.Find(locales.SignInWithGoogle()); !ok {
		t.Fatal("the navigation drawer did not open")
	}
	if err := tt.Click(locales.Explore()); err != nil {
		t.Fatalf("open Explore from the drawer: %v", err)
	}
	tt.Frame()
	if a.route.page != pageExplore {
		t.Fatalf("route = %v, want Explore", a.route.page)
	}
	if a.mobileMenuShown.Peek() {
		t.Fatal("the navigation drawer stayed open after navigating")
	}

	tt.Resize(1200, 800)
	if _, ok := tt.Find(locales.Navigation()); ok {
		t.Fatal("the phone navigation button is showing on the desktop layout")
	}
	if _, ok := tt.Find(locales.SignInWithGoogle()); !ok {
		t.Fatal("the desktop sidebar did not come back after resizing")
	}
}

func TestMobileBackButton(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageExplore}
	a.history = []route{{page: pageHome}}

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("click back: %v", err)
	}
	if a.route.page != pageHome {
		t.Fatalf("route = %v, want Home", a.route.page)
	}
}

func TestMobileDrawerClosesOnBack(t *testing.T) {
	a := newTestApp(t)
	a.mobileMenuShown.Set(true)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Advance(500 * time.Millisecond)
	if _, ok := tt.Find(locales.SignInWithGoogle()); !ok {
		t.Fatal("the navigation drawer did not open")
	}
	tt.Key(0, ui.KeyEscape)
	if a.mobileMenuShown.Peek() {
		t.Fatal("Escape did not close the navigation drawer")
	}
}

func TestMobileNowPlayingLayout(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID:         "track1",
		Title:      "晴天",
		Artists:    []ytmusic.ArtistRef{{Name: "周杰伦"}},
		DurationMs: 269000,
	}}, 0)

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if _, ok := tt.Find(locales.Volume()); ok {
		t.Fatal("the phone player bar shows the desktop volume control")
	}

	a.setNowPlaying(true)
	tt.Advance(700 * time.Millisecond)
	if _, ok := tt.Find(locales.Volume()); ok {
		t.Fatal("the phone Now Playing view shows the desktop volume control")
	}
	if _, ok := tt.Find(locales.Lyrics()); !ok {
		t.Fatal("the phone Now Playing view has no Lyrics tab")
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.nowPlayingOpen {
		t.Fatal("Escape did not close Now Playing")
	}
}

func TestTouchPullRefreshSyncsIndicator(t *testing.T) {
	releaseHome := make(chan struct{})
	var homeCalls atomic.Int32
	h := newAuditHarness(t, appRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := readJSONBody(req)
		if bid, _ := body["browseId"].(string); bid == "FEmusic_home" {
			homeCalls.Add(1)
			<-releaseHome
		}
		return jsonHTTPResponse(req, `{}`), nil
	}))
	a := h.app
	a.homeSections = []ytmusic.Section{{Title: "旧推荐"}}

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	// MyGo's PullToRefresh sets the signal when a finger's pull crosses the
	// threshold, then runs the refresh.
	a.pullSig.Set(true)
	a.touchPullRefresh()
	if !a.pullSig.Peek() || !a.pullTouch {
		t.Fatal("touch pull did not show the refreshing indicator")
	}
	h.waitUntil(t, 2*time.Second, "home refresh started", func() bool {
		tt.Frame()
		return homeCalls.Load() == 1 && a.homeLoading
	})
	if !a.pullSig.Peek() {
		t.Fatal("indicator went away while the refresh was still running")
	}
	close(releaseHome)
	h.waitUntil(t, 2*time.Second, "home refresh finished", func() bool {
		tt.Frame()
		return !a.homeLoading
	})
	if a.pullSig.Peek() || a.pullTouch {
		t.Fatal("indicator stayed after the refresh finished")
	}

	// A page that cannot refresh drops the indicator at once.
	a.route = route{page: pageSection}
	a.pullSig.Set(true)
	a.touchPullRefresh()
	if a.pullSig.Peek() || a.pullTouch {
		t.Fatal("indicator stayed for a page that cannot refresh")
	}
}

func TestMobileNowPlayingPullDownDismiss(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID:         "track1",
		Title:      "晴天",
		Artists:    []ytmusic.ArtistRef{{Name: "周杰伦"}},
		DurationMs: 269000,
	}}, 0)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Advance(700 * time.Millisecond)
	if !a.nowPlayingOpen {
		t.Fatal("Now Playing did not open")
	}

	// Start on the top bar, clear of its close button, and pull down.
	tt.Drag(ui.Point{X: 90, Y: 24}, ui.Point{X: 90, Y: 420})
	tt.Advance(2500 * time.Millisecond)
	if a.nowPlayingOpen {
		t.Fatal("pulling Now Playing down did not dismiss it")
	}
}

func TestNowPlayingCoversStatusBar(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID:         "track1",
		Title:      "晴天",
		Artists:    []ytmusic.ArtistRef{{Name: "周杰伦"}},
		DurationMs: 269000,
	}}, 0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetDark(true)
	tt.SetInsets(24, 0, 0, 0)
	tt.Frame()

	a.setNowPlaying(true)
	tt.Advance(700 * time.Millisecond)
	open := tt.Image().RGBAAt(10, 5)

	a.setNowPlaying(false)
	tt.Advance(1000 * time.Millisecond)
	closed := tt.Image().RGBAAt(10, 5)

	if open == closed {
		t.Fatalf("Now Playing leaves the page header under the status bar: %v", open)
	}
}

func TestMobileModalsCloseOnBack(t *testing.T) {
	t.Run("settings", func(t *testing.T) {
		a := newTestApp(t)
		a.openSettings()
		tt := ui.NewTester(a.view, 390, 844)
		tt.Frame()
		tt.Key(0, ui.KeyEscape)
		if a.settingsModalOpen {
			t.Fatal("Escape did not close Settings")
		}
	})
	t.Run("account", func(t *testing.T) {
		a := newTestApp(t)
		a.openLogin()
		tt := ui.NewTester(a.view, 390, 844)
		tt.Frame()
		tt.Key(0, ui.KeyEscape)
		if a.accountModalOpen {
			t.Fatal("Escape did not close the account dialog")
		}
	})
}

func TestLoginCookiesComplete(t *testing.T) {
	for _, tt := range []struct {
		name   string
		cookie string
		want   bool
	}{
		{"sapisid and sid", "SAPISID=token; SID=session", true},
		{"secure sapisid and login info", "__Secure-3PAPISID=token; LOGIN_INFO=session", true},
		{"secure sid", "SAPISID=token; __Secure-3PSID=session", true},
		{"sapisid only", "SAPISID=token; PREF=lang=en", false},
		{"session only", "SID=session; PREF=lang=en", false},
		{"empty values", "SAPISID=; SID=", false},
		{"none", "PREF=lang=en", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := loginCookiesComplete(tt.cookie); got != tt.want {
				t.Fatalf("loginCookiesComplete(%q) = %v, want %v", tt.cookie, got, tt.want)
			}
		})
	}
}

// The phone's bar carries the same transport controls as the desktop one;
// the queue and lyrics stay behind the Now Playing view it opens.
func TestMobilePlayerBarTransportControls(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{
		{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000},
		{ID: "track2", Title: "七里香", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 299000},
	}, 0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if !tt.HasText("晴天") {
		t.Fatalf("the phone player bar does not show the track, texts: %v", tt.Texts())
	}

	for _, label := range []string{
		locales.Shuffle(),
		locales.Previous(),
		locales.Next(),
		locales.Repeat(),
	} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("the phone player bar has no %q, texts: %v", label, tt.Texts())
		}
	}
	// SetQueue starts loading the track, so the button may say either play
	// or pause by the time the frame shows.
	if _, ok := tt.Find(locales.Play()); !ok {
		if _, ok := tt.Find(locales.Pause()); !ok {
			t.Fatalf("the phone player bar has no play or pause button, texts: %v", tt.Texts())
		}
	}
	if tt.HasText(locales.Volume()) {
		t.Fatal("the phone player bar shows the desktop volume control")
	}

	if err := tt.Click(locales.Shuffle()); err != nil {
		t.Fatalf("toggle shuffle from the phone bar: %v", err)
	}
	if !a.pl.Shuffle() {
		t.Fatal("shuffle was not enabled")
	}
	tt.Frame()
	if _, ok := tt.Find(locales.Shuffle()); !ok {
		t.Fatal("the phone bar lost its shuffle control after toggling it")
	}

	before := a.pl.Repeat()
	if err := tt.Click(locales.Repeat()); err != nil {
		t.Fatalf("toggle repeat from the phone bar: %v", err)
	}
	if a.pl.Repeat() == before {
		t.Fatal("repeat was not changed")
	}
	tt.Frame()
	if _, ok := tt.Find(locales.Repeat()); !ok {
		t.Fatal("the phone bar lost its repeat control after toggling it")
	}
}

func TestMarqueeOffset(t *testing.T) {
	const (
		travel = float32(200)
		speed  = float32(20)
		hold   = 1200 * time.Millisecond
		end    = 700 * time.Millisecond
	)
	for _, tc := range []struct {
		elapsed time.Duration
		want    float32
	}{
		{0, 0},
		{hold, 0},
		{hold + time.Second, 20},
		{hold + 5*time.Second, 100},
		{hold + 10*time.Second, travel},
		{hold + 10*time.Second + 300*time.Millisecond, travel},
		// After the rest at the end the next cycle starts from the beginning.
		{hold + 10*time.Second + end, 0},
		{hold + 10*time.Second + end + time.Millisecond, 0},
		{hold + 10*time.Second + end + 3*time.Second, 36},
	} {
		got := marqueeOffset(tc.elapsed, travel, speed, hold, end)
		if got != tc.want {
			t.Errorf("marqueeOffset(%v) = %v, want %v", tc.elapsed, got, tc.want)
		}
	}
}

// A title wider than the phone's bar scrolls instead of only being cut.
func TestMobilePlayerTitleScrolls(t *testing.T) {
	a := newTestApp(t)
	const title = "A very long track title that has to move across the phone player bar because it is wider than the space there"
	a.pl.SetQueue([]ytmusic.Track{
		{ID: "track1", Title: title, Artists: []ytmusic.ArtistRef{{Name: "孙燕姿"}}, DurationMs: 269000},
	}, 0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if !tt.HasText(title) {
		t.Fatalf("the phone bar does not show the title, texts: %v", tt.Texts())
	}
	if a.mnpTitleStart.IsZero() {
		t.Fatal("the title has no marquee start")
	}
	start := a.mnpTitleStart

	before := tt.Image()
	tt.Advance(2 * time.Second)
	tt.Frame()
	after := tt.Image()
	if !a.mnpTitleStart.Equal(start) {
		t.Fatal("a frame restarted the marquee")
	}
	r, ok := tt.Find(title)
	if !ok {
		t.Fatal("the title label disappeared")
	}
	changed := 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				changed++
			}
		}
	}
	if changed == 0 {
		t.Fatal("the long title did not move after the pause")
	}
}

// A track whose title is too long for the phone's list still takes one
// line: it must not wrap over the row below.
func TestMobileTrackRowKeepsLongTextInOneLine(t *testing.T) {
	a := newTestApp(t)
	const longTitle = `Mozart: Piano Sonata No. 11 In A, K.331 "Alla Turca": 3. Alla Turca (Allegretto) (1975 Recording)`
	a.liked = []ytmusic.Track{
		{ID: "liked-1", Title: "暗里着迷 (粤)", Artists: []ytmusic.ArtistRef{{Name: "等什么君"}}, DurationMs: 229000},
		{ID: "liked-2", Title: longTitle, Artists: []ytmusic.ArtistRef{
			{Name: "Alfred Brendel"},
			{Name: "Wiener Philharmoniker"},
			{Name: "Herbert von Karajan"},
		}, DurationMs: 170000},
		{ID: "liked-3", Title: "诺言 (Live)", Artists: []ytmusic.ArtistRef{{Name: "张偲偲"}}, DurationMs: 271000},
	}
	a.playlists["LM"] = &ytmusic.Playlist{ID: "LM", Title: "我喜欢的音乐", Tracks: a.liked, TrackCount: len(a.liked)}
	a.route = route{page: pageLiked}

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	title, ok := tt.Find(longTitle)
	if !ok {
		t.Fatalf("the long title is not shown, texts: %v", tt.Texts())
	}
	if title.H > 20 {
		t.Fatalf("the long title takes %v DIPs high, want one line: %+v", title.H, title)
	}
	next, ok := tt.Find("诺言 (Live)")
	if !ok {
		t.Fatalf("the next row is not shown, texts: %v", tt.Texts())
	}
	if title.Y+title.H > next.Y {
		t.Fatalf("the long title runs into the next row: title %+v, next %+v", title, next)
	}

	y := float32(-1)
	for _, name := range []string{"Alfred Brendel", "Wiener Philharmoniker", "Herbert von Karajan"} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("the artist %q is not shown, texts: %v", name, tt.Texts())
		}
		if y < 0 {
			y = r.Y
		} else if r.Y < y-0.5 || r.Y > y+0.5 {
			t.Fatalf("the artists wrap onto another line: %q at y=%v, want %v", name, r.Y, y)
		}
	}
}

// Android's media notification already follows the song, so the desktop
// song notification section has nothing to set there.
func TestAndroidSettingsHideSongNotifications(t *testing.T) {
	a := newTestApp(t)
	a.update = updateStatus{android: true, version: "0.7.1"}
	a.settingsModalOpen = true
	tt := ui.NewTester(a.view, 390, 2400)
	tt.Frame()

	for _, text := range []string{
		locales.SongNotifications(),
		locales.NotificationsToggle(),
		locales.NotificationsHint(),
	} {
		if tt.HasText(text) {
			t.Fatalf("the Android settings still show the desktop song notification section (%q)", text)
		}
	}
}

// Android has no menu-bar tray: closing the window leaves the app in the
// background under the system's control rather than quitting or minimizing.
func TestAndroidSettingsHideCloseBehavior(t *testing.T) {
	a := newTestApp(t)
	a.update = updateStatus{android: true, version: "0.7.3"}
	a.settingsModalOpen = true
	tt := ui.NewTester(a.view, 390, 2400)
	tt.Frame()

	for _, text := range []string{
		locales.WhenTheWindowCloses(),
		locales.CloseToTrayHint(),
		locales.QuitTheApp(),
		locales.KeepInTheMenuBar(),
	} {
		if tt.HasText(text) {
			t.Fatalf("the Android settings still show the desktop close-behavior section (%q)", text)
		}
	}
}

// A phone turned sideways has the width of a desktop window but only the
// compact height class. The liked page's cover must not push its list out of
// reach, and a finger on the list must still be able to scroll it.
func TestLandscapeLikedHeaderLeavesRoomForTheList(t *testing.T) {
	newLikedApp := func(t *testing.T) *app {
		t.Helper()
		a := newTestApp(t)
		for i := range 20 {
			a.liked = append(a.liked, ytmusic.Track{
				ID:         fmt.Sprintf("liked-%d", i),
				Title:      fmt.Sprintf("测试歌曲 %d", i),
				Artists:    []ytmusic.ArtistRef{{Name: "歌手"}},
				DurationMs: 210000,
			})
		}
		a.route = route{page: pageLiked}
		a.update = updateStatus{android: true, version: "0.7.4"}
		return a
	}

	t.Run("opened landscape", func(t *testing.T) {
		a := newLikedApp(t)
		tt := ui.NewTester(a.view, 915, 412)
		tt.SetInsets(24, 0, 24, 0)
		tt.Frame()
		first, ok := tt.Find("测试歌曲 0")
		if !ok {
			t.Fatal("the liked list did not render")
		}
		if first.Y >= 200 {
			t.Fatalf("the liked cover left the list starting at y=%v, want y < 200", first.Y)
		}
	})

	t.Run("rotated from portrait", func(t *testing.T) {
		a := newLikedApp(t)
		tt := ui.NewTester(a.view, 390, 844)
		tt.Frame()
		tt.Resize(873, 393)
		tt.SetInsets(24, 0, 24, 0)
		tt.Frame()

		first, ok := tt.Find("测试歌曲 0")
		if !ok {
			t.Fatal("the liked list did not render")
		}
		if first.Y >= 200 {
			t.Fatalf("after rotating, the liked cover left the list starting at y=%v, want y < 200", first.Y)
		}
		from := ui.Point{X: 400, Y: first.Y + 20}
		tt.FingerDown(from)
		for _, y := range []float32{first.Y + 14, first.Y + 4, first.Y - 6, first.Y - 20} {
			tt.FingerMove(ui.Point{X: from.X, Y: y})
		}
		tt.FingerUp(ui.Point{X: from.X, Y: first.Y - 20})
		after, ok := tt.Find("测试歌曲 0")
		if !ok || after.Y >= first.Y-10 {
			t.Fatalf("the liked list did not scroll under its compact header: before %+v, after %+v", first, after)
		}
	})
}

func TestLandscapeDetailHeadersStayCompact(t *testing.T) {
	for _, tc := range []struct {
		name  string
		title string
		first string
		setup func(*app)
	}{
		{
			name:  "playlist",
			title: "华语流行精选",
			first: "晴天",
			setup: func(a *app) { a.route = route{page: pagePlaylist, id: "pl1"} },
		},
		{
			name:  "album",
			title: "叶惠美",
			first: "晴天",
			setup: func(a *app) { a.route = route{page: pageAlbum, id: "al1"} },
		},
		{
			name:  "artist",
			title: "周杰伦",
			first: "晴天",
			setup: func(a *app) { a.route = route{page: pageArtist, id: "art1"} },
		},
		{
			name:  "artist songs",
			title: "周杰伦",
			first: "晴天",
			setup: func(a *app) {
				a.playlists[artistSongsKey("art1")] = &ytmusic.Playlist{
					ID:         "songs",
					Title:      "全部歌曲",
					TrackCount: 3,
					Tracks:     []ytmusic.Track{{ID: "s1", Title: "晴天"}},
				}
				a.route = route{page: pageArtistSongs, id: "art1"}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			tc.setup(a)
			a.update = updateStatus{android: true, version: "0.7.4"}
			tt := ui.NewTester(a.view, 915, 412)
			tt.SetInsets(24, 0, 24, 0)
			tt.Frame()
			if !tt.HasText(tc.title) {
				t.Fatalf("the %s header is missing its title", tc.name)
			}
			first, ok := tt.Find(tc.first)
			if !ok {
				t.Fatalf("the %s page is missing its first track", tc.name)
			}
			if first.Y >= 240 {
				t.Fatalf("the %s header left its list at y=%v, want y < 240", tc.name, first.Y)
			}
		})
	}
}
