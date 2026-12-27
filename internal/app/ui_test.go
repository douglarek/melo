package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/player"
	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

func TestNavGestureLeavesShelvesAlone(t *testing.T) {
	a := newTestApp(t)
	a.homeSections = []ytmusic.Section{{
		Title: "每日发现",
		Items: []ytmusic.CardItem{
			{ID: "a", Title: "A", Type: "track", Track: &ytmusic.Track{ID: "a", Title: "A"}},
			{ID: "b", Title: "B", Type: "track", Track: &ytmusic.Track{ID: "b", Title: "B"}},
		},
	}}
	a.exploreSections = []ytmusic.Section{{}}
	a.route = route{page: pageHome}
	a.history = []route{{page: pageExplore}}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Frame()
	if len(a.shelfEls) == 0 {
		t.Fatal("no shelf bounds were recorded")
	}
	r := a.shelfEls[0].Bounds()
	tt.Scroll(ui.Point{X: r.X + 10, Y: r.Y + 10}, -80, 0)
	if a.route.page != pageHome {
		t.Fatal("a swipe over the shelf navigated")
	}

	tt.Scroll(ui.Point{X: 20, Y: 300}, -80, 0)
	if a.route.page != pageExplore {
		t.Fatalf("a swipe outside the shelf did not go back: %v", a.route.page)
	}
}

func TestReconcileQueue(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{
		{ID: "a", Title: "A"},
		{ID: "dead", Title: "粉红色的回忆", Artists: []ytmusic.ArtistRef{{Name: "韩宝仪"}}},
		{ID: "b", Title: "B", Artists: []ytmusic.ArtistRef{{Name: "X"}}},
	}, 1)
	a.reconcileQueue(&ytmusic.Playlist{Tracks: []ytmusic.Track{
		{ID: "a", Title: "A", Artists: []ytmusic.ArtistRef{{Name: "Y"}}, Podcast: true},
		{ID: "b", Title: "B", Artists: []ytmusic.ArtistRef{{Name: "X"}}},
		{ID: "new", Title: "粉红色的回忆", Artists: []ytmusic.ArtistRef{{Name: "韩宝仪"}}, Podcast: true},
	}})
	queue := a.pl.Queue()
	if got := queue[1].ID; got != "new" {
		t.Fatalf("queue id = %s, want new", got)
	}
	if !queue[0].Podcast || !queue[1].Podcast || queue[2].Podcast {
		t.Fatalf("podcast flags = %v %v %v", queue[0].Podcast, queue[1].Podcast, queue[2].Podcast)
	}
	if got := queue[0].ArtistNames(); got != "Y" {
		t.Fatalf("queue artists = %q, want the playlist's", got)
	}
}

func TestNavScrollGesture(t *testing.T) {
	a := newTestApp(t)
	a.homeSections = []ytmusic.Section{{}}
	a.route = route{page: pageSearch, query: "x"}
	a.history = []route{{page: pageHome}}

	if a.navScroll(ui.ScrollEvent{DX: -30, Precise: true}) {
		t.Fatal("a short swipe was taken")
	}
	if len(a.history) != 1 {
		t.Fatal("a short swipe navigated")
	}
	if !a.navScroll(ui.ScrollEvent{DX: -40, Precise: true}) {
		t.Fatal("the swipe was not taken")
	}
	if a.route.page != pageHome || len(a.forwardHistory) != 1 {
		t.Fatalf("after back: route=%v forward=%d", a.route.page, len(a.forwardHistory))
	}

	if a.navScroll(ui.ScrollEvent{X: 50, Y: 50, DX: -100, Precise: true}) {
		t.Fatal("one gesture navigated twice")
	}
}

func TestNavigation(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// 1. Navigate to 探索 (Explore)
	if err := tt.Click("探索"); err != nil {
		t.Fatalf("click 探索 failed: %v", err)
	}
	tt.Frame()
	if a.route.page != pageExplore {
		t.Fatalf("expected pageExplore, got %v", a.route.page)
	}

	// 2. Navigate to 媒体库 (Library)
	if err := tt.Click("媒体库"); err != nil {
		t.Fatalf("click 媒体库 failed: %v", err)
	}
	tt.Frame()
	if a.route.page != pageLibrary {
		t.Fatalf("expected pageLibrary, got %v", a.route.page)
	}

	// 3. Navigate back to 首页 (Home)
	if err := tt.Click("首页"); err != nil {
		t.Fatalf("click 首页 failed: %v", err)
	}
	tt.Frame()
	if a.route.page != pageHome {
		t.Fatalf("expected pageHome, got %v", a.route.page)
	}
}

func TestExploreShortcutOpensCharts(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageExplore}
	a.exploreSections = []ytmusic.Section{{
		Layout: "shortcuts",
		Items: []ytmusic.CardItem{
			{ID: "FEmusic_new_releases", Title: "新发行", Type: "mood", Icon: "MUSIC_NEW_RELEASE"},
			{ID: "FEmusic_charts", Title: "排行榜", Type: "mood", Icon: "TRENDING_UP"},
		},
	}}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("新发行") || !tt.HasText("排行榜") {
		t.Fatal("shortcut tags did not render")
	}
	first, ok := tt.Find("新发行")
	if !ok {
		t.Fatal("the New releases shortcut tag is missing")
	}
	second, ok := tt.Find("排行榜")
	if !ok {
		t.Fatal("the Charts shortcut tag is missing")
	}
	if first.H > 44 || second.H > 44 {
		t.Fatalf("shortcuts render as tall cards, not compact tags: %+v %+v", first, second)
	}
	if first.Y < second.Y-0.5 || first.Y > second.Y+0.5 {
		t.Fatalf("shortcut tags are not on one row: first %+v second %+v", first, second)
	}
	if err := tt.Click("排行榜"); err != nil {
		t.Fatalf("click 排行榜 shortcut: %v", err)
	}
	tt.Frame()
	if a.route.page != pageCharts {
		t.Fatalf("shortcut opened %+v, want pageCharts", a.route)
	}
}

func TestLibraryPageRendersPlaylists(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageLibrary}
	a.libraryPlaylists = []ytmusic.PlaylistItem{{
		ID:         "pl1",
		Title:      "华语流行精选",
		Author:     "leo",
		TrackCount: "3 首歌曲",
	}}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, text := range []string{"媒体库", "播放列表", "赞过的音乐", "华语流行精选", "近期活动"} {
		if !tt.HasText(text) {
			t.Fatalf("library page missing %q", text)
		}
	}
	for _, text := range []string{"下载内容", "上传的内容"} {
		if tt.HasText(text) {
			t.Fatalf("library page still shows removed tab %q", text)
		}
	}

	if err := tt.Click("歌曲"); err != nil {
		t.Fatalf("click 歌曲 filter: %v", err)
	}
	tt.Frame()
	if a.libraryFilter != "songs" || !tt.HasText("暂无歌曲") {
		t.Fatalf("songs filter = %q, page = %v", a.libraryFilter, tt.HasText("暂无歌曲"))
	}
}

func TestLibraryFiltersStayOnOneLineInLandscape(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageLibrary}

	tt := ui.NewTester(a.view, 1280, 576)
	tt.Frame()
	for _, label := range []string{
		locales.All(),
		locales.Playlist(),
		locales.Songs(),
		locales.Albums(),
		locales.Artists(),
		locales.Profile(),
		locales.Podcasts(),
		locales.RecentActivity(),
	} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("the library filter %q is not shown", label)
		}
		if r.H > 22 {
			t.Fatalf("the library filter %q wraps onto another line: %+v", label, r)
		}
	}
}

func TestLibraryFiltersUseLandingItems(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageLibrary}
	a.profile = &ytmusic.Profile{Name: "测试用户", Handle: "@testuser"}
	a.libraryItems = []ytmusic.CardItem{
		{ID: "VLLM", Title: "赞过的音乐", Subtitle: "自动播放列表", Type: "playlist"},
		{ID: "UCtestartist", Title: "测试音乐人", Subtitle: "100位订阅者", Type: "artist"},
		{ID: "MPSPPLtestpodcast", Title: "测试播客", Subtitle: "测试主播", Type: "podcast"},
		{ID: "VLPLtestplaylist", Title: "测试歌单", Subtitle: "10 首曲目", Type: "playlist"},
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, text := range []string{"全部", "测试音乐人", "测试播客", "测试歌单"} {
		if !tt.HasText(text) {
			t.Fatalf("library all filter missing %q", text)
		}
	}

	if err := tt.Click("音乐人"); err != nil {
		t.Fatalf("click 音乐人 filter: %v", err)
	}
	tt.Frame()
	if !tt.HasText("测试音乐人") || tt.HasText("测试播客") {
		t.Fatalf("artists filter did not isolate artist items")
	}

	if err := tt.Click("播客"); err != nil {
		t.Fatalf("click 播客 filter: %v", err)
	}
	tt.Frame()
	if !tt.HasText("测试播客") || tt.HasText("测试音乐人") {
		t.Fatalf("podcasts filter did not isolate podcast items")
	}

	if err := tt.Click("个人资料"); err != nil {
		t.Fatalf("click 个人资料 filter: %v", err)
	}
	tt.Frame()
	if a.libraryFilter != "profile" || tt.HasText("暂无个人资料") {
		t.Fatalf("profile filter = %q", a.libraryFilter)
	}

	if err := tt.Click("专辑"); err != nil {
		t.Fatalf("click 专辑 filter: %v", err)
	}
	tt.Frame()
	if !tt.HasText("暂无专辑") {
		t.Fatal("albums filter should show an empty state")
	}
}

func TestCategoryMoodButtonsOpenSubcategory(t *testing.T) {
	a := newTestApp(t)
	const rootID = "FEmusic_moods_and_genres"
	a.route = route{page: pageCategory, id: rootID}
	a.categories[categoryKey(rootID, "")] = &ytmusic.Category{
		ID:    rootID,
		Title: "心情与流派",
		Sections: []ytmusic.Section{{
			Title:  "心情和场景",
			Layout: "moods",
			Items: []ytmusic.CardItem{{
				ID:     "FEmusic_moods_and_genres_category",
				Title:  "悲伤",
				Type:   "mood",
				Params: "sad-params",
			}},
		}},
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("悲伤"); err != nil {
		t.Fatalf("click 悲伤: %v", err)
	}
	tt.Frame()
	if a.route.page != pageCategory || a.route.params != "sad-params" {
		t.Fatalf("route = %+v, want sad category", a.route)
	}
}

func TestSidebarTopRowAlignsWithHeader(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	home, ok := tt.Find("首页")
	if !ok {
		t.Fatal("sidebar did not show 首页")
	}
	homeMid := home.Y + home.H/2
	headerMid := float32(headerHeight) / 2
	if diff := homeMid - headerMid; diff < -1 || diff > 1 {
		t.Fatalf("首页 center y=%.1f, header center y=%.1f", homeMid, headerMid)
	}
}

func TestSidebarTopRowClearsLeftWindowControls(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageExplore}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetTitleBar(ui.TitleBar{Height: 52, Left: 78})
	tt.Frame()

	home, ok := tt.Find("首页")
	if !ok {
		t.Fatal("sidebar did not show 首页")
	}
	if home.Y < 52 {
		t.Fatalf("首页 y=%.1f overlaps the window controls", home.Y)
	}
	if err := tt.Click("首页"); err != nil {
		t.Fatalf("click 首页 failed: %v", err)
	}
	if a.route.page != pageHome {
		t.Fatalf("expected pageHome, got %v", a.route.page)
	}
}

func TestHomeCardTitlesStartAtSameHeight(t *testing.T) {
	a := newTestApp(t)
	longTitle := "2026流行华语歌曲 - 华语流行歌曲2026 (中国音乐2026排行榜)"
	a.homeSections = []ytmusic.Section{{
		Title: "再听一遍",
		Items: []ytmusic.CardItem{
			{ID: "short", Title: "赞过的音乐", Subtitle: "自动播放列表", Type: "playlist"},
			{ID: "long", Title: longTitle, Subtitle: "Redlist - Biggest Songs • 2079万次观看", Type: "playlist"},
			{ID: "mid", Title: "华语流行轻音乐", Subtitle: "派伟俊、五月天 阿信、萧敬腾、陈零九", Type: "playlist"},
		},
	}}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	short, ok := tt.Find("赞过的音乐")
	if !ok {
		t.Fatal("short card title not found")
	}
	long, ok := tt.Find(longTitle)
	if !ok {
		t.Fatal("long card title not found")
	}
	mid, ok := tt.Find("华语流行轻音乐")
	if !ok {
		t.Fatal("middle card title not found")
	}
	if short.Y != long.Y || short.Y != mid.Y {
		t.Fatalf("card titles start at different heights: short=%.1f long=%.1f mid=%.1f", short.Y, long.Y, mid.Y)
	}
}

func TestBodyTextSelectionCopies(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	heading, ok := tt.Find("为您推荐")
	if !ok {
		t.Fatal("section heading not found")
	}
	tt.PressButton(ui.Point{X: heading.X + 1, Y: heading.Y + heading.H/2}, 0, 1)
	tt.MoveTo(ui.Point{X: heading.X + heading.W - 1, Y: heading.Y + heading.H/2})
	tt.ReleaseButton(ui.Point{X: heading.X + heading.W - 1, Y: heading.Y + heading.H/2}, 0)
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != "为您推荐" {
		t.Fatalf("copied %q, want 为您推荐", got)
	}
}

