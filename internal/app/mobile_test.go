package app

import (
	"fmt"
	"image"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

// The phone header is just a search box. The account avatar lives at the left
// of the player bar and opens the destination fan, Settings included.
func TestMobileHeaderIsSearchAndAccountLivesInPlayerBar(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageExplore}
	a.history = []route{{page: pageHome}}
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	if _, ok := tt.Find(locales.Back()); ok {
		t.Fatal("the phone header still shows a back arrow")
	}
	if _, ok := tt.Find(locales.Settings()); ok {
		t.Fatal("the account button is still in the phone header")
	}
	placeholder, ok := tt.Find(locales.SearchPlaceholder())
	if !ok {
		t.Fatal("the phone header has no search box")
	}
	if placeholder.X > 60 {
		t.Fatalf("the search box starts at x=%.1f, want it to fill the header from the left", placeholder.X)
	}

	nav, ok := tt.Find(locales.Navigation())
	if !ok {
		t.Fatal("the account turntable is missing from the player bar")
	}
	if nav.X > 60 {
		t.Fatalf("the account turntable is at x=%.1f, want it at the far left of the player bar", nav.X)
	}
	if nav.Y < 300 {
		t.Fatalf("the account turntable is at y=%.1f, want it in the bottom player bar", nav.Y)
	}
	openMobileDestinations(t, tt)
	for _, label := range []string{locales.Home(), locales.Explore(), locales.Library(), locales.Settings()} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("%q is missing from the account turntable fan", label)
		}
	}
	if err := tt.Click(locales.Settings()); err != nil {
		t.Fatalf("open settings from the account turntable fan: %v", err)
	}
	tt.Frame()
	if !a.settingsModalOpen {
		t.Fatal("the Settings fan entry did not open Settings")
	}
}

// The header's back arrow is gone; the system Back gesture still returns.
func TestMobileHeaderHasOnlySearchAndSystemBackReturns(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageExplore}
	a.history = []route{{page: pageHome}}

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if _, ok := tt.Find(locales.Back()); ok {
		t.Fatal("the phone header still shows a back arrow")
	}
	if _, ok := tt.Find(locales.Settings()); ok {
		t.Fatal("the phone header still shows the account button")
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route.page != pageHome {
		t.Fatalf("route = %v, want Home after system Back", a.route.page)
	}
}

// The account turntable's fan spreads out of the player bar and gathers
// back into it, both when opened and when closed.
func TestMobileNavFanAnimatesInAndOut(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	defer tt.Close()
	tt.Frame()
	before := tt.Image()
	fan := image.Rect(0, 560, 390, 790)

	if err := tt.Click(locales.Navigation()); err != nil {
		t.Fatalf("open the turntable destinations: %v", err)
	}
	tt.Frame()
	start := tt.Image()
	tt.Advance(32 * time.Millisecond)
	moving := tt.Image()
	if changedPixels(start, moving, fan) == 0 {
		t.Fatal("the turntable fan appeared all at once")
	}
	tt.Advance(600 * time.Millisecond)
	settled := tt.Image()
	tt.Advance(100 * time.Millisecond)
	if changedPixels(settled, tt.Image(), fan) != 0 {
		t.Fatal("the turntable fan kept moving after its spring settled")
	}

	tt.ClickAt(ui.Point{X: 20, Y: 200})
	tt.Frame()
	if a.navMenuOpen {
		t.Fatal("tapping outside left the turntable fan open")
	}
	leaving := tt.Image()
	tt.Advance(32 * time.Millisecond)
	out := tt.Image()
	if changedPixels(leaving, out, fan) == 0 {
		t.Fatal("the turntable fan vanished without animating out")
	}
	tt.Advance(600 * time.Millisecond)
	gone := tt.Image()
	if changed := changedPixels(before, gone, fan); changed != 0 {
		t.Fatalf("the page under the closed fan did not return to how it was: %d pixels differ", changed)
	}
}

