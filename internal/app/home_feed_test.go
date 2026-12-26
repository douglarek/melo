package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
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

func homeChipFeed(sectionTitle, selected string) string {
	labels := []string{"播客", "焕活能量", "休闲放松", "轻松愉悦", "通勤", "睡眠", "派对", "健身"}
	var chips []any
	for _, label := range labels {
		chips = append(chips, map[string]any{"chipCloudChipRenderer": map[string]any{
			"text":                map[string]any{"runs": []any{map[string]any{"text": label}}},
			"navigationEndpoint":  map[string]any{"browseEndpoint": map[string]any{"params": "chip:" + label}},
			"onDeselectedCommand": map[string]any{"browseEndpoint": map[string]any{"params": "base"}},
			"isSelected":          label == selected,
		}})
	}
	card := map[string]any{"musicTwoRowItemRenderer": map[string]any{
		"title":              map[string]any{"runs": []any{map[string]any{"text": "七里香"}}},
		"subtitle":           map[string]any{"runs": []any{map[string]any{"text": "周杰伦"}}},
		"navigationEndpoint": map[string]any{"watchEndpoint": map[string]any{"videoId": "vid-1"}},
	}}
	shelfHeader := map[string]any{"musicCarouselShelfBasicHeaderRenderer": map[string]any{
		"title": map[string]any{"runs": []any{map[string]any{"text": sectionTitle}}},
	}}
	shelf := map[string]any{"musicCarouselShelfRenderer": map[string]any{
		"header":   shelfHeader,
		"contents": []any{card},
	}}
	sectionList := map[string]any{
		"header":   map[string]any{"chipCloudRenderer": map[string]any{"chips": chips}},
		"contents": []any{shelf},
	}
	tab := map[string]any{"tabRenderer": map[string]any{"content": map[string]any{"sectionListRenderer": sectionList}}}
	single := map[string]any{"tabs": []any{tab}}
	root := map[string]any{"contents": map[string]any{"singleColumnBrowseResultsRenderer": single}}
	b, _ := json.Marshal(root)
	return string(b)
}

// The home category chips sit on one line like the library's filters, pan
// sideways when there are more than fit, and filter the feed when chosen.
func TestHomeChipsFilterTheFeedOnOneLine(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	h := newAuditHarness(t, appRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := readJSONBody(req)
		if bid, _ := body["browseId"].(string); bid == "FEmusic_home" {
			params, _ := body["params"].(string)
			mu.Lock()
			seen = append(seen, params)
			mu.Unlock()
			title, selected := "歌曲合辑", ""
			switch params {
			case "chip:健身":
				title, selected = "健身推荐", "健身"
			case "base":
				title, selected = "全部推荐", ""
			}
			return jsonHTTPResponse(req, homeChipFeed(title, selected)), nil
		}
		return jsonHTTPResponse(req, `{}`), nil
	}))
	a := h.app
	a.route = route{page: pageHome}
	a.loadCurrentRoute()
	tt := ui.NewTester(a.view, 390, 844)
	defer tt.Close()
	h.waitUntil(t, 2*time.Second, "home chips loaded", func() bool {
		tt.Frame()
		return len(a.homeChips) == 8 && !a.homeLoading
	})
	tt.Frame()

	labels := []string{"播客", "焕活能量", "休闲放松", "轻松愉悦", "通勤", "睡眠", "派对", "健身"}
	var top float32
	for i, label := range labels {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("the home chip %q is not shown", label)
		}
		if i == 0 {
			top = r.Y
			continue
		}
		if r.Y < top-0.5 || r.Y > top+0.5 {
			t.Fatalf("the home chip %q is on another line: %+v", label, r)
		}
	}
	last, ok := tt.Find("健身")
	if !ok {
		t.Fatal("the last home chip is missing")
	}
	if last.X+last.W <= 390 {
		t.Fatalf("the home chip row fits on the phone; want a case that scrolls: %+v", last)
	}

	first, _ := tt.Find("播客")
	y := first.Y + first.H/2
	tt.FingerDown(ui.Point{X: 330, Y: y})
	for _, x := range []float32{280, 230, 180, 130, 80, 30} {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: x, Y: y})
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(ui.Point{X: 30, Y: y})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	last, ok = tt.Find("健身")
	if !ok || last.X < 0 || last.X+last.W > 390 {
		t.Fatalf("the last home chip did not scroll into view: %+v", last)
	}

	if err := tt.Click("健身"); err != nil {
		t.Fatalf("choose the 健身 chip: %v", err)
	}
	h.waitUntil(t, 2*time.Second, "filtered home feed loaded", func() bool {
		tt.Frame()
		return a.homeParams == "chip:健身" && !a.homeLoading && len(a.homeSections) == 1 && a.homeSections[0].Title == "健身推荐"
	})
	tt.Frame()
	if !tt.HasText("健身推荐") {
		t.Fatal("the selected chip's feed is not shown")
	}
	if a.sectionScroll("home-chips").X() <= 0 {
		t.Fatal("choosing a chip put the strip back at its start")
	}

	// Tapping the chosen chip again returns to the unfiltered feed.
	if err := tt.Click("健身"); err != nil {
		t.Fatalf("clear the 健身 chip: %v", err)
	}
	h.waitUntil(t, 2*time.Second, "unfiltered home feed loaded", func() bool {
		tt.Frame()
		return a.homeParams == "" && len(a.homeChips) == 8 && !a.homeChips[7].Selected && !a.homeLoading && len(a.homeSections) == 1 && a.homeSections[0].Title == "全部推荐"
	})
	tt.Frame()
	if !tt.HasText("全部推荐") {
		t.Fatal("clearing the chip did not restore the home feed")
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{"", "chip:健身", "base"}
	if len(seen) != len(want) {
		t.Fatalf("home requests = %v, want %v", seen, want)
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Fatalf("home request %d = %q, want %q", i, seen[i], want[i])
		}
	}
}