func TestTrackRowContextMenuCopies(t *testing.T) {
	a := newTestApp(t)
	a.open(route{page: pagePlaylist, id: "pl1"})
	a.playlistRefreshing = map[string]bool{}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	track, ok := tt.Find("晴天")
	if !ok {
		t.Fatal("track row not found")
	}
	tt.RightClickAt(ui.Point{X: track.X + track.W/2, Y: track.Y + track.H/2})
	if err := tt.ChooseMenuItem("复制歌曲名"); err != nil {
		t.Fatalf("copy track title: %v", err)
	}
	if got := tt.Clipboard(); got != "晴天" {
		t.Fatalf("copied %q, want 晴天", got)
	}

	tt.RightClickAt(ui.Point{X: track.X + track.W/2, Y: track.Y + track.H/2})
	if err := tt.ChooseMenuItem("复制歌曲信息"); err != nil {
		t.Fatalf("copy track info: %v", err)
	}
	if got := tt.Clipboard(); got != "晴天 - 周杰伦" {
		t.Fatalf("copied %q, want 晴天 - 周杰伦", got)
	}
}

func TestCardContextMenuCopies(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	card, ok := tt.Find("华语流行精选")
	if !ok {
		t.Fatal("playlist card not found")
	}
	tt.RightClickAt(ui.Point{X: card.X + card.W/2, Y: card.Y + card.H/2})
	if err := tt.ChooseMenuItem("复制标题"); err != nil {
		t.Fatalf("copy card title: %v", err)
	}
	if got := tt.Clipboard(); got != "华语流行精选" {
		t.Fatalf("copied %q, want 华语流行精选", got)
	}
}

func TestExploreMoodCategory(t *testing.T) {
	a := newTestApp(t)
	const categoryID = "FEmusic_moods_and_genres_category"
	const categoryParams = "ggMPOg1uX2hXVUQwc0JTNXlE"
	a.route = route{page: pageExplore}
	a.exploreSections = []ytmusic.Section{{
		Title:  "心情与流派",
		Layout: "moods",
		Items: []ytmusic.CardItem{{
			ID:     categoryID,
			Title:  "华语/粤语流行音乐",
			Type:   "mood",
			Params: categoryParams,
		}},
	}}
	a.categories[categoryKey(categoryID, categoryParams)] = &ytmusic.Category{
		ID:    categoryID,
		Title: "华语/粤语流行音乐",
		Sections: []ytmusic.Section{{
			Title: "精选播放列表",
			Items: []ytmusic.CardItem{{
				ID:    "VLRDCLAK5uy_lMzHW51iFg1Kx0d_2EHpzbOgCrwtu8cgI",
				Title: "1980年代西洋金曲精选",
				Type:  "playlist",
			}},
		}},
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("心情与流派") {
		t.Fatal("moods section not rendered")
	}
	sectionTitle, ok := tt.Find("心情与流派")
	if !ok {
		t.Fatal("moods section title not found")
	}
	moodTitle, ok := tt.Find("华语/粤语流行音乐")
	if !ok {
		t.Fatal("mood button title not found")
	}
	if moodTitle.X-sectionTitle.X > 60 {
		t.Fatalf("mood content starts at x=%.1f, section title at x=%.1f; not left aligned", moodTitle.X, sectionTitle.X)
	}
	if err := tt.Click("华语/粤语流行音乐"); err != nil {
		t.Fatalf("click mood: %v", err)
	}
	tt.Frame()
	if a.route.page != pageCategory || a.route.id != categoryID || a.route.params != categoryParams {
		t.Fatalf("route = %+v", a.route)
	}
	if !tt.HasText("正在加载分类...") && !tt.HasText("华语/粤语流行音乐") {
		t.Fatal("category page did not render")
	}
	if !tt.HasText("精选播放列表") || !tt.HasText("1980年代西洋金曲精选") {
		t.Fatal("category sections did not render")
	}
}

func TestMoodButtonsEachColumnOpensItsCategory(t *testing.T) {
	a := newTestApp(t)
	const id = "FEmusic_moods_and_genres_category"
	a.route = route{page: pageExplore}

	var items []ytmusic.CardItem
	for i := 0; i < 6; i++ {
		title := fmt.Sprintf("流派%d", i)
		params := fmt.Sprintf("mood-%d", i)
		items = append(items, ytmusic.CardItem{ID: id, Title: title, Type: "mood", Params: params})
		a.categories[categoryKey(id, params)] = &ytmusic.Category{ID: id, Title: title}
	}
	a.exploreSections = []ytmusic.Section{{Title: "心情与流派", Layout: "moods", Items: items}}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for i, item := range items {
		a.route = route{page: pageExplore}
		a.touch()
		tt.Frame()
		if err := tt.Click(item.Title); err != nil {
			t.Fatalf("click %s: %v", item.Title, err)
		}
		tt.Frame()
		if a.route.page != pageCategory || a.route.params != item.Params {
			t.Fatalf("column %d opened route %+v, want params %q", i, a.route, item.Params)
		}
	}
}

func TestMouseSideButtonsNavigateHistory(t *testing.T) {
	a := newTestApp(t)
	a.history = []route{{page: pageHome}}
	a.route = route{page: pageExplore}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route.page != pageHome {
		t.Fatalf("back went to %+v, want pageHome", a.route)
	}

	tt.Key(0, ui.KeyForward)
	tt.Frame()
	if a.route.page != pageExplore {
		t.Fatalf("forward went to %+v, want pageExplore", a.route)
	}
}

func TestSectionMoreOpensAllItems(t *testing.T) {
	a := newTestApp(t)
	var items []ytmusic.CardItem
	for i := 0; i < 20; i++ {
		items = append(items, ytmusic.CardItem{ID: fmt.Sprintf("p%d", i), Title: fmt.Sprintf("卡片 %d", i), Type: "playlist"})
	}
	a.homeSections = []ytmusic.Section{{Title: "更多测试", Items: items}}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("click more: %v", err)
	}
	tt.Frame()
	if a.route.page != pageSection {
		t.Fatalf("more went to %+v, want pageSection", a.route)
	}
	if !tt.HasText("更多测试") || !tt.HasText("卡片 19") {
		t.Fatal("more page did not show the full section")
	}
}

func TestSectionMoreGridFillsPhoneWidth(t *testing.T) {
	a := newTestApp(t)
	var items []ytmusic.CardItem
	for i := 0; i < 6; i++ {
		items = append(items, ytmusic.CardItem{ID: fmt.Sprintf("p%d", i), Title: fmt.Sprintf("卡片 %d", i), Type: "playlist"})
	}
	a.homeSections = []ytmusic.Section{{Title: "更多测试", Items: items}}

	tt := ui.NewTester(a.view, 390, 800)
	tt.Frame()
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("click more: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	first, ok := tt.Find("卡片 0")
	if !ok {
		t.Fatal("the first card is not shown")
	}
	second, ok := tt.Find("卡片 1")
	if !ok || second.Y != first.Y {
		t.Fatalf("the second card is not beside the first: %+v", second)
	}
	cols, cardWidth := cardGridLayout(390-2*16, true, cardGridGap)
	if cols != 2 {
		t.Fatalf("phone columns = %d, want 2", cols)
	}
	if got, want := second.X-first.X, cardWidth+cardGridGap; got < want-1 || got > want+1 {
		t.Fatalf("second column starts %v from the first, want %v", got, want)
	}
	if right := second.X + cardWidth; right < 390-16-1 || right > 390-16+1 {
		t.Fatalf("the grid ends at %v, want the right content edge 374", right)
	}
	third, ok := tt.Find("卡片 2")
	if !ok || third.Y <= first.Y {
		t.Fatal("the third card did not wrap to the next row")
	}

	tt.Resize(430, 800)
	tt.Frame()
	secondWide, ok := tt.Find("卡片 1")
	if !ok || secondWide.X <= second.X {
		t.Fatalf("the grid did not reflow after the window became wider: %+v", secondWide)
	}
}

func TestCardGridLayoutFillsWidth(t *testing.T) {
	for _, tt := range []struct {
		available float32
		narrow    bool
		wantCols  int
	}{
		{358, true, 2},
		{300, true, 2},
		{916, false, 5},
		{636, false, 3},
		{1156, false, 7},
	} {
		cols, width := cardGridLayout(tt.available, tt.narrow, cardGridGap)
		if cols != tt.wantCols {
			t.Fatalf("available %v narrow %v: %d columns, want %d", tt.available, tt.narrow, cols, tt.wantCols)
		}
		total := width*float32(cols) + cardGridGap*float32(cols-1)
		if total < tt.available-0.01 || total > tt.available+0.01 {
			t.Fatalf("available %v narrow %v: columns fill %v, want %v", tt.available, tt.narrow, total, tt.available)
		}
	}
}

func TestSectionArrowsPageCarousel(t *testing.T) {
	a := newTestApp(t)
	var items []ytmusic.CardItem
	for i := 0; i < 20; i++ {
		items = append(items, ytmusic.CardItem{ID: fmt.Sprintf("p%d", i), Title: fmt.Sprintf("卡片 %d", i), Type: "playlist"})
	}
	a.homeSections = []ytmusic.Section{{Title: "箭头测试", Items: items}}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	more, ok := tt.Find("更多")
	if !ok {
		t.Fatal("more button not found")
	}
	nextX := more.X + more.W + 75
	y := more.Y + more.H/2

	tt.ClickAt(ui.Point{X: nextX, Y: y})
	tt.Advance(2 * time.Second)
	tt.Frame()
	state := a.sectionScroll("home-sec-0")
	if state.X() <= 0 {
		t.Fatalf("next arrow did not scroll: X=%.1f", state.X())
	}

	tt.ClickAt(ui.Point{X: nextX - 38, Y: y})
	tt.Advance(2 * time.Second)
	tt.Frame()
	if state.X() > 1 {
		t.Fatalf("previous arrow did not return: X=%.1f", state.X())
	}
}

func TestMoodSectionArrowsPage(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageExplore}
	var items []ytmusic.CardItem
	for i := 0; i < 30; i++ {
		items = append(items, ytmusic.CardItem{
			ID:     "FEmusic_moods_and_genres_category",
			Title:  fmt.Sprintf("流派 %d", i),
			Type:   "mood",
			Params: fmt.Sprintf("mood-%d", i),
		})
	}
	a.exploreSections = []ytmusic.Section{{Title: "心情与流派", Layout: "moods", Items: items}}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	first, ok := tt.Find("流派 0")
	if !ok {
		t.Fatal("first mood tag not found")
	}
	sixth, ok := tt.Find("流派 5")
	if !ok {
		t.Fatal("sixth mood tag not found")
	}
	if sixth.Y < first.Y-0.5 || sixth.Y > first.Y+0.5 {
		t.Fatalf("the first six moods are not a grid row: first %+v sixth %+v", first, sixth)
	}
	seventh, ok := tt.Find("流派 6")
	if !ok {
		t.Fatal("seventh mood tag not found")
	}
	if seventh.Y <= first.Y {
		t.Fatalf("the seventh mood did not wrap to the second row: first %+v seventh %+v", first, seventh)
	}
	if gap := seventh.Y - (first.Y + first.H); gap < 8 {
		t.Fatalf("the mood rows touch one another: gap %.1f", gap)
	}
	more, ok := tt.Find("更多")
	if !ok {
		t.Fatal("more button not found")
	}
	if _, ok := tt.Find(locales.NextPage()); !ok {
		t.Fatal("the mood grid has no next-page arrow on the desktop")
	}
	if err := tt.Click(locales.NextPage()); err != nil {
		t.Fatalf("click the mood next arrow: %v", err)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if got := a.sectionScroll("exp-sec-0").X(); got <= 0 {
		t.Fatalf("next arrow did not page the mood grid: X=%.1f", got)
	}
	next, ok := tt.Find("流派 24")
	if !ok || next.X < 0 || next.X > 1200 {
		t.Fatalf("the second mood page is not in the window: %+v", next)
	}
	_ = more
}

// A page the app rebuilds as its state changes shows where it did: no
// transition replays, and a scrolled list keeps its place.
func TestPageRebuildKeepsItsPlace(t *testing.T) {
	a := newTestApp(t)
	tracks := make([]ytmusic.Track, 60)
	for i := range tracks {
		tracks[i] = ytmusic.Track{ID: fmt.Sprintf("big-%d", i), Title: fmt.Sprintf("歌曲 %d", i)}
	}
	a.playlists["big"] = &ytmusic.Playlist{ID: "big", Title: "大歌单", Tracks: tracks, TrackCount: len(tracks)}
	a.open(route{page: pagePlaylist, id: "big"})

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Scroll(ui.Point{X: 600, Y: 400}, 0, 120)
	tt.Frame()

	before, ok := tt.Find("歌曲 6")
	if !ok {
		t.Fatal("the row did not show before the rebuild")
	}
	scroll := a.trackListScroll("playlist:big").Y()
	if scroll <= 0 {
		t.Fatalf("the list did not scroll: %v", scroll)
	}

	for i := 0; i < 3; i++ {
		a.touch()
		tt.Frame()
		after, ok := tt.Find("歌曲 6")
		if !ok || after != before {
			t.Fatalf("rebuild %d moved the page: %v -> %v", i, before, after)
		}
		if got := a.trackListScroll("playlist:big").Y(); got != scroll {
			t.Fatalf("rebuild %d moved the scroll: %v -> %v", i, scroll, got)
		}
	}
}

func TestPlaylistShowsLoadMoreFooter(t *testing.T) {
	a := newTestApp(t)
	a.playlists["pl1"].Continuation = "next-page"
	a.playlists["pl1"].TrackCount = 4
	a.loadingMore["pl1"] = true
	a.route = route{page: pagePlaylist, id: "pl1"}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("正在加载更多...") {
		t.Fatal("playlist did not show the load-more footer")
	}
}

func TestPlaylistHidesFooterWhenComplete(t *testing.T) {
	a := newTestApp(t)
	a.playlists["pl1"].Continuation = "stale-token"
	a.playlists["pl1"].TrackCount = 3
	a.route = route{page: pagePlaylist, id: "pl1"}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if tt.HasText("继续向下滚动加载更多") || tt.HasText("正在加载更多...") {
		t.Fatal("complete playlist still shows a load-more footer")
	}
}

func TestPlaylistHidesFooterWhenTrackCountUnknown(t *testing.T) {
	a := newTestApp(t)
	tracks := make([]ytmusic.Track, 120)
	for i := range tracks {
		tracks[i] = ytmusic.Track{ID: fmt.Sprintf("track-%d", i), Title: fmt.Sprintf("Song %d", i)}
	}
	a.playlists["pl1"].Tracks = tracks
	a.playlists["pl1"].TrackCount = 0
	a.playlists["pl1"].Continuation = "stale-token"
	a.route = route{page: pagePlaylist, id: "pl1"}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if tt.HasText("继续向下滚动加载更多") || tt.HasText("正在加载更多...") {
		t.Fatal("playlist shows a footer while not loading")
	}
}

func TestLikedHidesFooterWhenComplete(t *testing.T) {
	a := newTestApp(t)
	a.liked = []ytmusic.Track{
		{ID: "liked-1", Title: "One"},
		{ID: "liked-2", Title: "Two"},
	}
	a.playlists["LM"] = &ytmusic.Playlist{
		ID:           "LM",
		Title:        "我喜欢的音乐",
		Tracks:       a.liked,
		TrackCount:   len(a.liked),
		Continuation: "stale-token",
	}
	a.route = route{page: pageLiked}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if tt.HasText("继续向下滚动加载更多") || tt.HasText("正在加载更多...") {
		t.Fatal("complete liked playlist still shows a load-more footer")
	}
}

func TestLargePlaylistUsesVirtualList(t *testing.T) {
	a := newTestApp(t)
	tracks := make([]ytmusic.Track, 500)
	for i := range tracks {
		tracks[i] = ytmusic.Track{ID: fmt.Sprintf("track-%d", i), Title: fmt.Sprintf("Song %d", i)}
	}
	a.playlists["big"] = &ytmusic.Playlist{ID: "big", Title: "Big", Tracks: tracks, TrackCount: len(tracks)}
	a.route = route{page: pagePlaylist, id: "big"}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	first, last := a.listEl.Visible()
	if first < 0 || last < 0 || last-first > 40 {
		t.Fatalf("visible rows = %d..%d, expected a small window", first, last)
	}
	if last >= len(tracks) {
		t.Fatalf("visible last row = %d, want below %d", last, len(tracks))
	}

	a.listEl.ScrollTo(400, s.Start)
	tt.Frame()
	tt.Frame()
	first, last = a.listEl.Visible()
	if first > 400 || last < 400 {
		t.Fatalf("visible rows after scroll = %d..%d, want row 400", first, last)
	}
}

func TestSongSearchUsesVirtualList(t *testing.T) {
	a := newTestApp(t)
	tracks := make([]ytmusic.Track, 300)
	for i := range tracks {
		tracks[i] = ytmusic.Track{ID: fmt.Sprintf("search-%d", i), Title: fmt.Sprintf("Result %d", i)}
	}
	r := route{page: pageSearch, query: "test", kind: ytmusic.SearchSongs}
	a.route = r
	a.searches[r] = &ytmusic.SearchResult{Tracks: tracks}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	first, last := a.listEl.Visible()
	if first < 0 || last < 0 || last-first > 40 {
		t.Fatalf("visible search rows = %d..%d, expected a small window", first, last)
	}
	if !tt.HasText("歌曲") {
		t.Fatal("search list header was not rendered")
	}
}

func TestArtistPageShowsItsTopTracks(t *testing.T) {
	a := newTestApp(t)
	tracks := make([]ytmusic.Track, 30)
	for i := range tracks {
		tracks[i] = ytmusic.Track{ID: fmt.Sprintf("artist-%d", i), Title: fmt.Sprintf("Track %d", i)}
	}
	a.artists["art-big"] = &ytmusic.Artist{ID: "art-big", Name: "Artist", TopTracks: tracks}
	a.route = route{page: pageArtist, id: "art-big"}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("Track 0") {
		t.Fatal("artist page did not show its top tracks")
	}
}

func TestArtistAllSongsOpensTheArtistSongList(t *testing.T) {
	a := newTestApp(t)
	a.artists["art-song"] = &ytmusic.Artist{
		ID:          "art-song",
		Name:        "古典樂精選",
		SongsID:     "VLOLAK5uy_songs",
		SongsParams: "ggMCCAI%3D",
		TopTracks:   []ytmusic.Track{{ID: "preview1", Title: "月光奏鳴曲"}},
	}
	a.playlists[artistSongsKey("art-song")] = &ytmusic.Playlist{
		ID: "VLOLAK5uy_songs",
		Tracks: []ytmusic.Track{
			{ID: "song1", Title: "月光奏鳴曲"},
			{ID: "song2", Title: "致愛麗絲"},
		},
	}
	a.route = route{page: pageArtist, id: "art-song"}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("查看所有歌曲"); err != nil {
		t.Fatalf("click 查看所有歌曲: %v", err)
	}
	tt.Frame()

	// The old behaviour searched YouTube Music for the artist name, which
	// mixed in other artists' tracks; the button must open the artist's own
	// song list instead.
	if a.route.page != pageArtistSongs || a.route.id != "art-song" {
		t.Fatalf("route = %+v, want the artist songs page", a.route)
	}
	for _, text := range []string{"古典樂精選", "共 2 首歌曲", "致愛麗絲"} {
		if !tt.HasText(text) {
			t.Fatalf("artist songs page missing %q", text)
		}
	}
}

func TestArtistWithoutSongsShelfHidesAllSongs(t *testing.T) {
	a := newTestApp(t)
	a.artists["art-plain"] = &ytmusic.Artist{ID: "art-plain", Name: "Artist"}
	a.route = route{page: pageArtist, id: "art-plain"}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if tt.HasText("查看所有歌曲") {
		t.Fatal("查看所有歌曲 shown without a song list to open")
	}
}

func TestChartsShowsCountrySelector(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageCharts}
	a.chartCountries = []ytmusic.ChartCountry{
		{Code: "NG", Name: "尼日利亚"},
		{Code: "ZZ", Name: "全球"},
	}
	a.chartCountry.Set("NG")

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("排行榜") || !tt.HasText("尼日利亚") {
		t.Fatal("charts title or selected country not rendered")
	}
	if err := tt.Click("尼日利亚"); err != nil {
		t.Fatalf("open country menu: %v", err)
	}
	tt.Frame()
	if !tt.HasText("全球") {
		t.Fatal("country menu did not show its options")
	}
}

