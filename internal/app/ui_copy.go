package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/ytmusic"
)

func trackCopyText(t ytmusic.Track) string {
	if artists := t.ArtistNames(); artists != "" {
		return t.Title + " - " + artists
	}
	return t.Title
}

// trackMenu is the long-press (or right-click) menu of a song: first the
// artist and album pages it names, then the desktop copy actions.
func (a *app) trackMenu(t ytmusic.Track) func(*ui.Menu) {
	return a.trackMenuWithOptions(t, trackMenuOptions{})
}

func (a *app) trackMenuWithList(t ytmusic.Track, playList func(), playListLabel string) func(*ui.Menu) {
	opts := trackMenuOptions{playList: playList, playListLabel: playListLabel}
	if a.route.page == pagePlaylist && a.editablePlaylist(a.route.id) {
		opts.removeFromPlaylist = a.route.id
	}
	return a.trackMenuWithOptions(t, opts)
}

func (a *app) trackMenuInQueue(t ytmusic.Track, row int) func(*ui.Menu) {
	opts := trackMenuOptions{inQueue: true}
	if row >= 0 {
		opts.removeFromQueue = func() { a.removeQueueRow(row, t.ID) }
	}
	return a.trackMenuWithOptions(t, opts)
}

// removeQueueRow takes an upcoming song out of the queue. row is where the
// menu was opened; if playback moved the rows since, it removes the next
// upcoming copy of the same song rather than whatever sits there now.
func (a *app) removeQueueRow(row int, id string) {
	tracks, at := a.pl.QueueView()
	if row > at && row < len(tracks) && tracks[row].ID == id {
		if a.pl.RemoveQueueRow(row) {
			a.touch()
		}
		return
	}
	for i := at + 1; i < len(tracks); i++ {
		if tracks[i].ID == id {
			if a.pl.RemoveQueueRow(i) {
				a.touch()
			}
			return
		}
	}
}

type trackMenuOptions struct {
	playList           func()
	playListLabel      string
	inQueue            bool
	removeFromPlaylist string
	removeFromQueue    func()
}

func (a *app) trackMenuWithOptions(t ytmusic.Track, opts trackMenuOptions) func(*ui.Menu) {
	c := ui.Current()
	return func(m *ui.Menu) {
		touchMenuStyle(m)
		if !opts.inQueue {
			m.Item(locales.AddToQueue()).Icon(menuIconQueue).OnClick(func() {
				a.pl.Append(t)
				c.Toast(fmt.Sprintf(locales.AddedToQueue(), t.Title))
				a.touch()
			})
		}
		if opts.playList != nil {
			m.Item(opts.playListLabel).Icon(menuIconPlay).OnClick(func() {
				opts.playList()
				a.touch()
			})
		}
		m.Item(locales.AddToPlaylist()).Icon(menuIconPlaylistAdd).OnClick(func() {
			a.openPlaylistPicker(t)
		})
		if opts.removeFromPlaylist != "" {
			m.Item(locales.RemoveFromPlaylist()).Icon(menuIconTrash).OnClick(func() {
				a.removeTrackFromPlaylist(opts.removeFromPlaylist, t)
			})
		}
		if opts.removeFromQueue != nil {
			m.Item(locales.RemoveFromQueue()).Icon(menuIconTrash).OnClick(opts.removeFromQueue)
		}
		if a.cacheStateOf(t.ID) == cacheAbsent {
			m.Item(locales.CacheSong()).Icon(menuIconDownload).OnClick(func() {
				if n := a.cacheTracks([]ytmusic.Track{t}); n > 0 {
					c.Toast(fmt.Sprintf(locales.CacheQueuedNotice(), n))
				}
				a.touch()
			})
		} else {
			m.Item(locales.UncacheSong()).Icon(menuIconTrash).OnClick(func() {
				a.uncacheTrack(t.ID)
			})
		}
		m.Separator()

		fallback := ytmusic.SearchArtists
		if t.Podcast {
			fallback = ytmusic.SearchPodcasts
		}
		navigable := false
		for _, artist := range t.Artists {
			artist.Name = ytmusic.CleanArtistName(artist.Name)
			if artist.Name == "" {
				continue
			}
			m.Item(fmt.Sprintf(locales.GoToArtist(), artist.Name)).Icon(menuIconUser).OnClick(func() {
				a.setNowPlaying(false)
				a.open(artistRoute(artist, fallback))
				a.touch()
			})
			navigable = true
		}
		if t.Album.Name != "" {
			albumRoute := route{page: pageSearch, query: t.Album.Name, kind: ytmusic.SearchAlbums}
			if t.Album.ID != "" {
				albumRoute = route{page: pageAlbum, id: t.Album.ID}
			}
			m.Item(fmt.Sprintf(locales.GoToAlbum(), t.Album.Name)).Icon(menuIconDisc).OnClick(func() {
				a.setNowPlaying(false)
				a.open(albumRoute)
				a.touch()
			})
			navigable = true
		}
		if navigable {
			m.Separator()
		}
		if !androidUI {
			m.Item(locales.CopySongName()).Icon(menuIconCopy).OnClick(func() {
				c.Clipboard().SetText(t.Title)
			})
			if artists := t.ArtistNames(); artists != "" {
				m.Item(locales.CopyArtist()).Icon(menuIconCopy).OnClick(func() {
					c.Clipboard().SetText(artists)
				})
			}
			m.Separator()
		}
		m.Item(locales.CopySongInformation()).Icon(menuIconCopy).OnClick(func() {
			c.Clipboard().SetText(trackCopyText(t))
		})
	}
}

