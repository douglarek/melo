package ytmusic

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// HomePage is the home feed: its sections and the token for the sections
// that follow them, empty once the feed ends.
type HomePage struct {
	Sections     []Section
	Continuation string
	Chips        []HomeChip
}

// HomeChip is one of the home feed's category chips, which filter the feed.
// Params selects it; DeselectParams returns the feed to the chips it had
// before it was chosen.
type HomeChip struct {
	Title          string
	Params         string
	DeselectParams string
	Selected       bool
}

// BrowseHome retrieves home recommendations and carousels, the first page of
// the feed.
func (c *Client) BrowseHome(ctx context.Context) ([]Section, error) {
	page, err := c.BrowseHomePage(ctx, "")
	if err != nil {
		return nil, err
	}
	return page.Sections, nil
}

// BrowseHomePage retrieves the first page of the home feed, with the token for
// the sections after it. The home response holds only a few sections at first;
// the rest come a page at a time.
func (c *Client) BrowseHomePage(ctx context.Context, params string) (*HomePage, error) {
	body := map[string]any{"browseId": "FEmusic_home"}
	if params != "" {
		body["params"] = params
	}
	data, err := c.post(ctx, "browse", body, nil)
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	sections, continuation := parseSectionsPage(root)
	return &HomePage{Sections: sections, Continuation: continuation, Chips: parseHomeChips(root)}, nil
}

// parseHomeChips reads the home feed's header chips, which name the
// categories it can be filtered by.
func parseHomeChips(root map[string]any) []HomeChip {
	contents, _ := root["contents"].(map[string]any)
	single, _ := contents["singleColumnBrowseResultsRenderer"].(map[string]any)
	tabs, _ := single["tabs"].([]any)
	if len(tabs) == 0 {
		return nil
	}
	tab0, _ := tabs[0].(map[string]any)
	sectionList := navMap(asMap(tab0["tabRenderer"]), "content", "sectionListRenderer")
	cloud := navMap(sectionList, "header", "chipCloudRenderer")
	rawChips, _ := cloud["chips"].([]any)
	var chips []HomeChip
	for _, raw := range rawChips {
		chip := navMap(asMap(raw), "chipCloudChipRenderer")
		if chip == nil {
			continue
		}
		title := RunsToString(chip["text"])
		if title == "" {
			continue
		}
		params, _ := navMap(chip, "navigationEndpoint", "browseEndpoint")["params"].(string)
		deselect, _ := navMap(chip, "onDeselectedCommand", "browseEndpoint")["params"].(string)
		selected, _ := chip["isSelected"].(bool)
		chips = append(chips, HomeChip{
			Title:          title,
			Params:         params,
			DeselectParams: deselect,
			Selected:       selected,
		})
	}
	return chips
}

// HomeContinuation loads the next page of the home feed from a token, with
// the token for the page after it.
func (c *Client) HomeContinuation(ctx context.Context, token string) ([]Section, string, error) {
	data, err := c.post(ctx, "browse", map[string]any{"continuation": token}, nil)
	if err != nil {
		return nil, "", err
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, "", err
	}
	sections, next := parseSectionsPage(root)
	return sections, next, nil
}

// BrowseExplore retrieves new releases, moods and genres.
func (c *Client) BrowseExplore(ctx context.Context) ([]Section, error) {
	return c.browseSections(ctx, "FEmusic_explore")
}

// BrowseChartsPage retrieves the charts for country and the country menu.
// An empty country keeps the region YouTube Music chooses.
func (c *Client) BrowseChartsPage(ctx context.Context, country string) (*ChartsPage, error) {
	body := map[string]any{
		"browseId": "FEmusic_charts",
	}
	if country != "" {
		body["formData"] = map[string]any{"selectedValues": []string{country}}
	}
	data, err := c.post(ctx, "browse", body, nil)
	if err != nil {
		return nil, err
	}

	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	page := &ChartsPage{Sections: parseSections(root)}
	page.Countries, page.Selected = parseChartCountries(root)
	return page, nil
}

// BrowseCategory retrieves a mood or genre page, such as one opened from the
// moods and genres grid on Explore.
func (c *Client) BrowseCategory(ctx context.Context, browseID, params string) (*Category, error) {
	body := map[string]any{
		"browseId": browseID,
	}
	if params != "" {
		body["params"] = params
	}
	data, err := c.post(ctx, "browse", body, nil)
	if err != nil {
		return nil, err
	}

	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}

	cat := &Category{ID: browseID}
	if header, ok := root["header"].(map[string]any); ok {
		if musicHeader, ok := header["musicHeaderRenderer"].(map[string]any); ok {
			cat.Title = RunsToString(musicHeader["title"])
		}
	}
	cat.Sections = parseSections(root)
	return cat, nil
}

func (c *Client) browseSections(ctx context.Context, browseID string) ([]Section, error) {
	body := map[string]any{
		"browseId": browseID,
	}
	data, err := c.post(ctx, "browse", body, nil)
	if err != nil {
		return nil, err
	}

	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}

	return parseSections(root), nil
}

func parseChartCountries(root map[string]any) ([]ChartCountry, string) {
	contents, _ := root["contents"].(map[string]any)
	single, _ := contents["singleColumnBrowseResultsRenderer"].(map[string]any)
	tabs, _ := single["tabs"].([]any)
	if len(tabs) == 0 {
		return nil, ""
	}
	tab0, _ := tabs[0].(map[string]any)
	sectionList := navMap(asMap(tab0["tabRenderer"]), "content", "sectionListRenderer")
	rawSections, _ := sectionList["contents"].([]any)
	if len(rawSections) == 0 {
		return nil, ""
	}

	shelf := navMap(asMap(rawSections[0]), "musicShelfRenderer")
	subheaders, _ := shelf["subheaders"].([]any)
	if len(subheaders) == 0 {
		return nil, ""
	}
	startItems := navSlice(asMap(subheaders[0]), "musicSideAlignedItemRenderer", "startItems")
	if len(startItems) == 0 {
		return nil, ""
	}
	button := navMap(asMap(startItems[0]), "musicSortFilterButtonRenderer")
	menu := navMap(button, "menu", "musicMultiSelectMenuRenderer")
	options, _ := menu["options"].([]any)

	codes, selected := chartCountryTokens(root)
	selectedCode := ""
	countries := make([]ChartCountry, 0, len(options))
	for _, raw := range options {
		option := navMap(asMap(raw), "musicMultiSelectMenuItemRenderer")
		if option == nil {
			continue
		}
		name := RunsToString(option["title"])
		if name == "" {
			continue
		}
		entityKey, _ := option["formItemEntityKey"].(string)
		code := codes[entityKey]
		if _, has := option["selectedCommand"]; !has {
			selectedCode = code
		}
		countries = append(countries, ChartCountry{Code: code, Name: name})
	}
	if selected == "" {
		selected = selectedCode
	}
	return countries, selected
}

func chartCountryTokens(root map[string]any) (map[string]string, string) {
	updates, _ := root["frameworkUpdates"].(map[string]any)
	batch, _ := updates["entityBatchUpdate"].(map[string]any)
	mutations, _ := batch["mutations"].([]any)
	codes := map[string]string{}
	selected := ""
	for _, raw := range mutations {
		mutation, _ := raw.(map[string]any)
		choice := navMap(mutation, "payload", "musicFormBooleanChoice")
		code, _ := choice["opaqueToken"].(string)
		if code == "" {
			continue
		}
		entityKey, _ := mutation["entityKey"].(string)
		if entityKey != "" {
			codes[entityKey] = code
		}
		if on, _ := choice["selected"].(bool); on {
			selected = code
		}
	}
	return codes, selected
}

