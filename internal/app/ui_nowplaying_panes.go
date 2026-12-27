package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/ytmusic"
)

// npLyricsPane shows the lyrics of what plays, following the line sung.
func (a *app) npLyricsPane() {
	c := ui.Current()
	narrow := a.narrow(c)
	if a.lyricsLoading {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
			ui.Spinner()
			ui.Text(locales.LoadingLyrics()).Style(s.FontSize(14), s.TextColor(npWhite.Alpha(0.55)))
		})
		return
	}
	if a.lyrics == nil || len(a.lyrics.Lines) == 0 {
		npPaneMessage(locales.NoLyrics(), locales.LyricsEmptyHint())
		return
	}

	// The line that begins redraws the lyrics alone: the signal rebuilds
	// this pane, not the window, the page or the other panes.
	ui.DynamicOn(func() uint64 { return a.lyricSig.Get() }, func(uint64) {
		synced := a.lyrics.Synced
		pos := a.pl.Position()
		curLine := activeLyricLine(a.lyrics.Lines, synced, pos)
		// Redraw as the next line begins, rather than every frame, and not
		// while the pointer scrubs the progress bar.
		if synced && a.pl.Playing() && !a.seekHeld && curLine+1 < len(a.lyrics.Lines) {
			next := time.Duration(a.lyrics.Lines[curLine+1].TimeMs) * time.Millisecond
			if d := next - pos + 20*time.Millisecond; d > 0 {
				ui.OnCleanup(c.After(d, func() {
					a.postQuiet(func() { a.lyricSig.Update(func(n uint64) uint64 { return n + 1 }) })
				}))
			}
		}

		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			viewport := ui.Box().Key("np-lyrics-box").Style(s.Grow(1), s.Width(s.Fill))
			viewport.Children(func() {
				scroll := a.scrollView().Key("np-lyrics-scroll").TrackScroll(a.npLyricScroll).
					Label(locales.LyricsContent()).Style(s.Width(s.Fill), s.Height(s.Fill))
				// Scrolling the lines by hand stops them following playback,
				// until the listener asks them to again.
				scroll.OnScroll(func(ev ui.ScrollEvent) bool {
					if !a.npLyricsManual {
						a.npLyricsManual = true
						// The lines stay where the wheel put them, as the
						// region is built anew.
						_, dy := ev.Distance()
						a.npLyricScroll.ScrollTo(a.npLyricScroll.X(), a.npLyricScroll.Y()+dy)
						a.touch()
					}
					return false
				})
				var activeEl ui.Element
				scroll.Children(func() {
					bottom := float32(220)
					if narrow {
						bottom = 80
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(0, 0, bottom, 12)).Children(func() {
						for i := range a.lyrics.Lines {
							el := a.npLyricLine(i, synced, curLine)
							if synced && i == curLine {
								activeEl = el
							}
						}
					})
				})

				// Keep the line sung in the middle of the pane, gliding the
				// lines there without a build, unless the listener scrolled
				// them away.
				if synced && !a.npLyricsManual {
					if curLine < 0 {
						a.npLyricScroll.ScrollTo(a.npLyricScroll.X(), 0, ui.Smooth)
					} else {
						activeEl.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &ui.Smooth})
					}
				}
			})
		})
	})
}

// npLyricLine builds the i-th line, lit while it is sung, and seeking to it
// when it is clicked.
func (a *app) npLyricLine(i int, synced bool, curLine int) ui.Element {
	line := a.lyrics.Lines[i]
	active := synced && i == curLine
	narrow := a.narrow(ui.Current())
	activeSize, syncedSize, plainSize := float32(27), float32(19), float32(17)
	if narrow {
		activeSize, syncedSize, plainSize = 22, 16, 15
	}
	row := ui.Row().Key(fmt.Sprintf("lyric-row-%d", i)).Style(s.Width(s.Fill), s.Radius(10), s.Padding(6, 10))
	if synced {
		row.Style(s.Cursor(s.CursorPointer))
	}
	if !active {
		row.Style(s.Hover(s.Background(npWhite.Alpha(0.06))))
	}
	row.OnClick(func() {
		if !synced || !a.pl.CanSeek() {
			return
		}
		a.npLyricsManual = false
		a.pl.Seek(time.Duration(line.TimeMs) * time.Millisecond)
		a.touch()
	})
	row.Children(func() {
		text := ui.Text(line.Text)
		switch {
		case active:
			text.Style(s.FontSize(activeSize), s.FontWeight(700), s.LetterSpacing(-0.3), s.TextColor(npWhite))
		case synced:
			text.Style(s.FontSize(syncedSize), s.FontWeight(500), s.TextColor(npWhite.Alpha(0.36)), s.Hover(s.TextColor(npWhite.Alpha(0.62))))
		default:
			text.Style(s.FontSize(plainSize), s.TextColor(npWhite.Alpha(0.72)))
		}
	})
	return row
}

