package app

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/ytmusic"
)

// The home feed arrives a page at a time; the shelves after the first page
// are loaded and shown without the listener assembling them.
func TestHomeLoadsTheRestOfTheFeed(t *testing.T) {
	h := newAuditHarness(t, appRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := readJSONBody(req)
		if bid, _ := body["browseId"].(string); bid == "FEmusic_home" {
			return jsonHTTPResponse(req, `{"contents":{"singleColumnBrowseResultsRenderer":{"tabs":[{"tabRenderer":{"content":{"sectionListRenderer":{
				"contents":[{"musicCarouselShelfRenderer":{
					"header":{"musicCarouselShelfBasicHeaderRenderer":{"title":{"runs":[{"text":"歌曲合辑"}]}}},
					"contents":[{"musicTwoRowItemRenderer":{
						"title":{"runs":[{"text":"七里香"}]},
						"subtitle":{"runs":[{"text":"周杰伦"}]},
						"navigationEndpoint":{"watchEndpoint":{"videoId":"vid-1"}}
					}}]
				}}],
				"continuations":[{"nextContinuationData":{"continuation":"home-page-2"}}]
			}}}}]}}}`), nil
		}
		if token, _ := body["continuation"].(string); token == "home-page-2" {
			return jsonHTTPResponse(req, `{"continuationContents":{"sectionListContinuation":{
				"contents":[{"musicCarouselShelfRenderer":{
					"header":{"musicCarouselShelfBasicHeaderRenderer":{"title":{"runs":[{"text":"每日发现"}]}}},
					"contents":[{"musicTwoRowItemRenderer":{
						"title":{"runs":[{"text":"晴天"}]},
						"subtitle":{"runs":[{"text":"周杰伦"}]},
						"navigationEndpoint":{"watchEndpoint":{"videoId":"vid-2"}}
					}}]
				}}]
			}}}`), nil
		}
		return jsonHTTPResponse(req, `{}`), nil
	}))
	a := h.app
	a.route = route{page: pageHome}
	a.loadCurrentRoute()
	tt := ui.NewTester(a.view, 1200, 800)
	defer tt.Close()
	h.waitUntil(t, 2*time.Second, "home feed continuation loaded", func() bool {
		tt.Frame()
		return len(a.homeSections) == 2 && a.homeContinuation == ""
	})
	tt.Frame()
	if !tt.HasText("歌曲合辑") || !tt.HasText("每日发现") {
		t.Fatalf("the home feed is missing a shelf; texts: %v", tt.Texts())
	}
}

// A home page long enough to scroll asks for the next page as its end comes
// near, not before.
func TestHomeLoadsMoreOnScroll(t *testing.T) {
	var continuations int
	h := newAuditHarness(t, appRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := readJSONBody(req)
		if token, _ := body["continuation"].(string); token == "home-page-2" {
			continuations++
			return jsonHTTPResponse(req, `{"continuationContents":{"sectionListContinuation":{
				"contents":[{"musicCarouselShelfRenderer":{
					"header":{"musicCarouselShelfBasicHeaderRenderer":{"title":{"runs":[{"text":"新曲上线"}]}}},
					"contents":[{"musicTwoRowItemRenderer":{
						"title":{"runs":[{"text":"新歌"}]},
						"subtitle":{"runs":[{"text":"歌手"}]},
						"navigationEndpoint":{"watchEndpoint":{"videoId":"new-1"}}
					}}]
				}}]
			}}}`), nil
		}
		return jsonHTTPResponse(req, `{}`), nil
	}))
	a := h.app
	a.route = route{page: pageHome}
	a.homeSections = tallHomeSections()
	a.homeContinuation = "home-page-2"
	tt := ui.NewTester(a.view, 1200, 800)
	defer tt.Close()
	tt.Frame()
	if continuations != 0 {
		t.Fatalf("the next page loaded before the page was scrolled: %d calls", continuations)
	}
	tt.Wheel(ui.Point{X: 600, Y: 400}, 0, 2000, false, 0)
	tt.Frame()
	h.waitUntil(t, 2*time.Second, "home continuation loaded on scroll", func() bool {
		tt.Frame()
		return len(a.homeSections) == len(tallHomeSections())+1
	})
	if continuations != 1 {
		t.Fatalf("continuation calls = %d, want 1", continuations)
	}
	if !tt.HasText("新曲上线") {
		t.Fatal("the next home shelf is not shown after scrolling")
	}
}

// tallHomeSections fills more than one window so the page has somewhere to
// scroll before its continuation is asked for.
func tallHomeSections() []ytmusic.Section {
	sections := make([]ytmusic.Section, 10)
	for i := range sections {
		items := make([]ytmusic.CardItem, 8)
		for j := range items {
			id := fmt.Sprintf("tall-%d-%d", i, j)
			items[j] = ytmusic.CardItem{
				ID: id, Title: id, Subtitle: "歌手", Type: "track",
				Track: &ytmusic.Track{ID: id, Title: id, DurationMs: 180000},
			}
		}
		sections[i] = ytmusic.Section{Title: fmt.Sprintf("推荐 %d", i), Items: items}
	}
	return sections
}
