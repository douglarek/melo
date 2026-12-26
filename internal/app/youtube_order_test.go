package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/ytmusic"
)

func ytRuns(text string) map[string]any {
	return map[string]any{"runs": []any{map[string]any{"text": text}}}
}

func ytTwoRow(title, browseID string) map[string]any {
	return map[string]any{"musicTwoRowItemRenderer": map[string]any{
		"title":              ytRuns(title),
		"navigationEndpoint": map[string]any{"browseEndpoint": map[string]any{"browseId": browseID}},
	}}
}

func ytVideoCard(title, videoID string) map[string]any {
	return map[string]any{"musicTwoRowItemRenderer": map[string]any{
		"title":              ytRuns(title),
		"navigationEndpoint": map[string]any{"watchEndpoint": map[string]any{"videoId": videoID}},
	}}
}

func ytMultiRow(title, videoID string) map[string]any {
	return map[string]any{"musicMultiRowListItemRenderer": map[string]any{
		"title":       ytRuns(title),
		"secondTitle": ytRuns("播客 • 45分钟"),
		"onTap":       map[string]any{"watchEndpoint": map[string]any{"videoId": videoID}},
	}}
}

func ytShortcut(title, browseID string) map[string]any {
	return map[string]any{"musicNavigationButtonRenderer": map[string]any{
		"buttonText":   ytRuns(title),
		"clickCommand": map[string]any{"browseEndpoint": map[string]any{"browseId": browseID}},
	}}
}

func ytCarousel(title string, items ...any) map[string]any {
	return map[string]any{"musicCarouselShelfRenderer": map[string]any{
		"header": map[string]any{"musicCarouselShelfBasicHeaderRenderer": map[string]any{
			"title": ytRuns(title),
		}},
		"contents": items,
	}}
}

func ytSectionRoot(sectionList map[string]any) []byte {
	root := map[string]any{"contents": map[string]any{"singleColumnBrowseResultsRenderer": map[string]any{"tabs": []any{
		map[string]any{"tabRenderer": map[string]any{"content": map[string]any{"sectionListRenderer": sectionList}}},
	}}}}
	b, _ := json.Marshal(root)
	return b
}

func ytHomePage(sectionTitles []string, token string) []byte {
	var contents []any
	for _, title := range sectionTitles {
		contents = append(contents, ytCarousel(title, ytTwoRow("歌曲", "vid")))
	}
	sl := map[string]any{"contents": contents}
	if token != "" {
		sl["continuations"] = []any{map[string]any{"nextContinuationData": map[string]any{"continuation": token}}}
	}
	return ytSectionRoot(sl)
}

func ytHomeContinuation(sectionTitles []string, token string) []byte {
	var contents []any
	for _, title := range sectionTitles {
		contents = append(contents, ytCarousel(title, ytTwoRow("歌曲", "vid")))
	}
	cont := map[string]any{"contents": contents}
	if token != "" {
		cont["continuations"] = []any{map[string]any{"nextContinuationData": map[string]any{"continuation": token}}}
	}
	b, _ := json.Marshal(map[string]any{"continuationContents": map[string]any{"sectionListContinuation": cont}})
	return b
}

// The home feed's sections keep the order YouTube returns them in, across
// every continuation page.
func TestHomeKeepsFeedOrderAcrossPages(t *testing.T) {
	h := newAuditHarness(t, appRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := readJSONBody(req)
		if bid, _ := body["browseId"].(string); bid == "FEmusic_home" {
			return jsonHTTPResponse(req, string(ytHomePage([]string{"第一页"}, "token-2"))), nil
		}
		switch token, _ := body["continuation"].(string); token {
		case "token-2":
			return jsonHTTPResponse(req, string(ytHomeContinuation([]string{"第二页"}, "token-3"))), nil
		case "token-3":
			return jsonHTTPResponse(req, string(ytHomeContinuation([]string{"第三页"}, ""))), nil
		}
		return jsonHTTPResponse(req, `{}`), nil
	}))
	a := h.app
	a.route = route{page: pageHome}
	a.loadCurrentRoute()
	tt := ui.NewTester(a.view, 1200, 800)
	defer tt.Close()
	h.waitUntil(t, 2*time.Second, "all home pages loaded", func() bool {
		tt.Frame()
		return len(a.homeSections) == 3 && a.homeContinuation == ""
	})
	var titles []string
	for _, sec := range a.homeSections {
		titles = append(titles, sec.Title)
	}
	want := []string{"第一页", "第二页", "第三页"}
	for i := range want {
		if titles[i] != want[i] {
			t.Fatalf("home section order = %v, want %v", titles, want)
		}
	}
}