func parseSections(root map[string]any) []Section {
	sections, _ := parseSectionsPage(root)
	return sections
}

// parseSectionsPage reads the sections of a browse response, and the token
// for the sections after them, for the first page of a feed and the pages
// that follow it.
func parseSectionsPage(root map[string]any) ([]Section, string) {
	// A continuation response holds its sections on their own.
	if cc, ok := root["continuationContents"].(map[string]any); ok {
		if cont, ok := cc["sectionListContinuation"].(map[string]any); ok {
			rawSections, _ := cont["contents"].([]any)
			return parseSectionRenderers(rawSections), sectionContinuation(cont, rawSections)
		}
	}
	contents, _ := root["contents"].(map[string]any)
	single, _ := contents["singleColumnBrowseResultsRenderer"].(map[string]any)
	tabs, _ := single["tabs"].([]any)
	if len(tabs) == 0 {
		return nil, ""
	}

	tab0, _ := tabs[0].(map[string]any)
	sectionList := navMap(asMap(tab0["tabRenderer"]), "content", "sectionListRenderer")
	rawSections, _ := sectionList["contents"].([]any)
	return parseSectionRenderers(rawSections), sectionContinuation(sectionList, rawSections)
}

// sectionContinuation reads the token for the feed's next page: a shelf list
// keeps it in its continuations, or after the sections as an item.
func sectionContinuation(sectionList map[string]any, rawSections []any) string {
	if token := firstContinuation(sectionList["continuations"]); token != "" {
		return token
	}
	return continuationItemToken(rawSections)
}

func parseSectionRenderers(rawSections []any) []Section {
	var sections []Section
	for _, rs := range rawSections {
		sm, ok := rs.(map[string]any)
		if !ok {
			continue
		}
		car, ok := sm["musicCarouselShelfRenderer"].(map[string]any)
		if !ok {
			// Music grids (for example an era's "1980s" page) hold their
			// playlists in a gridRenderer instead of carousel shelves.
			if grid, ok := sm["gridRenderer"].(map[string]any); ok {
				var header map[string]any
				if h, ok := grid["header"].(map[string]any); ok {
					header, _ = h["gridHeaderRenderer"].(map[string]any)
				}
				title := RunsToString(header["title"])
				gridItems, _ := grid["items"].([]any)
				layout := ""
				if isNavigationButtonGrid(gridItems) {
					layout = "moods"
					// Explore starts with a headerless grid of shortcut buttons
					// (新发行/排行榜/心情与流派/播客).
					if title == "" {
						layout = "shortcuts"
					}
				}
				items := parseCarouselContents(gridItems)
				if len(items) > 0 {
					sections = append(sections, Section{Title: title, Items: items, Layout: layout})
				}
				continue
			}
			// Might be musicShelfRenderer
			if shelf, ok := sm["musicShelfRenderer"].(map[string]any); ok {
				title := RunsToString(shelf["title"])
				cList, _ := shelf["contents"].([]any)
				items := parseShelfItems(cList)
				if len(items) > 0 {
					sections = append(sections, Section{Title: title, Items: items})
				}
			}
			continue
		}

		header := navMap(car, "header", "musicCarouselShelfBasicHeaderRenderer")
		title := RunsToString(header["title"])
		cList, _ := car["contents"].([]any)
		items := parseCarouselContents(cList)
		if len(items) > 0 {
			layout := ""
			if isNavigationButtonGrid(cList) {
				layout = "moods"
			}
			sections = append(sections, Section{
				Title:  title,
				Items:  items,
				Layout: layout,
			})
		}
	}

	return sections
}

// isNavigationButtonGrid reports whether every item is a navigation button,
// the shape Explore uses for its headerless shortcut grid.
func isNavigationButtonGrid(rawItems []any) bool {
	if len(rawItems) == 0 {
		return false
	}
	for _, raw := range rawItems {
		item, _ := raw.(map[string]any)
		if _, ok := item["musicNavigationButtonRenderer"]; !ok {
			return false
		}
	}
	return true
}

func parseCarouselContents(rawItems []any) []CardItem {
	var items []CardItem
	for _, item := range rawItems {
		im, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if t, ok := im["musicTwoRowItemRenderer"].(map[string]any); ok {
			ci := parseTwoRowItem(t)
			if ci.ID != "" || ci.Title != "" {
				items = append(items, ci)
			}
		} else if r, ok := im["musicResponsiveListItemRenderer"].(map[string]any); ok {
			ci := parseResponsiveAsCard(r)
			if ci.ID != "" || ci.Title != "" {
				items = append(items, ci)
			}
		} else if n, ok := im["musicNavigationButtonRenderer"].(map[string]any); ok {
			ci := parseNavigationButton(n)
			if ci.ID != "" || ci.Title != "" {
				items = append(items, ci)
			}
		} else if _, ok := im["musicMultiRowListItemRenderer"].(map[string]any); ok {
			// A podcast feed lists episodes as rows inside its carousels.
			if ci, ok := cardFromItem(im); ok && (ci.ID != "" || ci.Title != "") {
				items = append(items, ci)
			}
		}
	}
	return items
}

func parseNavigationButton(n map[string]any) CardItem {
	title := RunsToString(n["buttonText"])
	click, _ := n["clickCommand"].(map[string]any)
	endpoint, _ := click["browseEndpoint"].(map[string]any)
	id, _ := endpoint["browseId"].(string)
	params, _ := endpoint["params"].(string)

	var color uint32
	if solid, ok := n["solid"].(map[string]any); ok {
		if v, ok := solid["leftStripeColor"].(float64); ok {
			color = uint32(v)
		}
	}

	var icon string
	if style, ok := n["iconStyle"].(map[string]any); ok {
		if kind, ok := style["icon"].(map[string]any); ok {
			icon, _ = kind["iconType"].(string)
		}
	}
	itemType := "mood"
	if icon != "" {
		itemType = "shortcut"
	}

	return CardItem{
		ID:     id,
		Title:  title,
		Type:   itemType,
		Params: params,
		Color:  color,
		Icon:   icon,
	}
}

func parseShelfItems(rawItems []any) []CardItem {
	var items []CardItem
	for _, item := range rawItems {
		im, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if r, ok := im["musicResponsiveListItemRenderer"].(map[string]any); ok {
			ci := parseResponsiveAsCard(r)
			if ci.ID != "" || ci.Title != "" {
				items = append(items, ci)
			}
		}
	}
	return items
}