// changedPixels counts the pixels in r that differ between two frames.
func changedPixels(a, b *image.RGBA, r image.Rectangle) int {
	changed := 0
	for y := max(r.Min.Y, 0); y < min(r.Max.Y, a.Bounds().Dy()); y++ {
		for x := max(r.Min.X, 0); x < min(r.Max.X, a.Bounds().Dx()); x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				changed++
			}
		}
	}
	return changed
}

// The account turntable carries the same page badge the cover used to: a
// small icon at its top-right naming the page or overlay the listener is on.
func TestMobileAccountTurntableBadgeShowsCurrentPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	defer tt.Close()
	tt.Frame()

	badge, ok := tt.Find(fmt.Sprintf(locales.CurrentPage(), locales.Home()))
	if !ok {
		t.Fatal("the account turntable has no Home page badge")
	}
	nav, ok := tt.Find(locales.Navigation())
	if !ok {
		t.Fatal("the account turntable is missing")
	}
	if badge.X < nav.X+nav.W/2 || badge.Y < nav.Y-0.5 || badge.X+badge.W > nav.X+nav.W+0.5 {
		t.Fatalf("the page badge %+v is not at the top-right of the account turntable %+v", badge, nav)
	}

	a.route = route{page: pageExplore}
	a.touch()
	tt.Frame()
	if _, ok := tt.Find(fmt.Sprintf(locales.CurrentPage(), locales.Explore())); !ok {
		t.Fatal("the page badge did not change to Explore")
	}
	if _, ok := tt.Find(fmt.Sprintf(locales.CurrentPage(), locales.Home())); ok {
		t.Fatal("the Home badge stayed after opening Explore")
	}

	a.route = route{page: pageLibrary}
	a.touch()
	tt.Frame()
	if _, ok := tt.Find(fmt.Sprintf(locales.CurrentPage(), locales.Library())); !ok {
		t.Fatal("the page badge did not change to Library")
	}

	a.openSettings()
	tt.Frame()
	if _, ok := tt.Find(fmt.Sprintf(locales.CurrentPage(), locales.Settings())); !ok {
		t.Fatal("the page badge did not change to Settings")
	}
}

// openMobileDestinations taps the phone bar's turntable and lets the fan
// settle before the test looks for one of its destinations.
func openMobileDestinations(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click(locales.Navigation()); err != nil {
		t.Fatalf("open the turntable destinations: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
}

func TestMobileNavFanExploreLongPressFocusesSearch(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	openMobileDestinations(t, tt)

	tab, ok := tt.Find(locales.Explore())
	if !ok {
		t.Fatal("the Explore destination is missing from the turntable fan")
	}
	fingerLongPress(tt, tab.Center())
	if !a.searchInput.Focused() {
		t.Fatal("holding the Explore tab did not focus the search input")
	}
	tt.Type("晴天")
	if got := a.searchQuery.Peek(); got != "晴天" {
		t.Fatalf("typing after holding Explore put %q in the search field, want %q", got, "晴天")
	}
}

func TestMobileNavFanExploreTapNavigates(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	openMobileDestinations(t, tt)

	tab, ok := tt.Find(locales.Explore())
	if !ok {
		t.Fatal("the Explore destination is missing from the turntable fan")
	}
	fingerTap(tt, tab.Center())
	if a.route.page != pageExplore {
		t.Fatalf("tapping Explore went to %v, want pageExplore", a.route.page)
	}
	if a.navMenuOpen {
		t.Fatal("choosing a destination left the turntable fan open")
	}
}

func TestMobileNavFanShowsAllDestinations(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	labels := []string{locales.Home(), locales.Explore(), locales.Library(), locales.Settings()}
	for _, label := range labels {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("%q is visible before the turntable is tapped", label)
		}
	}
	openMobileDestinations(t, tt)
	for _, label := range labels {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("%q is missing from the turntable fan", label)
		}
	}
	if _, ok := tt.Find(locales.Charts()); ok {
		t.Fatal("Charts is still in the turntable fan")
	}

	// Tapping the dimmed page closes the fan without leaving it.
	tt.ClickAt(ui.Point{X: 20, Y: 200})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.navMenuOpen {
		t.Fatal("tapping outside left the turntable fan open")
	}
	if _, ok := tt.Find(locales.Explore()); ok {
		t.Fatal("the turntable fan is still showing after tapping outside")
	}
}

