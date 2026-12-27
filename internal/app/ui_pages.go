package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/ytmusic"
)

func (a *app) viewHome() {
	p := a.pal

	if a.homeLoading && len(a.homeSections) == 0 {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
			ui.Spinner()
			ui.Text(locales.LoadingRecommendations()).Style(style.FontSize(14), style.TextColor(p.muted))
		})
		return
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(32)).Children(func() {
		if len(a.homeChips) > 0 {
			a.homeChipStrip()
		}
		for i, sec := range a.homeSections {
			a.renderSection(fmt.Sprintf("home-sec-%d", i), sec)
		}
		switch {
		case a.homeMoreFailed:
			a.homeMoreFailedFooter()
		case a.homeMoreLoading:
			a.homeMoreFooter()
		}
	})
}

// homeChipStrip is the feed's category filters, like the library's filters:
// one row that pans sideways when it is wider than the page.
func (a *app) homeChipStrip() {
	p := a.pal
	narrow := a.narrow(ui.Current())
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
		a.scrollView().Key("home-chip-scroll").Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.MinWidth(0)).TrackScroll(a.sectionScroll("home-chips")).Children(func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				height := float32(30)
				if narrow {
					if androidUI {
						height = m3ChipHeight
					} else {
						height = 34
					}
				}
				for i, chip := range a.homeChips {
					active := chip.Selected
					bg, col := style.Transparent, p.text
					borderW := float32(1)
					weight := style.Regular
					radius, fontSize := m3RadiusChip, float32(13)
					showCheck := false
					if androidUI {
						if active {
							bg, col = p.secondaryContainer, p.onSecondaryContainer
							borderW = 0
							weight = style.Medium
							showCheck = true
						}
					} else {
						bg, borderW, radius, fontSize = p.card, 0, 15, 12.5
						if active {
							bg, col = p.text, p.sidebar
							weight = style.Bold
						}
					}
					pill := ui.Row().Key(fmt.Sprintf("home-chip-%d", i)).Label(chip.Title).Style(style.Height(height), style.Radius(radius), style.Background(bg), style.BorderWidth(borderW), style.BorderColor(p.outlineVariant), style.Padding(0, 14), style.Align(style.Center), style.Gap(4), style.Cursor(style.CursorPointer), style.NoShrink(true))
					i := i
					pill.OnClick(func() {
						a.selectHomeChip(i)
					})
					pill.Children(func() {
						if showCheck {
							ui.Icon(iconCheck).Style(style.Width(15), style.Height(15), style.TextColor(col), style.NoShrink(true))
						}
						ui.Text(chip.Title).Style(style.FontSize(fontSize), style.FontWeight(weight), style.TextColor(col), style.SingleLine(true))
					})
				}
			})
		})
	})
}

func (a *app) homeMoreFooter() {
	p := a.pal
	ui.Row().Style(style.Width(style.Fill), style.Height(44), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
		ui.Spinner()
		ui.Text(locales.LoadingMore()).Style(style.FontSize(12), style.TextColor(p.muted))
	})
}

func (a *app) homeMoreFailedFooter() {
	p := a.pal
	row := ui.Row().Key("home-more-failed").Label(locales.LoadMoreFailed()).Style(style.Width(style.Fill), style.Height(44), style.Align(style.Center), style.Justify(style.Center), style.Radius(10), style.Cursor(style.CursorPointer), style.Hover(style.Background(p.hover)))
	row.OnClick(func() {
		a.retryHomePaging()
	})
	row.Children(func() {
		ui.Text(locales.LoadMoreFailed()).Style(style.FontSize(12), style.TextColor(p.muted))
	})
}

func (a *app) viewExplore() {
	p := a.pal

	if a.exploreLoading && len(a.exploreSections) == 0 {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
			ui.Spinner()
			ui.Text(locales.ExploringNewMusic()).Style(style.FontSize(14), style.TextColor(p.muted))
		})
		return
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(32)).Children(func() {
		for i, sec := range a.exploreSections {
			a.renderSection(fmt.Sprintf("exp-sec-%d", i), sec)
		}
	})
}

func (a *app) viewCategory() {
	p := a.pal
	cat := a.categories[categoryKey(a.route.id, a.route.params)]
	if cat == nil {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Spinner()
			ui.Text(locales.LoadingCategories()).Style(style.FontSize(14), style.TextColor(p.muted))
		})
		return
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(28)).Children(func() {
		ui.Text(cat.Title).Style(style.FontSize(28), style.FontWeight(style.Bold), style.TextColor(p.text))
		// Only near-viewport sections fetch artwork. A podcast page can hold
		// sixteen shelves, and loading every cover at once overwhelms the
		// art cache and redraws the window for each image.
		const sectionStride = 300
		first := max(0, int(a.contentScroll.Y()/sectionStride)-1)
		for i, sec := range cat.Sections {
			a.renderSectionWithArt(fmt.Sprintf("cat-%s-sec-%d", categoryKey(a.route.id, a.route.params), i), sec, i >= first && i <= first+4)
		}
	})
}

func (a *app) viewCharts() {
	p := a.pal

	if a.chartsLoading && len(a.chartsSections) == 0 {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
			ui.Spinner()
			ui.Text(locales.LoadingTheCharts()).Style(style.FontSize(14), style.TextColor(p.muted))
		})
		return
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(28)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(16)).Children(func() {
			ui.Text(locales.Charts()).Style(style.FontSize(28), style.FontWeight(style.Bold), style.TextColor(p.text))
			ui.Spacer()
			if len(a.chartCountries) > 0 {
				a.chartCountrySelector()
			}
		})
		for i, sec := range a.chartsSections {
			a.renderSection(fmt.Sprintf("chart-sec-%d", i), sec)
		}
	})
}

func (a *app) chartCountrySelector() {
	p := a.pal
	code := a.chartCountry.Peek()
	selectedName := locales.ChooseACountry()
	for _, country := range a.chartCountries {
		if country.Code == code {
			selectedName = country.Name
			break
		}
	}

	sel := ui.SelectBase(a.chartCountry)
	sel.Trigger.Key("chart-country").Label(locales.ChooseACountry()).Style(style.Height(34), style.Radius(17), style.Background(p.card), style.Padding(0, 14), style.Align(style.Center), style.Gap(8), style.Cursor(style.CursorPointer))
	sel.Trigger.OnChange(func() {
		a.loadChartsCountry()
	})
	sel.Trigger.Children(func() {
		ui.Text(selectedName).Style(style.FontSize(13), style.TextColor(p.text))
		ui.Icon(iconChevron).Style(style.Width(12), style.Height(12), style.TextColor(p.muted))
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(style.Width(260), style.Padding(6), style.Background(p.card), style.Radius(10), style.BorderWidth(1, 1, 1, 1), style.BorderColor(p.hairline))
		a.scrollView().Style(style.MaxHeight(400)).Children(func() {
			for _, country := range a.chartCountries {
				item := sel.Item(country.Code).Style(style.Height(32), style.Radius(6), style.Padding(0, 10), style.Align(style.Center), style.Gap(8), style.Cursor(style.CursorPointer), style.Focused(style.Background(p.hover)))
				item.Children(func() {
					ui.Box().Style(style.Width(16), style.Height(16)).Children(func() {
						if country.Code == code {
							ui.Icon(iconCheck).Style(style.Width(14), style.Height(14), style.TextColor(p.accent))
						}
					})
					ui.Text(country.Name).Style(style.FontSize(13), style.TextColor(p.text))
				})
			}
		})
	})
}

func (a *app) loadChartsCountry() {
	code := a.chartCountry.Peek()
	if code == "" {
		return
	}
	a.chartsGen++
	gen := a.chartsGen
	accGen, accCtx := a.currentAccount()
	a.chartsLoading = true
	a.touch()
	go func() {
		page, _ := ytmusic.DefaultClient.BrowseChartsPage(accCtx, code)
		a.post(func() {
			if !a.isAccountCurrent(accGen) || gen != a.chartsGen {
				return
			}
			a.chartsLoading = false
			if page == nil {
				return
			}
			a.chartsSections = page.Sections
			a.chartCountries = page.Countries
			a.chartCountry.Set(page.Selected)
		})
	}()
}

func (a *app) renderSection(key string, sec ytmusic.Section) {
	a.renderSectionWithArt(key, sec, true)
}