func parseTwoRowItem(t map[string]any) CardItem {
	title := RunsToString(t["title"])
	subtitle := RunsToString(t["subtitle"])
	thumbs := extractThumbnail(t)
	thumbURL := BestThumbnail(thumbs)

	nav, _ := t["navigationEndpoint"].(map[string]any)
	be, _ := nav["browseEndpoint"].(map[string]any)
	browseID, _ := be["browseId"].(string)
	pageType := ""
	if supported, ok := be["browseEndpointContextSupportedConfigs"].(map[string]any); ok {
		if musicConfig, ok := supported["browseEndpointContextMusicConfig"].(map[string]any); ok {
			pageType, _ = musicConfig["pageType"].(string)
		}
	}

	we, _ := nav["watchEndpoint"].(map[string]any)
	videoID, _ := we["videoId"].(string)
	episodeID, episode := podcastEpisodeID(browseID)

	itemType := "playlist"
	id := browseID
	switch {
	case strings.HasPrefix(browseID, "UC") || pageType == "MUSIC_PAGE_TYPE_ARTIST":
		itemType = "artist"
	case strings.HasPrefix(browseID, "MPREb_") || pageType == "MUSIC_PAGE_TYPE_ALBUM":
		itemType = "album"
	case IsPodcastShowID(browseID):
		itemType = "podcast"
	case strings.HasPrefix(browseID, "VL") || strings.HasPrefix(browseID, "PL"):
		itemType = "playlist"
	case episode:
		itemType = "track"
		id = episodeID
	case videoID != "":
		itemType = "track"
		id = videoID
	}

	// The subtitle names what the card points at: an artist, an author, a
	// year; the runs tell which of them a page backs.
	artists := extractArtistsFromRuns(navSlice(t, "subtitle", "runs"))
	if len(artists) == 0 {
		artists = artistsFromSubtitle(subtitle)
	}

	var track *Track
	switch {
	case itemType == "track" && videoID != "":
		track = &Track{
			ID:         videoID,
			Title:      title,
			DurationMs: durationFromSubtitle(subtitle),
			Thumbnail:  thumbURL,
			Thumbnails: thumbs,
			Artists:    artists,
			Video:      itemHasMusicVideo(t),
			Podcast:    itemHasPodcastEpisode(t),
		}
	case itemType == "track" && episode:
		track = &Track{
			ID:         episodeID,
			Title:      title,
			Artists:    podcastShowArtists(t),
			Thumbnail:  thumbURL,
			Thumbnails: thumbs,
			Podcast:    true,
		}
	}

	return CardItem{
		ID:        id,
		Title:     title,
		Subtitle:  subtitle,
		Thumbnail: thumbURL,
		Type:      itemType,
		Track:     track,
		Artists:   artists,
	}
}

// durationFromSubtitle finds a "4:43" segment in a "Artist • Album • 4:43"
// subtitle. Bare numbers are ignored so years are not mistaken for durations.
func durationFromSubtitle(subtitle string) int64 {
	for _, part := range strings.Split(subtitle, "•") {
		part = strings.TrimSpace(part)
		if strings.Contains(part, ":") {
			if d := ParseDurationMs(part); d > 0 {
				return d
			}
		}
	}
	return 0
}

func parseResponsiveAsCard(r map[string]any) CardItem {
	flexCols, _ := r["flexColumns"].([]any)
	if len(flexCols) == 0 {
		return CardItem{}
	}
	col0, _ := flexCols[0].(map[string]any)
	col0Flex, _ := col0["musicResponsiveListItemFlexColumnRenderer"].(map[string]any)
	title := RunsToString(col0Flex["text"])

	var subtitle string
	var artists []ArtistRef
	if len(flexCols) > 1 {
		col1, _ := flexCols[1].(map[string]any)
		col1Flex, _ := col1["musicResponsiveListItemFlexColumnRenderer"].(map[string]any)
		text, _ := col1Flex["text"].(map[string]any)
		runs, _ := text["runs"].([]any)
		subtitle = RunsToString(text)
		artists = extractArtistsFromRuns(runs)
		if len(artists) == 0 {
			artists = artistsFromSubtitle(subtitle)
		}
	}

	thumbs := extractThumbnail(r)
	thumbURL := BestThumbnail(thumbs)

	var videoID, setVideoID string
	if pid, ok := r["playlistItemData"].(map[string]any); ok {
		videoID, _ = pid["videoId"].(string)
		setVideoID, _ = pid["playlistSetVideoId"].(string)
	}
	if videoID == "" {
		videoID = extractOverlayVideoID(r)
	}
	if setVideoID == "" {
		setVideoID = playlistMenuSetVideoID(r)
	}

	var browseID, pageType string
	if nav, ok := r["navigationEndpoint"].(map[string]any); ok && nav != nil {
		if be, ok := nav["browseEndpoint"].(map[string]any); ok && be != nil {
			browseID, _ = be["browseId"].(string)
			if supported, ok := be["browseEndpointContextSupportedConfigs"].(map[string]any); ok {
				if musicConfig, ok := supported["browseEndpointContextMusicConfig"].(map[string]any); ok {
					pageType, _ = musicConfig["pageType"].(string)
				}
			}
		}
	}
	if browseID == "" && len(flexCols) > 0 {
		col0, _ := flexCols[0].(map[string]any)
		col0Flex, _ := col0["musicResponsiveListItemFlexColumnRenderer"].(map[string]any)
		if runs := navSlice(col0Flex, "text", "runs"); len(runs) > 0 {
			if run0, ok := runs[0].(map[string]any); ok {
				nav, _ := run0["navigationEndpoint"].(map[string]any)
				be, _ := nav["browseEndpoint"].(map[string]any)
				if be != nil {
					browseID, _ = be["browseId"].(string)
					if supported, ok := be["browseEndpointContextSupportedConfigs"].(map[string]any); ok {
						if musicConfig, ok := supported["browseEndpointContextMusicConfig"].(map[string]any); ok {
							pageType, _ = musicConfig["pageType"].(string)
						}
					}
				}
			}
		}
	}

	itemType := "playlist"
	id := browseID
	switch {
	case strings.HasPrefix(browseID, "UC") || pageType == "MUSIC_PAGE_TYPE_ARTIST":
		itemType = "artist"
	case strings.HasPrefix(browseID, "MPREb_") || pageType == "MUSIC_PAGE_TYPE_ALBUM":
		itemType = "album"
	case IsPodcastShowID(browseID):
		itemType = "podcast"
	case strings.HasPrefix(browseID, "VL") || strings.HasPrefix(browseID, "PL") || pageType == "MUSIC_PAGE_TYPE_PLAYLIST":
		itemType = "playlist"
	case videoID != "":
		itemType = "track"
		id = videoID
	}

	var track *Track
	if itemType == "track" && videoID != "" {
		track = &Track{
			ID:         videoID,
			Title:      title,
			DurationMs: extractDuration(r, flexCols),
			Thumbnail:  thumbURL,
			Thumbnails: thumbs,
			Artists:    artists,
			Video:      itemHasMusicVideo(r),
			Podcast:    itemHasPodcastEpisode(r),
			SetVideoID: setVideoID,
		}
	}

	return CardItem{
		ID:        id,
		Title:     title,
		Subtitle:  subtitle,
		Thumbnail: thumbURL,
		Type:      itemType,
		Track:     track,
		Artists:   artists,
	}
}

// artistsFromSubtitle extracts artist names from a plain "Song • Artist • 3:45"
// subtitle when the renderer gives no run-level navigation endpoints.
func artistsFromSubtitle(subtitle string) []ArtistRef {
	var artists []ArtistRef
	for _, part := range strings.Split(subtitle, "•") {
		part = strings.TrimSpace(part)
		if part == "" || part == "歌曲" || part == "视频" || strings.Contains(part, ":") {
			continue
		}
		artists = append(artists, ArtistRef{Name: part})
	}
	return artists
}

