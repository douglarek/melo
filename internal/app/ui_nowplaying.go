package app

import (
	"fmt"
	"sort"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/appcontrol"
	"github.com/douglarek/melo/internal/player"
	"github.com/douglarek/melo/internal/ytmusic"
)

// The Now Playing view fills the window with what plays: its cover over a
// backdrop of the cover's own colors, the controls under it, and the pane
// its tabs choose beside it.

const (
	// npMaxWidth is how wide the cover and the panes together go, at most.
	npMaxWidth = 1360
	// npTopBarHeight is the draggable strip along the top, holding the
	// chevron that closes the view.
	npTopBarHeight = 44
	// npTabsHeight is how tall the row of tabs is.
	npTabsHeight = 40
	// npSideGap is the room between the cover's column and the pane.
	npSideGap = 52
	// npBottomPadding keeps the pane clear of the window's foot.
	npBottomPadding = 24
	// npPaneInset is the room between the pane's left edge and its rows.
	npPaneInset = 10
	// npResize is how long the cover and panes take to follow a window resize.
	npResize = 160 * time.Millisecond
	// npSideBlock is how tall everything under the cover is.
	npSideBlock = 262
)

var (
	npWhite = style.RGB(255, 255, 255)
	npDeep  = style.Hex("#0a0d15")
	npCard  = style.RGBA(255, 255, 255, 0.08)
)

// activeLyricLine returns the last line whose timestamp has been reached, or
// -1 for plain lyrics.
func activeLyricLine(lines []ytmusic.LyricLine, synced bool, pos time.Duration) int {
	if !synced {
		return -1
	}
	if len(lines) == 0 {
		return -1
	}
	curMs := pos.Milliseconds()
	// Find first line with TimeMs > curMs; the active line is the one before it.
	idx := sort.Search(len(lines), func(i int) bool {
		return lines[i].TimeMs > curMs
	})
	return idx - 1
}

// npPanes returns the tabs Now Playing shows. A podcast episode has no
// lyrics to show and no related shelf worth a tab — YouTube keeps its related
// page empty for the shows these episodes come from — so it gets the queue.
func (a *app) npPanes() []paneKind {
	if cur := a.pl.Current(); cur != nil && cur.Podcast {
		return []paneKind{paneQueue}
	}
	return []paneKind{paneLyrics, paneQueue, paneRelated}
}

// showingPane is the pane the view fills: the chosen one, unless this track
// offers no such tab.
func (a *app) showingPane() paneKind {
	panes := a.npPanes()
	for _, pane := range panes {
		if pane == a.npPane {
			return pane
		}
	}
	if len(panes) > 0 {
		return panes[0]
	}
	return a.npPane
}

func npPaneLabel(pane paneKind) string {
	switch pane {
	case paneQueue:
		return locales.UpNext()
	case paneRelated:
		return locales.Related()
	default:
		return locales.Lyrics()
	}
}

func npPaneKey(pane paneKind) string {
	switch pane {
	case paneQueue:
		return "queue"
	case paneRelated:
		return "related"
	default:
		return "lyrics"
	}
}

// npUpcomingCount is the number of songs left in the queue after the
// current one, and whether the queue has any songs to count.
func (a *app) npUpcomingCount() (int, bool) {
	if a.pl == nil {
		return 0, false
	}
	tracks, at := a.pl.QueueView()
	if len(tracks) == 0 {
		return 0, false
	}
	return max(0, len(tracks)-max(at+1, 0)), true
}

// npTabContent labels a Now Playing tab. The queue tab also shows how many
// songs are up next, whether the tab bar is beside the pane or below the
// big cover on a phone.
func (a *app) npTabContent(pane paneKind, label string, fg style.Color) {
	ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(fg))
	if pane != paneQueue {
		return
	}
	if count, ok := a.npUpcomingCount(); ok {
		ui.Text(fmt.Sprint(count)).
			Style(style.FontSize(11), style.FontWeight(600), style.TextColor(fg.Alpha(0.6)))
	}
}

// choosePane shows pane in Now Playing, remembering where playback stands so
// that the queue opens at the track playing.
func (a *app) choosePane(pane paneKind) {
	a.npPane = pane
	switch pane {
	case paneRelated:
		a.loadRelated()
	case paneQueue:
		a.npQueueJump = true
	}
	a.touch()
}

// stepPane switches to the adjacent Now Playing tab (delta -1 or +1).
func (a *app) stepPane(delta int) {
	panes := a.npPanes()
	if len(panes) <= 1 {
		return
	}
	cur := a.showingPane()
	idx := 0
	for i, p := range panes {
		if p == cur {
			idx = i
			break
		}
	}
	next := idx + delta
	if next < 0 || next >= len(panes) {
		return
	}
	a.npPaneDir = delta
	appcontrol.Haptic("tick")
	a.choosePane(panes[next])
}

// closeNowPlaying starts hiding the view: the layer sinks away on its own
// track, and nothing under it is built again.
func (a *app) closeNowPlaying() {
	a.setNowPlaying(false)
}