// npQueuePane lists the whole queue in play order, the track playing marked
// among the others: a click plays one there.
// npQueueRowHeight is the room the queue gives each row: the row and the
// small gap between rows.
const npQueueRowHeight = 58

func (a *app) npQueuePane() {
	tracks, at := a.pl.QueueView()
	if len(tracks) == 0 {
		npPaneMessage(locales.NothingUpNext(), locales.NowPlayingEmptyHint())
		return
	}
	if a.npQueueJump {
		a.npQueueJump = false
		if at > 0 {
			a.npQueueScroll.ScrollTo(a.npQueueScroll.X(), float32(at)*npQueueRowHeight)
		}
	}
	// A list builds the rows that show, so a queue of hundreds of songs
	// costs what a pane of them costs: the old column built every row.
	list := ui.List(indexTracks(tracks), func(it indexedTrack) int { return it.i }, func(it indexedTrack, row ui.ListRow) {
		// Only the grip drags; holding the rest of the row opens its menu.
		menuRow := -1
		if it.i > at {
			menuRow = it.i
		}
		a.npTrackRow(fmt.Sprintf("np-queue-%d", it.i), it.t, it.i == at, func() {
			a.pl.PlayAt(it.i)
		}, a.trackMenuInQueue(it.t, menuRow), true)
	})
	list.Reorder(func(rows []int, to int) {
		if a.pl.MoveQueueRows(rows, to) {
			a.touch()
		}
	})
	list.RowHeight(npQueueRowHeight)
	list.KeyboardDismiss()
	list.TrackScroll(a.npQueueScroll).Style(s.Width(s.Fill), s.Height(s.Fill))
	a.hideScrollbars(list.Element)
}

// npTrackRow is a row of a pane's list: its cover, what it is, and how long
// it runs. A reorderable row ends with the drag handle.
func (a *app) npTrackRow(key string, t ytmusic.Track, playing bool, onClick func(), menu func(*ui.Menu), grip bool) ui.Element {
	row := ui.Row().Key(key).Style(s.Width(s.Fill), s.Height(56), s.Radius(10), s.Align(s.Center), s.Cursor(s.CursorPointer)).Unselectable()
	if playing {
		row.Style(s.Background(npWhite.Alpha(0.12)))
	} else {
		row.Style(s.Hover(s.Background(npWhite.Alpha(0.06))))
	}
	activate := func() {
		if playing {
			return
		}
		onClick()
		a.touch()
	}
	row.OnClick(activate)
	row.Children(func() {
		// Every non-grip part is covered by this wrapper. Its pointer handler
		// keeps a press off the list row's drag source and its context menu
		// keeps a long press on the row's contents opening the menu.
		content := ui.Row().Key(key+"-content").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill), s.Padding(0, 10), s.Align(s.Center), s.Gap(12)).OnPointer(func(ui.PointerEvent) {})
		content.OnClick(activate)
		content.ContextMenu(menu)
		content.Children(func() {
			a.coverImageTinted(t.Thumbnail, 44, 7, true, npCard, npWhite.Alpha(0.35))
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(3)).Children(func() {
				title := ui.Text(t.Title).Style(s.FontSize(14), s.TextColor(npWhite.Alpha(0.88)), s.SingleLine(true)).Tooltip(t.Title)
				col := npWhite.Alpha(0.45)
				if playing {
					title.Style(s.FontWeight(600), s.TextColor(npWhite))
					col = npWhite.Alpha(0.6)
				}
				fallback := ytmusic.SearchArtists
				if t.Podcast {
					fallback = ytmusic.SearchPodcasts
				}
				byline := a.artistByline(key+"-artists", t.Artists, 12, fallback, col, npWhite, true)
				if len(t.Artists) == 0 {
					byline = ui.Text(t.ArtistNames()).Style(s.FontSize(12), s.TextColor(col), s.SingleLine(true))
				}
				byline.Tooltip(t.ArtistNames())
			})
			if playing {
				ui.Icon(iconVolume).Style(s.Width(14), s.Height(14), s.TextColor(npWhite.Alpha(0.75)))
			}
			a.cacheBadge(t.ID, npWhite.Alpha(0.5))
			if t.DurationMs > 0 {
				ui.Text(t.DurationString()).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(npWhite.Alpha(0.4)))
			}
		})
		if grip {
			a.npQueueGrip(key + "-grip")
		}
	})
	return row
}