func TestSearchAlbumCardOpensAlbum(t *testing.T) {
	a := newTestApp(t)
	r := route{page: pageSearch, query: "毛不易", kind: ytmusic.SearchAlbums}
	a.route = r
	a.searches[r] = &ytmusic.SearchResult{Albums: []ytmusic.AlbumItem{{ID: "MPREb_1", Title: "平凡的一天", Artist: "专辑，毛不易"}}}
	a.albums["MPREb_1"] = &ytmusic.Album{ID: "MPREb_1", Title: "平凡的一天"}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if !tt.HasText("专辑") {
		t.Fatal("album result section not rendered")
	}
	if err := tt.Click("平凡的一天"); err != nil {
		t.Fatalf("click album: %v", err)
	}
	tt.Frame()
	if a.route.page != pageAlbum || a.route.id != "MPREb_1" {
		t.Fatalf("route = %+v, want album MPREb_1", a.route)
	}
}

func TestArtistPageMixedArtistCardOpensArtist(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageArtist, id: "UCmain"}
	a.artists["UCmain"] = &ytmusic.Artist{
		ID:   "UCmain",
		Name: "Ruger",
		Singles: []ytmusic.AlbumItem{
			{ID: "UCother", Title: "Kaestyle", Year: "每月听众：17.7万", Type: "artist"},
			{ID: "MPREb_1", Title: "Bounce", Year: "2024", Type: "Single"},
		},
	}
	a.artists["UCother"] = &ytmusic.Artist{ID: "UCother", Name: "Kaestyle"}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if !tt.HasText("Kaestyle") {
		t.Fatal("mixed artist card not rendered")
	}
	if err := tt.Click("Kaestyle"); err != nil {
		t.Fatalf("click artist card: %v", err)
	}
	tt.Frame()
	if a.route.page != pageArtist || a.route.id != "UCother" {
		t.Fatalf("route = %+v, want artist UCother", a.route)
	}
}

func TestArtistPageMixedTrackCardPlays(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageArtist, id: "UCmain"}
	a.artists["UCmain"] = &ytmusic.Artist{
		ID:   "UCmain",
		Name: "Asake",
		Singles: []ytmusic.AlbumItem{
			{ID: "vid1", Title: "Oba", Year: "Asake • 133万次观看", Type: "track", Track: &ytmusic.Track{ID: "vid1", Title: "Oba"}},
		},
	}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("Oba"); err != nil {
		t.Fatalf("click track card: %v", err)
	}
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != "vid1" {
		t.Fatalf("current track = %+v, want vid1", cur)
	}
	if a.route.page != pageArtist {
		t.Fatalf("track card navigated to %+v", a.route)
	}
}

func TestSearchFlow(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	a.search("周杰伦")
	tt.Frame()

	if a.route.page != pageSearch || a.route.query != "周杰伦" {
		t.Fatalf("expected search for 周杰伦, got %+v", a.route)
	}
	if !slices.Contains(a.settings.SearchHistory, "周杰伦") {
		t.Errorf("expected search history to contain 周杰伦, got %v", a.settings.SearchHistory)
	}

	// Click category filter pill "歌曲"
	if err := tt.Click("歌曲"); err != nil {
		t.Fatalf("click pill 歌曲 failed: %v", err)
	}
	tt.Frame()
	if a.route.kind != ytmusic.SearchSongs {
		t.Fatalf("expected search kind SearchSongs, got %v", a.route.kind)
	}

	// History navigation
	a.back()
	tt.Frame()
	if a.route.page != pageSearch || a.route.kind != ytmusic.SearchAll {
		t.Fatalf("back should return to previous search kind, got %+v", a.route)
	}
}

func TestPlaylistViewAndPlay(t *testing.T) {
	a := newTestApp(t)
	a.open(route{page: pagePlaylist, id: "pl1"})
	a.playlistRefreshing = map[string]bool{}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// Click "播放全部 (3 首)"
	if err := tt.Click("播放全部 (3 首)"); err != nil {
		t.Fatalf("click 播放全部 failed: %v", err)
	}
	tt.Frame()

	if a.pl.Current() == nil || a.pl.Current().Title != "晴天" {
		t.Fatalf("expected current track 晴天, got %+v", a.pl.Current())
	}
	if len(a.pl.Queue()) != 3 {
		t.Fatalf("expected queue of 3 tracks, got %d", len(a.pl.Queue()))
	}

	// Toggle like
	cur := *a.pl.Current()
	a.toggleLike(cur)
	if !a.isLiked(cur.ID) {
		t.Fatal("expected track to be liked")
	}
	a.toggleLike(cur)
	if a.isLiked(cur.ID) {
		t.Fatal("expected track to be unliked after toggle")
	}
}

func TestClickingASongKeepsTheExistingQueue(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{
		{ID: "queued-a", Title: "队列 A"},
		{ID: "queued-b", Title: "队列 B"},
	}, 0)
	a.route = route{page: pagePlaylist, id: "pl1"}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("晴天"); err != nil {
		t.Fatalf("click a playlist song: %v", err)
	}
	tt.Frame()

	view, at := a.pl.QueueView()
	got := make([]string, len(view))
	for i, track := range view {
		got[i] = track.ID
	}
	want := []string{"queued-a", "track1", "queued-b"}
	if !slices.Equal(got, want) || at != 1 || a.pl.Current() == nil || a.pl.Current().ID != "track1" {
		t.Fatalf("queue = %v at %d current %+v, want %v at 1 playing track1", got, at, a.pl.Current(), want)
	}
}

// A music playlist's header names its subtitle, not its creator.
func TestPlaylistPageShowsSubtitleInsteadOfCreator(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height float32
	}{
		{name: "regular", width: 1200, height: 800},
		{name: "compact", width: 1200, height: 420},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			pl := a.playlists["pl1"]
			pl.Subtitle = "播放列表 • 2022"
			a.route = route{page: pagePlaylist, id: "pl1"}

			tt := ui.NewTester(a.view, tc.width, tc.height)
			tt.Frame()
			if !tt.HasText(pl.Subtitle) {
				t.Fatalf("the playlist header does not show %q", pl.Subtitle)
			}
			if tt.HasText(locales.CreatedByPrefix()) || tt.HasText(pl.Author) {
				t.Fatalf("the playlist header still shows its creator: %v", tt.Texts())
			}
		})
	}
}