// BrowsePlaylist loads playlist metadata and its track listing.
func (c *Client) BrowsePlaylist(ctx context.Context, playlistID string) (*Playlist, error) {
	browseID := playlistID
	if !strings.HasPrefix(browseID, "VL") && strings.HasPrefix(browseID, "PL") {
		browseID = "VL" + browseID
	}
	body := map[string]any{
		"browseId": browseID,
	}
	data, err := c.post(ctx, "browse", body, nil)
	if err != nil {
		return nil, err
	}

	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}

	pl := &Playlist{
		ID: playlistID,
	}

	contents, _ := root["contents"].(map[string]any)

	// Check header
	headerObj := root["header"]
	if headerObj == nil {
		// Might be in twoColumnBrowseResultsRenderer
		tc, _ := contents["twoColumnBrowseResultsRenderer"].(map[string]any)
		if tc != nil {
			tabs, _ := tc["tabs"].([]any)
			if len(tabs) > 0 {
				tab0, _ := tabs[0].(map[string]any)
				if tr, ok := tab0["tabRenderer"].(map[string]any); ok {
					if content, ok := tr["content"].(map[string]any); ok {
						if sl, ok := content["sectionListRenderer"].(map[string]any); ok {
							secContent, _ := sl["contents"].([]any)
							if len(secContent) > 0 {
								if sc0, ok := secContent[0].(map[string]any); ok {
									headerObj = sc0["musicResponsiveHeaderRenderer"]
								}
							}
						}
					}
				}
			}
		}
	}

	parsePlaylistHeader(headerObj, pl)

	// Tracks can be in secondaryContents or singleColumnBrowseResultsRenderer
	rawTracks, continuation := listShelf(contents)

	for _, item := range rawTracks {
		appendPlaylistItem(pl, item)
	}
	pl.Continuation = continuation
	if pl.TrackCount == 0 && continuation == "" {
		pl.TrackCount = len(pl.Tracks)
	}
	// A show's page is browsed as a playlist, but it lists episodes. Say so.
	// A music playlist can hold a stray episode, which YouTube marks on a
	// song, so only a playlist made entirely of episodes is a podcast page.
	pl.Podcast = IsPodcastShowID(browseID)
	if !pl.Podcast && len(pl.Tracks) > 0 {
		pl.Podcast = true
		for _, t := range pl.Tracks {
			if !t.Podcast {
				pl.Podcast = false
				break
			}
		}
	}

	return pl, nil
}

// PlaylistTracks loads one more page of a playlist from its continuation
// token. It returns the tracks and the token for the page after them.
func (c *Client) PlaylistTracks(ctx context.Context, continuation string) ([]Track, string, error) {
	data, err := c.post(ctx, "browse", map[string]any{"continuation": continuation}, nil)
	if err != nil {
		return nil, "", err
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, "", err
	}
	items, next := continuationItems(root)
	pl := &Playlist{}
	for _, item := range items {
		appendPlaylistItem(pl, item)
	}
	return pl.Tracks, next, nil
}

func appendPlaylistItem(pl *Playlist, item any) {
	im, ok := item.(map[string]any)
	if !ok {
		return
	}
	if r, ok := im["musicResponsiveListItemRenderer"].(map[string]any); ok {
		track := parseTrackFromListItem(r)
		if track.ID != "" {
			pl.Tracks = append(pl.Tracks, track)
		}
		return
	}
	if r, ok := im["musicMultiRowListItemRenderer"].(map[string]any); ok {
		track := parseMultiRowTrack(r)
		if track.ID != "" {
			if len(track.Artists) == 0 && pl.Title != "" {
				track.Artists = []ArtistRef{{Name: pl.Title}}
			}
			pl.Tracks = append(pl.Tracks, track)
		}
	}
}

// continuationItems extracts playlist items and the next page token from a
// browse continuation response.
func continuationItems(root map[string]any) ([]any, string) {
	cc, _ := root["continuationContents"].(map[string]any)
	if cc != nil {
		for _, key := range []string{"musicShelfContinuation", "musicPlaylistShelfContinuation"} {
			shelf, ok := cc[key].(map[string]any)
			if !ok {
				continue
			}
			contents, _ := shelf["contents"].([]any)
			token := firstContinuation(shelf["continuations"])
			if token == "" {
				token = continuationItemToken(contents)
			}
			return contents, token
		}
	}

	// Liked Music and other owned playlists append their next page through
	// appendContinuationItemsAction.
	actions, _ := root["onResponseReceivedActions"].([]any)
	for _, raw := range actions {
		action, _ := raw.(map[string]any)
		appendAction, _ := action["appendContinuationItemsAction"].(map[string]any)
		if appendAction == nil {
			continue
		}
		items, _ := appendAction["continuationItems"].([]any)
		token := firstContinuation(appendAction["continuations"])
		if token == "" {
			token = continuationItemToken(items)
		}
		return items, token
	}

	return nil, ""
}

// continuationItemToken reads the next page token from the continuation item
// that large shelves append after their visible rows.
func continuationItemToken(items []any) string {
	for _, item := range items {
		im, _ := item.(map[string]any)
		ci, _ := im["continuationItemRenderer"].(map[string]any)
		endpoint, _ := ci["continuationEndpoint"].(map[string]any)
		command, _ := endpoint["continuationCommand"].(map[string]any)
		if token, _ := command["token"].(string); token != "" {
			return token
		}
	}
	return ""
}

func firstContinuation(raw any) string {
	items, _ := raw.([]any)
	for _, item := range items {
		im, _ := item.(map[string]any)
		if next, ok := im["nextContinuationData"].(map[string]any); ok {
			if token, ok := next["continuation"].(string); ok {
				return token
			}
		}
	}
	return ""
}

// parseMultiRowTrack parses a row of a music multi-row list, which carries
// its video ID on the tap endpoint and its length as localized text such as
// "21分钟". The renderer lists videos as well as podcast episodes, so the
// row's own endpoint says which it is.
func parseMultiRowTrack(r map[string]any) Track {
	title := RunsToString(r["title"])

	var videoID string
	if tap, ok := r["onTap"].(map[string]any); ok {
		if we, ok := tap["watchEndpoint"].(map[string]any); ok {
			videoID, _ = we["videoId"].(string)
		}
	}
	if videoID == "" {
		videoID = extractOverlayVideoID(r)
	}

	durationMs := int64(0)
	if pp, ok := r["playbackProgress"].(map[string]any); ok {
		if m, ok := pp["musicPlaybackProgressRenderer"].(map[string]any); ok {
			durationMs = parseHumanDurationMs(RunsToString(m["durationText"]))
		}
	}
	if durationMs == 0 {
		durationMs = extractDuration(r, nil)
	}

	thumbs := extractThumbnail(r)
	return Track{
		ID:         videoID,
		Title:      title,
		Artists:    podcastShowArtists(r),
		DurationMs: durationMs,
		Thumbnail:  BestThumbnail(thumbs),
		Thumbnails: thumbs,
		Podcast:    itemHasPodcastEpisode(r),
	}
}

var humanDurationReg = regexp.MustCompile(`(?i)(\d+)\s*(小时|小時|hours?|hrs?|分钟|分鐘|minutes?|mins?|时|時|分|秒|seconds?|secs?)`)