// setNowPlaying opens or closes Now Playing. Its signal changes what the
// layer shows, and the engine slides it there without rebuilding the window
// under it, which is what made the slide wait on the page before it moved.
func (a *app) setNowPlaying(open bool) {
	open = open && a.pl != nil && a.pl.Current() != nil
	if a.nowPlayingOpen == open {
		return
	}
	if open {
		a.setNavMenu(false)
	}
	if open && a.npDrag != nil {
		a.npDrag.Set(ui.Point{})
	}
	if open {
		a.npMobileExpanded = false
		a.npPaneDir = 0
	}
	a.nowPlayingOpen = open
	if a.npShown != nil {
		a.npShown.Set(open)
	}
	// The bar lights the queue and the lyrics for the view that shows: it
	// follows the chrome's signal, so opening or closing redraws it alone.
	if a.chromeSig != nil {
		a.chromeSig.Update(func(n uint64) uint64 { return n + 1 })
	}
	if !open && a.pageSig != nil && a.gen != nil {
		// What the layer covered catches up with the rebuilds it missed.
		a.pageSig.Set(a.gen.Peek())
	}
	a.syncNowPlayingWindowButtons()
	a.syncPredictiveBack()
}

// npSlide is how long Now Playing takes to slide in or down.
const npSlide = 380 * time.Millisecond

// nowPlayingLayer holds Now Playing over the whole window, rising into view
// as it opens and sinking away as it closes: it moves itself, staying on
// top all the way, rather than leaving at once, which would blink it away
// over the page under it. The page under it is not built again while it
// slides: only the layer's pose moves.
func (a *app) nowPlayingLayer(c *ui.Context) {
	ui.Overlay(func() {
		ui.Show(a.npShown, func() {
			layer := ui.Box().Key("now-playing-layer").Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				ui.Animate(&ui.Transition{Animation: npSpring, Pose: true, Opacity: true}),
				style.Enter(style.Y(npLift), style.Scale(0.96), style.Opacity(0)),
				style.Exit(style.Y(npLift), style.Scale(0.96), style.Opacity(0)),
			)
			layer.Children(func() {
				ui.DynamicOn(c.Size().Get, func(size ui.Size) {
					content := ui.Box().Key("now-playing-drag").Style(
						style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					)
					if size.Width < mobileBreakpoint && a.npDrag != nil {
						content = content.Draggable(a.npDrag, ui.DraggableOptions{
							Axis:      style.Vertical,
							Bounds:    &ui.Rect{H: size.Height},
							Animation: ui.Snappy,
							Snap: func(p ui.Point) ui.Point {
								if !a.npPaneAtTop() {
									return ui.Point{}
								}
								// When expanded on a pane, pulling down collapses
								// back to the big poster cover instead of dismissing.
								if a.npMobileExpanded {
									if p.Y > size.Height*0.16 {
										appcontrol.Haptic("tick")
										a.npMobileExpanded = false
										a.touch()
									}
									return ui.Point{}
								}
								if p.Y > size.Height*0.2 {
									return ui.Point{Y: size.Height}
								}
								return ui.Point{}
							},
							OnDragEnd: func(velocity ui.Point) {
								if !a.npPaneAtTop() || a.npMobileExpanded {
									return
								}
								if velocity.Y > 600 {
									a.closeNowPlaying()
								}
							},
							OnSettle: func(at ui.Point) {
								if !a.npMobileExpanded && at.Y >= size.Height*0.9 {
									a.closeNowPlaying()
								}
							},
						})
					}
					content.Children(func() {
						ui.DynamicOn(a.regionKey(c), func(regionKey) {
							a.nowPlayingView()
						})
					})
				})
			})
		})
	})
}

// npPaneAtTop reports whether the active Now Playing pane is scrolled to the
// top so vertical pull-down dismissal does not fight inner list scrolling.
func (a *app) npPaneAtTop() bool {
	switch a.showingPane() {
	case paneLyrics:
		return a.npLyricScroll == nil || a.npLyricScroll.Y() <= 1
	case paneQueue:
		return a.npQueueScroll == nil || a.npQueueScroll.Y() <= 1
	case paneRelated:
		return a.npRelatedScroll == nil || a.npRelatedScroll.Y() <= 1
	default:
		return true
	}
}

// npLift is how far down Now Playing starts from, and sinks to, in DIPs.
const npLift = 120

// npSpring is how Now Playing comes and goes: a gentle spring that rises
// and fades in, as it did before.
var npSpring = ui.Animation{Spring: ui.SpringOptions{Duration: npSlide, Bounce: 0.06}}

var npStateSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.05}}

// syncNowPlayingWindowButtons lights the window's buttons for the dark view
// while it shows, and back for the appearance's own once it is gone.
func (a *app) syncNowPlayingWindowButtons() {
	if a.nowPlayingOpen || a.pal.dark {
		mygo.SystemBars.SetStyle(mygo.BarStyleLight)
	} else {
		mygo.SystemBars.SetStyle(mygo.BarStyleDark)
	}
	if a.win == nil {
		return
	}
	src := mygo.ThemeSystem
	switch a.settings.Appearance {
	case "dark":
		src = mygo.ThemeDark
	case "light":
		src = mygo.ThemeLight
	}
	if a.nowPlayingOpen {
		src = mygo.ThemeDark
	}
	if a.npButtonTheme == src {
		return
	}
	a.npButtonTheme = src
	a.win.SetWindowButtonsTheme(src)
}

// npSideInset is how far in from the sides the cover and the pane sit: in a
// wide window they keep together in the middle.
func npSideInset(w float32) float32 {
	return max(48, (w-npMaxWidth)/2)
}

// npSideWidth is how wide the cover's column is.
func npSideWidth(w float32) float32 {
	return min(max(w*0.28, 248), 380)
}