// A show's page lists episodes, and says so: a podcast is not a playlist of
// songs, and its count is of episodes.
func TestPodcastPageSaysPodcast(t *testing.T) {
	a := newTestApp(t)
	a.playlists["MPSPPLshow"] = &ytmusic.Playlist{
		ID:         "MPSPPLshow",
		Title:      "相声汇",
		Author:     "夕阳孤影",
		Podcast:    true,
		TrackCount: 1,
		Tracks: []ytmusic.Track{{
			ID:         "episode1",
			Title:      "《生活.COM》",
			Podcast:    true,
			Artists:    []ytmusic.ArtistRef{{Name: "相声汇"}},
			DurationMs: 2100000,
		}},
	}
	a.route = route{page: pagePlaylist, id: "MPSPPLshow"}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	for _, want := range []string{"播客", "主播：夕阳孤影", "播放全部 (1 集)"} {
		if !tt.HasText(want) {
			t.Fatalf("podcast page missing %q, texts: %v", want, tt.Texts())
		}
	}
	for _, unwanted := range []string{"创建者：", "播放全部 (1 首)"} {
		if tt.HasText(unwanted) {
			t.Fatalf("podcast page still says %q", unwanted)
		}
	}

	// While it loads, the page names what it waits for just as well.
	loading := newTestApp(t)
	loading.route = route{page: pagePlaylist, id: "MPSPPLshow"}
	lt := ui.NewTester(loading.view, 1200, 900)
	lt.Frame()
	if !lt.HasText("正在加载播客...") {
		t.Fatalf("a show's page loads like a playlist, texts: %v", lt.Texts())
	}
}

// A podcast's name opens the show, not a search of musicians that finds
// nothing.
func TestPodcastShowNameOpensTheShow(t *testing.T) {
	a := newTestApp(t)
	r := route{page: pageSearch, query: "郭德纲", kind: ytmusic.SearchPodcastEpisodes}
	a.route = r
	a.searches[r] = &ytmusic.SearchResult{Tracks: []ytmusic.Track{{
		ID:      "ep1",
		Title:   "第 1 期",
		Podcast: true,
		Artists: []ytmusic.ArtistRef{{ID: "MPSPPLshow", Name: "德云社相声"}},
	}}}
	a.playlists["MPSPPLshow"] = &ytmusic.Playlist{ID: "MPSPPLshow", Title: "德云社相声", Podcast: true}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("德云社相声"); err != nil {
		t.Fatalf("click the show's name: %v", err)
	}
	tt.Frame()
	if a.route.page != pagePlaylist || a.route.id != "MPSPPLshow" {
		t.Fatalf("the show's name opened %+v, want the show's page", a.route)
	}
}

// Where a row names its show without the page's ID, the search is of
// podcasts, not of musicians.
func TestPodcastNameWithoutAShowSearchesPodcasts(t *testing.T) {
	a := newTestApp(t)
	r := route{page: pageSearch, query: "郭德纲", kind: ytmusic.SearchPodcastEpisodes}
	a.route = r
	a.searches[r] = &ytmusic.SearchResult{Tracks: []ytmusic.Track{{
		ID:      "ep2",
		Title:   "第 2 期",
		Podcast: true,
		Artists: []ytmusic.ArtistRef{{Name: "没有页面的节目"}},
	}}}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("没有页面的节目"); err != nil {
		t.Fatalf("click the show's name: %v", err)
	}
	tt.Frame()
	if a.route.page != pageSearch || a.route.kind != ytmusic.SearchPodcasts || a.route.query != "没有页面的节目" {
		t.Fatalf("the show's name opened %+v, want a podcast search", a.route)
	}
}

// The host of a podcast opens its channel, the page its episodes come from.
func TestPodcastHostOpensItsChannel(t *testing.T) {
	a := newTestApp(t)
	a.playlists["MPSPPLshow"] = &ytmusic.Playlist{
		ID: "MPSPPLshow", Title: "相声汇", Author: "德云茶舍", AuthorID: "UChost",
		Podcast: true, TrackCount: 1,
		Tracks: []ytmusic.Track{{ID: "ep1", Title: "第 1 期", Podcast: true}},
	}
	a.artists["UChost"] = &ytmusic.Artist{ID: "UChost", Name: "德云茶舍"}
	a.route = route{page: pagePlaylist, id: "MPSPPLshow"}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("德云茶舍"); err != nil {
		t.Fatalf("click the host: %v", err)
	}
	tt.Frame()
	if a.route.page != pageArtist || a.route.id != "UChost" {
		t.Fatalf("the host opened %+v, want its channel", a.route)
	}
}

// A channel page shows its carousels under the titles YouTube gave them, and
// a show card opens the show.
func TestChannelPageShowsItsCarousels(t *testing.T) {
	a := newTestApp(t)
	a.artists["UChost"] = &ytmusic.Artist{
		ID:   "UChost",
		Name: "德云茶舍",
		Collections: []ytmusic.ArtistCollection{
			{Title: "最新分集", Items: []ytmusic.CardItem{{
				ID: "ep1", Title: "第 1 期", Type: "track",
				Track: &ytmusic.Track{ID: "ep1", Title: "第 1 期", Podcast: true},
			}}},
			{Title: "播客", Items: []ytmusic.CardItem{{
				ID: "MPSPPLshow", Title: "相声汇", Subtitle: "夕阳孤影", Type: "podcast",
			}}},
		},
	}
	a.playlists["MPSPPLshow"] = &ytmusic.Playlist{ID: "MPSPPLshow", Title: "相声汇", Podcast: true}
	a.route = route{page: pageArtist, id: "UChost"}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	for _, want := range []string{"最新分集", "播客", "第 1 期", "相声汇"} {
		if !tt.HasText(want) {
			t.Fatalf("channel page missing %q, texts: %v", want, tt.Texts())
		}
	}
	if tt.HasText("单曲与迷你专辑") {
		t.Fatal("a channel's carousels are still filed under singles")
	}
	if err := tt.Click("相声汇"); err != nil {
		t.Fatalf("click the show card: %v", err)
	}
	tt.Frame()
	if a.route.page != pagePlaylist || a.route.id != "MPSPPLshow" {
		t.Fatalf("the show card opened %+v, want the show", a.route)
	}
}

func TestActiveLyricLine(t *testing.T) {
	lines := []ytmusic.LyricLine{
		{TimeMs: 5000, Text: "一"},
		{TimeMs: 10000, Text: "二"},
		{TimeMs: 15000, Text: "三"},
	}
	cases := []struct {
		pos  time.Duration
		want int
	}{
		{0, -1},
		{4999 * time.Millisecond, -1},
		{5000 * time.Millisecond, 0},
		{12000 * time.Millisecond, 1},
		{20000 * time.Millisecond, 2},
	}
	for _, tc := range cases {
		if got := activeLyricLine(lines, true, tc.pos); got != tc.want {
			t.Errorf("activeLyricLine(%v) = %d, want %d", tc.pos, got, tc.want)
		}
	}
	if got := activeLyricLine(lines, false, 20*time.Second); got != -1 {
		t.Errorf("plain lyrics active line = %d, want -1", got)
	}
}

func TestToggleLikeFillsDurationFromPlayer(t *testing.T) {
	a := newTestApp(t)
	a.pl.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return &ytmusic.StreamInfo{VideoID: track.ID, Format: "mp4", DirectURL: "http://127.0.0.1:1/none", DurationMs: 269000}, nil
	}
	a.pl.SetQueue([]ytmusic.Track{{ID: "track1", Title: "晴天"}}, 0)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && a.pl.Duration() != 269*time.Second {
		time.Sleep(10 * time.Millisecond)
	}
	if got := a.pl.Duration(); got != 269*time.Second {
		t.Fatalf("player did not resolve duration, got %v", got)
	}

	a.toggleLike(ytmusic.Track{ID: "track1", Title: "晴天"})
	if len(a.liked) != 1 {
		t.Fatalf("expected one liked track, got %d", len(a.liked))
	}
	if a.liked[0].DurationMs != 269000 {
		t.Errorf("liked track duration = %d, want 269000", a.liked[0].DurationMs)
	}
}

func TestToggleLikePersistsAcrossRestore(t *testing.T) {
	dir := t.TempDir()
	a := newTestAppAt(t, dir)
	a.toggleLike(ytmusic.Track{ID: "track1", Title: "晴天", DurationMs: 269000})

	b := newTestAppAt(t, dir)
	b.restoreLibraryCache()
	if len(b.liked) != 1 || b.liked[0].ID != "track1" {
		t.Fatalf("restored liked tracks = %+v, want track1", b.liked)
	}
}

func TestLikedPageUnlikeRemovesTrack(t *testing.T) {
	a := newTestApp(t)
	t1 := ytmusic.Track{ID: "liked1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000}
	t2 := ytmusic.Track{ID: "liked2", Title: "七里香", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 299000}
	a.liked = []ytmusic.Track{t1, t2}
	a.route = route{page: pageLiked}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("共 2 首歌曲") {
		t.Fatal("expected liked page to show 2 tracks")
	}

	if err := tt.Click("取消喜欢 晴天"); err != nil {
		t.Fatalf("click unlike failed: %v", err)
	}

	if len(a.liked) != 1 || a.liked[0].ID != "liked2" {
		t.Fatalf("expected 晴天 removed from liked list, got %+v", a.liked)
	}
	if !tt.HasText("共 1 首歌曲") {
		t.Error("liked page did not refresh after unlike")
	}
	if tt.HasText("晴天") {
		t.Error("unliked track is still shown")
	}
}

func TestLikedTracksBackfillDuration(t *testing.T) {
	a := newTestApp(t)
	a.liked = []ytmusic.Track{{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}}}
	a.playlists["LM"] = &ytmusic.Playlist{
		ID:     "LM",
		Title:  "赞过的音乐",
		Tracks: []ytmusic.Track{{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000}},
	}
	a.route = route{page: pageLiked}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if a.liked[0].DurationMs != 269000 {
		t.Errorf("liked duration = %d, want 269000", a.liked[0].DurationMs)
	}
	if !tt.HasText("4:29") {
		t.Error("liked page did not show the backfilled duration")
	}
}