// npQueueGrip is the two lines at the end of a queue row and the only place
// a press starts dragging the row. It fills the row's height so no part of
// the row outside it can start a drag.
func (a *app) npQueueGrip(key string) ui.Element {
	label := locales.DragToReorder()
	return ui.Row().Key(key).Label(label).Tooltip(label).Style(
		s.Width(48), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorGrab),
	).Children(func() {
		ui.Icon(iconDragHandle).Style(
			s.Width(24), s.Height(24), s.TextColor(npWhite.Alpha(0.45)),
			s.Hover(s.TextColor(npWhite.Alpha(0.8))),
		)
	})
}

// npRelatedPane shows what to play next, beside what plays: tracks you may
// like, and playlists to open.
func (a *app) npRelatedPane(paneW float32) {
	if !a.relatedLoaded && !a.relatedLoading {
		a.loadRelated()
	}
	if a.relatedLoading {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
			ui.Spinner()
			ui.Text(locales.LoadingRelatedMusic()).Style(s.FontSize(13), s.TextColor(npWhite.Alpha(0.55)))
		})
		return
	}

	var trackShelf, cardShelf *ytmusic.Section
	for i := range a.relatedSections {
		sec := &a.relatedSections[i]
		if len(sec.Items) == 0 {
			continue
		}
		switch sec.Items[0].Type {
		case "track":
			if trackShelf == nil {
				trackShelf = sec
			}
		case "playlist", "album", "podcast", "artist":
			if cardShelf == nil {
				cardShelf = sec
			}
		}
	}
	if trackShelf == nil && cardShelf == nil {
		npPaneMessage(locales.NothingRelatedYet(), locales.TryAnotherSong())
		return
	}

	a.scrollView().Key("np-related-scroll").TrackScroll(a.npRelatedScroll).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(28), s.Padding(0, 0, 24, npPaneInset)).Children(func() {
			if trackShelf != nil {
				var tracks []ytmusic.Track
				for _, item := range trackShelf.Items {
					if item.Track != nil {
						tracks = append(tracks, *item.Track)
					}
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					if trackShelf.Title != "" && trackShelf.Title != locales.YouMightAlsoLike() {
						a.npShelfTitle(trackShelf.Title)
					}
					for i := range tracks {
						idx := i
						tr := tracks[i]
						a.npTrackRow(fmt.Sprintf("np-related-track-%d", idx), tr, false, func() {
							a.playTrackNow(tr)
						}, a.trackMenu(tr), false)
					}
				})
			}
			if cardShelf != nil {
				ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					a.npShelfTitle(shelfTitle(cardShelf.Title, locales.RecommendedPlaylists()))
					a.npRelatedCards(cardShelf.Items, paneW)
				})
			}
		})
	})
}

func (a *app) npShelfTitle(title string) {
	ui.Text(title).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(npWhite.Alpha(0.85)), s.Margin(0, 10, 4, 10))
}

func shelfTitle(title, fallback string) string {
	if title == "" {
		return fallback
	}
	return title
}

// npRelatedCards lays playlist and album cards out in as many columns as fit.
func (a *app) npRelatedCards(items []ytmusic.CardItem, paneW float32) {
	const gap = float32(14)
	cols := max(2, min(int((paneW+gap)/156), 6))
	cardW := max(72, (paneW-gap*float32(cols-1))/float32(cols))
	for i := 0; i < len(items); i += cols {
		ui.Row().Style(s.Width(s.Fill), s.Gap(gap)).Children(func() {
			for j := 0; j < cols && i+j < len(items); j++ {
				idx := i + j
				a.npRelatedCard(fmt.Sprintf("np-related-card-%d", idx), items[idx], cardW)
			}
		})
	}
}

func (a *app) npRelatedCard(key string, item ytmusic.CardItem, width float32) {
	card := ui.Column().Key(key).Style(s.Width(width), s.Gap(8), s.Cursor(s.CursorPointer)).Unselectable().ContextMenu(a.cardMenu(item))
	card.OnClick(func() {
		a.closeNowPlaying()
		a.openCard(item)
		a.touch()
	})
	card.Children(func() {
		a.coverImageTinted(item.Thumbnail, width, 10, true, npCard, npWhite.Alpha(0.35))
		ui.Text(item.Title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(npWhite.Alpha(0.9)), s.MaxLines(2)).Tooltip(item.Title)
		if item.Subtitle != "" {
			a.cardSubtitle(item, 11.5, npWhite.Alpha(0.45), npWhite)
		}
	})
}