func TestMobileNavFanClosesOnBack(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	openMobileDestinations(t, tt)

	tt.Key(0, ui.KeyBack)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.navMenuOpen {
		t.Fatal("Back left the turntable fan open")
	}
	if _, ok := tt.Find(locales.Explore()); ok {
		t.Fatal("the turntable fan is still showing after Back")
	}
}

func TestMobileNavFanWorksWithoutTrack(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if !tt.HasText(locales.NowPlayingEmptyHint()) {
		t.Fatal("the empty player bar does not say how to start playing")
	}
	if _, ok := tt.Find(locales.NowPlaying()); ok {
		t.Fatal("the empty player bar offers a Now Playing control")
	}

	openMobileDestinations(t, tt)
	if err := tt.Click(locales.Library()); err != nil {
		t.Fatalf("open Library from the turntable fan: %v", err)
	}
	tt.Frame()
	if a.route.page != pageLibrary {
		t.Fatalf("route = %v, want pageLibrary", a.route.page)
	}
}

// On a phone the library's filters keep to one line and the strip pans
// sideways when the row is wider than the page.
func TestLibraryFiltersStayOnOneLineAndScrollOnPhone(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageLibrary}
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	labels := []string{
		locales.All(), locales.Playlist(), locales.Songs(), locales.Cached(),
		locales.Albums(), locales.Artists(), locales.Profile(), locales.Podcasts(),
	}
	var top float32
	for i, label := range labels {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("the library filter %q is not shown", label)
		}
		if i == 0 {
			top = r.Y
			continue
		}
		if r.Y < top-0.5 || r.Y > top+0.5 {
			t.Fatalf("the library filter %q starts on another line: %+v", label, r)
		}
	}
	all, ok := tt.Find(locales.All())
	if !ok {
		t.Fatal("the library filter row is missing")
	}
	last, ok := tt.Find(locales.Podcasts())
	if !ok {
		t.Fatal("the last library filter is missing")
	}
	if last.X+last.W <= 390 {
		t.Fatalf("the filter row fits on the phone; want a case that scrolls: %+v", last)
	}

	// A finger pans the strip, bringing the last filter into the window.
	y := all.Y + all.H/2
	tt.FingerDown(ui.Point{X: 330, Y: y})
	for _, x := range []float32{280, 230, 180, 130, 80, 30} {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: x, Y: y})
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(ui.Point{X: 30, Y: y})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	last, ok = tt.Find(locales.Podcasts())
	if !ok {
		t.Fatal("the last library filter disappeared after panning")
	}
	if last.X < 0 || last.X+last.W > 390 {
		t.Fatalf("the last library filter did not scroll into view: %+v", last)
	}
	if err := tt.Click(locales.Podcasts()); err != nil {
		t.Fatalf("choose the last library filter: %v", err)
	}
	tt.Frame()
	if a.libraryFilter != "podcasts" {
		t.Fatalf("library filter = %q, want podcasts", a.libraryFilter)
	}
	if a.sectionScroll("library-filters").X() <= 0 {
		t.Fatal("choosing a filter put the strip back at its start")
	}
}

