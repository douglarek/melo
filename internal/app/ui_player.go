package app

import (
	"context"
	"hash/fnv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/appcontrol"
	"github.com/douglarek/melo/internal/player"
	"github.com/douglarek/melo/internal/ytmusic"
)

// playerBarKey is what the player bar draws besides the position it scrubs:
// the bar is made anew as one of these changes, and its position and volume
// follow the signals the player keeps in step.
type playerBarKey struct {
	Track    string
	Artists  string
	Cover    string
	Active   bool
	Loading  bool
	Shuffle  bool
	Repeat   player.RepeatMode
	Liked    bool
	Duration int64
	CanSeek  bool
	Podcast  bool
	Open     bool
	Pane     paneKind
	Theme    regionKey
}

// queueKey names a queue: a track added, removed or replaced changes it,
// while playing, seeking or turning the volume up does not.
func queueKey(tracks []ytmusic.Track) uint64 {
	h := fnv.New64a()
	for i := range tracks {
		_, _ = h.Write([]byte(tracks[i].ID))
		_, _ = h.Write([]byte{0})
	}
	return h.Sum64()
}

func (a *app) playerBarKey() playerBarKey {
	cur := a.pl.Current()
	k := playerBarKey{
		Active:   a.pl.Active(),
		Loading:  a.pl.Loading(),
		Shuffle:  a.pl.Shuffle(),
		Repeat:   a.pl.Repeat(),
		CanSeek:  a.pl.CanSeek(),
		Duration: int64(a.pl.Duration().Seconds()),
		Open:     a.nowPlayingOpen,
		Pane:     a.npPane,
	}
	if cur != nil {
		k.Track = cur.Title
		k.Artists = cur.ArtistNames()
		k.Cover = cur.Thumbnail
		k.Liked = a.isLiked(cur.ID)
		k.Podcast = cur.Podcast
	}
	return k
}

// playerTickerLoop keeps the position and the volume the bar reads in step
// with the player, as the frames of the immediate view did. A write that
// changes nothing wakes no reader, so an idle player paints nothing.
func (a *app) playerTickerLoop(ctx context.Context) {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.postQuiet(a.syncPlayerSignals)
		}
	}
}

// syncPlayerSignals writes where the player is into the signals the bar
// binds, leaving the position alone while the pointer scrubs it.
func (a *app) syncPlayerSignals() {
	if a.pl == nil {
		return
	}
	if !a.seekHeld {
		a.posSig.Set(a.pl.Position().Seconds())
	}
	a.volSig.Set(a.pl.Volume())
}