// parseHumanDurationMs parses localized lengths such as "21分钟",
// "1小时2分钟" or "1 hr 2 min".
func parseHumanDurationMs(text string) int64 {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	if strings.Contains(text, ":") {
		if d := ParseDurationMs(text); d > 0 {
			return d
		}
	}

	var total int64
	for _, m := range humanDurationReg.FindAllStringSubmatch(text, -1) {
		n, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			continue
		}
		unit := strings.ToLower(m[2])
		switch {
		case strings.Contains(unit, "小时") || strings.Contains(unit, "小時") || unit == "时" || unit == "時" || strings.HasPrefix(unit, "hour") || strings.HasPrefix(unit, "hr"):
			total += n * 3600 * 1000
		case strings.Contains(unit, "分钟") || strings.Contains(unit, "分鐘") || unit == "分" || strings.HasPrefix(unit, "min"):
			total += n * 60 * 1000
		case strings.Contains(unit, "秒") || strings.HasPrefix(unit, "sec"):
			total += n * 1000
		}
	}
	return total
}

func parsePlaylistHeader(raw any, pl *Playlist) {
	m, ok := raw.(map[string]any)
	if !ok {
		return
	}
	title := RunsToString(m["title"])
	if title != "" {
		pl.Title = title
	}
	desc := RunsToString(m["description"])
	if desc != "" {
		pl.Description = desc
	}
	pl.Subtitle = strings.TrimSpace(RunsToString(m["subtitle"]))
	author, authorID := facepileAuthor(m["facepile"])
	if author == "" {
		author = RunsToString(m["straplineTextOne"])
		authorID = linkedChannelID(m["straplineTextOne"])
	}
	pl.Author = author
	pl.AuthorID = authorID

	if count := playlistTrackCount(m); count > 0 {
		pl.TrackCount = count
	}

	thumbs := extractThumbnail(m)
	pl.Thumbnail = BestThumbnail(thumbs)
}

// facepileAuthor reads the creator from the header's avatar stack. Newer
// playlist pages put the owner there instead of in straplineTextOne; their
// subtitle names the kind and year, not the owner.
func facepileAuthor(raw any) (string, string) {
	face, _ := raw.(map[string]any)
	stack, _ := face["avatarStackViewModel"].(map[string]any)
	text, _ := stack["text"].(map[string]any)
	author, _ := text["content"].(string)
	author = strings.TrimSpace(author)
	if author == "" {
		author = RunsToString(text)
	}

	ctx, _ := stack["rendererContext"].(map[string]any)
	if author == "" {
		accessibility, _ := ctx["accessibilityContext"].(map[string]any)
		author, _ = accessibility["label"].(string)
		author = strings.TrimSpace(author)
	}

	command, _ := ctx["commandContext"].(map[string]any)
	onTap, _ := command["onTap"].(map[string]any)
	innerTube, _ := onTap["innertubeCommand"].(map[string]any)
	browse, _ := innerTube["browseEndpoint"].(map[string]any)
	authorID, _ := browse["browseId"].(string)
	return author, authorID
}

// linkedChannelID returns the channel a line of runs links to, or "" when it
// names none: the creator of a playlist, the host of a podcast show. The line
// itself may be absent, as it is on the liked songs' page.
func linkedChannelID(raw any) string {
	line, ok := raw.(map[string]any)
	if !ok {
		return ""
	}
	runs, _ := line["runs"].([]any)
	for _, rawRun := range runs {
		run, _ := rawRun.(map[string]any)
		nav, _ := run["navigationEndpoint"].(map[string]any)
		be, _ := nav["browseEndpoint"].(map[string]any)
		if id, _ := be["browseId"].(string); strings.HasPrefix(id, "UC") {
			return id
		}
	}
	return ""
}

var playlistCountRE = regexp.MustCompile(`(?i)([0-9][0-9,]*)\s*(?:首|songs?|tracks?)`)

func playlistTrackCount(header map[string]any) int {
	for _, key := range []string{"secondSubtitle", "subtitle"} {
		text := RunsToString(header[key])
		match := playlistCountRE.FindStringSubmatch(text)
		if len(match) < 2 {
			continue
		}
		n, err := strconv.Atoi(strings.ReplaceAll(match[1], ",", ""))
		if err == nil {
			return n
		}
	}
	return 0
}

func parseTrackFromListItem(r map[string]any) Track {
	flexCols, _ := r["flexColumns"].([]any)
	if len(flexCols) == 0 {
		return Track{}
	}

	col0, _ := flexCols[0].(map[string]any)
	col0Flex, _ := col0["musicResponsiveListItemFlexColumnRenderer"].(map[string]any)
	title := RunsToString(col0Flex["text"])

	var artists []ArtistRef
	var album AlbumRef
	if len(flexCols) > 1 {
		col1, _ := flexCols[1].(map[string]any)
		col1Flex, _ := col1["musicResponsiveListItemFlexColumnRenderer"].(map[string]any)
		col1Runs := navSlice(col1Flex, "text", "runs")
		artists = extractArtistsFromRuns(col1Runs)
	}
	if len(flexCols) > 2 {
		col2, _ := flexCols[2].(map[string]any)
		col2Flex, _ := col2["musicResponsiveListItemFlexColumnRenderer"].(map[string]any)
		alName := RunsToString(col2Flex["text"])
		if alName != "" && !strings.Contains(alName, ":") {
			album.Name = alName
		}
	}

	durationMs := extractDuration(r, flexCols)

	var videoID, setVideoID string
	if pid, ok := r["playlistItemData"].(map[string]any); ok {
		videoID, _ = pid["videoId"].(string)
		setVideoID, _ = pid["playlistSetVideoId"].(string)
	}
	if videoID == "" {
		videoID = extractOverlayVideoID(r)
	}
	if setVideoID == "" {
		setVideoID = playlistMenuSetVideoID(r)
	}

	thumbs := extractThumbnail(r)

	return Track{
		ID:         videoID,
		Title:      title,
		Artists:    artists,
		Album:      album,
		DurationMs: durationMs,
		Thumbnail:  BestThumbnail(thumbs),
		Thumbnails: thumbs,
		Video:      itemHasMusicVideo(r),
		Podcast:    itemHasPodcastEpisode(r),
		SetVideoID: setVideoID,
	}
}

// playlistMenuSetVideoID reads a playlist entry's setVideoId from the edit
// action its menu carries, for responses that leave it out of
// playlistItemData.
func playlistMenuSetVideoID(r map[string]any) string {
	for _, it := range navSlice(r, "menu", "menuRenderer", "items") {
		service := navMap(asMap(it), "menuServiceItemRenderer", "serviceEndpoint")
		for _, act := range navSlice(service, "playlistEditEndpoint", "actions") {
			action := asMap(act)
			if action["action"] != "ACTION_REMOVE_VIDEO" {
				continue
			}
			if id, _ := action["setVideoId"].(string); id != "" {
				return id
			}
		}
	}
	return ""
}

// BrowseAlbum loads album metadata and track listing.
func (c *Client) BrowseAlbum(ctx context.Context, albumID string) (*Album, error) {
	body := map[string]any{
		"browseId": albumID,
	}
	data, err := c.post(ctx, "browse", body, nil)
	if err != nil {
		return nil, err
	}

	return parseAlbumResponse(data, albumID)
}