// The search categories stay on one line and pan sideways when the phone
// cannot show them all, instead of wrapping onto a second row.
func TestSearchFiltersStayOnOneLineAndScrollOnPhone(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageSearch, query: "周杰伦"}
	a.searches[route{page: pageSearch, query: "周杰伦", kind: ytmusic.SearchPodcastEpisodes}] = &ytmusic.SearchResult{
		Tracks: []ytmusic.Track{{ID: "ep1", Title: "第一期", Podcast: true}},
	}
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()

	labels := []string{
		locales.All(), locales.Songs(), locales.Videos(), locales.Albums(),
		locales.Artists(), locales.Playlists(), locales.Podcasts(), locales.Episodes(),
	}
	var top float32
	for i, label := range labels {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("the search filter %q is not shown", label)
		}
		if i == 0 {
			top = r.Y
			continue
		}
		if r.Y < top-0.5 || r.Y > top+0.5 {
			t.Fatalf("the search filter %q starts on another line: %+v", label, r)
		}
	}
	first, ok := tt.Find(locales.All())
	if !ok {
		t.Fatal("the search filter row is missing")
	}
	last, ok := tt.Find(locales.Episodes())
	if !ok {
		t.Fatal("the last search filter is missing")
	}
	if last.X+last.W <= 390 {
		t.Fatalf("the search filter row fits on the phone; want a case that scrolls: %+v", last)
	}

	ymid := first.Y + first.H/2
	tt.FingerDown(ui.Point{X: 330, Y: ymid})
	for _, x := range []float32{280, 230, 180, 130, 80, 30} {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: x, Y: ymid})
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(ui.Point{X: 30, Y: ymid})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	last, ok = tt.Find(locales.Episodes())
	if !ok {
		t.Fatal("the last search filter disappeared after panning")
	}
	if last.X < 0 || last.X+last.W > 390 {
		t.Fatalf("the last search filter did not scroll into view: %+v", last)
	}
	if err := tt.Click(locales.Episodes()); err != nil {
		t.Fatalf("choose the last search filter: %v", err)
	}
	tt.Frame()
	if a.route.kind != ytmusic.SearchPodcastEpisodes || a.searchFilter != ytmusic.SearchPodcastEpisodes {
		t.Fatalf("search filter = %+v/%v, want podcast episodes", a.route.kind, a.searchFilter)
	}
	if a.sectionScroll("search-filters").X() <= 0 {
		t.Fatal("choosing a search filter put the strip back at its start")
	}
}

// On a phone the mood grid keeps four rows, about the height of the cover
// shelf above it, and pages by swiping sideways instead of arrow buttons.
func TestMoodGridKeepsFourRowsAndPagesOnPhone(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageExplore}
	var items []ytmusic.CardItem
	for i := 0; i < 12; i++ {
		items = append(items, ytmusic.CardItem{
			ID:     "FEmusic_moods_and_genres_category",
			Title:  fmt.Sprintf("流派 %d", i),
			Type:   "mood",
			Params: fmt.Sprintf("mood-%d", i),
		})
	}
	a.exploreSections = []ytmusic.Section{{Title: "心情与流派", Layout: "moods", Items: items}}

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	first, ok := tt.Find("流派 0")
	if !ok {
		t.Fatal("the first mood is missing")
	}
	next, ok := tt.Find("流派 8")
	if !ok {
		t.Fatal("the second mood page is missing")
	}
	if next.X < first.X+300 {
		t.Fatalf("the second mood page starts on screen (%+v); the first page is too wide", next)
	}
	if next.X >= first.X+358 {
		t.Fatalf("the second mood page has no visible sliver (%+v); nothing hints that it swipes", next)
	}
	if next.Y < first.Y-0.5 || next.Y > first.Y+0.5 {
		t.Fatalf("the shorter second mood page is not aligned with the first: first %+v next %+v", first, next)
	}
	if _, ok := tt.Find(locales.NextPage()); ok {
		t.Fatal("the phone mood grid shows a next-page arrow instead of letting it swipe")
	}

	// A finger flick pages the grid to its second page.
	ymid := first.Y + first.H/2
	tt.FingerDown(ui.Point{X: 330, Y: ymid})
	for _, x := range []float32{280, 230, 180, 130, 80, 30} {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: x, Y: ymid})
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(ui.Point{X: 30, Y: ymid})
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if got := a.sectionScroll("exp-sec-0").X(); got <= 0 {
		t.Fatalf("swiping did not page the mood grid: X=%.1f", got)
	}
	first, ok = tt.Find("流派 0")
	if !ok || first.X+first.W > 0 {
		t.Fatalf("the first mood page stayed in view after swiping: %+v", first)
	}
	next, ok = tt.Find("流派 8")
	if !ok || next.X < 0 || next.X > 390 {
		t.Fatalf("the second mood page is not in view after swiping: %+v", next)
	}
	if next.Y < first.Y-0.5 || next.Y > first.Y+0.5 {
		t.Fatalf("the second mood page moved vertically after the swipe: %+v", next)
	}
}