func (a *app) playerBar() {
	if a.narrow(ui.Current()) {
		a.mobilePlayerBar()
		return
	}

	p := a.pal
	cur := a.pl.Current()
	loading := a.pl.Loading()
	active := a.pl.Active()
	durSec := a.pl.Duration().Seconds()
	if durSec <= 0 {
		durSec = 1
	}

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 16), s.Align(s.Center), s.Gap(12)).Children(func() {
		// 1. Left: Track Info & Like button (flexible width, shrinks cleanly without pushing controls)
		ui.Row().Style(s.Grow(1), s.Basis(0), s.Shrink(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
			if cur != nil {
				// Cover thumbnail
				cover := ui.Box().Key("np-cover-thumb").Style(s.Width(42), s.Height(42), s.Radius(6), s.Cursor(s.CursorPointer), s.NoShrink(true))
				cover.OnClick(func() {
					a.setNowPlaying(!a.nowPlayingOpen)
				})
				cover.Children(func() {
					a.coverImage(cur.Thumbnail, 42, 6)
				})

				// Title & Artist
				info := ui.Column().Style(s.Shrink(1), s.MinWidth(0), s.Gap(2)).Unselectable().ContextMenu(a.trackMenu(*cur))
				info.Children(func() {
					titleText := ui.Text(cur.Title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(p.text), s.Cursor(s.CursorPointer), s.SingleLine(true)).Tooltip(cur.Title)
					titleText.OnClick(func() {
						a.setNowPlaying(!a.nowPlayingOpen)
					})

					a.artistLinks(*cur, p.muted, p.text, true).Tooltip(cur.ArtistNames())
				})

				// Like button
				liked := a.isLiked(cur.ID)
				likeLabel := locales.LikePrefix() + cur.Title
				if liked {
					likeLabel = locales.UnlikePrefix() + cur.Title
				}
				likeBtn := ui.Box().Key("player-like-btn").Label(likeLabel).Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.NoShrink(true), s.Hover(s.Background(p.hover)))
				likeBtn.OnClick(func() {
					a.toggleLike(*cur)
					a.likeChanged()
				})
				likeBtn.Children(func() {
					if liked {
						ui.Icon(iconHeartFill).Style(s.Width(16), s.Height(16), s.TextColor(p.accent))
					} else {
						ui.Icon(iconHeart).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
					}
				})
			} else {
				ui.Box().Style(s.Width(1))
			}
		})

		// 2. Center: Controls & Timeline Scrubbing (responsive width, adapts to window size)
		ui.Column().Style(s.Grow(2), s.Shrink(1), s.MinWidth(260), s.Align(s.Center), s.Gap(4)).Children(func() {
			// Buttons
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				// Shuffle
				shufBtn := ui.Box().Key("ctl-shuffle").Style(s.Width(26), s.Height(26), s.Radius(13), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
				shufBtn.Label(locales.Shuffle())
				shufBtn.OnClick(func() {
					a.pl.SetShuffle(!a.pl.Shuffle())
					a.chromeSig.Update(func(n uint64) uint64 { return n + 1 })
				})
				shufBtn.Children(func() {
					col := p.muted
					if a.pl.Shuffle() {
						col = p.accent
					}
					ui.Icon(iconShuffle).Style(s.Width(15), s.Height(15), s.TextColor(col))
				})

				// Prev
				prevBtn := ui.Box().Key("ctl-prev").Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
				prevBtn.Label(locales.Previous())
				prevBtn.OnClick(func() {
					a.pl.Prev()
					a.touch()
				})
				prevBtn.Children(func() {
					ui.Icon(iconPrev).Style(s.Width(16), s.Height(16), s.TextColor(p.text))
				})

				// Play/Pause
				playLabel := locales.Play()
				if active {
					playLabel = locales.Pause()
				}
				playBtn := ui.Box().Key("ctl-play-pause").Label(playLabel).Style(s.Width(34), s.Height(34), s.Radius(17), s.Background(p.text), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.9)))
				playBtn.OnClick(func() {
					a.pl.TogglePlay()
					a.chromeSig.Update(func(n uint64) uint64 { return n + 1 })
				})
				playBtn.Children(func() {
					iconCol := p.sidebar
					if active {
						ui.Icon(iconPause).Style(s.Width(16), s.Height(16), s.TextColor(iconCol))
					} else {
						ui.Icon(iconPlay).Style(s.Width(16), s.Height(16), s.TextColor(iconCol))
					}
				})

				// Next
				nextBtn := ui.Box().Key("ctl-next").Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
				nextBtn.Label(locales.Next())
				nextBtn.OnClick(func() {
					a.pl.Next()
					a.touch()
				})
				nextBtn.Children(func() {
					ui.Icon(iconNext).Style(s.Width(16), s.Height(16), s.TextColor(p.text))
				})

				// Repeat
				repBtn := ui.Box().Key("ctl-repeat").Style(s.Width(26), s.Height(26), s.Radius(13), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
				repBtn.Label(locales.Repeat())
				repBtn.OnClick(func() {
					a.pl.ToggleRepeat()
					a.chromeSig.Update(func(n uint64) uint64 { return n + 1 })
				})
				repBtn.Children(func() {
					col := p.muted
					icon := iconRepeat
					if a.pl.Repeat() == player.RepeatOne {
						col = p.accent
						icon = iconRepeat1
					} else if a.pl.Repeat() == player.RepeatAll {
						col = p.accent
					}
					ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(col))
				})
			})

			// Progress bar row (FillWidth with MaxWidth 420, adapts to available space)
			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(420), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(func() string { return formatTime(time.Duration(a.posSig.Get() * float64(time.Second))) }).Style(s.FontSize(11), s.TextColor(p.muted), s.Width(36))
				if loading {
					ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
						ui.Spinner()
						ui.Text(locales.Loading()).Style(s.FontSize(11), s.TextColor(p.muted))
					})
				} else {
					slider := ui.Slider(a.posSig, 0, durSec)
					slider.OnPointer(func(ev ui.PointerEvent) {
						switch ev.Kind {
						case ui.PointerPress:
							a.seekHeld = true
						case ui.PointerRelease, ui.PointerCancel:
							a.seekHeld = false
							if a.pl.CanSeek() {
								a.pl.Seek(time.Duration(a.posSig.Peek() * float64(time.Second)))
							}
						}
					})
					slider.Style(s.Grow(1))
				}
				ui.Text(formatTime(time.Duration(durSec*float64(time.Second)))).Style(s.FontSize(11), s.TextColor(p.muted), s.Width(36))
			})
		})

		// 3. Right: Volume & Now Playing Buttons (Compact, Shrink(0), never cut off)
		ui.Row().Style(s.Width(196), s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.DynamicOn(func() int {
				switch v := a.volSig.Get(); {
				case v == 0:
					return 0
				case v < 0.5:
					return 1
				default:
					return 2
				}
			}, func(level int) {
				icon := iconVolume
				switch level {
				case 0:
					icon = iconMute
				case 1:
					icon = iconVolumeLow
				}
				ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(p.muted), s.NoShrink(true))
			})

			volSlider := ui.Slider(a.volSig, 0, 1.0)
			volSlider.OnChange(func() {
				a.pl.SetVolume(a.volSig.Peek())
			})
			volSlider.Style(s.Width(64), s.NoShrink(true))

			// Queue Button
			queueBtn := ui.Box().Key("ctl-queue-btn").Label(locales.OpenTheQueue()).Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.NoShrink(true), s.Hover(s.Background(p.hover)))
			queueBtn.OnClick(func() {
				a.choosePane(paneQueue)
				a.setNowPlaying(true)
			})
			queueBtn.Children(func() {
				col := p.muted
				if a.nowPlayingOpen && a.npPane == paneQueue {
					col = p.accent
				}
				ui.Icon(iconQueue).Style(s.Width(16), s.Height(16), s.TextColor(col))
			})

			// Lyrics / Now Playing Button, which a podcast has no lyrics for.
			if cur == nil || !cur.Podcast {
				npBtn := ui.Box().Key("ctl-lyrics-btn").Label(locales.OpenTheLyrics()).Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.NoShrink(true), s.Hover(s.Background(p.hover)))
				npBtn.OnClick(func() {
					a.choosePane(paneLyrics)
					a.setNowPlaying(true)
				})
				npBtn.Children(func() {
					col := p.muted
					if a.nowPlayingOpen && a.showingPane() == paneLyrics {
						col = p.accent
					}
					ui.Icon(iconLyrics).Style(s.Width(16), s.Height(16), s.TextColor(col))
				})
			}
		})
	})
}