func parseAlbumResponse(data []byte, albumID string) (*Album, error) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}

	al := &Album{
		ID: albumID,
	}

	contents, _ := root["contents"].(map[string]any)
	if contents == nil {
		return nil, fmt.Errorf("album %s unavailable", albumID)
	}
	tc, _ := contents["twoColumnBrowseResultsRenderer"].(map[string]any)
	if tc == nil {
		return nil, fmt.Errorf("album %s unavailable", albumID)
	}
	if tc != nil {
		tabs, _ := tc["tabs"].([]any)
		if len(tabs) > 0 {
			tab0, _ := tabs[0].(map[string]any)
			if tr, ok := tab0["tabRenderer"].(map[string]any); ok {
				if content, ok := tr["content"].(map[string]any); ok {
					if sl, ok := content["sectionListRenderer"].(map[string]any); ok {
						sec, _ := sl["contents"].([]any)
						if len(sec) > 0 {
							if sc0, ok := sec[0].(map[string]any); ok {
								header, _ := sc0["musicResponsiveHeaderRenderer"].(map[string]any)
								if header != nil {
									al.Title = RunsToString(header["title"])
									al.Description = RunsToString(header["description"])
									al.Artists = albumArtistsFromHeader(header)
									thumbs := extractThumbnail(header)
									al.Thumbnail = BestThumbnail(thumbs)
									subtitle := RunsToString(header["subtitle"])
									subParts := strings.Split(subtitle, "•")
									if len(subParts) > 1 {
										al.Year = strings.TrimSpace(subParts[len(subParts)-1])
									}
								}
							}
						}
					}
				}
			}
		}
	}

	secondaryContents, _ := tc["secondaryContents"].(map[string]any)
	sectionList, _ := secondaryContents["sectionListRenderer"].(map[string]any)
	secList, _ := sectionList["contents"].([]any)
	for _, s := range secList {
		sm := asMap(s)
		shelf := asMap(sm["musicShelfRenderer"])
		if shelf == nil {
			shelf = asMap(sm["musicPlaylistShelfRenderer"])
		}
		if shelf == nil {
			continue
		}
		rawTracks, _ := shelf["contents"].([]any)
		for _, item := range rawTracks {
			r := navMap(asMap(item), "musicResponsiveListItemRenderer")
			if r != nil {
				track := parseTrackFromListItem(r)
				if track.ID != "" {
					track.Album = AlbumRef{ID: albumID, Name: al.Title}
					if len(track.Artists) == 0 {
						track.Artists = al.Artists
					}
					if track.Thumbnail == "" {
						track.Thumbnail = al.Thumbnail
					}
					al.Tracks = append(al.Tracks, track)
				}
			}
		}
	}

	if al.Title == "" && len(al.Tracks) == 0 {
		return nil, fmt.Errorf("album %s unavailable", albumID)
	}

	return al, nil
}

// albumArtistsFromHeader reads the artist runs of an album header. A single's
// strapline may hold only the artist, while an album's may start with the
// "Album" or "单曲" label.
func albumArtistsFromHeader(header map[string]any) []ArtistRef {
	strapline, _ := header["straplineTextOne"].(map[string]any)
	runs, _ := strapline["runs"].([]any)
	var artists []ArtistRef
	for _, raw := range runs {
		run, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		text, _ := run["text"].(string)
		text = strings.TrimSpace(text)
		if text == "" || albumHeaderLabel(text) {
			continue
		}
		nav, _ := run["navigationEndpoint"].(map[string]any)
		be, _ := nav["browseEndpoint"].(map[string]any)
		browseID, _ := be["browseId"].(string)
		artists = append(artists, ArtistRef{ID: browseID, Name: text})
	}
	return artists
}

func albumHeaderLabel(text string) bool {
	switch text {
	case "•", ",", "&", "专辑", "单曲", "EP", "Album", "Single", "歌曲", "视频":
		return true
	}
	if strings.HasSuffix(text, "年") {
		if _, err := strconv.Atoi(strings.TrimSuffix(text, "年")); err == nil {
			return true
		}
	}
	return false
}

// BrowseArtist loads artist profile, top tracks, albums, and singles.
func (c *Client) BrowseArtist(ctx context.Context, artistID string) (*Artist, error) {
	body := map[string]any{
		"browseId": artistID,
	}
	data, err := c.post(ctx, "browse", body, nil)
	if err != nil {
		return nil, err
	}

	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}

	art := &Artist{
		ID: artistID,
	}

	var header map[string]any
	if rootHeader, ok := root["header"].(map[string]any); ok {
		header, _ = rootHeader["musicImmersiveHeaderRenderer"].(map[string]any)
		if header == nil {
			// A channel, as a podcast host's page is, names itself with the
			// visual header instead.
			header, _ = rootHeader["musicVisualHeaderRenderer"].(map[string]any)
		}
	}
	if header != nil {
		art.Name = RunsToString(header["title"])
		art.Description = RunsToString(header["description"])
		if subBtn, ok := header["subscriptionButton"].(map[string]any); ok {
			if sbr, ok := subBtn["subscribeButtonRenderer"].(map[string]any); ok {
				art.Subscribers = RunsToString(sbr["subscriberCountText"])
			}
		}
		thumbs := extractThumbnail(header)
		art.Thumbnail = BestThumbnail(thumbs)
	}

	var contents []any
	if rootContents, ok := root["contents"].(map[string]any); ok {
		if sc, ok := rootContents["singleColumnBrowseResultsRenderer"].(map[string]any); ok {
			contents, _ = sc["tabs"].([]any)
		}
	}
	if len(contents) > 0 {
		sections := tabSections(contents[0])
		for _, s := range sections {
			sm, ok := s.(map[string]any)
			if !ok {
				continue
			}
			// MusicShelfRenderer (Songs)
			if shelf, ok := sm["musicShelfRenderer"].(map[string]any); ok {
				title := RunsToString(shelf["title"])
				if strings.Contains(title, "歌曲") || strings.Contains(title, "Songs") || strings.Contains(title, "Top") {
					items, _ := shelf["contents"].([]any)
					var tracks []Track
					for _, item := range items {
						im, _ := item.(map[string]any)
						r, _ := im["musicResponsiveListItemRenderer"].(map[string]any)
						if r != nil {
							track := parseTrackFromListItem(r)
							if track.ID != "" {
								tracks = append(tracks, track)
							}
						}
					}
					art.TopTracks = append(art.TopTracks, tracks...)
					if len(tracks) > 0 {
						art.Sections = append(art.Sections, ArtistSection{
							Title:  title,
							Layout: "songs",
							Tracks: tracks,
						})
					}
					art.SongsID, art.SongsParams = moreEndpoint(shelf)
				}
			}
			// MusicCarouselShelfRenderer (Albums, Singles, or a channel's own)
			if car, ok := sm["musicCarouselShelfRenderer"].(map[string]any); ok {
				var carHeader map[string]any
				if h, ok := car["header"].(map[string]any); ok {
					carHeader, _ = h["musicCarouselShelfBasicHeaderRenderer"].(map[string]any)
				}
				title := RunsToString(carHeader["title"])
				items, _ := car["contents"].([]any)
				// Keep every carousel in the page's order under the title
				// YouTube gave it. Albums and singles are also recorded apart
				// below for callers that predate the ordered sections.
				if cards := parseCarouselContents(items); len(cards) > 0 {
					art.Sections = append(art.Sections, ArtistSection{Title: title, Items: cards})
				}
				singles := strings.Contains(title, "单曲") || strings.Contains(title, "Singles")
				albums := !singles && (strings.Contains(title, "专辑") || strings.Contains(title, "Albums"))
				if !albums && !singles {
					// The page's other carousels say what they hold — a
					// channel's shows and latest episodes, an artist's videos
					// and playlists — so keep their titles instead of filing
					// them under singles.
					if col := collectionShelf(title, items); col != nil {
						art.Collections = append(art.Collections, *col)
					}
					continue
				}
				for _, item := range items {
					im, _ := item.(map[string]any)
					twoRow, _ := im["musicTwoRowItemRenderer"].(map[string]any)
					if twoRow == nil {
						continue
					}
					ci := parseTwoRowItem(twoRow)
					ai := AlbumItem{
						ID:        ci.ID,
						Title:     ci.Title,
						Artist:    art.Name,
						Thumbnail: ci.Thumbnail,
						Year:      ci.Subtitle,
						Type:      ci.Type,
						Track:     ci.Track,
						Artists:   []ArtistRef{{ID: art.ID, Name: art.Name}},
					}
					switch ai.Type {
					case "album", "artist", "playlist", "track", "podcast":
					default:
						if albums {
							ai.Type = "Album"
						} else {
							ai.Type = "Single"
						}
					}
					if albums {
						art.Albums = append(art.Albums, ai)
					} else {
						art.Singles = append(art.Singles, ai)
					}
				}
			}
		}
	}

	return art, nil
}