// An incomplete last row keeps the column width instead of stretching its
// last tag across the whole row.
func TestMoodLastRowKeepsColumnWidthOnPhone(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageExplore}
	var items []ytmusic.CardItem
	for i := 0; i < 5; i++ {
		items = append(items, ytmusic.CardItem{
			ID:     "FEmusic_moods_and_genres_category",
			Title:  fmt.Sprintf("流派 %d", i),
			Type:   "mood",
			Params: fmt.Sprintf("mood-%d", i),
		})
	}
	a.exploreSections = []ytmusic.Section{{Title: "心情与流派", Layout: "moods", Items: items}}

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	first, ok := tt.Find("流派 0")
	if !ok {
		t.Fatal("the first mood is missing")
	}
	last, ok := tt.Find("流派 4")
	if !ok {
		t.Fatal("the last mood is missing")
	}
	if last.W > first.W+0.5 || last.W < first.W-0.5 {
		t.Fatalf("the last mood in an incomplete row stretched: width %.1f, first column %.1f", last.W, first.W)
	}
}

func TestMobilePlayerBarPlacesAccountTitleCoverAndControls(t *testing.T) {
	const title = "布局测试歌"
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID: "layout-track", Title: title, Artists: []ytmusic.ArtistRef{{Name: "歌手"}}, DurationMs: 269000,
	}}, 0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	nav, ok := tt.Find(locales.Navigation())
	if !ok {
		t.Fatal("the phone player bar has no account turntable")
	}
	if nav.X > 20 {
		t.Fatalf("the account turntable starts at x=%.1f, want it at the far left of the bar", nav.X)
	}
	titleBox, ok := tt.Find(title)
	if !ok {
		t.Fatal("the phone player bar has no title")
	}
	if titleBox.X < nav.X+nav.W-0.5 {
		t.Fatalf("the title at x=%.1f overlaps the account turntable ending at %.1f", titleBox.X, nav.X+nav.W)
	}
	if gap := titleBox.X - (nav.X + nav.W); gap < 11.5 {
		t.Fatalf("the title starts %.1f DIPs after the account button, want room for the avatar inset like the cover-to-transport gap", gap)
	}
	cover, ok := tt.Find(locales.NowPlaying())
	if !ok {
		t.Fatal("the phone player bar has no cover turntable")
	}
	if cover.X < titleBox.X+titleBox.W-0.5 {
		t.Fatalf("the cover at x=%.1f is not to the right of the title ending at %.1f", cover.X, titleBox.X+titleBox.W)
	}
	prev, ok := tt.Find(locales.Previous())
	if !ok {
		t.Fatal("the phone player bar has no previous button")
	}
	if prev.X < cover.X+cover.W-0.5 {
		t.Fatalf("the transport at x=%.1f is not to the right of the cover ending at %.1f", prev.X, cover.X+cover.W)
	}
	next, ok := tt.Find(locales.Next())
	if !ok {
		t.Fatal("the phone player bar has no next button")
	}
	if next.X+next.W > 390 {
		t.Fatalf("the transport ends at x=%.1f, outside the phone", next.X+next.W)
	}
	if _, ok := tt.Find(locales.LikePrefix() + title); ok {
		t.Fatal("the phone player bar still offers a like button")
	}
}