// npTint is the average color of a cover, which the backdrop takes.
func (a *app) npTint(u string) style.Color {
	tint := style.Hex("#464d68")
	if u != "" && a.art != nil {
		for _, side := range []int{artLargeSide, artMediumSide, artSmallSide} {
			if art := a.art.cached(u, side); art != nil && art.color.A > 0 {
				tint = art.color
				break
			}
		}
	}
	// Averages run grey; the brightest channel at 150 restores the hue's
	// saturation, which the backdrop wants.
	mx := max(tint.R, tint.G, tint.B)
	if mx < 40 {
		return tint
	}
	f := float32(150) / float32(mx)
	ch := func(v uint8) uint8 { return uint8(min(255, float32(v)*f)) }
	return style.RGB(ch(tint.R), ch(tint.G), ch(tint.B))
}

func (a *app) nowPlayingView() {
	c := ui.Current()
	cur := a.pl.Current()
	if cur == nil {
		a.setNowPlaying(false)
		return
	}

	a.npShortcuts()

	// The cover and the panes are measured against the window, so they are
	// made anew as it resizes.
	ui.DynamicOn(c.Size().Get, func(size ui.Size) {
		w, h := size.Width, size.Height
		tint := a.npTint(cur.Thumbnail)
		overlay := ui.Box().Key("now-playing-overlay").Style(
			style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill),
			ui.GradientFill(ui.LinearGradient{
				From:  tint.Mix(npDeep, 0.62),
				To:    npDeep,
				Angle: 180,
				Oklab: true,
			}),
		)
		overlay.Children(func() {
			a.npBackdrop(tint, w)
			// The backdrop fills the window, under the status bar as well;
			// the controls stay out of what covers its edges.
			ui.DynamicOn(c.SafeArea().Get, func(safe ui.Insets) {
				ui.Column().Style(
					style.Width(style.Fill), style.Height(style.Fill),
					style.Padding(safe.Top, safe.Right, safe.Bottom, safe.Left),
				).Children(func() {
					a.npTopBar()
					a.npBody(cur, w, h)
				})
			})
		})
	})
}

// npBackdrop adds the cover's color, gathered at the top of the view, to the
// backdrop's gradient.
func (a *app) npBackdrop(tint style.Color, w float32) {
	ui.Box().Key("np-glow").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.RadialGradient{
		Center: ui.Point{X: 0.3, Y: -0.04},
		Radius: max(560, w*0.8),
		Oklab:  true,
		Stops: []ui.GradientStop{
			{Color: tint.Alpha(0.28), At: 0},
			{Color: tint.Alpha(0.08), At: 0.55},
			{Color: style.Transparent, At: 1},
		},
	})).PassThrough(true)

}

// npShortcuts binds Esc to closing the view and ⌘1 to ⌘4 to its tabs.
func (a *app) npShortcuts() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.npMobileExpanded && a.win != nil {
			if w, _ := a.win.Size(); w < int(mobileBreakpoint) {
				a.npMobileExpanded = false
				a.touch()
				return
			}
		} else if a.npMobileExpanded && a.narrow(ui.Current()) {
			a.npMobileExpanded = false
			a.touch()
			return
		}
		a.closeNowPlaying()
	})
	for i, pane := range a.npPanes() {
		if i >= 4 {
			break
		}
		ui.Shortcut(ui.Cmd, ui.Key(int(ui.Key1)+i), func() { a.choosePane(pane) })
	}
}

func (a *app) npTopBar() {
	// A bare drag region: a click handler here would take the pointer and
	// the window would never move (see the sidebar's drag region).
	narrow := a.narrow(ui.Current())
	h := npTopBarHeight
	if narrow {
		h = 36
	}
	bar := ui.Row().Key("np-top-bar").Style(style.Width(style.Fill), style.Height(h), style.Align(style.Center), style.Justify(style.Center))
	if !narrow {
		bar.DragWindow()
	}
	bar.Children(func() {
		if narrow {
			handle := ui.Box().Key("np-close").Label(locales.HideNowPlaying()).Style(
				style.Width(72), style.Height(32), style.Align(style.Center), style.Justify(style.Center),
				style.Cursor(style.CursorPointer),
			)
			handle.OnClick(func() {
				a.closeNowPlaying()
			})
			handle.Children(func() {
				ui.Box().Style(style.Width(38), style.Height(4), style.Radius(2), style.Background(npWhite.Alpha(0.32)))
			})
			return
		}
		close := ui.Box().Key("np-close").Label(locales.HideNowPlaying()).Style(
			style.Width(34), style.Height(34), style.Radius(17), style.Align(style.Center), style.Justify(style.Center),
			style.Cursor(style.CursorPointer),
			style.Background(style.RGBA(255, 255, 255, 0.06)),
			style.Hover(style.Background(style.RGBA(255, 255, 255, 0.16))),
		)
		close.OnClick(func() {
			a.closeNowPlaying()
		})
		close.Children(func() {
			ui.Icon(iconChevron).Style(style.Width(18), style.Height(18), style.TextColor(npWhite.Alpha(0.8)))
		})
	})
}

func (a *app) npTabs() {
	ui.Row().Key("np-tabs").Style(style.Width(style.Fill), style.Height(npTabsHeight), style.Padding(0, 0, 0, npPaneInset), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: npResize, Ease: ui.EaseOut}, Position: true, Size: true}), style.Align(style.Center), style.Gap(4)).Children(func() {
		for _, pane := range a.npPanes() {
			a.npTabButton(pane)
		}
		ui.Spacer()
		a.npLyricsBadges()
	})
}