func TestLikedPlaylistUnlikeRemovesTrack(t *testing.T) {
	a := newTestApp(t)
	a.profile = &ytmusic.Profile{Name: "测试用户"}
	t1 := ytmusic.Track{ID: "liked1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000}
	t2 := ytmusic.Track{ID: "liked2", Title: "七里香", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 299000}
	a.liked = []ytmusic.Track{t1, t2}
	a.playlists["LM"] = &ytmusic.Playlist{ID: "LM", Title: "赞过的音乐", Tracks: []ytmusic.Track{t1, t2}}
	a.route = route{page: pagePlaylist, id: "LM"}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("播放全部 (2 首)") {
		t.Fatal("expected liked playlist to show 2 tracks")
	}

	if err := tt.Click("取消喜欢 晴天"); err != nil {
		t.Fatalf("click unlike failed: %v", err)
	}

	if len(a.liked) != 1 || a.liked[0].ID != "liked2" {
		t.Fatalf("expected 晴天 removed from liked list, got %+v", a.liked)
	}
	if !tt.HasText("播放全部 (1 首)") {
		t.Error("liked playlist did not refresh after unlike")
	}
	if tt.HasText("晴天") {
		t.Error("unliked track is still shown in the liked playlist")
	}
}

func TestAlbumAndArtistNavigation(t *testing.T) {
	a := newTestApp(t)

	// Open Album
	a.open(route{page: pageAlbum, id: "al1"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if a.route.page != pageAlbum || a.route.id != "al1" {
		t.Fatalf("expected pageAlbum al1, got %+v", a.route)
	}

	// Open Artist
	a.open(route{page: pageArtist, id: "art1"})
	tt.Frame()
	if a.route.page != pageArtist || a.route.id != "art1" {
		t.Fatalf("expected pageArtist art1, got %+v", a.route)
	}
}

func TestAlbumHeaderArtistOpensArtist(t *testing.T) {
	a := newTestApp(t)
	a.albums["al-zhou"] = &ytmusic.Album{
		ID:      "al-zhou",
		Title:   "绿豆沙",
		Year:    "2026年",
		Artists: []ytmusic.ArtistRef{{ID: "UCzhou", Name: "周传雄"}},
		// A different name on the track keeps the byline the only 周传雄 on
		// the page, so the click can only hit the header.
		Tracks: []ytmusic.Track{{ID: "t1", Title: "绿豆沙", Artists: []ytmusic.ArtistRef{{ID: "UCother", Name: "别的歌手"}}}},
	}
	a.artists["UCzhou"] = &ytmusic.Artist{ID: "UCzhou", Name: "周传雄"}
	a.route = route{page: pageAlbum, id: "al-zhou"}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("周传雄"); err != nil {
		t.Fatalf("click header artist: %v", err)
	}
	tt.Frame()
	if a.route.page != pageArtist || a.route.id != "UCzhou" {
		t.Fatalf("header artist opened %+v, want artist UCzhou", a.route)
	}
}

func TestAccountAndSettingsModals(t *testing.T) {
	origOpenWin := openWebLoginWindow
	defer func() {
		openWebLoginWindow = origOpenWin
	}()
	openWebLoginWindow = func(a *app) {}

	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// 1. Open Account Modal via login button
	if err := tt.Click("登录"); err != nil {
		t.Fatalf("click 登录 failed: %v", err)
	}
	tt.Frame()
	if !a.accountModalOpen {
		t.Fatal("expected accountModalOpen to be true")
	}

	// Click "打开 Google 登录窗口"
	if err := tt.Click("打开 Google 登录窗口"); err != nil {
		t.Fatalf("click 打开 Google 登录窗口 failed: %v", err)
	}
	// Simulate successful login completion
	a.profile = &ytmusic.Profile{Name: "测试用户", Handle: "@testuser"}
	a.accountModalOpen = false
	a.touch()
	tt.Frame()

	if a.accountModalOpen {
		t.Fatal("expected accountModalOpen to be false after login")
	}
	if a.profile == nil || a.profile.Name != "测试用户" {
		t.Fatalf("expected profile 测试用户, got %+v", a.profile)
	}
	// 2. Open Settings Modal
	a.settingsModalOpen = true
	a.touch()
	tt.Frame()
	if !a.settingsModalOpen {
		t.Fatal("expected settingsModalOpen to be true")
	}
	if !tt.HasText("测试用户") {
		t.Fatal("settings should display '测试用户'")
	}
	if !tt.HasText("Melo") {
		t.Fatal("settings should display the app name Melo")
	}

	// Switch theme
	if err := tt.Click("浅色外观"); err != nil {
		t.Fatalf("click 浅色外观 failed: %v", err)
	}
	tt.Frame()
	if a.settings.Appearance != "light" {
		t.Fatalf("expected appearance light, got %s", a.settings.Appearance)
	}

	a.settingsModalOpen = false
	tt.Frame()
}

func TestSignOutRefreshesInterface(t *testing.T) {
	a := newTestApp(t)
	a.profile = &ytmusic.Profile{Name: "测试用户"}
	a.libraryPlaylists = []ytmusic.PlaylistItem{{ID: "pl_test", Title: "私人歌单"}}
	a.liked = []ytmusic.Track{{ID: "liked_1", Title: "喜欢歌曲"}}
	a.playlists["LM"] = &ytmusic.Playlist{ID: "LM", Title: "我喜欢的音乐"}
	a.route = route{page: pageLiked}
	a.settingsModalOpen = true

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// Click "退出登录"
	if err := tt.Click("退出登录"); err != nil {
		t.Fatalf("click 退出登录 failed: %v", err)
	}
	tt.Frame()

	if a.profile != nil {
		t.Fatal("expected profile to be nil after sign out")
	}
	if len(a.libraryPlaylists) != 0 {
		t.Fatal("expected libraryPlaylists to be cleared")
	}
	if len(a.liked) != 0 {
		t.Fatal("expected liked to be cleared")
	}
	if a.playlists["LM"] != nil {
		t.Fatal("expected LM playlist to be deleted")
	}
	if a.route.page != pageHome {
		t.Fatalf("expected route pageHome after sign out, got %v", a.route.page)
	}
	if a.settingsModalOpen {
		t.Fatal("expected settingsModalOpen to be false")
	}
}

func TestDoubleClickTopBarMaximize(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// Double click header bar at top empty space
	tt.ClickAt(ui.Point{X: 300, Y: 20})
	tt.ClickAt(ui.Point{X: 300, Y: 20})
	tt.Frame()
}

func TestLoggedOutLibraryShowsLikedCard(t *testing.T) {
	a := newTestApp(t)
	a.profile = nil
	a.libraryItems = nil
	a.libraryPlaylists = nil
	a.route = route{page: pageLibrary}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("赞过的音乐") {
		t.Fatal("logged-out library should still show the liked music card")
	}
	if err := tt.Click("赞过的音乐"); err != nil {
		t.Fatalf("click liked card: %v", err)
	}
	tt.Frame()
	if a.route.page != pageLiked {
		t.Fatalf("liked card opened %+v, want pageLiked", a.route)
	}
	if tt.HasText("正在加载歌单...") {
		t.Fatal("logged-out liked page should not wait for a network playlist")
	}
}

func TestSidebarHidesLikedShortcut(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, text := range []string{"我的音乐库", "我喜欢的音乐"} {
		if tt.HasText(text) {
			t.Fatalf("sidebar still shows removed shortcut %q", text)
		}
	}
}

func TestSearchPodcastResults(t *testing.T) {
	a := newTestApp(t)
	r := route{page: pageSearch, query: "test", kind: ytmusic.SearchPodcasts}
	a.route = r
	a.searches[r] = &ytmusic.SearchResult{Podcasts: []ytmusic.CardItem{{
		ID:        "MPSPPLtest",
		Title:     "测试播客",
		Subtitle:  "测试主播",
		Type:      "podcast",
		Thumbnail: "",
	}}}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("播客") || !tt.HasText("测试播客") {
		t.Fatal("podcast search results did not render")
	}
	if err := tt.Click("测试播客"); err != nil {
		t.Fatalf("click podcast result: %v", err)
	}
	tt.Frame()
	if a.route.page != pagePlaylist || a.route.id != "MPSPPLtest" {
		t.Fatalf("podcast opened %+v", a.route)
	}
}

func TestSearchPodcastEpisodesUseTrackList(t *testing.T) {
	a := newTestApp(t)
	r := route{page: pageSearch, query: "test", kind: ytmusic.SearchPodcastEpisodes}
	a.route = r
	a.searches[r] = &ytmusic.SearchResult{Tracks: []ytmusic.Track{{
		ID: "episode1", Title: "测试分集", Video: true,
	}}}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("分集") || !tt.HasText("测试分集") {
		t.Fatal("podcast episode results did not render")
	}
}

func TestNowPlayingArtistLinkOpensArtist(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{
		ID:      "track1",
		Title:   "尘缘",
		Artists: []ytmusic.ArtistRef{{ID: "UCartist", Name: "罗文"}},
	}}, 0)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	// The player bar behind the overlay also shows the artist, so target the
	// link of the now-playing panel.
	if err := tt.Click("正在播放 · 罗文"); err != nil {
		t.Fatalf("click artist link: %v", err)
	}
	tt.Frame()
	if a.nowPlayingOpen {
		t.Fatal("artist link should close the now playing overlay")
	}
	if a.route.page != pageArtist || a.route.id != "UCartist" {
		t.Fatalf("route = %+v, want artist UCartist", a.route)
	}
}

func TestNowPlayingQueue(t *testing.T) {
	a := newTestApp(t)
	t1 := ytmusic.Track{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000}
	t2 := ytmusic.Track{ID: "track2", Title: "七里香", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 299000}
	t3 := ytmusic.Track{ID: "track3", Title: "搁浅", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 240000}
	a.pl.SetQueue([]ytmusic.Track{t1, t2, t3}, 0)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1600, 1000)
	tt.Frame()

	if !tt.HasText("待播清单") {
		t.Fatal("expected the queue tab")
	}
	if err := tt.Click("待播清单"); err != nil {
		t.Fatalf("click queue tab failed: %v", err)
	}
	tt.Frame()
	if !tt.HasText("搁浅") {
		t.Fatal("expected the queue pane to show 搁浅")
	}

	if err := tt.Click("搁浅"); err != nil {
		t.Fatalf("click queue item failed: %v", err)
	}
	tt.Frame()

	if a.pl.Current() == nil || a.pl.Current().ID != "track3" {
		t.Fatalf("expected queue click to play track3, got %+v", a.pl.Current())
	}
	if !tt.HasText("晴天") || !tt.HasText("七里香") {
		t.Error("the queue pane should keep listing the whole queue")
	}
}

func TestNowPlayingRelatedTab(t *testing.T) {
	a := newTestApp(t)
	current := ytmusic.Track{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000}
	a.pl.SetQueue([]ytmusic.Track{current}, 0)

	related := ytmusic.Track{ID: "related1", Title: "相关歌曲", Artists: []ytmusic.ArtistRef{{Name: "相关歌手"}}, DurationMs: 200000}
	playlist := ytmusic.CardItem{ID: "VLPL123", Title: "推荐歌单", Subtitle: "播放列表 • YouTube Music", Type: "playlist"}
	a.relatedSections = []ytmusic.Section{
		{Title: "你可能还喜欢", Items: []ytmusic.CardItem{{ID: related.ID, Title: related.Title, Subtitle: related.ArtistNames(), Type: "track", Track: &related}}},
		{Title: "推荐的播放列表", Items: []ytmusic.CardItem{playlist}},
	}
	a.relatedVideoID = current.ID
	a.relatedLoaded = true
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1600, 1000)
	tt.Frame()
	if tt.HasText("相关歌曲") {
		t.Fatal("related content should be hidden while another tab is active")
	}

	if err := tt.Click("相关推荐"); err != nil {
		t.Fatalf("click related tab failed: %v", err)
	}
	tt.Frame()
	for _, text := range []string{"相关歌曲", "推荐的播放列表", "推荐歌单"} {
		if !tt.HasText(text) {
			t.Fatalf("related tab is missing %q", text)
		}
	}
	if tt.HasText("你可能还喜欢") {
		t.Fatal("related tab should omit redundant YouMightAlsoLike heading")
	}

	tt.RightClickAt(pointAt(t, tt, "推荐歌单"))
	if !slices.Contains(tt.Menu(), locales.PlayThisPlaylist()) {
		t.Fatalf("a related playlist card has no play action: %v", tt.Menu())
	}
	tt.CloseMenu()

	if err := tt.Click("相关歌曲"); err != nil {
		t.Fatalf("click related track failed: %v", err)
	}
	if a.pl.Current() == nil || a.pl.Current().ID != "related1" {
		t.Fatalf("related track did not play: %+v", a.pl.Current())
	}

	if err := tt.Click("推荐歌单"); err != nil {
		t.Fatalf("click related playlist failed: %v", err)
	}
	if a.nowPlayingOpen {
		t.Error("opening a related playlist should close the now-playing view")
	}
	if a.route.page != pagePlaylist || a.route.id != "VLPL123" {
		t.Fatalf("route = %+v, want playlist VLPL123", a.route)
	}
}

// A podcast episode has the queue alone: no lyrics, and no related shelf —
// YouTube keeps the related page of the shows it comes from empty.
func TestPodcastNowPlayingHasNoLyricsTab(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{ID: "ep1", Title: "第 1 期", Podcast: true, Artists: []ytmusic.ArtistRef{{Name: "相声汇"}}, DurationMs: 2100000}}, 0)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1600, 1000)
	tt.Frame()
	for _, unwanted := range []string{"歌词", "相关推荐"} {
		if tt.HasText(unwanted) {
			t.Fatalf("a podcast offers a %q tab, texts: %v", unwanted, tt.Texts())
		}
	}
	if !tt.HasText("待播清单") {
		t.Fatalf("podcast tabs are missing 待播清单")
	}

	closed := newTestApp(t)
	closed.pl.SetQueue([]ytmusic.Track{{ID: "ep1", Title: "第 1 期", Podcast: true}}, 0)
	ct := ui.NewTester(closed.view, 1200, 800)
	ct.Frame()
	if _, ok := ct.Find("打开歌词"); ok {
		t.Fatal("a podcast keeps the lyrics button in the player bar")
	}
}

// The one tab a podcast has lists its queue, the episode playing included.
// Clicking an episode of a show that pages keeps the rest of the show coming:
// the queue takes the next pages as playback nears the end of this one.
func TestClickingAnEpisodeKeepsTheShowComing(t *testing.T) {
	a := newTestApp(t)
	eps := []ytmusic.Track{
		{ID: "ep1", Title: "第一段", Podcast: true},
		{ID: "ep2", Title: "第二段", Podcast: true},
		{ID: "ep3", Title: "第三段", Podcast: true},
	}
	a.playlists["MPSPPLshow"] = &ytmusic.Playlist{ID: "MPSPPLshow", Podcast: true, Continuation: "page2", Tracks: eps}
	a.route = route{page: pagePlaylist, id: "MPSPPLshow"}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("第三段"); err != nil {
		t.Fatalf("click the episode: %v", err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "ep3" {
		t.Fatalf("current = %+v, want the clicked episode", cur)
	}
	if !a.pl.Fed() {
		t.Fatal("the queue has no feed: the show stops at this page")
	}

	// A page that lists everything it says has no feed to attach.
	search := newTestApp(t)
	r := route{page: pageSearch, query: "相声", kind: ytmusic.SearchPodcastEpisodes}
	search.route = r
	search.searches[r] = &ytmusic.SearchResult{Tracks: eps}
	st := ui.NewTester(search.view, 1200, 900)
	st.Frame()
	if err := st.Click("第一段"); err != nil {
		t.Fatalf("click a search result: %v", err)
	}
	if search.pl.Fed() {
		t.Fatal("a search result queue expects a feed")
	}
}

// The byline inside Now Playing routes a podcast's show the way the player
// bar does: the show's page when the name carries it, a search of podcasts
// when it carries none — never a search of musicians.
func TestNowPlayingArtistLinkRoutesAPodcast(t *testing.T) {
	a := newTestApp(t)
	cur := ytmusic.Track{ID: "ep1", Title: "第 1 期", Podcast: true,
		Artists: []ytmusic.ArtistRef{{ID: "MPSPPLshow", Name: "相声汇"}}}
	a.pl.SetQueue([]ytmusic.Track{cur}, 0)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1600, 1000)
	tt.Frame()
	// The player bar behind the overlay shows the name too: target the
	// now-playing panel's own link.
	if err := tt.Click("正在播放 · 相声汇"); err != nil {
		t.Fatalf("click the show: %v", err)
	}
	if a.route.page != pagePlaylist || a.route.id != "MPSPPLshow" {
		t.Fatalf("the show opened %+v, want its page", a.route)
	}

	// No page named: the name is searched among podcasts.
	b := newTestApp(t)
	b.pl.SetQueue([]ytmusic.Track{{ID: "ep2", Title: "第 2 期", Podcast: true,
		Artists: []ytmusic.ArtistRef{{Name: "相声汇"}}}}, 0)
	b.setNowPlaying(true)
	bt := ui.NewTester(b.view, 1600, 1000)
	bt.Frame()
	if err := bt.Click("正在播放 · 相声汇"); err != nil {
		t.Fatalf("click the show's name: %v", err)
	}
	if b.route.page != pageSearch || b.route.kind != ytmusic.SearchPodcasts || b.route.query != "相声汇" {
		t.Fatalf("the name opened %+v, want a search of podcasts", b.route)
	}
}

func TestPodcastQueueTabShowsTheQueue(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{
		{ID: "ep1", Title: "第一段", Podcast: true, DurationMs: 2100000},
		{ID: "ep2", Title: "第二段", Podcast: true, DurationMs: 1900000},
	}, 0)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1600, 1000)
	tt.Frame()
	for _, want := range []string{"第一段", "第二段"} {
		if !tt.HasText(want) {
			t.Fatalf("the queue is missing %q, texts: %v", want, tt.Texts())
		}
	}
	if tt.HasText("相关推荐") {
		t.Fatal("a podcast has a related tab")
	}
}