// Tapping the song information opens the artist's page; the cover opens Now
// Playing.
func TestMobilePlayerInfoOpensArtistAndCoverOpensNowPlaying(t *testing.T) {
	const title = "只此一首"
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID: "info-track", Title: title,
		Artists: []ytmusic.ArtistRef{{ID: "UCartist", Name: "只此歌手"}}, DurationMs: 269000,
	}}, 0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if err := tt.Click(title); err != nil {
		t.Fatalf("click the song title: %v", err)
	}
	tt.Frame()
	if a.route.page != pageArtist || a.route.id != "UCartist" {
		t.Fatalf("the song information opened %+v, want the artist page", a.route)
	}
	if a.nowPlayingOpen {
		t.Fatal("the song information opened Now Playing instead of the artist")
	}
	tt.Close()

	b := newTestApp(t)
	b.pl.SetQueue([]ytmusic.Track{{
		ID: "cover-track", Title: title,
		Artists: []ytmusic.ArtistRef{{ID: "UCartist", Name: "只此歌手"}}, DurationMs: 269000,
	}}, 0)
	tt2 := ui.NewTester(b.view, 390, 844)
	defer tt2.Close()
	tt2.Frame()
	if err := tt2.Click(locales.NowPlaying()); err != nil {
		t.Fatalf("click the cover turntable: %v", err)
	}
	tt2.Frame()
	if !b.nowPlayingOpen {
		t.Fatal("the cover turntable did not open Now Playing")
	}
}

// A foldable or tablet in the rail band has no destination fan, so its
// disc opens Now Playing instead of being a dead button.
func TestRailPlayerDiscOpensNowPlaying(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000,
	}}, 0)
	tt := ui.NewTester(a.view, 700, 800)
	tt.Frame()
	if _, ok := tt.Find(locales.Navigation()); ok {
		t.Fatal("the rail player bar still offers the phone's destination fan")
	}
	if _, ok := tt.Find(locales.NowPlaying()); !ok {
		t.Fatal("the rail player bar has no disc that opens Now Playing")
	}
	if err := tt.Click(locales.NowPlaying()); err != nil {
		t.Fatalf("click the rail player disc: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.nowPlayingOpen {
		t.Fatal("the rail player disc did not open Now Playing")
	}
}

// On a foldable or tablet the account button in the player bar is the way to
// Settings, since the header no longer carries it.
func TestRailAccountButtonOpensSettings(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 700, 800)
	defer tt.Close()
	tt.Frame()
	if _, ok := tt.Find(locales.Navigation()); ok {
		t.Fatal("the rail player bar offers the phone's destination fan")
	}
	if err := tt.Click(locales.Settings()); err != nil {
		t.Fatalf("open Settings from the rail player bar: %v", err)
	}
	tt.Frame()
	if !a.settingsModalOpen {
		t.Fatal("the rail account button did not open Settings")
	}
}