func (a *app) renderSectionWithArt(key string, sec ytmusic.Section, loadArt bool) {
	ui.Column().Key(key).Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
		if sec.Layout == "moods" {
			a.renderMoodSection(key, sec)
			return
		}
		if sec.Layout == "shortcuts" {
			a.renderShortcuts(key, sec)
			return
		}

		state := a.sectionScroll(key)
		step := float32(6 * (150 + 16))
		prevOn := func() bool { return state.X() > 0.5 }
		nextOn := func() bool { return state.X() < state.MaxX()-0.5 || (state.MaxX() == 0 && len(sec.Items) > 5) }
		if sec.Title != "" {
			a.sectionHeader(key, sec.Title, !a.narrow(ui.Current()), prevOn, nextOn,
				func() {
					state.ScrollTo(max(0, state.X()-step), 0, ui.Smooth)
					a.touch()
				},
				func() {
					target := state.X() + step
					if state.MaxX() > 0 && target > state.MaxX() {
						target = state.MaxX()
					}
					state.ScrollTo(target, 0, ui.Smooth)
					a.touch()
				},
				func() {
					a.openMore(key, sec)
				},
			)
		}

		items := sec.Items
		var shelf ui.Element
		a.scrollView().Ref(&shelf).Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).TrackScroll(state).Children(func() {
			ui.Row().Style(style.Gap(16), style.Padding(0, 0, 10, 0), style.Align(style.Start)).Children(func() {
				// Load covers for the visible cards and a small buffer. Loading
				// every cover in a long shelf floods the art cache and forces a
				// full redraw for each image.
				first := max(0, int(state.X()/(150+16))-1)
				last := first + 8
				for j, item := range items {
					a.renderCardWithArt(item, loadArt && j >= first && j <= last)
				}
			})
		})
		a.shelfEls = append(a.shelfEls, shelf)
	})
}

func (a *app) renderShortcuts(key string, sec ytmusic.Section) {
	p := a.pal
	// The shortcuts are compact tags with their icons, on one row that pans
	// sideways when the window cannot hold them all.
	a.scrollView().Key("shortcut-scroll-"+key).Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).TrackScroll(a.sectionScroll(key)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(0, 0, 10, 0)).Children(func() {
			for i, item := range sec.Items {
				item := item
				tag := ui.Row().Key(fmt.Sprintf("%s-%d", key, i)).Label(item.Title).Style(
					style.Height(38), style.Radius(19), style.Background(p.card), style.Padding(0, 14),
					style.Align(style.Center), style.Gap(8), style.NoShrink(true),
					style.Cursor(style.CursorPointer), style.Hover(style.Background(p.hover)),
				)
				tag.OnClick(func() {
					a.openShortcut(item)
					a.touch()
				})
				tag.Children(func() {
					ui.Icon(shortcutIcon(item.Icon)).Style(style.Width(18), style.Height(18), style.TextColor(p.text), style.NoShrink(true))
					ui.Text(item.Title).Style(style.FontSize(13), style.TextColor(p.text), style.SingleLine(true))
				})
			}
		})
	})
}

func (a *app) openShortcut(item ytmusic.CardItem) {
	if item.ID == "" {
		return
	}
	if item.ID == "FEmusic_charts" {
		a.open(route{page: pageCharts})
		return
	}
	a.open(route{page: pageCategory, id: item.ID, params: item.Params})
}

func (a *app) viewLibrary() {
	p := a.pal
	if a.libraryFilter == "" {
		a.libraryFilter = "all"
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(24)).Children(func() {
		a.libraryFilters()

		if a.libraryLoading && len(a.libraryPlaylists) == 0 {
			ui.Column().Style(style.Width(style.Fill), style.Height(220), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
				ui.Spinner()
				ui.Text(locales.SyncingYourLibrary()).Style(style.FontSize(13), style.TextColor(p.muted))
			})
			return
		}

		switch a.libraryFilter {
		case "songs":
			a.librarySongs()
		case "cached":
			a.libraryCachedSongs()
		case "all", "playlists", "albums", "artists", "profile", "podcasts":
			a.libraryGrid()
		default:
			a.libraryEmpty(locales.NothingHereYet())
		}
	})
}

func (a *app) libraryFilters() {
	p := a.pal
	narrow := a.narrow(ui.Current())
	filters := []struct {
		key   string
		label string
	}{
		{"all", locales.All()},
		{"playlists", locales.Playlist()},
		{"songs", locales.Songs()},
		{"cached", locales.Cached()},
		{"albums", locales.Albums()},
		{"artists", locales.Artists()},
		{"profile", locales.Profile()},
		{"podcasts", locales.Podcasts()},
	}

	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
		// The filters stay on one line: a finger pans the strip when it is
		// wider than the page, and the state keeps that position as the
		// chosen filter rebuilds the page.
		a.scrollView().Key("lib-filter-scroll").Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.MinWidth(0)).TrackScroll(a.sectionScroll("library-filters")).Children(func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				height := float32(30)
				if narrow {
					if androidUI {
						height = m3ChipHeight
					} else {
						height = 34
					}
				}
				for _, f := range filters {
					active := a.libraryFilter == f.key
					bg, col := style.Transparent, p.text
					borderW := float32(1)
					weight := style.Regular
					radius, fontSize := m3RadiusChip, float32(13)
					showCheck := false
					if androidUI {
						if active {
							bg, col = p.secondaryContainer, p.onSecondaryContainer
							borderW = 0
							weight = style.Medium
							showCheck = true
						}
					} else {
						bg, borderW, radius, fontSize = p.card, 0, 15, 12.5
						if active {
							bg, col = p.text, p.sidebar
							weight = style.Bold
						}
					}
					pill := ui.Row().Key("lib-filter-"+f.key).Style(style.Height(height), style.Radius(radius), style.Background(bg), style.BorderWidth(borderW), style.BorderColor(p.outlineVariant), style.Padding(0, 14), style.Align(style.Center), style.Gap(4), style.Cursor(style.CursorPointer), style.NoShrink(true))
					pill.OnClick(func() {
						a.libraryFilter = f.key
						a.touch()
					})
					pill.Children(func() {
						if showCheck {
							ui.Icon(iconCheck).Style(style.Width(15), style.Height(15), style.TextColor(col), style.NoShrink(true))
						}
						ui.Text(f.label).Style(style.FontSize(fontSize), style.FontWeight(weight), style.TextColor(col), style.SingleLine(true))
					})
				}
			})
		})
		if narrow {
			return
		}
		sort := ui.Row().Key("lib-sort").Style(style.Height(30), style.Radius(15), style.Background(p.card), style.Padding(0, 12), style.Align(style.Center), style.Gap(8), style.Cursor(style.CursorPointer), style.NoShrink(true))
		sort.Children(func() {
			ui.Text(locales.RecentActivity()).Style(style.FontSize(12.5), style.TextColor(p.text), style.SingleLine(true))
			ui.Icon(iconChevron).Style(style.Width(12), style.Height(12), style.TextColor(p.muted))
		})
	})
}

func (a *app) libraryGrid() {
	items := a.libraryFilterItems()
	if len(items) == 0 {
		labels := map[string]string{
			"playlists": locales.NoPlaylistsYet(),
			"albums":    locales.NoAlbumsYet(),
			"artists":   locales.NoArtistsYet(),
			"profile":   locales.NoProfileYet(),
			"podcasts":  locales.NoPodcastsYet(),
		}
		text := labels[a.libraryFilter]
		if text == "" {
			text = locales.NothingHereYet()
		}
		a.libraryEmpty(text)
		return
	}

	a.cardGrid(items, 24)
}

