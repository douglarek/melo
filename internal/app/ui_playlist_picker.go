package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

var (
	addTrackToPlaylistAPI = func(ctx context.Context, playlistID, videoID string) error {
		return ytmusic.DefaultClient.AddToPlaylist(ctx, playlistID, videoID)
	}
	createPlaylistAPI = func(ctx context.Context, title, videoID string) (string, error) {
		return ytmusic.DefaultClient.CreatePlaylist(ctx, title, videoID)
	}
)

func (a *app) openPlaylistPicker(track ytmusic.Track) {
	a.playlistPickerOpen = true
	a.playlistPickerTrack = track
	a.playlistPickerBusy = false
	a.playlistPickerBusyText = ""
	a.playlistPickerErr = ""
	a.playlistPickerSeq++
	a.playlistName.Set("")
	a.playlistPickerScroll.ScrollTo(0, 0)
	if a.profile != nil && a.win != nil {
		a.loadLibrary()
	}
	a.touch()
}

func (a *app) closePlaylistPicker() {
	a.playlistPickerOpen = false
	a.playlistPickerBusy = false
	a.playlistPickerBusyText = ""
	a.playlistPickerErr = ""
	a.playlistPickerSeq++
	a.playlistName.Set("")
}

// playlistChoices are the library's editable song playlists, once each.
func (a *app) playlistChoices() []ytmusic.PlaylistItem {
	seen := map[string]bool{}
	choices := make([]ytmusic.PlaylistItem, 0, len(a.libraryPlaylists))
	for _, item := range a.libraryPlaylists {
		id := playlistWriteID(item.ID)
		if id == "" || isLikedPlaylistID(item.ID) || seen[id] {
			continue
		}
		seen[id] = true
		choices = append(choices, item)
	}
	return choices
}

func playlistWriteID(id string) string {
	return strings.TrimPrefix(id, "VL")
}

func (a *app) addTrackToPlaylistFromPicker(item ytmusic.PlaylistItem) {
	if a.profile == nil || a.playlistPickerBusy {
		return
	}
	seq := a.playlistPickerSeq
	track := a.playlistPickerTrack
	gen, acctCtx := a.currentAccount()
	a.playlistPickerBusy = true
	a.playlistPickerBusyText = locales.AddingToPlaylist()
	a.playlistPickerErr = ""
	a.touch()
	go func() {
		ctx, cancel := context.WithTimeout(acctCtx, 30*time.Second)
		defer cancel()
		err := addTrackToPlaylistAPI(ctx, item.ID, track.ID)
		a.post(func() {
			if !a.isAccountCurrent(gen) || seq != a.playlistPickerSeq {
				return
			}
			a.playlistPickerBusy = false
			a.playlistPickerBusyText = ""
			if err != nil {
				a.playlistPickerErr = fmt.Sprintf(locales.AddToPlaylistFailed(), err)
				return
			}
			a.closePlaylistPicker()
			a.rememberTrackInPlaylist(item.ID, track)
			a.notice = fmt.Sprintf(locales.AddedToPlaylist(), item.Title)
		})
	}()
}

func (a *app) createPlaylistFromPicker() {
	if a.profile == nil || a.playlistPickerBusy {
		return
	}
	title := strings.TrimSpace(a.playlistName.Peek())
	if title == "" {
		a.playlistPickerErr = locales.PlaylistNameRequired()
		a.touch()
		return
	}
	seq := a.playlistPickerSeq
	track := a.playlistPickerTrack
	gen, acctCtx := a.currentAccount()
	a.playlistPickerBusy = true
	a.playlistPickerBusyText = locales.CreatingPlaylist()
	a.playlistPickerErr = ""
	a.touch()
	go func() {
		ctx, cancel := context.WithTimeout(acctCtx, 30*time.Second)
		defer cancel()
		id, err := createPlaylistAPI(ctx, title, track.ID)
		a.post(func() {
			if !a.isAccountCurrent(gen) || seq != a.playlistPickerSeq {
				return
			}
			a.playlistPickerBusy = false
			a.playlistPickerBusyText = ""
			if err != nil {
				a.playlistPickerErr = fmt.Sprintf(locales.CreatePlaylistFailed(), err)
				return
			}
			a.closePlaylistPicker()
			a.rememberCreatedPlaylist(id, title, track)
			a.notice = fmt.Sprintf(locales.AddedToPlaylist(), title)
		})
	}()
}