// With no song there is nothing for the rail band's disc to open, so it
// stays a prop rather than a button that does nothing.
func TestRailPlayerDiscWithoutTrackLeavesNoButton(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 700, 800)
	tt.Frame()
	if _, ok := tt.Find(locales.NowPlaying()); ok {
		t.Fatal("the empty rail player bar offers a Now Playing control")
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

	// Default phone view shows the large poster cover.
	if a.npMobileExpanded {
		t.Fatal("Now Playing should open in the big-cover view by default")
	}
	// Tapping a bottom tab expands into the full-height pane view.
	if err := tt.Click(locales.Lyrics()); err != nil {
		t.Fatalf("expand lyrics pane: %v", err)
	}
	tt.Frame()
	if !a.npMobileExpanded {
		t.Fatal("tapping Lyrics did not expand Now Playing pane")
	}
	// Tapping the active tab collapses back to the big-cover view.
	if err := tt.Click(locales.Lyrics()); err != nil {
		t.Fatalf("collapse lyrics pane: %v", err)
	}
	tt.Frame()
	if a.npMobileExpanded {
		t.Fatal("tapping the active tab did not collapse back to the big-cover view")
	}

	// Re-expand and verify left/right swipe switches Lyrics <-> Queue <-> Related.
	if err := tt.Click(locales.Lyrics()); err != nil {
		t.Fatalf("re-expand lyrics pane: %v", err)
	}
	tt.Frame()
	swipe := func(fromX, toX, y float32) {
		tt.FingerDown(ui.Point{X: fromX, Y: y})
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: (fromX + toX) / 2, Y: y})
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: toX, Y: y})
		tt.Advance(16 * time.Millisecond)
		tt.FingerUp(ui.Point{X: toX, Y: y})
		tt.Frame()
	}
	swipe(320, 100, 460)
	if a.npPane != paneQueue {
		t.Fatalf("swipe left from Lyrics = %v, want Queue", a.npPane)
	}
	swipe(320, 100, 460)
	if a.npPane != paneRelated {
		t.Fatalf("swipe left from Queue = %v, want Related", a.npPane)
	}
	swipe(80, 300, 460)
	if a.npPane != paneQueue {
		t.Fatalf("swipe right from Related = %v, want Queue", a.npPane)
	}
	// Pull down while expanded collapses back to the big-cover view instead of closing.
	tt.FingerDown(ui.Point{X: 200, Y: 60})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(ui.Point{X: 200, Y: 260})
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(ui.Point{X: 200, Y: 260})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.nowPlayingOpen {
		t.Fatal("pull down from expanded pane should return to cover, not close Now Playing")
	}
	if a.npMobileExpanded {
		t.Fatal("pull down from expanded pane did not collapse back to the big-cover view")
	}
	// Re-expand and verify Back collapses expanded pane before closing Now Playing.
	if err := tt.Click(locales.Lyrics()); err != nil {
		t.Fatalf("re-expand lyrics pane for Escape test: %v", err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.nowPlayingOpen || a.npMobileExpanded {
		t.Fatalf("first Escape should collapse expanded pane, open=%v expanded=%v", a.nowPlayingOpen, a.npMobileExpanded)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.nowPlayingOpen {
		t.Fatal("Escape did not close Now Playing")
	}
}

// A large phone turned sideways is wider than the phone breakpoint, but it
// still has far too little height for the desktop layout: the transport
// controls must stay inside the window.
func TestLandscapeNowPlayingKeepsTransportControls(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000,
	}}, 0)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 915, 412)
	tt.SetInsets(24, 0, 24, 0)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()

	play, ok := tt.Find(locales.Play())
	if !ok {
		play, ok = tt.Find(locales.Pause())
	}
	if !ok {
		t.Fatal("landscape Now Playing has no play control")
	}
	for _, label := range []string{locales.Shuffle(), locales.Previous(), locales.Next(), locales.Repeat()} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("landscape Now Playing has no %q control", label)
		}
		if r.X < 0 || r.Y < 0 || r.X+r.W > 915 || r.Y+r.H > 412 {
			t.Fatalf("the %q control is outside the landscape window: %+v", label, r)
		}
	}
	if play.X < 0 || play.Y < 0 || play.X+play.W > 915 || play.Y+play.H > 412 {
		t.Fatalf("the play control is outside the landscape window: %+v", play)
	}
}