func (a *app) libraryFilterItems() []ytmusic.CardItem {
	if a.libraryFilter == "profile" {
		if a.profile == nil {
			return nil
		}
		return []ytmusic.CardItem{{
			ID:        "profile",
			Title:     a.profile.Name,
			Subtitle:  a.profile.Handle,
			Thumbnail: a.profile.Avatar,
			Type:      "profile",
		}}
	}

	var items []ytmusic.CardItem
	if a.libraryFilter == "all" || a.libraryFilter == "playlists" {
		items = append(items, ytmusic.CardItem{
			ID:       "LM",
			Title:    locales.LikedMusicCached(),
			Subtitle: locales.AutoPlaylist(),
			Type:     "playlist",
		})
	}

	if len(a.libraryItems) > 0 {
		for _, item := range a.libraryItems {
			if isLikedPlaylistID(item.ID) {
				continue
			}
			switch a.libraryFilter {
			case "all":
				items = append(items, item)
			case "playlists":
				if item.Type == "playlist" {
					items = append(items, item)
				}
			case "albums":
				if item.Type == "album" {
					items = append(items, item)
				}
			case "artists":
				if item.Type == "artist" {
					items = append(items, item)
				}
			case "podcasts":
				if item.Type == "podcast" {
					items = append(items, item)
				}
			}
		}
		return items
	}

	if a.libraryFilter != "all" && a.libraryFilter != "playlists" {
		return items
	}
	for _, pl := range a.libraryPlaylists {
		subtitle := locales.Playlist()
		if pl.Author != "" {
			subtitle += " • " + pl.Author
		}
		if pl.TrackCount != "" {
			subtitle += " • " + pl.TrackCount
		}
		items = append(items, ytmusic.CardItem{
			ID:        pl.ID,
			Title:     pl.Title,
			Subtitle:  subtitle,
			Thumbnail: pl.Thumbnail,
			Type:      "playlist",
			Artists:   pl.Artists,
		})
	}
	return items
}

func (a *app) librarySongs() {
	tracks := a.likedTracks()
	if len(tracks) == 0 {
		a.libraryEmpty(locales.NoSongsYet())
		return
	}

	cur := a.pl.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		for i := range tracks {
			a.renderTrackRow(tracks, i, cur)
		}
	})
}

func (a *app) libraryCachedSongs() {
	tracks := a.cachedTracks()
	if len(tracks) == 0 {
		a.libraryEmpty(locales.NoSongsYet())
		return
	}
	cur := a.pl.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		for i := range tracks {
			a.renderTrackRow(tracks, i, cur)
		}
	})
}

func (a *app) libraryEmpty(text string) {
	p := a.pal
	ui.Column().Style(style.Width(style.Fill), style.Height(220), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
		ui.Icon(iconLibrary).Style(style.Width(30), style.Height(30), style.TextColor(p.faint))
		ui.Text(text).Style(style.FontSize(13), style.TextColor(p.muted))
	})
}

func (a *app) openMore(key string, sec ytmusic.Section) {
	a.more[key] = sec
	a.open(route{page: pageSection, id: key})
	a.touch()
}

func (a *app) trackListScroll(key string) *ui.ScrollState {
	if a.listScrolls == nil {
		a.listScrolls = map[string]*ui.ScrollState{}
	}
	s := a.listScrolls[key]
	if s == nil {
		s = ui.NewScrollState()
		a.listScrolls[key] = s
	}
	return s
}

// playTracksFromPage plays a clicked track from a page's list. An existing
// queue stays intact and the clicked track goes right after what plays now.
// With no queue the list starts at idx; a page that pages by continuation —
// a show's episodes, a playlist's songs — keeps feeding it, so a click near
// its end still holds what comes after.
func (a *app) playTracksFromPage(tracks []ytmusic.Track, idx int) {
	if len(a.pl.Queue()) > 0 {
		a.pl.PlayNow(tracks[idx])
		return
	}
	a.playListFromPage(tracks, idx)
}

// playListFromPage replaces the queue with the page's list, starting at idx.
func (a *app) playListFromPage(tracks []ytmusic.Track, idx int) {
	if key := a.listedPlaylistKey(); key != "" {
		if pl := a.playlists[key]; pl != nil && pl.Continuation != "" {
			a.playListAt(key, tracks, idx)
			return
		}
	}
	a.pl.SetQueue(tracks, idx)
}

// trackListPlayLabel names the current page's list in a song's menu.
func (a *app) trackListPlayLabel() string {
	switch a.route.page {
	case pageAlbum:
		return locales.PlayThisAlbum()
	case pagePlaylist:
		if pl := a.playlists[a.route.id]; pl != nil && pl.Podcast {
			return locales.PlayThisPodcast()
		}
		return locales.PlayThisPlaylist()
	case pageLiked:
		return locales.PlayThisPlaylist()
	default:
		return locales.PlayThisList()
	}
}

// listedPlaylistKey is the cached playlist the current page lists, when it
// pages by continuation.
func (a *app) listedPlaylistKey() string {
	switch a.route.page {
	case pagePlaylist:
		return playlistKey(a.route.id)
	case pageLiked:
		return "LM"
	case pageArtistSongs:
		return artistSongsKey(a.route.id)
	}
	return ""
}

func (a *app) pageUsesTrackList() bool {
	switch a.route.page {
	case pagePlaylist, pageAlbum, pageLiked, pageArtist, pageArtistSongs:
		return true
	case pageSearch:
		if a.route.kind != ytmusic.SearchSongs && a.route.kind != ytmusic.SearchVideos && a.route.kind != ytmusic.SearchPodcastEpisodes {
			return false
		}
		res := a.searches[a.route]
		return res != nil && len(res.Tracks) > 0 &&
			len(res.Artists) == 0 && len(res.Albums) == 0 && len(res.Playlists) == 0 && len(res.Podcasts) == 0
	default:
		return false
	}
}

func (a *app) currentTrackListKey() string {
	switch a.route.page {
	case pagePlaylist:
		return "playlist:" + playlistKey(a.route.id)
	case pageAlbum:
		return "album:" + a.route.id
	case pageArtist:
		return "artist:" + a.route.id
	case pageLiked:
		return "liked"
	case pageArtistSongs:
		return artistSongsKey(a.route.id)
	case pageSearch:
		return fmt.Sprintf("search:%s:%d", a.route.query, a.route.kind)
	default:
		return ""
	}
}

func (a *app) currentTrackListScroll() *ui.ScrollState {
	if key := a.currentTrackListKey(); key != "" {
		return a.trackListScroll(key)
	}
	return nil
}

func (a *app) sectionScroll(key string) *ui.ScrollState {
	s := a.scrolled[key]
	if s == nil {
		s = ui.NewScrollState()
		a.scrolled[key] = s
	}
	return s
}

func (a *app) sectionHeader(key, title string, arrows bool, prevOn, nextOn func() bool, prev, next, more func()) {
	p := a.pal

	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(title).Style(style.FontSize(20), style.FontWeight(style.Bold), style.TextColor(p.text))
		ui.Spacer()

		moreBtn := ui.Row().Key("sec-more-"+key).Style(style.Height(30), style.Padding(0, 14), style.Radius(15), style.Background(p.card), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Hover(style.Background(p.hover)))
		moreBtn.Label(locales.More())
		moreBtn.OnClick(func() {
			more()
		})
		moreBtn.Children(func() {
			ui.Text(locales.More()).Style(style.FontSize(12), style.TextColor(p.text))
		})

		arrow := func(label string, suffix string, icon *ui.SVG, on func() bool, fn func()) {
			b := ui.Box().Key("sec-"+suffix+"-"+key).Label(label).Style(style.Width(30), style.Height(30), style.Radius(15), style.BorderColor(p.hairline), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.BorderWidth(1, 1, 1, 1),
				style.Opacity(func() float32 {
					if on() {
						return 1
					}
					return 0.3
				}),
				style.Hover(style.Background(p.hover)))
			b.Disabled(func() bool { return !on() })
			b.OnClick(func() {
				fn()
			})
			b.Children(func() {
				ui.Icon(icon).Style(style.Width(14), style.Height(14), style.TextColor(p.text))
			})
		}
		if arrows {
			arrow(locales.PreviousPage(), "prev", iconBack, prevOn, prev)
			arrow(locales.NextPage(), "next", iconForward, nextOn, next)
		}
	})
}

