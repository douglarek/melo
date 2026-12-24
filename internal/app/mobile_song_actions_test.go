package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

func fingerTap(tt *ui.Tester, p ui.Point) {
	tt.FingerDown(p)
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(p)
	tt.Frame()
}

func fingerLongPress(tt *ui.Tester, p ui.Point) {
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(p)
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
}

func pointAt(t *testing.T, tt *ui.Tester, text string) ui.Point {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("%q is not shown", text)
	}
	return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

func TestTouchArtistLinksOpenArtist(t *testing.T) {
	t.Run("track row", func(t *testing.T) {
		a := newTestApp(t)
		a.liked = []ytmusic.Track{{
			ID:      "track1",
			Title:   "晴天",
			Artists: []ytmusic.ArtistRef{{ID: "UCjay", Name: "周杰伦"}},
		}}
		a.artists["UCjay"] = &ytmusic.Artist{ID: "UCjay", Name: "周杰伦"}
		a.route = route{page: pageLiked}

		tt := ui.NewTester(a.view, 390, 844)
		tt.SetInsets(24, 0, 24, 0)
		tt.Frame()
		fingerTap(tt, pointAt(t, tt, "周杰伦"))
		if a.route.page != pageArtist || a.route.id != "UCjay" {
			t.Fatalf("route = %+v, want artist UCjay", a.route)
		}
	})

	t.Run("queue row", func(t *testing.T) {
		a := newTestApp(t)
		a.pl.SetQueue([]ytmusic.Track{
			{ID: "current", Title: "当前歌曲", Artists: []ytmusic.ArtistRef{{ID: "UCcurrent", Name: "歌手甲"}}},
			{ID: "queued", Title: "待播歌曲", Artists: []ytmusic.ArtistRef{{ID: "UCluo", Name: "罗文"}}},
		}, 0)
		a.npPane = paneQueue
		a.setNowPlaying(true)
		a.npMobileExpanded = true

		tt := ui.NewTester(a.view, 390, 844)
		tt.SetInsets(24, 0, 24, 0)
		tt.Frame()
		fingerTap(tt, pointAt(t, tt, "罗文"))
		if a.route.page != pageArtist || a.route.id != "UCluo" {
			t.Fatalf("route = %+v, want artist UCluo", a.route)
		}
	})

	t.Run("now playing", func(t *testing.T) {
		a := newTestApp(t)
		a.pl.SetQueue([]ytmusic.Track{{
			ID:      "track1",
			Title:   "尘缘",
			Artists: []ytmusic.ArtistRef{{ID: "UCartist", Name: "罗文"}},
		}}, 0)
		a.setNowPlaying(true)

		tt := ui.NewTester(a.view, 390, 844)
		tt.SetInsets(24, 0, 24, 0)
		tt.Frame()
		fingerTap(tt, pointAt(t, tt, "正在播放 · 罗文"))
		if a.route.page != pageArtist || a.route.id != "UCartist" {
			t.Fatalf("route = %+v, want artist UCartist", a.route)
		}
		if a.nowPlayingOpen {
			t.Fatal("the layer stayed over the artist it opened")
		}
	})
}

func TestLongPressSongMenuOpensArtistAndAlbum(t *testing.T) {
	track := ytmusic.Track{
		ID:      "track1",
		Title:   "晴天",
		Artists: []ytmusic.ArtistRef{{ID: "UCjay", Name: "周杰伦"}},
		Album:   ytmusic.AlbumRef{ID: "MPREalbum", Name: "叶惠美"},
	}
	for _, tc := range []struct {
		name  string
		queue bool
		item  string
		want  pageKind
		id    string
	}{
		{"track artist", false, fmt.Sprintf(locales.GoToArtist(), "周杰伦"), pageArtist, "UCjay"},
		{"track album", false, fmt.Sprintf(locales.GoToAlbum(), "叶惠美"), pageAlbum, "MPREalbum"},
		{"queue artist", true, fmt.Sprintf(locales.GoToArtist(), "周杰伦"), pageArtist, "UCjay"},
		{"queue album", true, fmt.Sprintf(locales.GoToAlbum(), "叶惠美"), pageAlbum, "MPREalbum"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			a.artists["UCjay"] = &ytmusic.Artist{ID: "UCjay", Name: "周杰伦"}
			a.albums["MPREalbum"] = &ytmusic.Album{ID: "MPREalbum", Title: "叶惠美"}
			if tc.queue {
				a.pl.SetQueue([]ytmusic.Track{
					{ID: "current", Title: "当前歌曲"},
					track,
				}, 0)
				a.npPane = paneQueue
				a.setNowPlaying(true)
				a.npMobileExpanded = true
			} else {
				a.liked = []ytmusic.Track{track}
				a.route = route{page: pageLiked}
			}

			tt := ui.NewTester(a.view, 390, 844)
			tt.SetInsets(24, 0, 24, 0)
			tt.Frame()
			if menu := tt.Menu(); menu != nil {
				t.Fatalf("a menu is open before the long press: %v", menu)
			}
			fingerLongPress(tt, pointAt(t, tt, "晴天"))
			if err := tt.ChooseMenuItem(tc.item); err != nil {
				t.Fatalf("choose %q: %v", tc.item, err)
			}
			tt.Frame()
			if a.route.page != tc.want || a.route.id != tc.id {
				t.Fatalf("route = %+v, want page %d id %q", a.route, tc.want, tc.id)
			}
			if a.nowPlayingOpen {
				t.Fatal("the layer stayed over the page the menu opened")
			}
		})
	}
}