// rememberTrackInPlaylist keeps a loaded copy of the playlist current after
// the server accepted the new song.
func (a *app) rememberTrackInPlaylist(playlistID string, track ytmusic.Track) {
	target := playlistWriteID(playlistID)
	seen := map[*ytmusic.Playlist]bool{}
	for key, pl := range a.playlists {
		if pl == nil || seen[pl] {
			continue
		}
		if playlistWriteID(key) != target && playlistWriteID(pl.ID) != target {
			continue
		}
		seen[pl] = true
		if slices.ContainsFunc(pl.Tracks, func(t ytmusic.Track) bool { return t.ID == track.ID }) {
			continue
		}
		track.SetVideoID = ""
		pl.Tracks = append(pl.Tracks, track)
		if pl.TrackCount > 0 {
			pl.TrackCount++
		} else {
			pl.TrackCount = len(pl.Tracks)
		}
	}
}

func (a *app) rememberCreatedPlaylist(id, title string, track ytmusic.Track) {
	a.libraryPlaylists = append(a.libraryPlaylists, ytmusic.PlaylistItem{
		ID:         id,
		Title:      title,
		TrackCount: fmt.Sprintf(locales.SongCount(), 1),
	})
	if len(a.libraryItems) > 0 {
		a.libraryItems = append(a.libraryItems, ytmusic.CardItem{
			ID:       id,
			Title:    title,
			Subtitle: locales.Playlist(),
			Type:     "playlist",
		})
	}
	// A new entry has no setVideoId of its own yet; the one that named the
	// song in another playlist must not go with it.
	track.SetVideoID = ""
	a.playlists[id] = &ytmusic.Playlist{
		ID:         id,
		Title:      title,
		TrackCount: 1,
		Tracks:     []ytmusic.Track{track},
	}
	a.saveLibraryCache()
}