func TestNowPlayingCloseAnimates(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{ID: "track1", Title: "晴天", DurationMs: 269000}}, 0)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("收起正在播放"); err != nil {
		t.Fatalf("click the close chevron: %v", err)
	}
	if a.nowPlayingOpen {
		t.Fatal("the close chevron should start the view closing")
	}

	// The page under it takes the clicks as soon as the view starts leaving.
	tt.Frame()
	if err := tt.Click("探索"); err != nil {
		t.Fatalf("click the page under the closing view: %v", err)
	}
	tt.Frame()
	if a.route.page != pageExplore {
		t.Fatalf("route = %v, want the page under the closing view", a.route.page)
	}

	// It sinks away on its own track: frames paint, and the window under it is
	// not built again.
	mid := tt.Stats()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	gone := tt.Stats()
	if gone.Painted == mid.Painted {
		t.Fatal("the exit painted no frame")
	}
	if made := gone.Made - mid.Made; made != 0 {
		t.Fatalf("%d nodes were built while the view sank away", made)
	}
	if run := gone.Bindings - mid.Bindings; run > 8 {
		t.Fatalf("%d bindings ran while the view sank away", run)
	}

	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if tt.HasText("收起正在播放") {
		t.Fatal("the view should be gone once its animation ends")
	}
	if a.nowPlayingOpen {
		t.Fatal("the view is still open after closing")
	}
}

func TestNowPlayingShowsMediaInfo(t *testing.T) {
	a := newTestApp(t)
	track := ytmusic.Track{
		ID:         "track1",
		Title:      "晴天",
		Artists:    []ytmusic.ArtistRef{{Name: "周杰伦"}},
		Album:      ytmusic.AlbumRef{Name: "叶惠美"},
		DurationMs: 269000,
	}
	a.pl.SetQueue([]ytmusic.Track{track}, 0)
	a.publishNowPlaying()

	info, ok := mygo.NowPlaying.Info()
	if !ok {
		t.Fatal("the system shows nothing for the track playing")
	}
	if info.Title != "晴天" || info.Artist != "周杰伦" || info.Album != "叶惠美" {
		t.Fatalf("info = %q / %q / %q", info.Title, info.Artist, info.Album)
	}
	if info.Duration != 269*time.Second {
		t.Fatalf("duration = %v, want 4m29s", info.Duration)
	}
	if info.State != mygo.PlaybackPaused {
		t.Fatalf("state = %v, want paused", info.State)
	}
	if info.Commands&mygo.MediaPlay == 0 || info.Commands&mygo.MediaNext == 0 || info.Commands&mygo.MediaSeek == 0 {
		t.Fatalf("commands = %v, want play, next and seek", info.Commands)
	}
}

func TestMediaKeysDriveThePlayer(t *testing.T) {
	a := newTestApp(t)
	t1 := ytmusic.Track{ID: "track1", Title: "晴天", DurationMs: 269000}
	t2 := ytmusic.Track{ID: "track2", Title: "七里香", DurationMs: 299000}
	a.pl.SetQueue([]ytmusic.Track{t1, t2}, 0)

	a.handleMediaCommand(mygo.MediaNext, 0)
	if cur := a.pl.Current(); cur == nil || cur.ID != "track2" {
		t.Fatalf("next played %+v, want track2", cur)
	}
	a.handleMediaCommand(mygo.MediaPrevious, 0)
	if cur := a.pl.Current(); cur == nil || cur.ID != "track1" {
		t.Fatalf("previous played %+v, want track1", cur)
	}
	a.handleMediaCommand(mygo.MediaSeek, 42*time.Second)
	if got := a.pl.Position(); got != 42*time.Second {
		t.Fatalf("seek moved to %v, want 42s", got)
	}
}

func TestPlayerBarQueueButtonOpensQueue(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{ID: "track1", Title: "晴天", DurationMs: 269000}}, 0)

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("打开播放队列"); err != nil {
		t.Fatalf("click queue button: %v", err)
	}
	tt.Frame()
	if !a.nowPlayingOpen || a.npPane != paneQueue {
		t.Fatalf("open = %v pane = %v, want the queue pane", a.nowPlayingOpen, a.npPane)
	}
}

func TestLyricsFollowPlayback(t *testing.T) {
	a := newTestApp(t)
	track := ytmusic.Track{ID: "track-lyrics", Title: "测试曲目", DurationMs: 300000}
	a.pl.SetQueue([]ytmusic.Track{track}, 0)
	a.pl.Seek(40 * time.Second)
	lines := make([]ytmusic.LyricLine, 40)
	for i := range lines {
		lines[i] = ytmusic.LyricLine{TimeMs: int64(i) * 2000, Text: fmt.Sprintf("第 %d 行歌词", i+1)}
	}
	a.lyrics = &ytmusic.Lyrics{Synced: true, Lines: lines}
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1400, 900)
	for range 60 {
		tt.Frame()
	}
	if a.npLyricsManual {
		t.Fatal("following playback should not read as a manual scroll")
	}
	if a.npLyricScroll.Y() <= 0 {
		t.Fatalf("lyrics did not follow the line sung: y=%v", a.npLyricScroll.Y())
	}
}

func TestPersistenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	oldUserDataDir := userDataDir
	userDataDir = func() (string, error) { return dir, nil }
	defer func() { userDataDir = oldUserDataDir }()

	a := newTestAppAt(t, dir)
	t1 := ytmusic.Track{ID: "track1", Title: "晴天", DurationMs: 269000}
	t2 := ytmusic.Track{ID: "track2", Title: "七里香", DurationMs: 299000}
	a.pl.SetQueue([]ytmusic.Track{t1, t2}, 1)
	a.pl.Seek(42 * time.Second)
	a.savePlayerSession()

	b := newTestAppAt(t, dir)
	b.restorePlayerSession()
	if b.pl.Current() == nil || b.pl.Current().ID != "track2" {
		t.Fatalf("restored current = %+v", b.pl.Current())
	}
	if got := b.pl.Position(); got != 42*time.Second {
		t.Fatalf("restored position = %v, want 42s", got)
	}

	a.libraryPlaylists = []ytmusic.PlaylistItem{{ID: "pl1", Title: "华语流行精选"}}
	a.playlists["LM"] = &ytmusic.Playlist{ID: "LM", Title: "赞过的音乐", Tracks: []ytmusic.Track{t1}}
	a.liked = []ytmusic.Track{t1}
	a.saveLibraryCache()

	c := newTestAppAt(t, dir)
	c.restoreLibraryCache()
	if len(c.libraryPlaylists) != 1 || c.libraryPlaylists[0].ID != "pl1" {
		t.Fatalf("restored playlists = %+v", c.libraryPlaylists)
	}
	if len(c.liked) != 1 || c.liked[0].ID != "track1" {
		t.Fatalf("restored liked = %+v", c.liked)
	}

	a.libraryPlaylists = []ytmusic.PlaylistItem{
		{ID: "SPunlimited", Title: "升级"},
		{ID: "FEmusic_home", Title: "首页"},
		{ID: "VLLM", Title: "赞过的音乐"},
	}
	a.saveLibraryCache()
	filtered := newTestAppAt(t, dir)
	filtered.restoreLibraryCache()
	if len(filtered.libraryPlaylists) != 1 || filtered.libraryPlaylists[0].ID != "VLLM" {
		t.Fatalf("filtered restored playlists = %+v, want only VLLM", filtered.libraryPlaylists)
	}

	c.deleteLibraryCache()
	d := newTestApp(t)
	d.restoreLibraryCache()
	if len(d.libraryPlaylists) != 0 || len(d.liked) != 0 {
		t.Fatal("deleted library cache should not restore")
	}
}

func TestPersistenceKeepsPlayNowQueueOrder(t *testing.T) {
	dir := t.TempDir()
	a := newTestAppAt(t, dir)
	a.pl.SetQueue([]ytmusic.Track{
		{ID: "v1", Title: "一"},
		{ID: "v2", Title: "二"},
		{ID: "v3", Title: "三"},
	}, 0)
	a.pl.PlayNow(ytmusic.Track{ID: "x1", Title: "插播"})
	a.savePlayerSession()

	b := newTestAppAt(t, dir)
	b.restorePlayerSession()
	view, at := b.pl.QueueView()
	ids := make([]string, len(view))
	for i, track := range view {
		ids[i] = track.ID
	}
	if want := []string{"v1", "x1", "v2", "v3"}; !slices.Equal(ids, want) || at != 1 {
		t.Fatalf("restored queue = %v at %d, want %v at 1", ids, at, want)
	}
	if cur := b.pl.Current(); cur == nil || cur.ID != "x1" {
		t.Fatalf("restored current = %+v, want x1", cur)
	}
	if remaining := len(view) - max(at+1, 0); remaining != 2 {
		t.Fatalf("queue tab would show %d songs after the current one, want 2", remaining)
	}
}

func TestLyricsManualScroll(t *testing.T) {
	a := newTestApp(t)
	track := ytmusic.Track{ID: "track-lyrics", Title: "测试曲目", Artists: []ytmusic.ArtistRef{{Name: "测试歌手"}}, DurationMs: 300000}
	a.pl.SetQueue([]ytmusic.Track{track}, 0)
	lines := make([]ytmusic.LyricLine, 40)
	for i := range lines {
		lines[i] = ytmusic.LyricLine{TimeMs: int64(i) * 5000, Text: fmt.Sprintf("第 %d 行歌词", i+1)}
	}
	a.lyrics = &ytmusic.Lyrics{Synced: true, Lines: lines}
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()

	box, ok := tt.Find("歌词内容")
	if !ok {
		t.Fatal("lyrics pane not found")
	}
	if a.npLyricScroll.MaxY() <= 0 {
		t.Fatal("lyrics did not overflow, nothing to scroll")
	}

	tt.Scroll(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}, 0, 160)
	tt.Frame()
	if !a.npLyricsManual {
		t.Fatal("scrolling lyrics should pause auto-follow")
	}
	if a.npLyricScroll.Y() <= 0 {
		t.Fatal("lyrics did not scroll")
	}

	tt.Frame()
	if !a.npLyricsManual {
		t.Fatal("manually scrolled lyrics should stay put")
	}

	if err := tt.Click("跟随播放"); err != nil {
		t.Fatalf("click follow button failed: %v", err)
	}
	tt.Frame()
	if a.npLyricsManual {
		t.Fatal("follow button should resume auto-follow")
	}
}

func TestPlayerBarLoadingState(t *testing.T) {
	a := newTestApp(t)
	started := make(chan struct{})
	release := make(chan struct{})
	a.pl.Resolve = func(ctx context.Context, track ytmusic.Track) (*ytmusic.StreamInfo, error) {
		close(started)
		<-release
		return nil, context.Canceled
	}
	a.pl.SetQueue([]ytmusic.Track{{ID: "track-loading", Title: "加载中的歌曲"}}, 0)
	<-started
	defer close(release)

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if !tt.HasText("加载中...") {
		t.Fatal("expected a loading indicator in the progress row")
	}
	if _, ok := tt.Find("暂停"); !ok {
		t.Fatal("play button should show the pause state while loading")
	}

	if err := tt.Click("暂停"); err != nil {
		t.Fatalf("pause during loading failed: %v", err)
	}
	tt.Frame()

	if _, ok := tt.Find("播放"); !ok {
		t.Fatal("play button should return to play after pausing the pending load")
	}
	if !tt.HasText("加载中...") {
		t.Fatal("loading indicator should remain while the stream is loading")
	}
}

func TestPlayerLikeButtonNearTitle(t *testing.T) {
	a := newTestApp(t)
	track := ytmusic.Track{ID: "track-like", Title: "测试曲目", Artists: []ytmusic.ArtistRef{{Name: "测试歌手"}}, DurationMs: 180000}
	a.pl.SetQueue([]ytmusic.Track{track}, 0)

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	title, ok := tt.Find("测试曲目")
	if !ok {
		t.Fatal("player bar did not show the track title")
	}
	like, ok := tt.Find("喜欢 测试曲目")
	if !ok {
		t.Fatal("player bar did not show the like button")
	}
	if like.X <= title.X {
		t.Fatalf("like button x=%.0f is not after the title x=%.0f", like.X, title.X)
	}
	if gap := like.X - (title.X + title.W); gap > 30 {
		t.Fatalf("like button is %.0f px from the title, want it next to the track info", gap)
	}
}

func TestNowPlayingAndLyrics(t *testing.T) {
	a := newTestApp(t)
	t1 := ytmusic.Track{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000}
	a.pl.SetQueue([]ytmusic.Track{t1}, 0)

	a.lyrics = &ytmusic.Lyrics{
		Synced: true,
		Lines: []ytmusic.LyricLine{
			{TimeMs: 0, Text: "故事的小黄花"},
			{TimeMs: 15000, Text: "从出生那年就飘着"},
		},
	}
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// Verify track info is rendered
	if !tt.HasText("故事的小黄花") {
		t.Fatal("expected lyrics text '故事的小黄花' in Now Playing view")
	}
}

