package app

import (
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

func (a *app) trackCopyMenu(t ytmusic.Track) func(*ui.Menu) {
	c := ui.Current()
	return func(m *ui.Menu) {
		m.Item(locales.CopySongName()).OnClick(func() {
			c.Clipboard().SetText(t.Title)
		})
		if artists := t.ArtistNames(); artists != "" {
			m.Item(locales.CopyArtist()).OnClick(func() {
				c.Clipboard().SetText(artists)
			})
		}
		m.Separator()
		m.Item(locales.CopySongInformation()).OnClick(func() {
			c.Clipboard().SetText(trackCopyText(t))
		})
	}
}

func (a *app) cardCopyMenu(item ytmusic.CardItem) func(*ui.Menu) {
	c := ui.Current()
	return func(m *ui.Menu) {
		m.Item(locales.CopyTitle()).OnClick(func() {
			c.Clipboard().SetText(item.Title)
		})
		if item.Subtitle != "" {
			m.Item(locales.CopySubtitle()).OnClick(func() {
				c.Clipboard().SetText(item.Subtitle)
			})
			m.Separator()
			m.Item(locales.CopyInformation()).OnClick(func() {
				c.Clipboard().SetText(item.Title + " - " + item.Subtitle)
			})
		}
	}
}

func (a *app) playlistCopyMenu(title string) func(*ui.Menu) {
	c := ui.Current()
	return func(m *ui.Menu) {
		m.Item(locales.CopyPlaylistName()).OnClick(func() {
			c.Clipboard().SetText(title)
		})
	}
}