// cardFromItem parses one item of a carousel, of either kind: a card, or the
// row a channel and a podcast's related page lists episodes as.
func cardFromItem(item map[string]any) (CardItem, bool) {
	if twoRow, ok := item["musicTwoRowItemRenderer"].(map[string]any); ok {
		return parseTwoRowItem(twoRow), true
	}
	if row, ok := item["musicMultiRowListItemRenderer"].(map[string]any); ok {
		track := parseMultiRowTrack(row)
		if track.ID == "" {
			return CardItem{}, false
		}
		return CardItem{
			ID:        track.ID,
			Title:     track.Title,
			Subtitle:  RunsToString(row["secondTitle"]),
			Thumbnail: track.Thumbnail,
			Type:      "track",
			Track:     &track,
		}, true
	}
	return CardItem{}, false
}

// collectionShelf parses a carousel whose items are of either kind: a channel
// lists its shows as two-row cards and its latest episodes as rows.
func collectionShelf(title string, items []any) *ArtistCollection {
	col := ArtistCollection{Title: title}
	for _, item := range items {
		im, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if card, ok := cardFromItem(im); ok {
			col.Items = append(col.Items, card)
		}
	}
	if len(col.Items) == 0 {
		return nil
	}
	return &col
}

// BrowseArtistSongs loads the complete song list an artist page's songs shelf
// links to. YouTube Music paginates it like a playlist, so the returned
// continuation token feeds PlaylistTracks.
func (c *Client) BrowseArtistSongs(ctx context.Context, browseID, params string) (*Playlist, error) {
	body := map[string]any{
		"browseId": browseID,
	}
	if params != "" {
		body["params"] = params
	}
	data, err := c.post(ctx, "browse", body, nil)
	if err != nil {
		return nil, err
	}

	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}

	pl := &Playlist{ID: browseID}
	contents, _ := root["contents"].(map[string]any)
	items, continuation := listShelf(contents)
	for _, item := range items {
		appendPlaylistItem(pl, item)
	}
	pl.Continuation = continuation
	if continuation == "" {
		pl.TrackCount = len(pl.Tracks)
	}
	return pl, nil
}

// moreEndpoint reads the "see all" link of a shelf: the bottom endpoint on a
// song shelf, or the more button on carousels.
func moreEndpoint(shelf map[string]any) (id, params string) {
	endpoint, _ := shelf["bottomEndpoint"].(map[string]any)
	if endpoint == nil {
		button, _ := shelf["moreContentButton"].(map[string]any)
		renderer, _ := button["buttonRenderer"].(map[string]any)
		endpoint, _ = renderer["navigationEndpoint"].(map[string]any)
	}
	be, _ := endpoint["browseEndpoint"].(map[string]any)
	id, _ = be["browseId"].(string)
	params, _ = be["params"].(string)
	return id, params
}

// tabSections extracts the section list from a tab renderer.
func tabSections(raw any) []any {
	tab, _ := raw.(map[string]any)
	tr, _ := tab["tabRenderer"].(map[string]any)
	content, _ := tr["content"].(map[string]any)
	sl, _ := content["sectionListRenderer"].(map[string]any)
	sections, _ := sl["contents"].([]any)
	return sections
}

// listShelf finds the track shelf and its continuation token in a browse
// response's contents, for both the single- and two-column layouts.
func listShelf(contents map[string]any) ([]any, string) {
	if tc, ok := contents["twoColumnBrowseResultsRenderer"].(map[string]any); ok {
		sec := navSlice(tc, "secondaryContents", "sectionListRenderer", "contents")
		return findShelfContents(sec)
	}
	if sc, ok := contents["singleColumnBrowseResultsRenderer"].(map[string]any); ok {
		tabs, _ := sc["tabs"].([]any)
		if len(tabs) > 0 {
			return findShelfContents(tabSections(tabs[0]))
		}
	}
	return nil, ""
}

func findShelfContents(sections []any) ([]any, string) {
	for _, s := range sections {
		sm, ok := s.(map[string]any)
		if !ok {
			continue
		}
		if shelf, ok := sm["musicPlaylistShelfRenderer"].(map[string]any); ok {
			if c, token := shelfPage(shelf); c != nil {
				return c, token
			}
		}
		if shelf, ok := sm["musicShelfRenderer"].(map[string]any); ok {
			if c, token := shelfPage(shelf); c != nil {
				return c, token
			}
		}
		if isr, ok := sm["itemSectionRenderer"].(map[string]any); ok {
			if isrContents, ok := isr["contents"].([]any); ok {
				for _, it := range isrContents {
					itm, ok := it.(map[string]any)
					if !ok {
						continue
					}
					if shelf, ok := itm["musicPlaylistShelfRenderer"].(map[string]any); ok {
						if c, token := shelfPage(shelf); c != nil {
							return c, token
						}
					}
					if shelf, ok := itm["musicShelfRenderer"].(map[string]any); ok {
						if c, token := shelfPage(shelf); c != nil {
							return c, token
						}
					}
				}
			}
		}
	}
	return nil, ""
}

func shelfPage(shelf map[string]any) ([]any, string) {
	contents, ok := shelf["contents"].([]any)
	if !ok {
		return nil, ""
	}
	token := firstContinuation(shelf["continuations"])
	if token == "" {
		token = continuationItemToken(contents)
	}
	return contents, token
}

func findGridItems(sections []any) []any {
	var allItems []any
	for _, s := range sections {
		sm, ok := s.(map[string]any)
		if !ok {
			continue
		}
		for _, k := range []string{"gridRenderer", "musicGridRenderer", "musicShelfRenderer"} {
			if g, ok := sm[k].(map[string]any); ok {
				if items, ok := g["items"].([]any); ok {
					allItems = append(allItems, items...)
				} else if contents, ok := g["contents"].([]any); ok {
					allItems = append(allItems, contents...)
				}
			}
		}
		if isr, ok := sm["itemSectionRenderer"].(map[string]any); ok {
			if isrContents, ok := isr["contents"].([]any); ok {
				for _, it := range isrContents {
					itm, ok := it.(map[string]any)
					if !ok {
						continue
					}
					for _, k := range []string{"gridRenderer", "musicGridRenderer", "musicShelfRenderer"} {
						if g, ok := itm[k].(map[string]any); ok {
							if items, ok := g["items"].([]any); ok {
								allItems = append(allItems, items...)
							} else if contents, ok := g["contents"].([]any); ok {
								allItems = append(allItems, contents...)
							}
						}
					}
				}
			}
		}
	}
	return allItems
}