func TestIdleFrameBudget(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	before := tt.Stats()
	tt.Advance(2 * time.Second)
	after := tt.Stats()
	if frames := after.Frames - before.Frames; frames > 2 {
		t.Errorf("app ran %d frames while idle", frames)
	}
	if bindings := after.Bindings - before.Bindings; bindings > 0 {
		t.Errorf("app ran %d bindings while idle", bindings)
	}
}

func TestRenderScenes(t *testing.T) {
	outDir := t.TempDir()
	_ = os.MkdirAll(outDir, 0o755)

	scenes := []struct {
		name string
		prep func(a *app)
		dark bool
	}{
		{
			name: "home-dark",
			prep: func(a *app) { a.open(route{page: pageHome}) },
			dark: true,
		},
		{
			name: "home-light",
			prep: func(a *app) { a.open(route{page: pageHome}) },
			dark: false,
		},
		{
			name: "playlist",
			prep: func(a *app) {
				a.open(route{page: pagePlaylist, id: "pl1"})
				a.playlistRefreshing = map[string]bool{}
			},
			dark: true,
		},
		{
			name: "now-playing",
			prep: func(a *app) {
				t1 := ytmusic.Track{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000}
				a.pl.SetQueue([]ytmusic.Track{t1}, 0)
				a.lyrics = &ytmusic.Lyrics{
					Synced: true,
					Lines:  []ytmusic.LyricLine{{TimeMs: 0, Text: "故事的小黄花"}, {TimeMs: 15000, Text: "从出生那年就飘着"}},
				}
				a.setNowPlaying(true)
			},
			dark: true,
		},
		{
			name: "now-playing-queue",
			prep: func(a *app) {
				t1 := ytmusic.Track{ID: "track1", Title: "晴天", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 269000}
				t2 := ytmusic.Track{ID: "track2", Title: "七里香", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 299000}
				t3 := ytmusic.Track{ID: "track3", Title: "搁浅", Artists: []ytmusic.ArtistRef{{Name: "周杰伦"}}, DurationMs: 240000}
				a.pl.SetQueue([]ytmusic.Track{t1, t2, t3}, 0)
				a.setNowPlaying(true)
			},
			dark: true,
		},
	}

	for _, sc := range scenes {
		a := newTestApp(t)
		sc.prep(a)
		tt := ui.NewTester(a.view, 1200, 800)
		tt.SetDark(sc.dark)
		tt.Frame()

		img := tt.Image()
		if img != nil {
			f, err := os.Create(filepath.Join(outDir, sc.name+".png"))
			if err == nil {
				_ = png.Encode(f, img)
				f.Close()
			}
		}
	}
}

// TestLikedPlaylistShowsCachedSongs checks the liked playlist the library
// lists by YouTube's own ID, which is not the LM the cached songs live under:
// the page must play the songs it has rather than wait forever for a playlist
// it never fetches.
func TestLikedPlaylistShowsCachedSongs(t *testing.T) {
	a := newTestApp(t)
	a.profile = &ytmusic.Profile{Name: "测试用户"}
	a.liked = []ytmusic.Track{
		{ID: "track1", Title: "晴天"},
		{ID: "track2", Title: "七里香"},
	}
	a.open(route{page: pagePlaylist, id: "VLLM"})

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("播放全部 (2 首)"); err != nil {
		t.Fatalf("liked playlist did not render its songs: %v", err)
	}
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.Title != "晴天" {
		t.Fatalf("playing the liked songs started %+v", cur)
	}
	if got := len(a.pl.Queue()); got != 2 {
		t.Fatalf("queue = %d tracks, want 2", got)
	}
}

// TestLikedPlaylistFetchesWhenEmpty checks that a liked page with nothing
// cached asks for the songs, and that the answered page plays them.
func TestLikedPlaylistFetchesWhenEmpty(t *testing.T) {
	a := newTestApp(t)
	a.profile = &ytmusic.Profile{Name: "测试用户"}
	asked := make(chan struct{}, 1)
	old := browseLikedSongs
	browseLikedSongs = func(ctx context.Context) (*ytmusic.Playlist, error) {
		asked <- struct{}{}
		return &ytmusic.Playlist{ID: "LM", Title: "赞过的音乐"}, nil
	}
	t.Cleanup(func() { browseLikedSongs = old })

	a.loadLiked()
	select {
	case <-asked:
	case <-time.After(2 * time.Second):
		t.Fatal("the liked page did not ask for the songs")
	}
	if !a.likedLoading {
		t.Fatal("a page waiting for the liked songs does not know it is loading")
	}

	// What the fetch's callback does once the window takes it.
	a.likedLoading = false
	a.playlists["LM"] = &ytmusic.Playlist{ID: "LM", Title: "赞过的音乐", Tracks: []ytmusic.Track{{ID: "track1", Title: "晴天"}}}
	a.liked = append([]ytmusic.Track(nil), a.playlists["LM"].Tracks...)

	a.open(route{page: pagePlaylist, id: "VLLM"})
	a.likedLoading = false
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("播放全部 (1 首)"); err != nil {
		t.Fatalf("liked playlist did not render the fetched songs: %v", err)
	}
	if cur := a.pl.Current(); cur == nil || cur.Title != "晴天" {
		t.Fatalf("playing the liked songs started %+v", cur)
	}
}

// TestRestoredQueueLearnsItsPodcasts checks the kind a queue saved before a
// track carried it: its episodes still play from their show's feed.
func TestRestoredQueueLearnsItsPodcasts(t *testing.T) {
	dir := t.TempDir()
	a := newTestAppAt(t, dir)
	saved := player.Session{Queue: []ytmusic.Track{
		{ID: "ep", Title: "《生活.COM》郭德纲 于谦", Thumbnail: "https://lh3.googleusercontent.com/youtube-podcasts-ingestion-proxy/ALXq/episode.jpg"},
		{ID: "song", Title: "晴天", Thumbnail: "https://lh3.googleusercontent.com/abc/song.jpg"},
	}}
	data, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "player.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	a.restorePlayerSession()
	queue := a.pl.Queue()
	if len(queue) != 2 || !queue[0].Podcast || queue[1].Podcast {
		t.Fatalf("restored queue = %+v", queue)
	}
}

func TestPullToRefreshHomeAndPlaylist(t *testing.T) {
	releaseHome := make(chan struct{})
	releasePL := make(chan struct{})
	var homeCalls, plCalls int

	h := newAuditHarness(t, appRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := readJSONBody(req)
		bid, _ := body["browseId"].(string)
		switch bid {
		case "FEmusic_home":
			homeCalls++
			<-releaseHome
			return jsonHTTPResponse(req, `{"contents":{"singleColumnBrowseResultsRenderer":{"tabs":[{"tabRenderer":{"content":{"sectionListRenderer":{"contents":[{
				"musicCarouselShelfRenderer":{
					"header":{"musicCarouselShelfBasicHeaderRenderer":{"title":{"runs":[{"text":"刷新后的推荐"}]}}},
					"contents":[{"musicTwoRowItemRenderer":{
						"title":{"runs":[{"text":"新歌速递"}]},
						"subtitle":{"runs":[{"text":"林俊杰"}]},
						"navigationEndpoint":{"browseEndpoint":{"browseId":"VLPLnew1"}}
					}}]
				}
			}]}}}}]}}}`), nil
		case "VLpl1", "pl1":
			plCalls++
			<-releasePL
			return jsonHTTPResponse(req, makePlaylistPageJSON("华语流行精选", "2 首歌曲", "fresh", 1, 2, "")), nil
		}
		return jsonHTTPResponse(req, `{}`), nil
	}))
	a := h.app
	a.homeSections = []ytmusic.Section{{
		Title: "旧推荐",
		Items: []ytmusic.CardItem{{ID: "pl1", Title: "华语流行精选", Type: "playlist"}},
	}}
	a.playlists["pl1"] = &ytmusic.Playlist{
		ID:     "pl1",
		Title:  "华语流行精选",
		Tracks: []ytmusic.Track{{ID: "old1", Title: "旧歌"}},
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	tt.Scroll(ui.Point{X: 50, Y: 200}, 0, -120)
	tt.Frame()
	if tt.HasText("下拉刷新") || tt.HasText("正在刷新...") {
		t.Fatal("sidebar scroll triggered pull-to-refresh")
	}

	tt.Scroll(ui.Point{X: 600, Y: 200}, 0, -40)
	tt.Frame()
	if !tt.HasText("下拉刷新") {
		t.Fatal("expected pull-to-refresh hint on partial pull")
	}
	if homeCalls != 0 {
		t.Fatalf("homeCalls = %d, want 0 on partial pull", homeCalls)
	}

	tt.Scroll(ui.Point{X: 600, Y: 200}, 0, -60)
	tt.Frame()
	if !tt.HasText("正在刷新...") {
		t.Fatal("expected refreshing indicator after crossing pull threshold")
	}
	close(releaseHome)
	h.waitUntil(t, 2*time.Second, "home refreshed", func() bool {
		tt.Frame()
		return len(a.homeSections) == 1 && a.homeSections[0].Title == "刷新后的推荐" && !a.homeLoading
	})
	if homeCalls != 1 {
		t.Fatalf("homeCalls = %d, want 1", homeCalls)
	}
	tt.Frame()
	if tt.HasText("正在刷新...") {
		t.Fatal("refreshing banner remained visible after home refresh finished")
	}

	a.route = route{page: pagePlaylist, id: "pl1"}
	a.touch()
	tt.Frame()
	if !tt.HasText("旧歌") {
		t.Fatal("expected existing playlist track before refresh")
	}

	a.trackListScroll("playlist:pl1").ScrollTo(0, 120)
	tt.Frame()
	tt.Scroll(ui.Point{X: 600, Y: 200}, 0, -120)
	tt.Frame()
	if plCalls != 0 {
		t.Fatalf("plCalls = %d, want 0 while scrolled down", plCalls)
	}

	a.trackListScroll("playlist:pl1").ScrollTo(0, 0)
	tt.Frame()
	a.pullWasDownAt = time.Time{}
	a.pullFired = false
	a.pullRaw = 0
	a.pullAt = time.Time{}
	tt.Scroll(ui.Point{X: 600, Y: 200}, 0, -50)
	tt.Scroll(ui.Point{X: 600, Y: 200}, 0, -50)
	tt.Frame()
	if !tt.HasText("正在刷新...") || !tt.HasText("旧歌") {
		t.Fatal("expected refreshing indicator alongside existing playlist tracks")
	}
	close(releasePL)
	h.waitUntil(t, 2*time.Second, "playlist refreshed", func() bool {
		tt.Frame()
		pl := a.playlists["pl1"]
		return pl != nil && len(pl.Tracks) == 2 && pl.Tracks[0].ID == "fresh-1" && !a.playlistRefreshing["pl1"]
	})
	if plCalls != 1 {
		t.Fatalf("plCalls = %d, want 1", plCalls)
	}
}

func TestRefreshButtonAndShortcutRefreshLiked(t *testing.T) {
	var likedCalls int
	old := browseLikedSongs
	browseLikedSongs = func(ctx context.Context) (*ytmusic.Playlist, error) {
		likedCalls++
		return &ytmusic.Playlist{
			ID:     "LM",
			Title:  "赞过的音乐",
			Tracks: []ytmusic.Track{{ID: fmt.Sprintf("liked-%d", likedCalls), Title: fmt.Sprintf("喜欢的歌 %d", likedCalls)}},
		}, nil
	}
	t.Cleanup(func() { browseLikedSongs = old })

	h := newAuditHarness(t, appRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return jsonHTTPResponse(req, `{}`), nil
	}))
	a := h.app
	a.profile = &ytmusic.Profile{Name: "Leo"}
	a.liked = []ytmusic.Track{{ID: "old-liked", Title: "旧喜欢"}}
	a.playlists["LM"] = &ytmusic.Playlist{ID: "LM", Title: "赞过的音乐", Tracks: a.liked}
	a.route = route{page: pageLiked}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("刷新"); err != nil {
		t.Fatalf("click refresh button: %v", err)
	}
	h.waitUntil(t, 2*time.Second, "liked refreshed by button", func() bool {
		tt.Frame()
		return len(a.liked) == 1 && a.liked[0].ID == "liked-1" && !a.likedLoading
	})

	tt.Key(ui.Cmd, ui.KeyR)
	h.waitUntil(t, 2*time.Second, "liked refreshed by shortcut", func() bool {
		tt.Frame()
		return len(a.liked) == 1 && a.liked[0].ID == "liked-2" && !a.likedLoading
	})
}

// TestNavigatingAfterNowPlayingCloses: what the layer covered catches up
// once it leaves, so the sidebar and the page take their clicks again.
func TestNavigatingAfterNowPlayingCloses(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{ID: "track1", Title: "晴天", DurationMs: 269000}}, 0)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	a.setNowPlaying(true)
	tt.Frame()
	// A rebuild while it covers the page, as a loading lyric or cover does.
	a.touch()
	tt.Frame()
	a.setNowPlaying(false)
	tt.Frame()

	if err := tt.Click("探索"); err != nil {
		t.Fatalf("click the sidebar: %v", err)
	}
	tt.Frame()
	if a.route.page != pageExplore {
		t.Fatalf("route = %v, want the page the sidebar names", a.route.page)
	}
	if tt.HasText("为您推荐") {
		t.Fatal("the page under the layer kept its old content after the click")
	}

	// Back works too, as the page under the layer follows its rebuilds.
	a.back()
	a.touch()
	tt.Frame()
	if a.route.page != pageHome {
		t.Fatalf("route = %v after back, want home", a.route.page)
	}
}