func (a *app) renderMoodSection(key string, sec ytmusic.Section) {
	// Four rows a page: the grid stays about as tall as the cover shelf
	// above, and the next page is a horizontal swipe away. Phones page by
	// swiping, as the shelves do; wider windows also keep the arrows.
	const rowsPerPage = 4
	c := ui.Current()
	narrow := a.narrow(c)
	cols := 6
	if narrow {
		cols = 2
	}
	perPage := cols * rowsPerPage
	pages := (len(sec.Items) + perPage - 1) / perPage
	if pages == 0 {
		return
	}
	pageGap, peek := float32(0), float32(0)
	if narrow {
		// A sliver of the next column shows beside the two full ones, so a
		// finger can tell the strip goes on.
		pageGap, peek = 10, 22
	}
	width := func() float32 { return max(a.pageContentWidth(c)-pageGap-peek, 1) }
	state := a.sectionScroll(key)
	step := width
	prevOn := func() bool { return state.X() > 0.5 }
	nextOn := func() bool { return state.X() < state.MaxX()-0.5 }
	a.sectionHeader(key, sec.Title, !narrow, prevOn, nextOn,
		func() {
			state.ScrollTo(max(0, state.X()-step()), 0, ui.Smooth)
		},
		func() {
			target := state.X() + step()
			if state.MaxX() > 0 && target > state.MaxX() {
				target = state.MaxX()
			}
			state.ScrollTo(target, 0, ui.Smooth)
		},
		func() {
			a.openMore(key, sec)
		},
	)

	a.scrollView().Key("mood-pages-"+key).Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).ScrollSnap(style.SnapPaged).TrackScroll(state).Children(func() {
		ui.Row().Style(style.Align(style.Start), style.Gap(pageGap)).Children(func() {
			for p := 0; p < pages; p++ {
				start := p * perPage
				end := min(start+perPage, len(sec.Items))
				pane := ui.Column().Key(fmt.Sprintf("%s-page-%d", key, p)).Style(style.Width(width), style.NoShrink(true), style.SnapAlign(style.Start), style.Gap(10))
				pane.Children(func() {
					a.renderMoodGrid(sec.Items[start:end], 0, width)
				})
			}
		})
	})
}

// pageContentWidth is the room a page's content takes: the window less the
// sidebar or rail and the page's horizontal padding.
func (a *app) pageContentWidth(c *ui.Context) float32 {
	w := c.Size().Get().Width
	switch {
	case a.isPhone(c):
		w -= 2 * 16
	case a.isRail(c):
		w -= railWidth + 2*16
	default:
		w -= sidebarWidth + 2*32
	}
	return max(w, 1)
}

func (a *app) viewSection() {
	p := a.pal
	c := ui.Current()
	sec, ok := a.more[a.route.id]
	if !ok {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Text(locales.NotAvailable()).Style(style.FontSize(14), style.TextColor(p.muted))
		})
		return
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(20)).Children(func() {
		ui.Text(sec.Title).Style(style.FontSize(28), style.FontWeight(style.Bold), style.TextColor(p.text))
		if sec.Layout == "moods" {
			a.renderMoodGrid(sec.Items, 0, func() float32 { return a.pageContentWidth(c) })
			return
		}
		a.cardGrid(sec.Items, cardGridGap)
	})
}

func (a *app) renderMoodGrid(items []ytmusic.CardItem, limit int, width func() float32) {
	c := ui.Current()
	p := a.pal
	cols := 6
	if a.narrow(ui.Current()) {
		cols = 2
	}
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	cellWidth := func() float32 {
		return max((width()-float32(cols-1)*10)/float32(cols), 1)
	}

	for start := 0; start < len(items); start += cols {
		end := min(start+cols, len(items))
		ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			for i := start; i < end; i++ {
				item := items[i]
				// Every mood shares one browse id, so the unique params must
				// be part of the key or all buttons share one state.
				moodKey := "mood-" + item.Params
				if item.Params == "" {
					moodKey = fmt.Sprintf("mood-%s-%d", item.ID, i)
				}
				pill := ui.ButtonBase().Key(moodKey).Label(item.Title).Style(style.Width(cellWidth), style.Height(44), style.Radius(12), style.Background(p.card), style.Align(style.Center), style.Justify(style.Start), style.Gap(10), style.Padding(0, 12, 0, 0), style.Cursor(style.CursorPointer), style.Hover(style.Background(p.hover)))
				pill.OnClick(func() {
					a.open(route{page: pageCategory, id: item.ID, params: item.Params})
					a.touch()
				})
				pill.ContextMenu(func(m *ui.Menu) {
					touchMenuStyle(m)
					m.Item(locales.CopyName()).Icon(menuIconCopy).OnClick(func() {
						c.Clipboard().SetText(item.Title)
					})
				})
				pill.Children(func() {
					col := p.accent
					if item.Color != 0 {
						col = style.RGB(uint8(item.Color>>16), uint8(item.Color>>8), uint8(item.Color))
					}
					ui.Box().Style(style.Width(4), style.Height(20), style.Radius(2), style.Background(col))
					// Keep the pill free of tooltips: their popups can take the
					// click that should open the category.
					ui.Text(item.Title).Style(style.FontSize(13), style.TextColor(p.text), style.SingleLine(true))
				})
			}
		})
	}
}

func (a *app) renderCardWithArt(item ytmusic.CardItem, loadArt bool) {
	a.renderCardAt(item, loadArt, 150)
}

// cardGrid lays cards out in rows that share the content width. On a phone
// two columns fill it edge to edge; wider windows get as many columns as
// cards of the shelf's width allow, with each card taking its share.
func (a *app) cardGrid(items []ytmusic.CardItem, gap float32) {
	c := ui.Current()
	ui.DynamicOn(func() cardGridDims {
		available := c.Size().Get().Width
		narrow := a.narrow(c)
		if narrow {
			available -= 2 * 16
		} else {
			available -= sidebarWidth + 2*32
		}
		cols, cardWidth := cardGridLayout(available, narrow, gap)
		return cardGridDims{cols: cols, width: cardWidth}
	}, func(dims cardGridDims) {
		ui.Column().Style(style.Width(style.Fill), style.Gap(gap)).Children(func() {
			for start := 0; start < len(items); start += dims.cols {
				end := min(start+dims.cols, len(items))
				ui.Row().Style(style.Width(style.Fill), style.Gap(gap), style.Align(style.Start)).Children(func() {
					for _, item := range items[start:end] {
						a.renderCardAt(item, true, dims.width)
					}
				})
			}
		})
	})
}

type cardGridDims struct {
	cols  int
	width float32
}

const (
	cardGridMinWidth = float32(150)
	cardGridGap      = float32(16)
)

func cardGridLayout(available float32, narrow bool, gap float32) (int, float32) {
	cols := int((available + gap) / (cardGridMinWidth + gap))
	if narrow {
		cols = max(2, cols)
	}
	cols = max(1, cols)
	return cols, max(1, (available-gap*float32(cols-1))/float32(cols))
}

func (a *app) renderCardAt(item ytmusic.CardItem, loadArt bool, width float32) {
	p := a.pal

	card := ui.Column().Style(style.Width(width), style.Gap(8), style.Cursor(style.CursorPointer)).Unselectable().ContextMenu(a.cardMenu(item))
	card.OnClick(func() {
		a.openCard(item)
		a.touch()
	})

	card.Children(func() {
		// Cover image
		if isLikedPlaylistID(item.ID) {
			liked := ui.Box().Style(style.Width(width), style.Height(width), style.Radius(8), ui.GradientFill(ui.LinearGradient{
				From:  style.RGB(236, 64, 122),
				To:    style.RGB(156, 39, 176),
				Angle: 135,
			}), style.Align(style.Center), style.Justify(style.Center))
			liked.Children(func() {
				ui.Icon(iconHeartFill).Style(style.Width(48), style.Height(48), style.TextColor(style.RGBA(1, 1, 1, 0.92)))
			})
		} else if loadArt {
			a.coverImage(item.Thumbnail, width, 8)
		} else {
			a.coverImageCached(item.Thumbnail, width, 8)
		}

		// Titles
		ui.Text(item.Title).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(p.text), style.MaxLines(2)).Tooltip(item.Title)
		if item.Subtitle != "" {
			a.cardSubtitle(item, 12, p.muted, p.text)
		}
	})
}