// npLyricsBadges say what the lyrics are, and resume following them after
// the listener scrolled them, beside the tabs.
func (a *app) npLyricsBadges() {
	if a.showingPane() != paneLyrics || a.lyrics == nil {
		return
	}
	if !a.lyrics.Synced {
		badge := ui.Row().Key("lyrics-plain").Style(style.Padding(2, 8), style.Radius(6), style.Background(npWhite.Alpha(0.08)), style.Align(style.Center))
		badge.Children(func() {
			ui.Text(locales.PlainLyrics()).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(npWhite.Alpha(0.5)))
		})
		return
	}
	if !a.npLyricsManual {
		return
	}
	follow := ui.Row().Key("lyrics-follow").Label(locales.FollowPlayback()).Style(
		style.Height(28), style.Radius(14), style.Background(npWhite.Alpha(0.12)), style.Padding(0, 12), style.Align(style.Center), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(npWhite.Alpha(0.2))),
	)
	follow.OnClick(func() {
		a.npLyricsManual = false
		a.touch()
	})
	follow.Children(func() {
		ui.Text(locales.FollowPlayback()).Style(style.FontSize(12), style.TextColor(npWhite))
	})
}

func (a *app) npTabButton(pane paneKind) {
	label := npPaneLabel(pane)
	active := a.showingPane() == pane
	bg := style.Transparent
	fg := npWhite.Alpha(0.55)
	if active {
		bg = npWhite.Alpha(0.14)
		fg = npWhite
	}
	btn := ui.ButtonBase().Key("np-tab-"+npPaneKey(pane)).Style(
		style.Padding(6, 14), style.Radius(999), style.Cursor(style.CursorPointer), style.Gap(6),
		style.Background(bg),
	).FocusRing(false).Label(label)
	if !active {
		btn.Style(style.Hover(style.Background(npWhite.Alpha(0.07))))
	}
	btn.Children(func() {
		a.npTabContent(pane, label, fg)
	})
	btn.OnClick(func() {
		if a.narrow(ui.Current()) && a.npMobileExpanded && a.showingPane() == pane {
			a.npMobileExpanded = false
			a.touch()
			return
		}
		a.choosePane(pane)
	})
}

// npLayout is where the cover and the pane beside it lie in a window w×h.
type npLayout struct {
	inset   float32
	sideW   float32
	cover   float32
	paneX   float32
	paneW   float32
	rowH    float32
	paneTop float32
}

func npMetrics(w, h float32) npLayout {
	inset := npSideInset(w)
	sideW := npSideWidth(w)
	cover := min(sideW, max(160, h*0.40))
	sideW = max(cover, 264)
	rowH := h - npTopBarHeight - npBottomPadding
	paneX := inset + sideW + npSideGap
	return npLayout{
		inset:   inset,
		sideW:   sideW,
		cover:   cover,
		paneX:   paneX,
		paneW:   w - inset - paneX,
		rowH:    rowH,
		paneTop: max(0, (rowH-cover-npSideBlock)/2),
	}
}

func (a *app) npBody(cur *ytmusic.Track, w, h float32) {
	if h < 560 && w >= 560 {
		a.npWideShortBody(cur, w, h)
		return
	}
	if w < mobileBreakpoint {
		a.npMobileBody(cur, w, h)
		return
	}

	m := npMetrics(w, h)

	ui.Row().Key("np-body").Style(style.Grow(1), style.Width(style.Fill), style.Padding(0, m.inset, npBottomPadding, m.inset), style.Gap(npSideGap), style.Align(style.Stretch)).Children(func() {
		ui.Column().Key("np-side").Style(style.Width(m.sideW), style.Height(style.Fill), style.Justify(style.Center), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: npResize, Ease: ui.EaseOut}, Position: true, Size: true})).Children(func() {
			a.npCover(cur, m.cover)
			a.npInfo(cur)
			a.npScrubber()
			a.npTimes()
			a.npTransport()
			a.npVolume()
		})

		ui.Column().Key("np-pane").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(style.Fill), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: npResize, Ease: ui.EaseOut}, Position: true, Size: true})).Children(func() {
			if m.paneTop > 0 {
				ui.Box().Style(style.Height(m.paneTop))
			}
			a.npTabs()
			a.npPaneContent(cur, m.paneW, m.rowH-m.paneTop-npTabsHeight)
		})
	})
}

// npWideShortBody is Now Playing in a short, wide window, such as a phone
// turned sideways: there is too little height for the cover and controls
// above the pane, so the cover and controls keep a column on the start side
// and the pane takes the rest.
func (a *app) npWideShortBody(cur *ytmusic.Track, w, h float32) {
	const inset, gap = float32(24), float32(24)
	sideW := min(max(w*0.32, 252), 320)
	cover := min(sideW-40, max(float32(84), h*0.28))
	paneW := w - 2*inset - sideW - gap
	rowH := h - npTopBarHeight - 12
	ui.Row().Key("np-body").Style(style.Grow(1), style.Width(style.Fill), style.Padding(0, inset, 12, inset), style.Gap(gap), style.Align(style.Stretch)).Children(func() {
		ui.Column().Key("np-side").Style(style.Width(sideW), style.Height(style.Fill), style.Justify(style.Center)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
				a.npCover(cur, cover)
			})
			a.npInfo(cur)
			a.npScrubber()
			a.npTimes()
			a.npTransport()
		})
		ui.Column().Key("np-pane").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
			a.npTabs()
			ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
				a.npPaneContent(cur, paneW, rowH-npTabsHeight)
			})
		})
	})
}