// TestPlayerBarRedrawsForNowPlaying: the bar lights the queue or the lyrics
// for the view that shows, so opening and closing it redraws the bar even
// though nothing else about the bar changed.
func TestPlayerBarRedrawsForNowPlaying(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue([]ytmusic.Track{{ID: "track1", Title: "晴天", DurationMs: 269000}}, 0)

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	for _, open := range []bool{true, false} {
		before := tt.Stats()
		a.setNowPlaying(open)
		tt.Frame()
		if made := tt.Stats().Made; made == before.Made {
			t.Fatalf("setNowPlaying(%v) left the bar drawing the state it had", open)
		}
	}
	if a.nowPlayingOpen {
		t.Fatal("the view should be closed")
	}
}

// TestPlaybackErrorShowsWhy: a track that does not play says so, and the bar
// leaves the state the load put it in instead of keeping it.
func TestPlaybackErrorShowsWhy(t *testing.T) {
	a := newTestApp(t)
	uiQ := queueOnTest(t, a)
	a.pl.Resolve = func(ctx context.Context, tr ytmusic.Track) (*ytmusic.StreamInfo, error) {
		return nil, ytmusic.ErrUnavailable
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	a.pl.SetQueue([]ytmusic.Track{{ID: "track1", Title: "晴天", DurationMs: 269000}}, 0)
	waitOnTest(t, uiQ, "the failed load", func() bool { return !a.pl.Loading() })
	tt.Frame()
	if !tt.HasText(locales.PlaybackUnavailable()) {
		t.Fatal("the window did not say why the track did not play")
	}
}

// TestPlayerBarLeavesLoading: a load that ends while the player stays paused
// changes neither the track nor the play button, and the bar still has to
// drop the "loading" line it drew.
func TestPlayerBarLeavesLoading(t *testing.T) {
	a := newTestApp(t)
	uiQ := queueOnTest(t, a)
	release := make(chan struct{})
	a.pl.Resolve = func(ctx context.Context, tr ytmusic.Track) (*ytmusic.StreamInfo, error) {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return nil, errors.New("offline")
	}
	// A failure redraws the bar on its own: leave it out, so only the
	// loading state is left to carry the end of the load.
	a.pl.Error = nil
	a.pl.SetQueue([]ytmusic.Track{{ID: "track1", Title: "晴天", DurationMs: 269000}}, 0)
	a.pl.Pause()
	drainOnTest(t, uiQ)

	before := a.chromeSig.Peek()
	close(release)
	waitOnTest(t, uiQ, "the end of the load", func() bool {
		return !a.pl.Loading() && a.chromeSig.Peek() != before
	})
}

// TestPlayerBarFollowsLoading: the bar draws "loading" from the player, and
// follows it through the chrome's signal as the load starts and ends.
func TestPlayerBarFollowsLoading(t *testing.T) {
	a := newTestApp(t)
	uiQ := queueOnTest(t, a)
	release := make(chan struct{})
	a.pl.Resolve = func(ctx context.Context, tr ytmusic.Track) (*ytmusic.StreamInfo, error) {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return nil, errors.New("offline")
	}
	defer close(release)

	// SetQueue starts the track at once: the load begins before the bar has
	// drawn anything, so the signal it follows has to carry it.
	before := a.chromeSig.Peek()
	a.pl.SetQueue([]ytmusic.Track{{ID: "track1", Title: "晴天", DurationMs: 269000}}, 0)
	waitOnTest(t, uiQ, "the loading state", func() bool {
		return a.chromeSig.Peek() != before
	})
}

// queueOnTest makes the app's posted work wait for the test's own goroutine,
// as the window's thread runs it: a load's callback and a frame never race.
func queueOnTest(t *testing.T, a *app) chan func() {
	t.Helper()
	uiQ := make(chan func(), 256)
	a.postFn = func(fn func()) {
		select {
		case uiQ <- fn:
		default:
			t.Error("posted work overflowed")
		}
	}
	return uiQ
}

// drainOnTest runs what the app posted, and reports whether it ran anything.
func drainOnTest(t *testing.T, uiQ chan func()) bool {
	t.Helper()
	ran := false
	for {
		select {
		case fn := <-uiQ:
			fn()
			ran = true
		default:
			return ran
		}
	}
}

// waitOnTest runs what the app posted until the test's condition holds.
func waitOnTest(t *testing.T, uiQ chan func(), desc string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		drainOnTest(t, uiQ)
		if done() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", desc)
		}
		time.Sleep(time.Millisecond)
	}
}

// queueOf makes tracks titled in order, to tell which rows a pane built.
func queueOf(n int) []ytmusic.Track {
	tracks := make([]ytmusic.Track, n)
	for i := range tracks {
		tracks[i] = ytmusic.Track{
			ID:         fmt.Sprintf("queue-%d", i),
			Title:      fmt.Sprintf("歌曲 %d", i),
			Artists:    []ytmusic.ArtistRef{{Name: "歌手"}},
			DurationMs: 180000,
		}
	}
	return tracks
}

// TestQueuePaneBuildsOnlyVisibleRows: the queue shows the rows in view, not
// every song after them.
func TestQueuePaneBuildsOnlyVisibleRows(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue(queueOf(200), 0)
	a.npPane = paneQueue
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1200, 800)
	for range 5 {
		tt.Frame()
	}
	if !tt.HasText("歌曲 0") {
		t.Fatal("the first row of the queue did not show")
	}
	if tt.HasText("歌曲 150") {
		t.Fatal("the pane built rows far below what it shows")
	}
	built := 0
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "歌曲 ") {
			built++
		}
	}
	if built > 30 {
		t.Fatalf("the pane built %d rows for the few it shows", built)
	}
}

// TestQueuePaneOpensAtWhatPlays: opening the queue from a song deep in it
// starts the list where that song is, not at the top.
func TestQueuePaneOpensAtWhatPlays(t *testing.T) {
	a := newTestApp(t)
	a.pl.SetQueue(queueOf(200), 120)
	a.choosePane(paneQueue)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1200, 800)
	for range 5 {
		tt.Frame()
	}
	if !tt.HasText("歌曲 120") {
		t.Fatal("the queue did not scroll to what plays")
	}
	if tt.HasText("歌曲 0") {
		t.Fatal("the queue stayed at its top")
	}
}

func TestQueuePaneKeepsItsPlaceWhenChoosingATrack(t *testing.T) {
	a := newTestApp(t)
	uiQ := queueOnTest(t, a)
	a.pl.SetQueue(queueOf(20), 5)
	a.choosePane(paneQueue)
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1200, 800)
	waitOnTest(t, uiQ, "the player to report the queued track", func() bool {
		return a.uiTrackID == "queue-5"
	})
	frames(tt, 5)
	before := a.npQueueScroll.Y()
	if before == 0 {
		t.Fatal("the queue did not open scrolled to the song playing")
	}

	if err := tt.Click("歌曲 6"); err != nil {
		t.Fatalf("click the next song in the queue: %v", err)
	}
	waitOnTest(t, uiQ, "the player to report the chosen track", func() bool {
		return a.uiTrackID == "queue-6"
	})
	frames(tt, 5)
	if got := a.pl.At(); got != 6 {
		t.Fatalf("playing index = %d, want 6", got)
	}
	if after := a.npQueueScroll.Y(); after != before {
		t.Fatalf("the queue scrolled from %v to %v after choosing a visible song", before, after)
	}
	if !tt.HasText("歌曲 6") {
		t.Fatal("the song chosen is no longer where the queue shows")
	}
}

// frames lays out and paints what the app made since the last frame.
func frames(tt *ui.Tester, n int) {
	for range n {
		tt.Frame()
	}
}

// madeSince counts the nodes the app built anew since it had made n
// remakes: the ones that replaced what showed, not the first of a dynamic.
func madeSince(tt *ui.Tester, n int) int {
	made := 0
	for _, r := range tt.Remakes()[n:] {
		if r.Remade() {
			made += r.Made
		}
	}
	return made
}

// TestQuietUpdatesRemakeNothing: a volume move or a seek moves the sound
// alone. The bar and the buttons follow their signals, and nothing is built
// anew on the way.
func TestQuietUpdatesRemakeNothing(t *testing.T) {
	a := newTestApp(t)
	uiQ := queueOnTest(t, a)
	a.pl.SetQueue([]ytmusic.Track{{ID: "track1", Title: "晴天", DurationMs: 269000}}, 0)

	tt := ui.NewTester(a.view, 1200, 800)
	drainOnTest(t, uiQ)
	frames(tt, 3)
	if tt.Remakes() == nil {
		t.Skip("the build has no inspector to count remakes")
	}

	for _, step := range []struct {
		name string
		do   func()
		// budget is the one node the volume icon takes when its level
		// changes, and nothing else.
		budget int
	}{
		{"a volume move", func() { a.pl.SetVolume(0.35) }, 1},
		{"a seek", func() { a.pl.Seek(30 * time.Second) }, 0},
	} {
		n := len(tt.Remakes())
		step.do()
		drainOnTest(t, uiQ)
		frames(tt, 3)
		if made := madeSince(tt, n); made > step.budget {
			t.Errorf("%s built %d nodes anew, budget %d", step.name, made, step.budget)
			for _, r := range tt.Remakes()[n:] {
				if r.Remade() {
					t.Logf("  %d at %s", r.Made, r.At)
				}
			}
		}
	}
}

// TestNowPlayingToggleRemakesOnlyTheChrome: opening or closing Now Playing
// redraws the bar and its buttons, not the page the layer covers.
func TestNowPlayingToggleRemakesOnlyTheChrome(t *testing.T) {
	a := newTestApp(t)
	uiQ := queueOnTest(t, a)
	a.pl.SetQueue([]ytmusic.Track{{ID: "track1", Title: "晴天", DurationMs: 269000}}, 0)

	tt := ui.NewTester(a.view, 1200, 800)
	drainOnTest(t, uiQ)
	frames(tt, 3)
	if tt.Remakes() == nil {
		t.Skip("the build has no inspector to count remakes")
	}

	// A full refresh is what a toggle has to stay well under: it rebuilds
	// the sidebar, the page, the bar and the layer's buttons.
	n := len(tt.Remakes())
	a.touch()
	frames(tt, 3)
	full := madeSince(tt, n)
	if full == 0 {
		t.Fatal("a refresh built nothing, so nothing can be measured")
	}

	for _, open := range []bool{true, false} {
		n := len(tt.Remakes())
		a.setNowPlaying(open)
		frames(tt, 3)
		made := madeSince(tt, n)
		if made == 0 {
			t.Fatalf("setNowPlaying(%v) never redrew the bar", open)
		}
		if made >= full/2 {
			t.Fatalf("setNowPlaying(%v) built %d nodes, a full refresh builds %d", open, made, full)
		}
	}
}

// TestCardSubtitleLinksTheArtist: a shelf card says "Artist • Views", and
// clicking the name opens the artist instead of the card's own page.
func TestCardSubtitleLinksTheArtist(t *testing.T) {
	a := newTestApp(t)
	a.homeSections = []ytmusic.Section{{
		Title: "再听一遍",
		Items: []ytmusic.CardItem{{
			ID:       "VLmature",
			Title:    "成熟味歌单",
			Subtitle: "HaHa Lin • 播放次数: 1853万",
			Type:     "playlist",
			Artists:  []ytmusic.ArtistRef{{ID: "UCartist1", Name: "HaHa Lin"}},
		}},
	}}

	tt := ui.NewTester(a.view, 1200, 800)
	for range 3 {
		tt.Frame()
	}
	name, ok := tt.Find("HaHa Lin")
	if !ok {
		t.Fatal("the card did not show the artist's name")
	}
	tail, ok := tt.Find("播放次数: 1853万")
	if !ok {
		t.Fatal("the card did not show the rest of the subtitle")
	}
	if tail.X+tail.W > name.X+150+1 {
		t.Fatalf("the subtitle runs past the card: %v past %v", tail, name)
	}
	if err := tt.Click("HaHa Lin"); err != nil {
		t.Fatalf("click the artist in the subtitle: %v", err)
	}
	tt.Frame()
	if a.route.page != pageArtist || a.route.id != "UCartist1" {
		t.Fatalf("route = %+v, want the artist's page", a.route)
	}

	// The rest of the card still opens what it names.
	a.route = route{page: pageHome}
	a.touch()
	for range 3 {
		tt.Frame()
	}
	if err := tt.Click("成熟味歌单"); err != nil {
		t.Fatalf("click the card: %v", err)
	}
	tt.Frame()
	if a.route.page != pagePlaylist || a.route.id != "VLmature" {
		t.Fatalf("route = %+v, want the playlist", a.route)
	}
}

// TestNowPlayingRowLinksTheArtist: a row of the queue or the related shelf
// says the artist under the title, and the name opens the artist's page.
func TestNowPlayingRowLinksTheArtist(t *testing.T) {
	a := newTestApp(t)
	tracks := []ytmusic.Track{{
		ID:         "track1",
		Title:      "晴天",
		Artists:    []ytmusic.ArtistRef{{ID: "UCjay", Name: "周杰伦"}},
		DurationMs: 269000,
	}}
	a.pl.SetQueue(tracks, 0)
	a.npPane = paneQueue
	a.setNowPlaying(true)

	tt := ui.NewTester(a.view, 1200, 800)
	frames(tt, 5)
	if err := tt.Click("周杰伦"); err != nil {
		t.Fatalf("click the artist under a queue row: %v", err)
	}
	tt.Frame()
	if a.route.page != pageArtist || a.route.id != "UCjay" {
		t.Fatalf("route = %+v, want the artist's page", a.route)
	}
	if a.nowPlayingOpen {
		t.Fatal("the layer stayed over the page it opened")
	}
}