// A shelf shows every item YouTube returned, in the returned order, instead
// of dropping what follows the fortieth.
func TestHomeShelfShowsEveryReturnedItem(t *testing.T) {
	a := newTestApp(t)
	items := make([]ytmusic.CardItem, 45)
	for i := range items {
		id := fmt.Sprintf("long-%d", i)
		items[i] = ytmusic.CardItem{
			ID: id, Title: fmt.Sprintf("卡片 %d", i), Type: "track",
			Track: &ytmusic.Track{ID: id, Title: fmt.Sprintf("卡片 %d", i)},
		}
	}
	a.homeSections = []ytmusic.Section{{Title: "长列表", Items: items}}
	a.route = route{page: pageHome}
	tt := ui.NewTester(a.view, 1200, 800)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("卡片 44") {
		t.Fatal("the last item of a shelf longer than 40 was dropped")
	}
	first, okFirst := tt.Find("卡片 0")
	last, okLast := tt.Find("卡片 44")
	if !okFirst || !okLast {
		t.Fatalf("shelf ends not found: first=%v last=%v", okFirst, okLast)
	}
	if last.X <= first.X {
		t.Fatalf("shelf items are not in returned order: first X=%.1f last X=%.1f", first.X, last.X)
	}
}

// A failed continuation page shows a retry at the end of the feed instead of
// silently stopping at the last loaded shelf.
func TestHomeContinuationFailureShowsRetry(t *testing.T) {
	var calls atomic.Int32
	h := newAuditHarness(t, appRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := readJSONBody(req)
		if bid, _ := body["browseId"].(string); bid == "FEmusic_home" {
			return jsonHTTPResponse(req, string(ytHomePage([]string{"第一页"}, "token-2"))), nil
		}
		if token, _ := body["continuation"].(string); token == "token-2" {
			if calls.Add(1) == 1 {
				return nil, errors.New("network down")
			}
			return jsonHTTPResponse(req, string(ytHomeContinuation([]string{"第二页"}, ""))), nil
		}
		return jsonHTTPResponse(req, `{}`), nil
	}))
	a := h.app
	a.route = route{page: pageHome}
	a.loadCurrentRoute()
	tt := ui.NewTester(a.view, 1200, 800)
	defer tt.Close()
	h.waitUntil(t, 2*time.Second, "home continuation failed", func() bool {
		tt.Frame()
		return len(a.homeSections) == 1 && a.homeMoreFailed && !a.homeMoreLoading
	})
	tt.Frame()
	if !tt.HasText(locales.LoadMoreFailed()) {
		t.Fatal("the failed continuation shows no retry")
	}
	if err := tt.Click(locales.LoadMoreFailed()); err != nil {
		t.Fatalf("retry the home continuation: %v", err)
	}
	h.waitUntil(t, 2*time.Second, "home continuation retried", func() bool {
		tt.Frame()
		return len(a.homeSections) == 2 && !a.homeMoreFailed && a.homeContinuation == ""
	})
	tt.Frame()
	if !tt.HasText("第二页") {
		t.Fatal("the retried home page is not shown")
	}
}