func isSingleCard(item ytmusic.CardItem) bool {
	sub := strings.TrimSpace(item.Subtitle)
	if sub == "" {
		return false
	}
	for _, prefix := range []string{"单曲", "單曲", "single"} {
		low := strings.ToLower(sub)
		if low == prefix ||
			strings.HasPrefix(low, prefix+" ") ||
			strings.HasPrefix(low, prefix+"•") ||
			strings.HasPrefix(low, prefix+"·") {
			return true
		}
	}
	return false
}

func (a *app) cardMenu(item ytmusic.CardItem) func(*ui.Menu) {
	if item.Type == "track" || item.Track != nil {
		track := ytmusic.Track{
			ID:        item.ID,
			Title:     item.Title,
			Thumbnail: item.Thumbnail,
			Artists:   item.Artists,
		}
		if item.Track != nil {
			track = *item.Track
		}
		return a.trackMenu(track)
	}
	c := ui.Current()
	return func(m *ui.Menu) {
		touchMenuStyle(m)
		playable := false
		switch item.Type {
		case "playlist":
			m.Item(locales.PlayThisPlaylist()).Icon(menuIconPlay).OnClick(func() {
				a.playPlaylistCard(item)
				a.touch()
			})
			m.Item(locales.CachePlaylist()).Icon(menuIconDownload).OnClick(func() {
				a.cachePlaylistByID(item.ID)
				a.touch()
			})
			playable = true
		case "album":
			playLabel := locales.PlayThisAlbum()
			cacheLabel := locales.CacheAlbum()
			if isSingleCard(item) {
				playLabel = locales.Play()
				cacheLabel = locales.CacheSong()
			}
			m.Item(playLabel).Icon(menuIconPlay).OnClick(func() {
				a.playAlbumCard(item)
				a.touch()
			})
			m.Item(cacheLabel).Icon(menuIconDownload).OnClick(func() {
				a.cacheAlbumByID(item.ID)
				a.touch()
			})
			playable = true
		case "podcast":
			m.Item(locales.PlayThisPodcast()).Icon(menuIconPlay).OnClick(func() {
				a.playPlaylistCard(item)
				a.touch()
			})
			playable = true
		case "artist":
			m.Item(fmt.Sprintf(locales.GoToArtist(), item.Title)).Icon(menuIconUser).OnClick(func() {
				a.openCard(item)
				a.touch()
			})
			playable = true
		}
		if playable {
			m.Separator()
		}
		if androidUI {
			text := item.Title
			label := locales.CopyTitle()
			if item.Subtitle != "" {
				text = item.Title + " - " + item.Subtitle
				label = locales.CopyInformation()
			}
			m.Item(label).Icon(menuIconCopy).OnClick(func() {
				c.Clipboard().SetText(text)
			})
		} else {
			m.Item(locales.CopyTitle()).Icon(menuIconCopy).OnClick(func() {
				c.Clipboard().SetText(item.Title)
			})
			if item.Subtitle != "" {
				m.Item(locales.CopySubtitle()).Icon(menuIconCopy).OnClick(func() {
					c.Clipboard().SetText(item.Subtitle)
				})
				m.Separator()
				m.Item(locales.CopyInformation()).Icon(menuIconCopy).OnClick(func() {
					c.Clipboard().SetText(item.Title + " - " + item.Subtitle)
				})
			}
		}
	}
}

func (a *app) playlistMenu(title string, play, cache func()) func(*ui.Menu) {
	c := ui.Current()
	return func(m *ui.Menu) {
		touchMenuStyle(m)
		m.Item(locales.PlayThisPlaylist()).Icon(menuIconPlay).OnClick(func() {
			play()
			a.touch()
		})
		if cache != nil {
			m.Item(locales.CachePlaylist()).Icon(menuIconDownload).OnClick(func() {
				cache()
				a.touch()
			})
		}
		m.Separator()
		m.Item(locales.CopyPlaylistName()).Icon(menuIconCopy).OnClick(func() {
			c.Clipboard().SetText(title)
		})
	}
}