func TestLongPressSongMenuAddsToQueue(t *testing.T) {
	track := ytmusic.Track{ID: "track1", Title: "晴天"}
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{ID: "current", Title: "当前歌曲"}}, 0)
	a.liked = []ytmusic.Track{track}
	a.route = route{page: pageLiked}

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(24, 0, 24, 0)
	tt.Frame()
	fingerLongPress(tt, pointAt(t, tt, "晴天"))
	if err := tt.ChooseMenuItem(locales.AddToQueue()); err != nil {
		t.Fatalf("choose %q: %v", locales.AddToQueue(), err)
	}
	tt.Frame()
	queue := a.pl.Queue()
	if len(queue) < 2 || queue[len(queue)-1].ID != track.ID {
		t.Fatalf("queue = %v, want %q added at the end", queue, track.ID)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "current" {
		t.Fatalf("current track = %+v, want it unchanged", cur)
	}
	if !tt.HasText(fmt.Sprintf(locales.AddedToQueue(), track.Title)) {
		t.Fatal("no confirmation that the song joined the queue")
	}
}

func TestQueueRowMenuDoesNotOfferAddToQueue(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{
		{ID: "current", Title: "当前歌曲"},
		{ID: "track1", Title: "晴天"},
	}, 0)
	a.npPane = paneQueue
	a.setNowPlaying(true)
	a.npMobileExpanded = true

	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(24, 0, 24, 0)
	tt.Frame()
	fingerLongPress(tt, pointAt(t, tt, "晴天"))
	menu := tt.Menu()
	if len(menu) == 0 {
		t.Fatal("the queue row did not show its menu")
	}
	if slices.Contains(menu, locales.AddToQueue()) {
		t.Fatalf("a queued song offered %q again; menu = %v", locales.AddToQueue(), menu)
	}
}

func TestPlayThisListMenuClearsTheQueue(t *testing.T) {
	for _, tc := range []struct {
		name     string
		menuItem string
		setup    func(*app)
		want     []string
	}{
		{
			name:     "playlist",
			menuItem: locales.PlayThisPlaylist(),
			setup:    func(a *app) { a.route = route{page: pagePlaylist, id: "pl1"} },
			want:     []string{"track1", "track2", "track3"},
		},
		{
			name:     "album",
			menuItem: locales.PlayThisAlbum(),
			setup:    func(a *app) { a.route = route{page: pageAlbum, id: "al1"} },
			want:     []string{"track1", "track2"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			a.pl.SetQueue([]ytmusic.Track{
				{ID: "queued-a", Title: "队列 A"},
				{ID: "queued-b", Title: "队列 B"},
			}, 0)
			tc.setup(a)

			tt := ui.NewTester(a.view, 1200, 800)
			tt.SetInsets(24, 0, 24, 0)
			tt.Frame()
			tt.RightClickAt(pointAt(t, tt, "晴天"))
			if err := tt.ChooseMenuItem(tc.menuItem); err != nil {
				t.Fatalf("choose %q: %v", tc.menuItem, err)
			}
			tt.Frame()

			view, at := a.pl.QueueView()
			got := make([]string, len(view))
			for i, track := range view {
				got[i] = track.ID
			}
			if !slices.Equal(got, tc.want) || at != 0 || a.pl.Current() == nil || a.pl.Current().ID != tc.want[0] {
				t.Fatalf("queue = %v at %d current %+v, want %v at 0", got, at, a.pl.Current(), tc.want)
			}
		})
	}
}