// mobilePlayerBar is the bar along the bottom of a phone: the disc that
// opens the destinations fan, the song and the transport controls, with a
// heart to like the song. Swiping up opens Now Playing and swiping
// left/right changes track.
func (a *app) mobilePlayerBar() {
	p := a.pal
	cur := a.pl.Current()
	active := a.pl.Active()

	var startX, startY float32
	var tracking bool
	bar := ui.Box().Key("mnp-bar").Style(s.Width(s.Fill), s.Height(s.Fill)).OnPointer(func(ev ui.PointerEvent) {
		if cur == nil {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			tracking = true
			startX, startY = ev.Window.X, ev.Window.Y
		case ui.PointerCancel:
			tracking = false
		case ui.PointerRelease:
			if !tracking {
				return
			}
			tracking = false
			dx := ev.Window.X - startX
			dy := ev.Window.Y - startY
			adx, ady := dx, dy
			if adx < 0 {
				adx = -adx
			}
			if ady < 0 {
				ady = -ady
			}
			switch {
			case dy < -28 && ady > adx:
				appcontrol.Haptic("tick")
				a.setNowPlaying(true)
			case dx < -48 && adx > ady:
				appcontrol.Haptic("tick")
				a.pl.Next()
				a.touch()
			case dx > 48 && adx > ady:
				appcontrol.Haptic("tick")
				a.pl.Prev()
				a.touch()
			}
		}
	})
	bar.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 8, 0, 8), s.Align(s.Center)).Children(func() {
			a.mobileTurntable(cur, p, a.isPhone(ui.Current()))
			ui.Box().Style(s.Width(s.Percent(mobilePlayerGutterPercent)), s.NoShrink(true))

			titleBlock := ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center))
			if cur != nil {
				titleBlock.Style(s.Cursor(s.CursorPointer)).OnClick(func() {
					a.setNowPlaying(true)
				})
			}
			titleBlock.Children(func() {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2), s.Justify(s.Center)).Children(func() {
					if cur == nil {
						ui.Text(locales.NowPlayingEmptyHint()).Style(s.FontSize(11), s.TextColor(p.muted), s.MaxLines(3), s.LineHeight(1.35))
						return
					}
					if a.mnpTitle != cur.Title {
						a.mnpTitle = cur.Title
						a.mnpTitleStart = ui.Current().Now()
					}
					a.mobilePlayerTitle(cur.Title, p)
					artist := cur.ArtistNames()
					if artist == "" {
						artist = locales.UnknownArtist()
					}
					ui.Text(artist).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true)).Tooltip(artist)
				})
				if cur == nil {
					return
				}
				expand := ui.Box().Key("mnp-expand").Label(locales.NowPlaying()).Tooltip(locales.NowPlaying()).Style(
					s.Width(24), s.Height(48), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
				)
				expand.OnClick(func() {
					a.setNowPlaying(true)
				})
				expand.Children(func() {
					ui.Icon(iconChevron).Style(s.Width(16), s.Height(16), s.TextColor(p.muted), s.Rotate(180))
				})
			})

			if cur == nil {
				return
			}

			ui.Box().Style(s.Width(s.Percent(mobilePlayerGutterPercent)), s.NoShrink(true))
			ui.Row().Style(s.NoShrink(true), s.Align(s.Center)).Children(func() {
				prevBtn := ui.Box().Key("mnp-prev").Label(locales.Previous()).Style(s.Width(36), s.Height(48), s.Radius(18), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)), s.NoShrink(true))
				prevBtn.OnClick(func() {
					appcontrol.Haptic("tick")
					a.pl.Prev()
					a.touch()
				})
				prevBtn.Children(func() {
					ui.Icon(iconPrev).Style(s.Width(18), s.Height(18), s.TextColor(p.text))
				})

				playLabel := locales.Play()
				if active {
					playLabel = locales.Pause()
				}
				playBtn := ui.Box().Key("mnp-play").Label(playLabel).Style(s.Width(42), s.Height(48), s.Radius(21), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)), s.NoShrink(true))
				playBtn.OnClick(func() {
					appcontrol.Haptic("tick")
					a.pl.TogglePlay()
					a.chromeSig.Update(func(n uint64) uint64 { return n + 1 })
				})
				playBtn.Children(func() {
					icon := iconPlay
					if active {
						icon = iconPause
					}
					ui.Box().Style(s.Width(36), s.Height(36), s.Radius(18), s.Background(p.text), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(p.sidebar))
					})
				})

				nextBtn := ui.Box().Key("mnp-next").Label(locales.Next()).Style(s.Width(36), s.Height(48), s.Radius(18), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)), s.NoShrink(true))
				nextBtn.OnClick(func() {
					appcontrol.Haptic("tick")
					a.pl.Next()
					a.touch()
				})
				nextBtn.Children(func() {
					ui.Icon(iconNext).Style(s.Width(18), s.Height(18), s.TextColor(p.text))
				})

				liked := a.isLiked(cur.ID)
				likeLabel := locales.LikePrefix() + cur.Title
				if liked {
					likeLabel = locales.UnlikePrefix() + cur.Title
				}
				likeBtn := ui.Box().Key("mnp-like").Label(likeLabel).Style(s.Width(36), s.Height(48), s.Radius(18), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)), s.NoShrink(true))
				likeBtn.OnClick(func() {
					a.toggleLike(*cur)
					a.likeChanged()
				})
				likeBtn.Children(func() {
					if liked {
						ui.Icon(iconHeartFill).Style(s.Width(18), s.Height(18), s.TextColor(p.accent))
						return
					}
					ui.Icon(iconHeart).Style(s.Width(18), s.Height(18), s.TextColor(p.muted))
				})
			})
		})
	})
}

