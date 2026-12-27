package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/ytmusic"
)

// indexedTrack is a track of a page with its place there: the key of the row
// that shows it, which stays the same as the page loads more.
type indexedTrack struct {
	i int
	t ytmusic.Track
}

// indexTracks numbers a page's tracks for the list that shows them.
func indexTracks(tracks []ytmusic.Track) []indexedTrack {
	out := make([]indexedTrack, len(tracks))
	for i, t := range tracks {
		out[i] = indexedTrack{i: i, t: t}
	}
	return out
}

func (a *app) searchFilters(r route) {
	p := a.pal
	categories := []struct {
		label string
		kind  ytmusic.SearchType
	}{
		{locales.All(), ytmusic.SearchAll},
		{locales.Songs(), ytmusic.SearchSongs},
		{locales.Videos(), ytmusic.SearchVideos},
		{locales.Albums(), ytmusic.SearchAlbums},
		{locales.Artists(), ytmusic.SearchArtists},
		{locales.Playlists(), ytmusic.SearchPlaylists},
		{locales.Podcasts(), ytmusic.SearchPodcasts},
		{locales.Episodes(), ytmusic.SearchPodcastEpisodes},
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		// The filters stay on one line: a finger pans the strip when it is
		// wider than the page, and the state keeps that position as the
		// chosen filter rebuilds the page.
		a.scrollView().Key("search-filter-scroll").Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1), s.MinWidth(0)).TrackScroll(a.sectionScroll("search-filters")).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				for _, cat := range categories {
					active := r.kind == cat.kind
					height, radius, pad := m3ChipHeight, m3RadiusChip, float32(14)
					bg, txtCol := s.Transparent, p.muted
					borderW := float32(1)
					showCheck := false
					if androidUI {
						if active {
							bg = p.secondaryContainer
							txtCol = p.onSecondaryContainer
							borderW = 0
							showCheck = true
						}
					} else {
						height, radius, pad = 32, 16, 16
						bg, borderW = p.card, 0
						if active {
							bg, txtCol = p.text, p.sidebar
						}
					}
					pill := ui.Row().Key("pill-"+cat.label).Style(s.Height(height), s.Radius(radius), s.Background(bg), s.BorderWidth(borderW), s.BorderColor(p.outlineVariant), s.Padding(0, pad), s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer), s.NoShrink(true))
					pill.OnClick(func() {
						a.searchFilter = cat.kind
						a.open(route{
							page:  pageSearch,
							query: r.query,
							kind:  cat.kind,
						})
						a.touch()
					})
					pill.Children(func() {
						if showCheck {
							ui.Icon(iconCheck).Style(s.Width(15), s.Height(15), s.TextColor(txtCol), s.NoShrink(true))
						}
						ui.Text(cat.label).Style(s.FontSize(13), s.TextColor(txtCol), s.FontWeight(weightOf(active)), s.SingleLine(true))
					})
				}
			})
		})
	})
}

// weightOf picks the weight of a label the state marks as chosen.
func weightOf(chosen bool) s.Weight {
	if chosen {
		return s.Bold
	}
	return s.Regular
}

func (a *app) searchTrackList(r route, res *ytmusic.SearchResult) {
	key := fmt.Sprintf("search:%s:%d", r.query, r.kind)
	cur := a.pl.Current()
	title := locales.Songs()
	switch r.kind {
	case ytmusic.SearchVideos:
		title = locales.Videos()
	case ytmusic.SearchPodcastEpisodes:
		title = locales.Episodes()
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(20), s.Padding(0, 0, 12, 0)).Children(func() {
			a.searchFilters(r)
			ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(a.pal.text))
		})
		a.trackList(res.Tracks, key, cur)
	})
}

func (a *app) viewSearch() {
	p := a.pal
	r := a.route
	res := a.searches[r]

	if a.pageUsesTrackList() && res != nil && len(res.Tracks) > 0 &&
		len(res.Artists) == 0 && len(res.Albums) == 0 && len(res.Playlists) == 0 {
		a.searchTrackList(r, res)
		return
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(20)).Children(func() {
		a.searchFilters(r)

		// Loading indicator
		if res == nil {
			ui.Column().Style(s.Width(s.Fill), s.Height(200), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
				ui.Spinner()
				ui.Textf(locales.SearchingFor(), r.query).Style(s.FontSize(14), s.TextColor(p.muted))
			})
			return
		}

		// Empty check
		hasResults := len(res.Tracks) > 0 || len(res.Artists) > 0 || len(res.Albums) > 0 || len(res.Playlists) > 0 || len(res.Podcasts) > 0
		if !hasResults {
			ui.Column().Style(s.Width(s.Fill), s.Height(200), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text(locales.NoResultsFound()).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(p.muted))
				ui.Text(locales.TryOtherWords()).Style(s.FontSize(13), s.TextColor(p.faint))
			})
			return
		}

		// Tracks
		if len(res.Tracks) > 0 {
			title := locales.Songs()
			if r.kind == ytmusic.SearchPodcastEpisodes {
				title = locales.Episodes()
			}
			ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(p.text))
			a.renderTrackTable(res.Tracks)
		}

		searchKey := fmt.Sprintf("search-%s-%d", r.query, r.kind)

		// Artists
		if len(res.Artists) > 0 {
			items := make([]ytmusic.CardItem, len(res.Artists))
			for i, art := range res.Artists {
				items[i] = ytmusic.CardItem{
					ID:        art.ID,
					Title:     art.Name,
					Thumbnail: art.Thumbnail,
					Type:      "artist",
				}
			}
			a.renderSection(searchKey+"-artists", ytmusic.Section{Title: locales.Artists(), Items: items})
		}

		// Albums
		if len(res.Albums) > 0 {
			items := make([]ytmusic.CardItem, len(res.Albums))
			for i, al := range res.Albums {
				items[i] = ytmusic.CardItem{
					ID:        al.ID,
					Title:     al.Title,
					Subtitle:  al.Artist,
					Thumbnail: al.Thumbnail,
					Type:      "album",
					Artists:   al.Artists,
				}
			}
			a.renderSection(searchKey+"-albums", ytmusic.Section{Title: locales.Albums(), Items: items})
		}

		// Playlists
		if len(res.Playlists) > 0 {
			items := make([]ytmusic.CardItem, len(res.Playlists))
			for i, pl := range res.Playlists {
				items[i] = ytmusic.CardItem{
					ID:        pl.ID,
					Title:     pl.Title,
					Subtitle:  pl.Author,
					Thumbnail: pl.Thumbnail,
					Type:      "playlist",
					Artists:   pl.Artists,
				}
			}
			a.renderSection(searchKey+"-playlists", ytmusic.Section{Title: locales.Playlists(), Items: items})
		}

		// Podcast shows
		if len(res.Podcasts) > 0 {
			a.renderSection(searchKey+"-podcasts", ytmusic.Section{Title: locales.Podcasts(), Items: res.Podcasts})
		}
	})
}