func (a *app) playlistPickerLayer(c *ui.Context) {
	if !a.playlistPickerOpen {
		return
	}
	p := a.pal
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.closePlaylistPicker()
		a.touch()
	})
	dialogWidth := func() float32 {
		area := c.SafeArea().Get()
		room := c.Size().Get().Width - area.Left - area.Right
		return min(float32(420), max(float32(0), room-32))
	}

	ui.Overlay(func() {
		backdrop := ui.Box().Key("playlist-picker-backdrop").Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(0, 0, 0, 0.65)), s.Align(s.Center), s.Justify(s.Center))
		// This layer covers the window, not only the room the root leaves
		// inside its safe area. Keep the dialog clear of the status bar and
		// of the keyboard that the name field raises.
		backdrop.Style(s.Dynamic(func() s.Attr {
			area := c.SafeArea().Get()
			return s.Of(s.Padding(area.Top, area.Right, area.Bottom, area.Left))
		}))
		backdrop.OnClick(func() {
			a.closePlaylistPicker()
			a.touch()
		})
		backdrop.Children(func() {
			dialog := ui.Column().Key("playlist-picker-dialog")
			if androidUI {
				dialog.Style(s.Width(dialogWidth), s.MaxHeight(s.Fill), s.Radius(m3RadiusDialog), s.Background(p.surfaceHigh), s.Padding(24), s.Gap(14), s.Shadow(s.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -8, Color: s.RGBA(0, 0, 0, 0.5)}))
			} else {
				dialog.Style(s.Width(dialogWidth), s.MaxHeight(s.Fill), s.Radius(16), s.Background(p.sidebar), s.BorderWidth(1), s.BorderColor(p.hairline), s.Padding(20), s.Gap(14), s.Shadow(s.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -8, Color: s.RGBA(0, 0, 0, 0.5)}))
			}
			dialog.OnClick(func() {})
			dialog.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(iconPlaylistAdd).Style(s.Width(18), s.Height(18), s.TextColor(p.accent))
					ui.Text(locales.AddToPlaylistTitle()).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(p.text))
					ui.Spacer()
					closeSize, closeRadius := float32(40), float32(20)
					if !androidUI {
						closeSize, closeRadius = 28, 14
					}
					closeBtn := ui.Box().Key("playlist-picker-close").Style(s.Width(closeSize), s.Height(closeSize), s.Radius(closeRadius), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
					closeBtn.OnClick(func() {
						a.closePlaylistPicker()
						a.touch()
					})
					closeBtn.Children(func() {
						ui.Icon(iconClose).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
					})
				})

				body := a.scrollView().Key("playlist-picker-scroll").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).TrackScroll(a.playlistPickerScroll)
				body.Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(0, 4, 0, 0)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
							ui.Text(a.playlistPickerTrack.Title).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(p.text), s.SingleLine(true)).Tooltip(a.playlistPickerTrack.Title)
							if artists := a.playlistPickerTrack.ArtistNames(); artists != "" {
								ui.Text(artists).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true)).Tooltip(artists)
							}
						})

						if a.playlistPickerErr != "" {
							ui.Text(a.playlistPickerErr).Style(s.FontSize(12.5), s.TextColor(p.accent), s.Wrap(true))
						}
						if a.playlistPickerBusy {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Spinner()
								ui.Text(a.playlistPickerBusyText).Style(s.FontSize(12), s.TextColor(p.muted))
							})
						}

						if a.profile == nil {
							ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(0, 8)).Children(func() {
								ui.Text(locales.SignInToAddToPlaylist()).Style(s.FontSize(13), s.TextColor(p.muted))
								signIn := ui.Row().Key("playlist-picker-sign-in").Style(s.Height(38), s.Radius(19), s.Background(p.accent), s.Padding(0, 18), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.9)))
								signIn.OnClick(func() {
									a.closePlaylistPicker()
									a.closeNowPlaying()
									a.openLogin()
								})
								signIn.Children(func() {
									ui.Text(locales.SignIn()).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(p.onAccent))
								})
							})
							return
						}

						choices := a.playlistChoices()
						if len(choices) > 0 {
							ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								for _, choice := range choices {
									item := choice
									row := ui.Row().Key("playlist-choice-"+item.ID).Style(s.Width(s.Fill), s.Height(48), s.Radius(8), s.Padding(0, 12), s.Align(s.Center), s.Gap(10), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
									row.OnClick(func() {
										a.addTrackToPlaylistFromPicker(item)
									})
									row.Children(func() {
										a.coverImage(item.Thumbnail, 30, 6)
										ui.Text(item.Title).Style(s.FontSize(14), s.TextColor(p.text), s.SingleLine(true), s.Grow(1)).Tooltip(item.Title)
										if item.TrackCount != "" {
											ui.Text(item.TrackCount).Style(s.FontSize(11.5), s.TextColor(p.muted))
										}
									})
								}
							})
						} else if a.libraryLoading {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(0, 10)).Children(func() {
								ui.Spinner()
								ui.Text(locales.SyncingPlaylists()).Style(s.FontSize(12.5), s.TextColor(p.muted))
							})
						} else {
							ui.Text(locales.NoPlaylistsToAddTo()).Style(s.FontSize(12.5), s.TextColor(p.muted))
						}

						ui.Column().Style(s.Width(s.Fill), s.Gap(7), s.Padding(0, 12, 0, 0)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Icon(iconNew).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
								ui.Text(locales.NewPlaylist()).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(p.text))
							})
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								input := ui.TextInput(a.playlistName).Placeholder(locales.NewPlaylistName())
								input.Label(locales.NewPlaylistName())
								input.OnSubmit(a.createPlaylistFromPicker)
								input.Style(s.Grow(1), s.MinWidth(0), s.Height(38), s.Radius(8), s.Background(p.card), s.BorderWidth(0), s.FontSize(13), s.TextColor(p.text), s.Padding(0, 12))
								createBtn := ui.Row().Key("playlist-create-and-add").Style(s.Height(38), s.Radius(8), s.Background(p.accent), s.Padding(0, 14), s.Align(s.Center), s.Gap(4), s.Cursor(s.CursorPointer), s.NoShrink(true), s.Hover(s.Opacity(0.9)))
								createBtn.OnClick(a.createPlaylistFromPicker)
								createBtn.Children(func() {
									ui.Icon(iconNew).Style(s.Width(14), s.Height(14), s.TextColor(p.onAccent))
									ui.Text(locales.CreatePlaylistAndAdd()).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(p.onAccent))
								})
							})
						})
					})
				})
			})
		})
	})
}