// The Up Next count shows on the bottom tab bar of the big-cover view too,
// not only after the tab is tapped and the pane opens.
func TestMobileNowPlayingTabShowsUpcomingCount(t *testing.T) {
	tests := []struct {
		name string
		at   int
		want string
	}{
		{"songs up next", 1, "2"},
		{"nothing up next", 3, "0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			a.pl.SetQueue(queueOf(4), tc.at)
			a.setNowPlaying(true)

			tt := ui.NewTester(a.view, 390, 844)
			tt.SetInsets(24, 0, 24, 0)
			frames(tt, 5)
			if a.npMobileExpanded {
				t.Fatal("Now Playing should open as the big-cover view")
			}
			if !tt.HasExactText(tc.want) {
				t.Fatalf("the bottom Up Next tab did not show %q", tc.want)
			}

			if err := tt.Click(locales.UpNext()); err != nil {
				t.Fatalf("expand the queue pane: %v", err)
			}
			tt.Frame()
			if !a.npMobileExpanded {
				t.Fatal("tapping Up Next did not expand the pane")
			}
			if !tt.HasExactText(tc.want) {
				t.Fatalf("the open Up Next tab did not show %q", tc.want)
			}
		})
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

	if _, ok := tt.Find(locales.Previous()); !ok {
		t.Fatalf("the phone player bar has no %q, texts: %v", locales.Previous(), tt.Texts())
	}
	if _, ok := tt.Find(locales.Next()); !ok {
		t.Fatalf("the phone player bar has no %q, texts: %v", locales.Next(), tt.Texts())
	}
	// SetQueue starts loading the track, so the button may say either play
	// or pause by the time the frame shows.
	playRect, ok := tt.Find(locales.Play())
	if !ok {
		playRect, ok = tt.Find(locales.Pause())
		if !ok {
			t.Fatalf("the phone player bar has no play or pause button, texts: %v", tt.Texts())
		}
	}
	if playRect.H < 48 {
		t.Fatalf("play button height = %.0f, want at least 48", playRect.H)
	}
	prevRect, _ := tt.Find(locales.Previous())
	nextRect, _ := tt.Find(locales.Next())
	if prevRect.H < 48 || nextRect.H < 48 {
		t.Fatalf("prev/next height = %.0f/%.0f, want at least 48", prevRect.H, nextRect.H)
	}
	for _, hidden := range []string{locales.Shuffle(), locales.Repeat(), locales.Volume()} {
		if tt.HasText(hidden) {
			t.Fatalf("the phone mini player bar should not crowd in %q", hidden)
		}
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

// A playlist title wider than the phone's detail header stays on one line
// and scrolls instead of wrapping into the rows below.
func TestPlaylistTitleScrollsOnOneLine(t *testing.T) {
	a := newTestApp(t)
	const title = "热门现场表演前 100 榜单 - 美国"
	a.playlists["pl1"].Title = title
	a.playlists["pl1"].Subtitle = "播放列表 • 2026"
	a.route = route{page: pagePlaylist, id: "pl1"}

	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if !tt.HasText(title) {
		t.Fatalf("the playlist header does not show its title, texts: %v", tt.Texts())
	}
	if a.detailTitleStart.IsZero() {
		t.Fatal("the detail title has no marquee start")
	}
	r, ok := tt.Find(title)
	if !ok {
		t.Fatal("the detail title label disappeared")
	}
	if r.H > 40 {
		t.Fatalf("the detail title wraps: %+v", r)
	}
	start := a.detailTitleStart

	before := tt.Image()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !a.detailTitleStart.Equal(start) {
		t.Fatal("a frame restarted the detail title marquee")
	}
	after := tt.Image()
	changed := 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				changed++
			}
		}
	}
	if changed == 0 {
		t.Fatal("the long playlist title did not move after the pause")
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

func TestMobileBottomChromeHidesForKeyboard(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{
		{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000},
	}, 0)
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetInsets(24, 0, 24, 0)
	tt.Frame()

	if _, ok := tt.Find(locales.Navigation()); !ok {
		t.Fatal("the player bar's turntable is hidden with no keyboard")
	}
	if _, ok := tt.Find(locales.Next()); !ok {
		t.Fatal("the player bar's Next is hidden with no keyboard")
	}

	// Simulate soft keyboard pushing bottom inset above keyboardInsetThreshold.
	tt.SetInsets(24, 0, 320, 0)
	tt.Frame()
	if _, ok := tt.Find(locales.Navigation()); ok {
		t.Fatal("the player bar's turntable stayed visible above the keyboard")
	}
	if _, ok := tt.Find(locales.Next()); ok {
		t.Fatal("the player bar's Next stayed visible above the keyboard")
	}

	// Dismiss keyboard: bottom chrome returns cleanly.
	tt.SetInsets(24, 0, 24, 0)
	tt.Frame()
	if _, ok := tt.Find(locales.Navigation()); !ok {
		t.Fatal("the player bar's turntable did not return after keyboard dismissed")
	}
	if _, ok := tt.Find(locales.Next()); !ok {
		t.Fatal("the player bar's Next did not return after keyboard dismissed")
	}
}