// cardSubtitle shows a card's subtitle with the artist its names link: a
// shelf says "Artist • 28万次观看", and clicking the name opens the artist
// while the rest of the line stays as it was.
func (a *app) cardSubtitle(item ytmusic.CardItem, size float32, color, hover style.Color) {
	linked := map[string]ytmusic.ArtistRef{}
	for _, ar := range item.Artists {
		if ar.ID == "" {
			continue
		}
		linked[ytmusic.CleanArtistName(ar.Name)] = ar
	}
	// A name no page backs is no link: the line keeps the text it had.
	var parts []string
	for _, part := range strings.Split(item.Subtitle, "•") {
		if text := strings.TrimSpace(part); text != "" {
			parts = append(parts, text)
		}
	}
	if len(linked) == 0 || len(parts) == 0 {
		ui.Text(item.Subtitle).Style(style.FontSize(size), style.TextColor(color), style.SingleLine(true)).Tooltip(item.Subtitle)
		return
	}
	// The last part takes the room left, and the ellipsis with it.
	sizing := func(last bool) []style.Attr {
		if last {
			return []style.Attr{style.Grow(1), style.MinWidth(0), style.SingleLine(true)}
		}
		return []style.Attr{style.NoShrink(true), style.SingleLine(true)}
	}
	row := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Overflow(style.Clip)).Tooltip(item.Subtitle)
	row.Children(func() {
		for i, text := range parts {
			if i > 0 {
				ui.Text(" • ").Style(style.FontSize(size), style.TextColor(color), style.NoShrink(true))
			}
			last := i == len(parts)-1
			attrs := append([]style.Attr{style.FontSize(size), style.TextColor(color)}, sizing(last)...)
			if ar, ok := linked[text]; ok {
				link := ui.Row().Style(append([]style.Attr{style.Align(style.Center), style.Cursor(style.CursorPointer)}, sizing(last)...)...)
				link.OnClick(func() {
					a.setNowPlaying(false)
					a.open(artistRoute(ar, ytmusic.SearchArtists))
					a.touch()
				})
				link.Children(func() {
					ui.Text(text).Style(append(attrs, style.Hover(style.TextColor(hover), style.Underline(true)))...)
				})
				continue
			}
			ui.Text(text).Style(attrs...)
		}
	})
}

func (a *app) viewPlaylist() {
	liked := isLikedPlaylistID(a.route.id)
	if liked && a.profile == nil {
		a.viewLiked()
		return
	}
	if liked {
		a.loadLiked()
	}
	pl := a.playlists[a.route.id]
	if liked {
		if pl == nil {
			pl = a.playlists["LM"]
		}
		if pl == nil {
			pl = &ytmusic.Playlist{ID: a.route.id, Title: locales.LikedMusic()}
		}
	}
	if pl == nil {
		a.playlistLoading()
		return
	}
	tracks := pl.Tracks
	if liked || isLikedPlaylistID(pl.ID) {
		tracks = a.likedTracks()
		if len(tracks) == 0 && a.likedLoading {
			a.playlistLoading()
			return
		}
	}
	a.playlistTrackList(pl, tracks)
}

// playlistLoading fills the page while its playlist is on its way.
func (a *app) playlistLoading() {
	p := a.pal
	loading := locales.LoadingThePlaylist()
	if ytmusic.IsPodcastShowID(a.route.id) {
		loading = locales.LoadingThePodcast()
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
		ui.Spinner()
		ui.Text(loading).Style(style.FontSize(14), style.TextColor(p.muted))
	})
}

func (a *app) playlistTrackList(pl *ytmusic.Playlist, tracks []ytmusic.Track) {
	key := playlistKey(pl.ID)
	cur := a.pl.Current()

	listKey := "playlist:" + key
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.playlistHeader(pl, tracks)
		a.trackList(tracks, listKey, cur)
		if a.loadingMore[key] {
			a.playlistMoreFooter(key)
		}
	})
}

// trackList scrolls a page's songs under the header the page keeps above it,
// asking for the next page as the rows in view reach the end.
func (a *app) trackList(tracks []ytmusic.Track, key string, cur *ytmusic.Track) {
	list := ui.List(indexTracks(tracks), func(it indexedTrack) int { return it.i }, func(it indexedTrack, _ ui.ListRow) {
		a.renderTrackRow(tracks, it.i, cur)
	})
	list.EndReached(func(int) {
		a.loadMoreCurrentList()
	})
	list.KeyboardDismiss()
	a.listEl = list
	a.touchPullToRefresh(list)
	list.TrackScroll(a.trackListScroll(key)).Style(style.Grow(1), style.Width(style.Fill), style.Gap(2))
	a.hideScrollbars(list.Element)
}

func (a *app) playlistHeader(pl *ytmusic.Playlist, tracks []ytmusic.Track) {
	ui.DynamicOn(ui.Current().Size().Get, func(size ui.Size) {
		a.playlistHeaderView(pl, tracks, size)
	})
}

func (a *app) playlistHeaderView(pl *ytmusic.Playlist, tracks []ytmusic.Track, size ui.Size) {
	p := a.pal
	// A show's page lists episodes, not songs: name it and count them so.
	kind, byline, playAll := locales.Playlists(), locales.CreatedByPrefix(), locales.PlayAllCount()
	if pl.Podcast {
		kind, byline, playAll = locales.Podcasts(), locales.HostedByPrefix(), locales.PlayAllEpisodes()
	}
	if size.Height < detailHeaderCompactHeight {
		total := max(pl.TrackCount, len(tracks))
		meta := kind
		if pl.Podcast && pl.Author != "" {
			meta += " · " + byline + pl.Author
		} else if !pl.Podcast && pl.Subtitle != "" {
			meta = pl.Subtitle
		}
		var onAction func()
		if len(tracks) > 0 {
			onAction = func() { a.playAllPlaylist(playlistKey(pl.ID), tracks) }
		}
		a.renderCompactDetailHeader(compactDetailHeader{
			cover:       func(size float32) { a.playlistCover(pl, size, 10) },
			title:       pl.Title,
			meta:        meta,
			actionKey:   "pl-play-all",
			actionIcon:  iconPlay,
			actionLabel: fmt.Sprintf(playAll, total),
			onAction:    onAction,
		})
		return
	}
	narrow := size.Width < mobileBreakpoint
	coverSize, gap, titleSize := float32(160), float32(24), float32(28)
	if narrow {
		coverSize, gap, titleSize = 112, 16, 22
	}
	ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, 24, 0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(gap), style.Align(style.End)).Children(func() {
			a.playlistCover(pl, coverSize, 12)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				ui.Text(kind).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(p.accent))
				a.detailMarqueeTitle(pl.Title, titleSize, p.text)
				if pl.Podcast && pl.Author != "" {
					if pl.AuthorID != "" {
						// The author's channel, or the host's: a page to open.
						r := artistRoute(ytmusic.ArtistRef{ID: pl.AuthorID, Name: pl.Author}, ytmusic.SearchArtists)
						ui.Row().Style(style.Align(style.Center)).Children(func() {
							ui.Text(byline).Style(style.FontSize(13), style.TextColor(p.muted))
							a.link(pl.Author, 13, p.muted, p.text, r, false)
						})
					} else {
						ui.Text(byline+pl.Author).Style(style.FontSize(13), style.TextColor(p.muted))
					}
				} else if !pl.Podcast && pl.Subtitle != "" {
					ui.Text(pl.Subtitle).Style(style.FontSize(13), style.TextColor(p.muted))
				}
				if pl.Description != "" {
					ui.Text(pl.Description).Style(style.FontSize(12), style.TextColor(p.faint), style.MaxLines(2)).Tooltip(pl.Description)
				}
				playAllH, playAllPad := float32(36), float32(18)
				if androidUI {
					playAllH, playAllPad = m3ButtonHeight, 20
				}
				playAllBtn := ui.Row().Key("pl-play-all").Style(style.AlignSelf(style.Start), style.Height(playAllH), style.Radius(playAllH/2), style.Background(p.accent), style.Padding(0, playAllPad), style.Align(style.Center), style.Gap(8), style.Cursor(style.CursorPointer))
				playAllBtn.OnClick(func() {
					if len(tracks) > 0 {
						a.playAllPlaylist(playlistKey(pl.ID), tracks)
					}
					a.touch()
				})
				playAllBtn.Children(func() {
					ui.Icon(iconPlay).Style(style.Width(16), style.Height(16), style.TextColor(p.onAccent))
					total := pl.TrackCount
					if total < len(tracks) {
						total = len(tracks)
					}
					ui.Textf(playAll, total).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(p.onAccent))
				})
			})
		})
	})
}

func playlistKey(id string) string {
	if isLikedPlaylistID(id) {
		return "LM"
	}
	return id
}

// artistSongsKey is the cache key of an artist's complete song list. The list
// is playlist-shaped — it pages by continuation and plays as a queue — so it
// lives in the playlist cache, under a key no playlist route can use.
func artistSongsKey(artistID string) string {
	return "artist-songs:" + artistID
}