// mobileTurntable is the disc at the left of the compact player bar: album
// art and playback progress, with a badge naming the page underneath. On a
// phone tapping it opens the destinations fan. On a foldable or tablet the
// destinations already live in the left rail, so the disc opens Now Playing.
func (a *app) mobileTurntable(cur *ytmusic.Track, p palette, phone bool) {
	key, label := "mnp-cover", locales.NowPlaying()
	if phone {
		key, label = "mnp-nav", locales.Navigation()
	}
	cover := ui.Box().Key(key).Style(
		s.Width(56), s.Height(56), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
	)
	if phone || cur != nil {
		cover.Label(label).Style(s.Cursor(s.CursorPointer))
		cover.OnClick(func() {
			if phone {
				a.setNavMenu(!a.navMenuOpen)
				return
			}
			a.setNowPlaying(true)
		})
	}
	cover.Children(func() {
		disc := ui.Box().Style(
			s.Width(48), s.Height(48), s.Radius(24), s.Overflow(s.Clip), s.Background(p.card),
			s.Align(s.Center), s.Justify(s.Center),
		)
		if cur != nil {
			disc.Children(func() {
				a.coverImage(cur.Thumbnail, 48, 24)
			})
		} else {
			disc.Children(func() {
				icon := iconMusic
				if phone {
					icon = mobileNavIcon(a.route.page)
				}
				ui.Icon(icon).Style(s.Width(22), s.Height(22), s.TextColor(p.muted))
			})
		}
		// The outline keeps the wheel visible even when there is no artwork
		// and no playback progress to draw on it.
		outline := ui.Box().Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(56), s.Height(56),
		).PassThrough(true)
		outline.Draw(func(pt *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			pt.StrokePath(new(ui.Path).Circle(cx, cy, 25.5), 2, p.muted.Alpha(0.28))
		})
		if cur != nil {
			ui.DynamicOn(func() int { return int(a.posSig.Get() * 4) }, func(int) {
				arc := ui.Box().Style(
					s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(56), s.Height(56),
				).PassThrough(true)
				arc.Draw(func(pt *ui.Painter, r ui.Rect) {
					cx, cy := r.X+r.W/2, r.Y+r.H/2
					durSec := a.pl.Duration().Seconds()
					if durSec <= 0 && cur.DurationMs > 0 {
						durSec = float64(cur.DurationMs) / 1000
					}
					if durSec <= 0 {
						return
					}
					frac := clamp32(float32(a.posSig.Peek()/durSec), 0, 1)
					if frac <= 0 {
						return
					}
					seg := new(ui.Path).Circle(cx, cy, 25.5).Trim(0, frac)
					pt.Transform(ui.Rotation(-90).Around(cx, cy), func() {
						pt.StrokePath(seg, 2.4, p.accent)
					})
				})
			})
			badge := ui.Box().Key("mnp-nav-badge").Style(
				s.Position(s.Absolute), s.Top(2), s.Right(2), s.Width(20), s.Height(20), s.Radius(10),
				s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.outlineVariant),
				s.Align(s.Center), s.Justify(s.Center),
			).PassThrough(true)
			badge.Children(func() {
				ui.Icon(mobileNavIcon(a.route.page)).Style(s.Width(12), s.Height(12), s.TextColor(p.text))
			})
		}
	})
}