// npMobileBody is Now Playing on a phone: the cover and controls run down the
// window, with the tabs and their pane taking the room that is left. The
// volume slider is a desktop gesture; phones have their own volume keys.
func (a *app) npMobileBody(cur *ytmusic.Track, w, h float32) {
	if a.npMobileExpanded {
		a.npMobileExpandedBody(cur, w)
		return
	}
	const inset = float32(24)
	cover := min(w-2*inset, max(float32(180), h*0.42))
	ui.Column().Key("np-body-poster").Style(
		style.Grow(1), style.Width(style.Fill), style.Padding(0, inset, 14, inset), style.MinHeight(0),
		ui.Animate(&ui.Transition{Animation: npStateSpring, Pose: true, Opacity: true}),
		style.Enter(style.Y(-18), style.Scale(0.97), style.Opacity(0)),
		style.Exit(style.Y(-18), style.Opacity(0)),
	).Children(func() {
		ui.Spacer()
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
			a.npCover(cur, cover)
		})
		ui.Spacer()
		a.npInfo(cur)
		a.npScrubber()
		a.npTimes()
		a.npTransport()
		a.npMobileTabBar()
	})
}

func (a *app) npMobileExpandedBody(cur *ytmusic.Track, w float32) {
	const inset = float32(16)
	ui.Column().Key("np-body-expanded").Style(
		style.Grow(1), style.Width(style.Fill), style.Padding(0, inset, 12, inset), style.Gap(10), style.MinHeight(0),
		ui.Animate(&ui.Transition{Animation: npStateSpring, Pose: true, Opacity: true}),
		style.Enter(style.Y(24), style.Opacity(0)),
		style.Exit(style.Y(24), style.Opacity(0)),
	).Children(func() {
		// Tapping the compact header collapses back to the full poster view.
		header := ui.Row().Key("np-mini-header").Style(
			style.Width(style.Fill), style.Height(56), style.Align(style.Center), style.Gap(12),
			style.Padding(0, 2), style.Cursor(style.CursorPointer),
		)
		header.OnClick(func() {
			a.npMobileExpanded = false
			a.touch()
		})
		header.Children(func() {
			a.coverImageTinted(cur.Thumbnail, 44, 8, true, npCard, npWhite.Alpha(0.35))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(cur.Title).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(npWhite), style.SingleLine(true))
				ui.Text(cur.ArtistNames()).Style(style.FontSize(12.5), style.TextColor(npWhite.Alpha(0.55)), style.SingleLine(true))
			})
			ui.DynamicOn(func() uint64 { return a.chromeSig.Get() }, func(uint64) {
				active := a.pl.Active()
				label := locales.Play()
				icon := iconPlay
				if active {
					label = locales.Pause()
					icon = iconPause
				}
				play := ui.Box().Key("np-mini-play").Label(label).Style(
					style.Width(40), style.Height(40), style.Radius(20),
					style.Background(npWhite.Alpha(0.14)), style.Align(style.Center), style.Justify(style.Center),
					style.Cursor(style.CursorPointer), style.NoShrink(true),
				)
				play.OnClick(func() {
					a.pl.TogglePlay()
					a.chromeSig.Update(func(n uint64) uint64 { return n + 1 })
				})
				play.Children(func() {
					ui.Icon(icon).Style(style.Width(18), style.Height(18), style.TextColor(npWhite))
				})
			})
			a.npMoreButton(*cur)
		})
		a.npTabs()
		dragX := ui.NewSignal(float32(0))
		dragging := ui.NewSignal(false)
		var startX, startY float32
		var tracking bool
		enterX := float32(0)
		if a.npPaneDir > 0 {
			enterX = 28
		} else if a.npPaneDir < 0 {
			enterX = -28
		}
		paneKey := "np-pane-swipe-" + npPaneKey(a.showingPane())
		paneBox := ui.Box().Key(paneKey).DragAxis(style.Horizontal).Style(style.Dynamic(func() style.Attr {
			var trans *ui.Transition
			if !dragging.Get() {
				trans = &ui.Transition{Animation: npStateSpring, Pose: true, Opacity: true}
			}
			return style.Of(
				style.Grow(1), style.Width(style.Fill), style.MinHeight(0),
				style.Overflow(style.ClipX),
				style.X(dragX.Get()),
				style.Enter(style.X(enterX), style.Opacity(0.15)),
				ui.Animate(trans),
			)
		}))
		paneBox.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				tracking = true
				startX, startY = ev.Window.X, ev.Window.Y
				dragging.Set(true)
			case ui.PointerMove:
				if !tracking {
					return
				}
				dx := ev.Window.X - startX
				dy := ev.Window.Y - startY
				adx, ady := dx, dy
				if adx < 0 {
					adx = -adx
				}
				if ady < 0 {
					ady = -ady
				}
				if adx > ady {
					// Slight rubber-band follow under the finger while dragging horizontally.
					dragX.Set(clamp32(dx*0.35, -60, 60))
				}
			case ui.PointerCancel:
				tracking = false
				dragging.Set(false)
				dragX.Set(0)
			case ui.PointerRelease:
				if !tracking {
					return
				}
				tracking = false
				dx := ev.Window.X - startX
				dy := ev.Window.Y - startY
				dragging.Set(false)
				dragX.Set(0)
				adx, ady := dx, dy
				if adx < 0 {
					adx = -adx
				}
				if ady < 0 {
					ady = -ady
				}
				if adx > 48 && adx > ady*1.25 {
					if dx < 0 {
						a.stepPane(1)
					} else {
						a.stepPane(-1)
					}
				}
			}
		})
		paneBox.Children(func() {
			a.npPaneContent(cur, w-2*inset, 0)
		})
	})
}