func (a *app) playlistMoreFooter(key string) {
	p := a.pal
	ui.Row().Style(style.Width(style.Fill), style.Height(44), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
		if a.loadingMore[key] {
			ui.Spinner()
			ui.Text(locales.LoadingMore()).Style(style.FontSize(12), style.TextColor(p.muted))
		} else {
			ui.Text(locales.LoadMoreHint()).Style(style.FontSize(12), style.TextColor(p.faint))
		}
	})
}

func (a *app) viewAlbum() {
	al := a.albums[a.route.id]
	if al == nil {
		p := a.pal
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Spinner()
			ui.Text(locales.LoadingTheAlbum()).Style(style.FontSize(14), style.TextColor(p.muted))
		})
		return
	}

	cur := a.pl.Current()
	listKey := "album:" + al.ID
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.albumHeader(al)
		a.trackList(al.Tracks, listKey, cur)
	})
}

func (a *app) albumHeader(al *ytmusic.Album) {
	ui.DynamicOn(ui.Current().Size().Get, func(size ui.Size) {
		a.albumHeaderView(al, size)
	})
}

func (a *app) albumHeaderView(al *ytmusic.Album, size ui.Size) {
	p := a.pal
	if size.Height < detailHeaderCompactHeight {
		meta := locales.Albums()
		var names []string
		for _, ar := range al.Artists {
			if name := strings.TrimSpace(ytmusic.CleanArtistName(ar.Name)); name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			meta += " · " + strings.Join(names, ", ")
		}
		if al.Year != "" {
			meta += " · " + al.Year
		}
		var onAction func()
		if len(al.Tracks) > 0 {
			onAction = func() { a.pl.SetQueue(al.Tracks, 0) }
		}
		a.renderCompactDetailHeader(compactDetailHeader{
			cover:       func(size float32) { a.coverImage(al.Thumbnail, size, 10) },
			title:       al.Title,
			meta:        meta,
			actionKey:   "al-play-all",
			actionIcon:  iconPlay,
			actionLabel: fmt.Sprintf(locales.PlayAlbumCount(), len(al.Tracks)),
			onAction:    onAction,
		})
		return
	}
	narrow := size.Width < mobileBreakpoint
	coverSize, gap, titleSize := float32(160), float32(24), float32(28)
	if narrow {
		coverSize, gap, titleSize = 112, 16, 22
	}
	ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, 24, 0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(gap), style.Align(style.End)).Children(func() {
			a.coverImage(al.Thumbnail, coverSize, 12)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				ui.Text(locales.Albums()).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(p.accent))
				a.detailMarqueeTitle(al.Title, titleSize, p.text)
				if len(al.Artists) > 0 {
					// The byline links like the artist line of every track
					// below it, opening the artist rather than dead-ending.
					a.artistByline("album-"+al.ID, al.Artists, 14, ytmusic.SearchArtists, p.text, p.text, false)
				}
				if al.Year != "" {
					ui.Text(al.Year).Style(style.FontSize(12), style.TextColor(p.muted))
				}
				playAllH, playAllPad := float32(36), float32(18)
				if androidUI {
					playAllH, playAllPad = m3ButtonHeight, 20
				}
				playAllBtn := ui.Row().Key("al-play-all").Style(style.AlignSelf(style.Start), style.Height(playAllH), style.Radius(playAllH/2), style.Background(p.accent), style.Padding(0, playAllPad), style.Align(style.Center), style.Gap(8), style.Cursor(style.CursorPointer))
				playAllBtn.OnClick(func() {
					if len(al.Tracks) > 0 {
						a.pl.SetQueue(al.Tracks, 0)
					}
					a.touch()
				})
				playAllBtn.Children(func() {
					ui.Icon(iconPlay).Style(style.Width(16), style.Height(16), style.TextColor(p.onAccent))
					ui.Textf(locales.PlayAlbumCount(), len(al.Tracks)).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(p.onAccent))
				})
			})
		})
	})
}

func (a *app) viewArtist() {
	art := a.artists[a.route.id]
	if art == nil {
		p := a.pal
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Spinner()
			ui.Text(locales.LoadingTheArtist()).Style(style.FontSize(14), style.TextColor(p.muted))
		})
		return
	}

	cur := a.pl.Current()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.artistHeader(art)
		// The songs and the page's other carousels scroll together under the
		// header, which stays where it is.
		scroll := a.scrollView().Style(style.Grow(1), style.Width(style.Fill)).TrackScroll(a.trackListScroll("artist:" + art.ID))
		a.touchPullToRefresh(scroll)
		scroll.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
				for i, sec := range artistSections(art) {
					if sec.Layout == "songs" {
						a.artistSongsSection(sec, cur)
						continue
					}
					a.renderSection(fmt.Sprintf("artist-%s-sec-%d", art.ID, i), ytmusic.Section{Title: sec.Title, Items: sec.Items})
				}
			})
		})
	})
}

// artistSections is the page's sections in the order YouTube lists them.
// Older fixtures and cached pages built before ordered sections fall back to
// the grouped fields in the order they used to show.
func artistSections(art *ytmusic.Artist) []ytmusic.ArtistSection {
	if len(art.Sections) > 0 {
		return art.Sections
	}
	var sections []ytmusic.ArtistSection
	if len(art.TopTracks) > 0 {
		sections = append(sections, ytmusic.ArtistSection{Title: locales.PopularSongs(), Layout: "songs", Tracks: art.TopTracks})
	}
	if len(art.Albums) > 0 {
		sections = append(sections, ytmusic.ArtistSection{Title: locales.Albums(), Items: albumCards(art.Albums)})
	}
	if len(art.Singles) > 0 {
		sections = append(sections, ytmusic.ArtistSection{Title: locales.SinglesAndEPs(), Items: albumCards(art.Singles)})
	}
	for _, col := range art.Collections {
		sections = append(sections, ytmusic.ArtistSection{Title: col.Title, Items: col.Items})
	}
	return sections
}

func albumCards(items []ytmusic.AlbumItem) []ytmusic.CardItem {
	cards := make([]ytmusic.CardItem, len(items))
	for i, al := range items {
		cards[i] = ytmusic.CardItem{
			ID:        al.ID,
			Title:     al.Title,
			Subtitle:  al.Year,
			Thumbnail: al.Thumbnail,
			Type:      albumCardType(al.Type),
			Track:     al.Track,
		}
	}
	return cards
}

func (a *app) artistSongsSection(sec ytmusic.ArtistSection, cur *ytmusic.Track) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		if sec.Title != "" {
			ui.Text(sec.Title).Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(a.pal.text), style.Padding(0, 0, 10, 0))
		}
		for i := range sec.Tracks {
			a.renderTrackRow(sec.Tracks, i, cur)
		}
	})
}

func (a *app) artistHeader(art *ytmusic.Artist) {
	ui.DynamicOn(ui.Current().Size().Get, func(size ui.Size) {
		a.artistHeaderView(art, size)
	})
}

func (a *app) artistHeaderView(art *ytmusic.Artist, size ui.Size) {
	p := a.pal
	if size.Height < detailHeaderCompactHeight {
		meta := ""
		if art.Subscribers != "" {
			meta = art.Subscribers + locales.SubscribersSuffix()
		}
		var onAction func()
		if art.SongsID != "" {
			onAction = func() { a.open(route{page: pageArtistSongs, id: art.ID}) }
		}
		a.renderCompactDetailHeader(compactDetailHeader{
			cover:       func(size float32) { a.coverImage(art.Thumbnail, size, size/2) },
			title:       art.Name,
			meta:        meta,
			subheading:  "",
			actionKey:   "art-all-songs",
			actionIcon:  iconMusic,
			actionLabel: locales.SeeAllSongs(),
			onAction:    onAction,
		})
		return
	}
	narrow := size.Width < mobileBreakpoint
	coverSize, coverRadius, gap, titleSize := float32(120), float32(60), float32(24), float32(32)
	if narrow {
		coverSize, coverRadius, gap, titleSize = 88, 44, 16, 26
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(24), style.Padding(0, 0, 20, 0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(gap), style.Align(style.Center)).Children(func() {
			a.coverImage(art.Thumbnail, coverSize, coverRadius)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				a.detailMarqueeTitle(art.Name, titleSize, p.text)
				if art.Subscribers != "" {
					ui.Text(art.Subscribers+locales.SubscribersSuffix()).Style(style.FontSize(13), style.TextColor(p.muted))
				}
				// The shelf's more button is the only way to the artist's
				// complete song list; without it there is nothing to show.
				if art.SongsID != "" {
					allSongsH, allSongsPad := float32(32), float32(16)
					allSongsBg := p.card
					if androidUI {
						allSongsH, allSongsPad = m3ButtonHeight, 18
						allSongsBg = p.secondaryContainer
					}
					allSongsBtn := ui.Row().Key("art-all-songs").Style(style.AlignSelf(style.Start), style.Height(allSongsH), style.Radius(allSongsH/2), style.Background(allSongsBg), style.Padding(0, allSongsPad), style.Align(style.Center), style.Gap(6), style.Cursor(style.CursorPointer))
					allSongsBtn.OnClick(func() {
						a.open(route{page: pageArtistSongs, id: art.ID})
						a.touch()
					})
					allSongsBtn.Children(func() {
						ui.Icon(iconMusic).Style(style.Width(14), style.Height(14), style.TextColor(p.text))
						ui.Text(locales.SeeAllSongs()).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(p.text))
					})
				}
			})
		})
	})
}