// Explore's Podcasts shortcut page shows 热门分集, whose rows are multi-row
// podcast episodes.
func TestExplorePodcastsPageShowsPopularEpisodes(t *testing.T) {
	explore := ytSectionRoot(map[string]any{"contents": []any{
		map[string]any{"gridRenderer": map[string]any{"items": []any{ytShortcut("播客", "FEmusic_non_music_audio")}}},
		ytCarousel("热门分集", ytMultiRow("热门单集一", "ep1"), ytMultiRow("热门单集二", "ep2")),
	}})
	podcasts := ytSectionRoot(map[string]any{"contents": []any{
		ytCarousel("热门节目", ytTwoRow("节目一", "MPSPPL1")),
		ytCarousel("热门分集", ytMultiRow("热门单集一", "ep1"), ytMultiRow("热门单集二", "ep2")),
	}})
	h := newAuditHarness(t, appRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := readJSONBody(req)
		switch bid, _ := body["browseId"].(string); bid {
		case "FEmusic_explore":
			return jsonHTTPResponse(req, string(explore)), nil
		case "FEmusic_non_music_audio":
			return jsonHTTPResponse(req, string(podcasts)), nil
		}
		return jsonHTTPResponse(req, `{}`), nil
	}))
	a := h.app
	a.route = route{page: pageExplore}
	a.loadCurrentRoute()
	tt := ui.NewTester(a.view, 1200, 900)
	defer tt.Close()
	h.waitUntil(t, 2*time.Second, "explore loaded", func() bool {
		tt.Frame()
		return len(a.exploreSections) == 2 && !a.exploreLoading
	})
	tt.Frame()
	if !tt.HasText("热门分集") || !tt.HasText("热门单集一") {
		t.Fatal("Explore is missing its 热门分集 shelf")
	}
	if err := tt.Click("播客"); err != nil {
		t.Fatalf("open Podcasts from Explore: %v", err)
	}
	h.waitUntil(t, 2*time.Second, "podcasts page loaded", func() bool {
		tt.Frame()
		cat := a.categories[categoryKey("FEmusic_non_music_audio", "")]
		return cat != nil && len(cat.Sections) == 2
	})
	tt.Frame()
	cat := a.categories[categoryKey("FEmusic_non_music_audio", "")]
	if cat.Sections[1].Title != "热门分集" || len(cat.Sections[1].Items) != 2 {
		t.Fatalf("podcasts sections = %+v, want 热门分集 with two episodes", cat.Sections)
	}
	if !tt.HasText("热门节目") || !tt.HasText("热门分集") || !tt.HasText("热门单集一") {
		t.Fatal("the Podcasts page is missing 热门分集 or its episodes")
	}
}

// The artist page keeps YouTube's section order and titles, including
// "单曲和迷你专辑" as its own shelf between albums and videos.
func TestArtistPageShowsSectionsInOrder(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageArtist, id: "art-order"}
	a.artists["art-order"] = &ytmusic.Artist{
		ID:   "art-order",
		Name: "周杰倫",
		Sections: []ytmusic.ArtistSection{
			{Title: "热门歌曲", Layout: "songs", Tracks: []ytmusic.Track{{ID: "s1", Title: "歌曲一"}}},
			{Title: "专辑", Items: []ytmusic.CardItem{{ID: "MPREb_1", Title: "专辑一", Type: "album"}}},
			{Title: "单曲和迷你专辑", Items: []ytmusic.CardItem{{ID: "MPREb_2", Title: "单曲一", Type: "album"}}},
			{Title: "视频", Items: []ytmusic.CardItem{{ID: "v1", Title: "视频一", Type: "album"}}},
		},
	}
	tt := ui.NewTester(a.view, 1200, 900)
	defer tt.Close()
	tt.Frame()
	for _, want := range []string{"热门歌曲", "歌曲一", "专辑", "专辑一", "单曲和迷你专辑", "单曲一", "视频", "视频一"} {
		if !tt.HasText(want) {
			t.Fatalf("artist page missing %q", want)
		}
	}
	lastY := float32(-1)
	for _, title := range []string{"热门歌曲", "专辑", "单曲和迷你专辑", "视频"} {
		r, ok := tt.Find(title)
		if !ok {
			t.Fatalf("artist section %q not found", title)
		}
		if r.Y <= lastY {
			t.Fatalf("artist section %q is out of order: Y=%.1f after %.1f", title, r.Y, lastY)
		}
		lastY = r.Y
	}
}