func (a *app) npMobileTabBar() {
	panes := a.npPanes()
	ui.Row().Key("np-mobile-tabs").Style(
		style.Width(style.Fill), style.Height(48), style.Margin(18, 0, 0, 0),
		style.BorderWidth(1, 0, 0, 0), style.BorderColor(npWhite.Alpha(0.1)),
		style.Align(style.Center),
	).Children(func() {
		for _, pane := range panes {
			p := pane
			label := npPaneLabel(p)
			btn := ui.ButtonBase().Key("np-tab-"+npPaneKey(p)).Style(
				style.Grow(1), style.Height(44), style.Align(style.Center), style.Justify(style.Center),
				style.Cursor(style.CursorPointer), style.Radius(10), style.Gap(5),
				style.Hover(style.Background(npWhite.Alpha(0.08))),
			).FocusRing(false).Label(label)
			btn.OnClick(func() {
				a.npMobileExpanded = true
				a.choosePane(p)
			})
			btn.Children(func() {
				a.npTabContent(p, label, npWhite.Alpha(0.75))
			})
		}
	})
}

func (a *app) npCover(cur *ytmusic.Track, size float32) {
	// The cover breathes as music plays, and settles as it pauses.
	scale := float32(1)
	if !a.pl.Playing() {
		scale = 0.965
	}
	pose := style.Transform{Scale: scale}
	anim := ui.Animation{Spring: ui.SpringOptions{Duration: 650 * time.Millisecond, Bounce: 0.12}}
	radius := float32(12)
	if a.narrow(ui.Current()) {
		radius = 20
	}
	box := ui.Box().Key("np-cover").Style(
		style.Width(size), style.Height(size), style.Radius(radius), style.Cursor(style.CursorPointer),
		style.Pose(pose),
		style.Shadow(style.BoxShadow{Y: 26, Blur: 52, Spread: -18, Color: style.RGBA(0, 0, 0, 0.7)}),
		style.Hover(
			style.Pose(style.Transform{Scale: scale + 0.035, Y: -5}),
			style.Shadow(style.BoxShadow{Y: 34, Blur: 64, Spread: -18, Color: style.RGBA(0, 0, 0, 0.7)}),
		),
		ui.Animate(&ui.Transition{Animation: anim, Pose: true, Shadow: true}),
	)
	box.OnClick(func() {
		a.pl.TogglePlay()
		a.touch()
	})
	box.Children(func() {
		if cur.Thumbnail == "" {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(radius), style.Background(npCard), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconMusic).Style(style.Width(size*0.3), style.Height(size*0.3), style.TextColor(npWhite.Alpha(0.35)))
			})
			return
		}
		a.coverImageTinted(cur.Thumbnail, size, radius, true, npCard, npWhite.Alpha(0.35))
	})
}

func (a *app) npInfo(cur *ytmusic.Track) {
	narrow := a.narrow(ui.Current())
	top, titleSize := float32(26), float32(22)
	if narrow {
		top, titleSize = 20, 22
	}
	ui.Column().Style(style.Width(style.Fill), style.Margin(top, 0, 0, 0), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(2)).Children(func() {
			ui.Text(cur.Title).Style(style.FontSize(titleSize), style.FontWeight(700), style.LetterSpacing(-0.3), style.TextColor(npWhite), style.SingleLine(true), style.Grow(1), style.MinWidth(0)).Tooltip(cur.Title)
			a.npLikeButton(*cur)
			a.npMoreButton(*cur)
		})
		a.npArtists(*cur)
		if a.pl.StreamFallback() {
			ui.Text(locales.AudioFellBackTo96Kbps()).Style(style.FontSize(11), style.TextColor(npWhite.Alpha(0.4)))
		}
	})
}

func (a *app) npLikeButton(t ytmusic.Track) {
	ui.DynamicOn(func() bool {
		_ = a.chromeSig.Get()
		return a.isLiked(t.ID)
	}, func(liked bool) {
		label := locales.LikePrefix() + t.Title
		if liked {
			label = locales.UnlikePrefix() + t.Title
		}
		btn := ui.Box().Key("np-like").Label(label).Style(
			style.Width(30), style.Height(30), style.Radius(15), style.Align(style.Center), style.Justify(style.Center),
			style.Cursor(style.CursorPointer), style.NoShrink(true),
			style.Hover(style.Background(style.RGBA(255, 255, 255, 0.1))),
		)
		btn.OnClick(func() {
			a.toggleLike(t)
			a.likeChanged()
		})
		btn.Children(func() {
			if liked {
				ui.Icon(iconHeartFill).Style(style.Width(18), style.Height(18), style.TextColor(npWhite))
			} else {
				ui.Icon(iconHeart).Style(style.Width(18), style.Height(18), style.TextColor(npWhite.Alpha(0.65)))
			}
		})
	})
}

func (a *app) npMoreButton(t ytmusic.Track) {
	btn := ui.Box().Key("np-more").Label(locales.MoreActions()).Style(
		style.Width(30), style.Height(30), style.Radius(15), style.Align(style.Center), style.Justify(style.Center),
		style.Cursor(style.CursorPointer), style.NoShrink(true),
		style.Hover(style.Background(style.RGBA(255, 255, 255, 0.1))),
	).
		Menu(func(m *ui.Menu) {
			a.trackMenuInQueue(t, -1)(m)
			npDarkMenuStyle(m)
		})
	btn.Children(func() {
		ui.Icon(iconMore).Style(style.Width(18), style.Height(18), style.TextColor(npWhite.Alpha(0.65)))
	})
}