// BrowseGuide retrieves the sidebar playlists from YouTube Music.
func (c *Client) BrowseGuide(ctx context.Context) ([]PlaylistItem, error) {
	data, err := c.post(ctx, "guide", map[string]any{}, nil)
	if err != nil {
		return nil, err
	}

	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}

	var playlists []PlaylistItem
	items, _ := root["items"].([]any)
	for _, it := range items {
		itm, ok := it.(map[string]any)
		if !ok {
			continue
		}
		sec, ok := itm["guideSectionRenderer"].(map[string]any)
		if !ok {
			continue
		}
		secItems, _ := sec["items"].([]any)
		for _, si := range secItems {
			sim, ok := si.(map[string]any)
			if !ok {
				continue
			}
			entry, ok := sim["guideEntryRenderer"].(map[string]any)
			if !ok {
				continue
			}
			if primary, _ := entry["isPrimary"].(bool); primary {
				continue
			}
			title := RunsToString(entry["formattedTitle"])
			nav, _ := entry["navigationEndpoint"].(map[string]any)
			be, _ := nav["browseEndpoint"].(map[string]any)
			bid, _ := be["browseId"].(string)
			pageType := browsePageType(be)

			if !isGuidePlaylist(bid, pageType) {
				continue
			}

			if title != "" {
				thumbs := extractThumbnail(entry)
				playlists = append(playlists, PlaylistItem{
					ID:        bid,
					Title:     title,
					Thumbnail: BestThumbnail(thumbs),
				})
			}
		}
	}
	return playlists, nil
}

func browsePageType(be map[string]any) string {
	supported, _ := be["browseEndpointContextSupportedConfigs"].(map[string]any)
	musicConfig, _ := supported["browseEndpointContextMusicConfig"].(map[string]any)
	pageType, _ := musicConfig["pageType"].(string)
	return pageType
}

func isNonPlaylistBrowseID(browseID string) bool {
	return strings.HasPrefix(browseID, "SP") || strings.HasPrefix(browseID, "FE")
}

func isGuidePlaylist(browseID, pageType string) bool {
	if browseID == "" || isNonPlaylistBrowseID(browseID) {
		return false
	}
	if pageType != "" {
		return pageType == "MUSIC_PAGE_TYPE_PLAYLIST"
	}
	return strings.HasPrefix(browseID, "VL") ||
		strings.HasPrefix(browseID, "PL") ||
		browseID == "LM" ||
		browseID == "SE"
}

// BrowseLibraryPlaylists retrieves the user's saved library playlists.
func (c *Client) BrowseLibraryPlaylists(ctx context.Context) ([]PlaylistItem, error) {
	var playlists []PlaylistItem
	seen := map[string]bool{}

	// 1. First source: Guide endpoint (sidebar playlists shown in YouTube Music)
	guideItems, _ := c.BrowseGuide(ctx)
	for _, pl := range guideItems {
		if !seen[pl.ID] {
			seen[pl.ID] = true
			playlists = append(playlists, pl)
		}
	}

	// 2. Second source: FEmusic_liked_playlists browse endpoint
	body := map[string]any{
		"browseId": "FEmusic_liked_playlists",
	}
	data, err := c.post(ctx, "browse", body, nil)
	if err == nil {
		var root map[string]any
		if json.Unmarshal(data, &root) == nil {
			contents, _ := root["contents"].(map[string]any)
			sc, _ := contents["singleColumnBrowseResultsRenderer"].(map[string]any)
			if sc != nil {
				tabs, _ := sc["tabs"].([]any)
				if len(tabs) > 0 {
					tab0, _ := tabs[0].(map[string]any)
					tr, _ := tab0["tabRenderer"].(map[string]any)
					if tr != nil {
						content, _ := tr["content"].(map[string]any)
						if content != nil {
							sl, _ := content["sectionListRenderer"].(map[string]any)
							if sl != nil {
								secList, _ := sl["contents"].([]any)
								items := findGridItems(secList)
								for _, it := range items {
									itm, ok := it.(map[string]any)
									if !ok {
										continue
									}
									if twoRow, ok := itm["musicTwoRowItemRenderer"].(map[string]any); ok {
										ci := parseTwoRowItem(twoRow)
										if ci.ID != "" && ci.Title != "" && ci.Type == "playlist" && !isNonPlaylistBrowseID(ci.ID) && !seen[ci.ID] {
											seen[ci.ID] = true
											playlists = append(playlists, PlaylistItem{
												ID:         ci.ID,
												Title:      ci.Title,
												Author:     ci.Subtitle,
												Thumbnail:  ci.Thumbnail,
												TrackCount: ci.Subtitle,
												Artists:    ci.Artists,
											})
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}

	return playlists, nil
}

// BrowseLibrary retrieves the mixed recent-activity grid from the library
// landing page. It includes playlists, artists, albums, and podcasts.
func (c *Client) BrowseLibrary(ctx context.Context) ([]CardItem, error) {
	data, err := c.post(ctx, "browse", map[string]any{"browseId": "FEmusic_library_landing"}, nil)
	if err != nil {
		return nil, err
	}

	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	contents, _ := root["contents"].(map[string]any)
	sc, _ := contents["singleColumnBrowseResultsRenderer"].(map[string]any)
	tabs, _ := sc["tabs"].([]any)
	if len(tabs) == 0 {
		return nil, nil
	}
	tab0, _ := tabs[0].(map[string]any)
	tr, _ := tab0["tabRenderer"].(map[string]any)
	content, _ := tr["content"].(map[string]any)
	sl, _ := content["sectionListRenderer"].(map[string]any)
	secList, _ := sl["contents"].([]any)

	var cards []CardItem
	seen := map[string]bool{}
	for _, raw := range findGridItems(secList) {
		item, _ := raw.(map[string]any)
		twoRow, ok := item["musicTwoRowItemRenderer"].(map[string]any)
		if !ok {
			continue
		}
		card := parseTwoRowItem(twoRow)
		if card.ID == "" || card.Title == "" || seen[card.ID] {
			continue
		}
		if IsPodcastShowID(card.ID) || strings.HasPrefix(card.Subtitle, "播客") {
			card.Type = "podcast"
		}
		seen[card.ID] = true
		cards = append(cards, card)
	}
	return cards, nil
}

// BrowseLikedSongs retrieves the authenticated user's Liked Music playlist.
func (c *Client) BrowseLikedSongs(ctx context.Context) (*Playlist, error) {
	pl, err := c.BrowsePlaylist(ctx, "VLLM")
	if err != nil || pl == nil || len(pl.Tracks) == 0 {
		return c.BrowsePlaylist(ctx, "LM")
	}
	return pl, nil
}

// LikeSong adds a song to the user's liked music in YouTube Music.
func (c *Client) LikeSong(ctx context.Context, videoID string) error {
	body := map[string]any{
		"target": map[string]any{
			"videoId": videoID,
		},
	}
	_, err := c.post(ctx, "like/like", body, nil)
	return err
}

// UnlikeSong removes a song from the user's liked music in YouTube Music.
func (c *Client) UnlikeSong(ctx context.Context, videoID string) error {
	body := map[string]any{
		"target": map[string]any{
			"videoId": videoID,
		},
	}
	_, err := c.post(ctx, "like/removelike", body, nil)
	return err
}