// viewArtistSongs shows the song list behind an artist page. The shelf on the
// artist page previews only a handful of songs, and searching the artist's
// name would hand back other artists' hits under that name.
func (a *app) viewArtistSongs() {
	p := a.pal
	id := a.route.id
	key := artistSongsKey(id)
	pl := a.playlists[key]
	if pl == nil {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
			ui.Spinner()
			ui.Text(locales.LoadingSongs()).Style(style.FontSize(14), style.TextColor(p.muted))
		})
		return
	}

	tracks := pl.Tracks
	if len(tracks) == 0 && !a.loadingMore[key] {
		ui.Column().Style(style.Width(style.Fill), style.Gap(20)).Children(func() {
			a.artistSongsHeader(id, key, pl, tracks)
			a.libraryEmpty(locales.NoSongsYet())
		})
		return
	}

	cur := a.pl.Current()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.artistSongsHeader(id, key, pl, tracks)
		a.trackList(tracks, key, cur)
		if a.loadingMore[key] {
			a.playlistMoreFooter(key)
		}
	})
}

func (a *app) artistSongsHeader(artistID, key string, pl *ytmusic.Playlist, tracks []ytmusic.Track) {
	ui.DynamicOn(ui.Current().Size().Get, func(size ui.Size) {
		a.artistSongsHeaderView(artistID, key, pl, tracks, size)
	})
}

func (a *app) artistSongsHeaderView(artistID, key string, pl *ytmusic.Playlist, tracks []ytmusic.Track, size ui.Size) {
	p := a.pal
	name, cover := pl.Title, ""
	if art := a.artists[artistID]; art != nil {
		name, cover = art.Name, art.Thumbnail
	}
	if name == "" {
		name = locales.AllSongs()
	}
	if size.Height < detailHeaderCompactHeight {
		var onAction func()
		if len(tracks) > 0 {
			onAction = func() { a.playAllPlaylist(key, tracks) }
		}
		a.renderCompactDetailHeader(compactDetailHeader{
			cover:       func(size float32) { a.coverImage(cover, size, 10) },
			title:       name,
			meta:        artistSongsCount(len(tracks), pl.Continuation != ""),
			actionKey:   "artist-songs-play-all",
			actionIcon:  iconPlay,
			actionLabel: fmt.Sprintf(locales.PlayAllCount(), len(tracks)),
			onAction:    onAction,
		})
		return
	}
	narrow := size.Width < mobileBreakpoint
	coverSize, gap, titleSize := float32(160), float32(24), float32(28)
	if narrow {
		coverSize, gap, titleSize = 112, 16, 22
	}

	ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, 24, 0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(gap), style.Align(style.End)).Children(func() {
			a.coverImage(cover, coverSize, 12)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				ui.Text(locales.Artists()).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(p.accent))
				a.detailMarqueeTitle(name, titleSize, p.text)
				ui.Text(artistSongsCount(len(tracks), pl.Continuation != "")).Style(style.FontSize(13), style.TextColor(p.muted))
				playAllH, playAllPad := float32(36), float32(18)
				if androidUI {
					playAllH, playAllPad = m3ButtonHeight, 20
				}
				playAllBtn := ui.Row().Key("artist-songs-play-all").Style(style.AlignSelf(style.Start), style.Height(playAllH), style.Radius(playAllH/2), style.Background(p.accent), style.Padding(0, playAllPad), style.Align(style.Center), style.Gap(8), style.Cursor(style.CursorPointer))
				playAllBtn.OnClick(func() {
					if len(tracks) > 0 {
						a.playAllPlaylist(key, tracks)
					}
					a.touch()
				})
				playAllBtn.Children(func() {
					ui.Icon(iconPlay).Style(style.Width(16), style.Height(16), style.TextColor(p.onAccent))
					ui.Textf(locales.PlayAllCount(), len(tracks)).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(p.onAccent))
				})
			})
		})
	})
}

// artistSongsCount reports how much of a paged song list has arrived: the
// endpoint answers a page at a time until its continuation runs dry.
func artistSongsCount(loaded int, more bool) string {
	if more {
		return fmt.Sprintf(locales.SongsLoaded(), loaded)
	}
	return fmt.Sprintf(locales.SongCount(), loaded)
}

func (a *app) viewLiked() {
	likedPlaylist := a.playlists["LM"]
	tracks := a.likedTracks()
	total := len(tracks)
	if likedPlaylist != nil && likedPlaylist.TrackCount > total {
		total = likedPlaylist.TrackCount
	}

	if len(tracks) == 0 {
		if a.likedLoading {
			a.playlistLoading()
			return
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(24)).Children(func() {
			a.likedHeader(likedPlaylist, tracks, total)
			a.likedEmpty()
		})
		return
	}

	cur := a.pl.Current()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.likedHeader(likedPlaylist, tracks, total)
		a.trackList(tracks, "liked", cur)
		if a.loadingMore["LM"] {
			a.playlistMoreFooter("LM")
		}
	})
}

func (a *app) likedHeader(likedPlaylist *ytmusic.Playlist, tracks []ytmusic.Track, total int) {
	ui.DynamicOn(ui.Current().Size().Get, func(size ui.Size) {
		a.likedHeaderView(likedPlaylist, tracks, total, size)
	})
}

func (a *app) likedHeaderView(likedPlaylist *ytmusic.Playlist, tracks []ytmusic.Track, total int, size ui.Size) {
	p := a.pal
	if size.Height < detailHeaderCompactHeight {
		var onAction func()
		if len(tracks) > 0 {
			onAction = func() {
				if likedPlaylist != nil {
					a.playAllPlaylist("LM", tracks)
				} else {
					a.pl.SetQueue(tracks, 0)
				}
			}
		}
		a.renderCompactDetailHeader(compactDetailHeader{
			cover: func(size float32) {
				ui.Box().Style(style.Width(size), style.Height(size), style.Radius(8), ui.GradientFill(ui.LinearGradient{
					From:  style.RGB(236, 64, 122),
					To:    style.RGB(156, 39, 176),
					Angle: 135,
				}), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(iconHeartFill).Style(style.Width(size*0.4), style.Height(size*0.4), style.TextColor(style.RGBA(1, 1, 1, 0.92)))
				})
			},
			title:       locales.LikedMusic(),
			meta:        fmt.Sprintf(locales.SongCount(), total),
			actionKey:   "liked-play-all",
			actionIcon:  iconPlay,
			actionLabel: locales.PlayAll(),
			onAction:    onAction,
		})
		return
	}
	narrow := size.Width < mobileBreakpoint
	coverSize, gap, titleSize, iconSize := float32(120), float32(20), float32(28), float32(48)
	if narrow {
		coverSize, gap, titleSize, iconSize = 96, 14, 24, 38
	}
	ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, 24, 0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(gap), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(coverSize), style.Height(coverSize), style.Radius(12), style.Background(p.accent), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconHeartFill).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(p.onAccent))
			})
			ui.Column().Style(style.Gap(6)).Children(func() {
				ui.Text(locales.LikedMusic()).Style(style.FontSize(titleSize), style.FontWeight(style.Bold), style.TextColor(p.text))
				ui.Textf(locales.SongCount(), total).Style(style.FontSize(13), style.TextColor(p.muted))
				if len(tracks) > 0 {
					playAllBtn := ui.Row().Key("liked-play-all").Style(style.AlignSelf(style.Start), style.Height(34), style.Radius(17), style.Background(p.accent), style.Padding(0, 16), style.Align(style.Center), style.Gap(6), style.Cursor(style.CursorPointer))
					playAllBtn.OnClick(func() {
						if likedPlaylist != nil {
							a.playAllPlaylist("LM", tracks)
						} else {
							a.pl.SetQueue(tracks, 0)
						}
						a.touch()
					})
					playAllBtn.Children(func() {
						ui.Icon(iconPlay).Style(style.Width(14), style.Height(14), style.TextColor(p.onAccent))
						ui.Text(locales.PlayAll()).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(p.onAccent))
					})
				}
			})
		})
	})
}