// npArtists shows who sings what plays, each opening their page.
func (a *app) npArtists(t ytmusic.Track) {
	artists := make([]ytmusic.ArtistRef, 0, len(t.Artists))
	isVideo := t.Video
	for _, ar := range t.Artists {
		if ytmusic.VideoByline(ar.Name) {
			isVideo = true
		}
		ar.Name = ytmusic.CleanArtistName(ar.Name)
		if ar.Name != "" {
			artists = append(artists, ar)
		}
	}
	ui.Row().Style(style.Wrap(true), style.Align(style.Center)).Children(func() {
		if isVideo {
			ui.Box().Key("np-video-badge").Style(style.Padding(2, 7), style.Margin(0, 8, 0, 0), style.Radius(4), style.Background(style.RGBA(255, 255, 255, 0.1))).Children(func() {
				ui.Text(locales.MusicVideo()).Style(style.FontSize(10.5), style.TextColor(npWhite.Alpha(0.6)))
			})
		}
		if len(artists) == 0 {
			ui.Text(locales.UnknownArtist()).Style(style.FontSize(14), style.TextColor(npWhite.Alpha(0.5)))
			return
		}
		for i, ar := range artists {
			if i > 0 {
				ui.Text(", ").Style(style.FontSize(14), style.TextColor(npWhite.Alpha(0.42)))
			}
			artist := ar
			fallback := ytmusic.SearchArtists
			if t.Podcast {
				fallback = ytmusic.SearchPodcasts
			}
			r := artistRoute(artist, fallback)
			link := ui.Row().Key(fmt.Sprintf("np-artist-%s-%d", t.ID, i)).
				Label(locales.NowPlayingPrefix()+artist.Name).Style(
				style.Align(style.Center), style.Cursor(style.CursorPointer),
				style.TextColor(npWhite.Alpha(0.55)),
				style.Hover(style.TextColor(npWhite), style.Underline(true)),
			)
			link.Children(func() {
				ui.Text(artist.Name).Style(style.FontSize(14))
			})
			link.OnClick(func() {
				a.closeNowPlaying()
				a.open(r)
			})
		}
	})
}

func (a *app) npScrubber() {
	dur := a.pl.Duration()
	durSec := dur.Seconds()
	if durSec <= 0 {
		durSec = 1
	}
	hot := ui.NewSignal(false)
	top := float32(20)
	if a.narrow(ui.Current()) {
		top = 10
	}
	s := ui.SliderBase(a.posSig, 0, durSec).Key("np-scrub").Style(style.Height(18), style.Padding(0, 7, 0, 7), style.Margin(top, 0, 0, 0), style.Cursor(style.CursorPointer)).FocusRing(false).Label(locales.PlaybackPosition())
	// The press and its release come to the bar wherever the pointer is, and
	// go on to the slider, which follows it: the position holds where the
	// pointer put it, seeking there as it lets go.
	s.OnPress(func(down bool) {
		if down {
			a.seekHeld = true
			s.Repaint()
			return
		}
		if !a.seekHeld {
			return
		}
		a.seekHeld = false
		a.seekScrub(dur)
		a.touch()
	})
	s.OnChange(func() {
		// Held, the bar seeks once the pointer lets it go.
		if !a.seekHeld {
			a.seekScrub(dur)
		}
		s.Repaint()
	})
	s.OnHover(func(in bool) {
		hot.Set(in)
		s.Repaint()
	})
	s.Draw(func(pt *ui.Painter, r ui.Rect) {
		thick := float32(4)
		knob := float32(0)
		if hot.Peek() || a.seekHeld {
			thick = 6
			knob = 1
		}
		v := float32(min(1, max(0, a.posSig.Peek()/durSec)))
		y := r.Y + (r.H-thick)/2
		head := r.X + r.W*v
		pt.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, npWhite.Alpha(0.18), thick/2)
		pt.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, head-r.X), H: thick}, npWhite.Alpha(0.92), thick/2)
		if knob > 0.01 {
			k := 12 * knob
			pt.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, npWhite, k/2)
		}
	})
}

// seekScrub seeks to where the progress bar is dragged, short of its end,
// where the track would end as it began.
func (a *app) seekScrub(dur time.Duration) {
	if dur <= 0 || !a.pl.CanSeek() {
		return
	}
	pos := time.Duration(a.posSig.Peek() * float64(time.Second))
	pos = min(max(pos, 0), max(0, dur-time.Second))
	a.pl.Seek(pos)
}

func (a *app) npTimes() {
	dur := a.pl.Duration()
	ui.Row().Style(style.Width(style.Fill), style.Margin(4, 0, 0, 0), style.Height(16), style.Align(style.Center)).Children(func() {
		// The times follow the position the bar plays, without a build.
		ui.Text(func() string {
			return formatTime(time.Duration(a.posSig.Get() * float64(time.Second)))
		}).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(npWhite.Alpha(0.5)))
		ui.Spacer()
		ui.Text(func() string {
			if a.pl.Loading() {
				return locales.Buffering()
			}
			pos := time.Duration(a.posSig.Get() * float64(time.Second))
			return "-" + formatTime(max(0, dur-pos))
		}).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(npWhite.Alpha(0.5)))
	})
}