// mobilePlayerTitle draws the song of the phone's player bar. A title that
// fits stays still; a longer one scrolls across the bar like a marquee,
// after a short pause, and wraps around with the same gap after it leaves.
func (a *app) mobilePlayerTitle(title string, p palette) {
	const (
		gap       = float32(48)
		speed     = float32(28) // DIPs per second
		holdStart = 1200 * time.Millisecond
		holdEnd   = 700 * time.Millisecond
	)
	titleStyle := s.Of(s.FontSize(13), s.FontWeight(s.Bold))
	titleBox := ui.Box().Key("mnp-title").Label(title).Tooltip(title).Style(
		s.Width(s.Fill), s.Height(18), s.Cursor(s.CursorPointer), s.Overflow(s.ClipX),
	)
	titleBox.OnClick(func() {
		a.setNowPlaying(true)
	})
	titleBox.Draw(func(pt *ui.Painter, r ui.Rect) {
		if pt.ReduceMotion() {
			l := pt.ShapeText(title, s.Of(titleStyle, s.SingleLine(true)), r.W)
			pt.Text(l, r.X, r.Y+(r.H-l.Height)/2, p.text)
			return
		}
		l := pt.ShapeText(title, titleStyle, 0)
		y := r.Y + (r.H-l.Height)/2
		if l.Width <= r.W {
			pt.Text(l, r.X, y, p.text)
			return
		}
		offset := marqueeOffset(pt.Now().Sub(a.mnpTitleStart), l.Width+gap, speed, holdStart, holdEnd)
		pt.Clip(r, 0, func() {
			pt.Text(l, r.X-offset, y, p.text)
			if offset > 0 {
				pt.Text(l, r.X-offset+l.Width+gap, y, p.text)
			}
		})
		if !a.appInactive {
			pt.AnimationFrameRate(30)
		}
	})
}

// marqueeOffset is how far a title of the given width has moved after
// elapsed: it rests, travels its whole width and the gap, rests again,
// and starts over.
func marqueeOffset(elapsed time.Duration, travel, speed float32, holdStart, holdEnd time.Duration) float32 {
	moving := time.Duration(float32(time.Second) * travel / max(speed, 1))
	period := holdStart + moving + holdEnd
	if period <= 0 {
		return 0
	}
	elapsed %= period
	if elapsed < 0 {
		elapsed += period
	}
	if elapsed <= holdStart {
		return 0
	}
	if elapsed >= holdStart+moving {
		return travel
	}
	return float32((elapsed - holdStart).Seconds()) * speed
}