func (a *app) likedEmpty() {
	p := a.pal
	if a.profile != nil && a.libraryLoading {
		ui.Column().Style(style.Width(style.Fill), style.Height(200), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
			ui.Spinner()
			ui.Text(locales.SyncingLikedMusicFromYouTube()).Style(style.FontSize(14), style.TextColor(p.muted))
		})
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(200), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
		ui.Text(locales.NoLikedMusicYet()).Style(style.FontSize(15), style.FontWeight(style.Bold), style.TextColor(p.muted))
		ui.Text(locales.LikedEmptyHint()).Style(style.FontSize(13), style.TextColor(p.faint))
	})
}

func (a *app) renderTrackTable(tracks []ytmusic.Track) {
	cur := a.pl.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		for i := range tracks {
			a.renderTrackRow(tracks, i, cur)
		}
	})
}

func (a *app) renderTrackRow(tracks []ytmusic.Track, idx int, cur *ytmusic.Track) {
	p := a.pal
	t := tracks[idx]
	isPlaying := cur != nil && cur.ID == t.ID

	playList := func() {
		a.playListFromPage(tracks, idx)
		a.touch()
	}
	row := ui.Row().Key(fmt.Sprintf("track-%s-%d", t.ID, idx)).Style(style.Width(style.Fill), style.Height(52), style.Radius(8), style.Padding(0, 12), style.Align(style.Center), style.Gap(14), style.Cursor(style.CursorPointer), style.Hover(style.Background(p.hover))).Unselectable().ContextMenu(a.trackMenuWithList(t, playList, a.trackListPlayLabel()))
	row.OnClick(func() {
		a.playTracksFromPage(tracks, idx)
		a.touch()
	})

	row.Children(func() {
		// Index or play indicator
		ui.Box().Style(style.Width(24), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if isPlaying {
				ui.Icon(iconPlay).Style(style.Width(14), style.Height(14), style.TextColor(p.accent))
			} else {
				ui.Textf("%d", idx+1).Style(style.FontSize(13), style.TextColor(p.muted))
			}
		})

		// Thumbnail
		a.coverImage(t.Thumbnail, 36, 6)

		// Title & artist
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			tText := ui.Text(t.Title).Style(style.FontSize(14), style.SingleLine(true)).Tooltip(t.Title)
			if isPlaying {
				tText.Style(style.FontWeight(style.Bold), style.TextColor(p.accent))
			} else {
				tText.Style(style.TextColor(p.text))
			}
			a.artistLinks(t, p.muted, p.text, true)
		})

		// Like button, redrawn alone when it changes.
		ui.DynamicOn(func() bool {
			_ = a.chromeSig.Get()
			return a.isLiked(t.ID)
		}, func(liked bool) {
			likeLabel := locales.LikePrefix() + t.Title
			if liked {
				likeLabel = locales.UnlikePrefix() + t.Title
			}
			likeBtn := ui.Box().Key(fmt.Sprintf("like-row-%d", idx)).Label(likeLabel).Style(style.Width(28), style.Height(28), style.Radius(14), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
			likeBtn.OnClick(func() {
				a.toggleLike(t)
				a.likeChanged()
			})
			likeBtn.Children(func() {
				if liked {
					ui.Icon(iconHeartFill).Style(style.Width(16), style.Height(16), style.TextColor(p.accent))
				} else {
					ui.Icon(iconHeart).Style(style.Width(16), style.Height(16), style.TextColor(p.faint))
				}
			})
		})

		// What the cache is doing with this song, when it is doing anything.
		a.cacheBadge(t.ID, p.muted)

		// Duration: only reserve the fixed column when at least one track in
		// the list reports a duration (artist top-tracks shelves omit it).
		if tracksHaveDuration(tracks) {
			durStr := t.DurationString()
			if t.DurationMs <= 0 {
				durStr = ""
			}
			ui.Text(durStr).Style(style.FontSize(12), style.TextColor(p.muted), style.Width(48))
		}
	})
}

func tracksHaveDuration(tracks []ytmusic.Track) bool {
	for i := range tracks {
		if tracks[i].DurationMs > 0 {
			return true
		}
	}
	return false
}

func (a *app) artistLinks(t ytmusic.Track, color, hover style.Color, singleLine bool) ui.Element {
	// A show a podcast episode plays under is not a musician: searching its
	// name among the artists finds nothing.
	fallback := ytmusic.SearchArtists
	if t.Podcast {
		fallback = ytmusic.SearchPodcasts
	}
	return a.artistByline(t.ID, t.Artists, 12, fallback, color, hover, singleLine)
}

// artistByline renders artist names that open the artist's page, the show's
// page for a podcast, and a search of the artists or the podcasts when the
// name carries no page. Page headers and track rows share it so a name links
// wherever it appears; key scopes the links within the caller. singleLine
// keeps the names on one line, cutting what does not fit, rather than
// wrapping them into the room of the row below.
func (a *app) artistByline(key string, artists []ytmusic.ArtistRef, size float32, fallback ytmusic.SearchType, color, hover style.Color, singleLine bool) ui.Element {
	return ui.Row().Style(style.Wrap(!singleLine), style.Align(style.Center)).Children(func() {
		if len(artists) == 0 {
			t := ui.Text(locales.UnknownArtist()).Style(style.FontSize(size), style.TextColor(color))
			if singleLine {
				t.Style(style.SingleLine(true))
			}
			return
		}
		n := 0
		for _, ar := range artists {
			artist := ar
			artist.Name = ytmusic.CleanArtistName(artist.Name)
			if artist.Name == "" {
				continue
			}
			if n > 0 {
				sep := ui.Text(", ").Style(style.FontSize(size), style.TextColor(color))
				if singleLine {
					sep.Style(style.SingleLine(true))
				}
			}
			a.link(artist.Name, size, color, hover, artistRoute(artist, fallback), singleLine)
			n++
		}
	})
}

// artistRoute is where a name leads: the artist's page, the show's page for a
// podcast, or a search of the artists or the podcasts when it names no page.
func artistRoute(artist ytmusic.ArtistRef, fallback ytmusic.SearchType) route {
	r := route{page: pageSearch, query: artist.Name, kind: fallback}
	switch {
	case strings.HasPrefix(artist.ID, "UC"):
		r = route{page: pageArtist, id: artist.ID}
	case ytmusic.IsPodcastShowID(artist.ID):
		r = route{page: pagePlaylist, id: artist.ID}
	}
	return r
}

func (a *app) link(text string, size float32, color, hover style.Color, r route, singleLine bool) {
	// Hover on the clickable row, not its text: with a hovering child under a
	// clickable row MyGo's touch hit-test lets the row take the tap.
	ui.Row().Style(style.Align(style.Center), style.Cursor(style.CursorPointer), style.TextColor(color), style.Hover(style.TextColor(hover), style.Underline(true))).OnClick(func() {
		a.setNowPlaying(false)
		a.open(r)
		a.touch()
	}).Children(func() {
		t := ui.Text(text).Style(style.FontSize(size))
		if singleLine {
			t.Style(style.SingleLine(true))
		}
	})
}

// likeChanged redraws what a like changes: the hearts alone, unless the page
// lists the liked songs, whose rows come and go with them.
func (a *app) likeChanged() {
	a.chromeSig.Update(func(n uint64) uint64 { return n + 1 })
	if a.route.page == pageLiked || a.route.id == "LM" {
		a.touch()
	}
	if a.pl != nil {
		a.resumeMediaSession()
		a.publishNowPlaying()
	}
}

func albumCardType(typ string) string {
	switch typ {
	case "artist", "playlist", "track", "podcast":
		return typ
	default:
		return "album"
	}
}