func (a *app) npTransport() {
	narrow := a.narrow(ui.Current())
	top, height, gap := float32(16), float32(56), float32(10)
	if narrow {
		top, height, gap = 18, 64, 14
	}
	ui.Row().Style(style.Width(style.Fill), style.Margin(top, 0, 0, 0), style.Height(height), style.Align(style.Center), style.Justify(style.Center), style.Gap(gap)).Children(func() {
		a.npIconButton("np-shuffle", iconShuffle, 18, locales.Shuffle(), a.pl.Shuffle(), func() {
			a.pl.SetShuffle(!a.pl.Shuffle())
		})
		// Previous and next are not toggles, so they keep the player bar's
		// full color. Only shuffle and repeat fade when they are off.
		a.npIconButton("np-prev", iconPrev, 20, locales.Previous(), true, a.pl.Prev)
		a.npPlayButton()
		a.npIconButton("np-next", iconNext, 20, locales.Next(), true, a.pl.Next)
		icon := iconRepeat
		if a.pl.Repeat() == player.RepeatOne {
			icon = iconRepeat1
		}
		a.npIconButton("np-repeat", icon, 18, locales.Repeat(), a.pl.Repeat() != player.RepeatOff, a.pl.ToggleRepeat)
	})
}

func (a *app) npIconButton(key string, icon *ui.SVG, size float32, label string, on bool, onClick func()) {
	buttonSize := float32(40)
	if a.narrow(ui.Current()) {
		buttonSize = 36
	}
	btn := ui.Box().Key(key).Label(label).Style(
		style.Width(buttonSize), style.Height(buttonSize), style.Radius(buttonSize/2), style.Align(style.Center), style.Justify(style.Center),
		style.Cursor(style.CursorPointer), style.NoShrink(true),
		style.Hover(style.Background(style.RGBA(255, 255, 255, 0.08))),
	)
	btn.OnClick(func() {
		onClick()
		a.touch()
	})
	col := npWhite.Alpha(0.6)
	if on {
		col = npWhite
	}
	btn.Children(func() {
		ui.Icon(icon).Style(style.Width(size), style.Height(size), style.TextColor(col))
	})
}

func (a *app) npPlayButton() {
	ui.DynamicOn(func() uint64 { return a.chromeSig.Get() }, func(uint64) {
		active := a.pl.Active()
		label := locales.Play()
		if active {
			label = locales.Pause()
		}
		size, iconSize := float32(56), float32(36)
		if a.narrow(ui.Current()) {
			size, iconSize = 64, 28
		}
		bg := style.Transparent
		fg := npWhite
		if a.narrow(ui.Current()) {
			bg = npWhite
			fg = npDeep
		}
		btn := ui.Box().Key("np-play").Label(label).Style(
			style.Width(size), style.Height(size), style.Radius(size/2), style.Align(style.Center), style.Justify(style.Center),
			style.Background(bg),
			style.Cursor(style.CursorPointer),
			style.Hover(style.Opacity(0.92)),
		)
		btn.OnClick(func() {
			a.pl.TogglePlay()
			a.chromeSig.Update(func(n uint64) uint64 { return n + 1 })
		})
		btn.Children(func() {
			icon := iconPlay
			if active {
				icon = iconPause
			}
			ui.Icon(icon).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(fg))
		})
	})
}

func (a *app) npVolume() {
	ui.Row().Style(style.Width(style.Fill), style.Margin(18, 0, 0, 0), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
		mute := ui.Box().Key("np-mute").Label(locales.Mute()).Style(
			style.Width(26), style.Height(26), style.Radius(13), style.Align(style.Center), style.Justify(style.Center),
			style.Cursor(style.CursorPointer), style.NoShrink(true),
			style.Hover(style.Background(style.RGBA(255, 255, 255, 0.08))),
		)
		mute.OnClick(func() {
			vol := float64(0.8)
			if a.volSig.Peek() > 0 {
				vol = 0
			}
			a.pl.SetVolume(vol)
			a.volSig.Set(vol)
		})
		mute.Children(func() {
			// The icon is the button's content, and follows the volume as
			// the bar drags it.
			ui.DynamicOn(func() int {
				switch vol := a.volSig.Get(); {
				case vol == 0:
					return 0
				case vol < 0.5:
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
				ui.Icon(icon).Style(style.Width(16), style.Height(16), style.TextColor(npWhite.Alpha(0.6)))
			})
		})

		hot := ui.NewSignal(false)
		bar := ui.SliderBase(a.volSig, 0, 1).Key("np-volume").Style(style.Width(124), style.Height(16)).FocusRing(false).Label(locales.Volume())
		bar.OnChange(func() {
			a.pl.SetVolume(a.volSig.Peek())
			bar.Repaint()
		})
		bar.OnHover(func(in bool) {
			hot.Set(in)
			bar.Repaint()
		})
		bar.Draw(func(pt *ui.Painter, r ui.Rect) {
			thick := float32(4)
			if hot.Peek() {
				thick = 5
			}
			fill := float32(a.volSig.Peek())
			y := r.Y + (r.H-thick)/2
			pt.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, npWhite.Alpha(0.18), thick/2)
			pt.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*fill), H: thick}, npWhite.Alpha(0.85), thick/2)
		})
	})
}

// npPaneContent fills the pane beside the cover, as the chosen tab says.
func (a *app) npPaneContent(cur *ytmusic.Track, paneW, paneH float32) {
	switch a.showingPane() {
	case paneQueue:
		a.npQueuePane()
	case paneRelated:
		a.npRelatedPane(paneW)
	default:
		a.npLyricsPane()
	}
}

// npPaneMessage centers a message in place of a pane's content.
func npPaneMessage(title, detail string) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
		ui.Text(title).Style(style.FontSize(18), style.FontWeight(600), style.TextColor(npWhite.Alpha(0.7)), style.TextAlign(style.Center))
		if detail != "" {
			ui.Text(detail).Style(style.FontSize(13), style.TextColor(npWhite.Alpha(0.35)), style.TextAlign(style.Center))
		}
	})
}

func clamp32(v, lo, hi float32) float32 {
	if hi < lo {
		return lo
	}
	return min(max(v, lo), hi)
}
