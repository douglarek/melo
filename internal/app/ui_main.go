package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/appcontrol"
)

const sidebarWidth = 220
const playerHeight = 72
const mobilePlayerHeight = 64
const mobilePlayerInset = 10
const mobilePlayerBottom = 10

// mobilePlayerGutterPercent is the space on each side of the song's text as
// a share of the bar's content width, so it grows with the window.
const mobilePlayerGutterPercent float32 = 4
const mobileNavItemWidth = 66
const mobileNavItemHeight = 58
const mobileNavFanWidth = 340
const mobileNavFanHeight = 150
const mobileNavFanRadius = 150
const railWidth = 72
const headerHeight = 56
const navRowHeight = 38

// keyboardInsetThreshold distinguishes software keyboards (typically 240-400dp)
// from system navigation bars / home indicators (typically 16-48dp).
const keyboardInsetThreshold float32 = 120

func keyboardOpen(c *ui.Context) bool {
	return c.SafeArea().Get().Bottom > keyboardInsetThreshold
}

// mobileBreakpoint is where the desktop shell gives way to the phone's:
// a sidebar that would leave too little room for the page becomes a drawer,
// and the player bar its compact form.
const mobileBreakpoint float32 = 900

// phoneBreakpoint separates phones (floating player bar with the turntable
// navigation) from foldables and portrait tablets (compact left rail).
const phoneBreakpoint float32 = 600

// narrow reports whether the window is too narrow for the desktop shell.
// Reading it subscribes the caller to the window's size.
func (a *app) narrow(c *ui.Context) bool {
	return c.Size().Get().Width < mobileBreakpoint
}

// isPhone reports whether the window should use the phone player bar.
func (a *app) isPhone(c *ui.Context) bool {
	return c.Size().Get().Width < phoneBreakpoint
}

// isRail reports whether the window is in the foldable/tablet width band that
// shows a compact icon navigation rail instead of a full sidebar or drawer-only shell.
func (a *app) isRail(c *ui.Context) bool {
	w := c.Size().Get().Width
	return w >= phoneBreakpoint && w < mobileBreakpoint
}

// sidebarTopInset keeps the first sidebar row level with the header
// controls. The room the window controls take wins where they sit over the
// sidebar, as the macOS traffic lights do.
func sidebarTopInset(bar ui.TitleBar) float32 {
	if bar.Left > 0 {
		return max(bar.Height, headerHeight)
	}
	return (headerHeight - navRowHeight) / 2
}

// paletteOf reads the window's theme as the palette of its colors; the
// DynamicOn regions key on Theme.Dark and rebuild when it changes.
func (a *app) paletteOf(c *ui.Context) palette {
	return paletteFor(ui.Untrack(c.Theme))
}

// liveBackground and liveTextColor follow the theme on the elements the shell
// keeps across rebuilds.
func liveBackground(c *ui.Context, pick func(palette) style.Color) style.Attr {
	return style.Background(func() style.Color { return pick(paletteFor(c.Theme())) })
}

func liveTextColor(c *ui.Context, pick func(palette) style.Color) style.Attr {
	return style.TextColor(func() style.Color { return pick(paletteFor(c.Theme())) })
}

func liveBorderColor(c *ui.Context, pick func(palette) style.Color) style.Attr {
	return style.BorderColor(func() style.Color { return pick(paletteFor(c.Theme())) })
}

// applyTheme gives the window Melo's light and dark themes: the app's
// appearance picks one, as the system's does for both.
func (a *app) applyTheme(c *ui.Context) {
	light, dark := *ui.LightTheme(), *ui.DarkTheme()
	lp, dp := paletteFor(&light), paletteFor(&dark)
	light.Accent, light.AccentText = lp.accent, lp.onAccent
	dark.Accent, dark.AccentText = dp.accent, dp.onAccent
	// MyGo's drawer and popovers paint their own safe-area bands with the
	// theme's background; Melo's chrome uses the sidebar color, so match it.
	light.Background, dark.Background = lp.sidebar, dp.sidebar
	c.SetThemes(&light, &dark)
}

// regionKey is what the view's regions are made anew on: the app's state, and
// the window's theme of light and dark, whose colors the regions take.
type regionKey struct {
	gen    uint64
	dark   bool
	narrow bool
}

func (a *app) regionKey(c *ui.Context) func() regionKey {
	return func() regionKey {
		return regionKey{gen: a.gen.Get(), dark: c.Theme().Dark, narrow: a.narrow(c)}
	}
}

// coveredKey freezes what Now Playing covers: a touch under the layer would
// rebuild a page nobody sees, spending the frames the slide needs. It
// follows a signal of its own, which catches up once the layer leaves, so
// the page and the sidebar never stop listening to the rebuilds.
func (a *app) coveredKey(c *ui.Context) func() regionKey {
	return func() regionKey {
		return regionKey{gen: a.pageSig.Get(), dark: c.Theme().Dark, narrow: a.narrow(c)}
	}
}

// refreshPalette rereads the theme's colors for the region it is about to
// build.
func (a *app) refreshPalette(c *ui.Context) palette {
	a.pal = a.paletteOf(c)
	return a.pal
}

// view makes the window's shell: the parts that last as long as the window,
// and the regions ui.DynamicOn rebuilds as a.touch marks them changed.
func (a *app) view() {
	if a.gen == nil {
		a.initView()
	}
	c := ui.Current()
	if androidUI {
		// Android's system popup menus drop an item's icon. Menus drawn in
		// the window keep it, for the song and card menus that have one.
		c.SetMenuPresentation(ui.PopoverMenus)
	}
	a.syncMediaArtwork()
	p := a.paletteOf(c)
	a.pal = p
	a.artPins = map[string]bool{}
	if a.art != nil {
		defer a.art.setPinned(a.artPins)
	}

	a.applyTheme(c)
	a.syncNowPlayingWindowButtons()

	// The focused element takes the keys it uses first: a space typed in the
	// search box never reaches these.
	ui.Shortcut(0, ui.KeySpace, a.togglePlay)
	ui.Shortcut(0, ui.KeyBack, func() { a.goBack(c) })
	ui.Shortcut(0, ui.KeyForward, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyR, a.refreshShortcut)
	ui.Shortcut(0, ui.KeyF5, a.refreshShortcut)

	rk := a.regionKey(c)
	ck := a.coveredKey(c)
	bg := liveBackground(c, func(p palette) style.Color { return p.bg })
	root := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), bg).
		OnScroll(func(ev ui.ScrollEvent) bool {
			return a.pullScroll(ev) || a.navScroll(ev)
		})
	if !androidUI {
		root.Selectable()
	}
	root.Children(func() {
		ui.DynamicOn(func() int {
			switch {
			case a.isPhone(c):
				return 0
			case a.isRail(c):
				return 1
			default:
				return 2
			}
		}, func(mode int) {
			narrow := mode != 2
			phone := mode == 0
			rail := mode == 1
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				if mode == 2 {
					ui.DynamicOn(ck, func(regionKey) {
						a.sidebarPane(c)
					})
				} else if rail {
					ui.DynamicOn(ck, func(regionKey) {
						a.navigationRail(c)
					})
				}

				ui.Box().Key("main").Style(style.Grow(1), style.Height(style.Fill), bg).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
						a.header(c)
						// Subtle offline indicator when ConnectivityManager reports no network.
						if a.offline != nil {
							ui.Show(a.offline.Get, func() {
								ui.Row().Key("offline-banner").Style(
									style.Width(style.Fill), style.Height(28),
									style.Padding(0, 14), style.Align(style.Center), style.Justify(style.Center),
									liveBackground(c, func(p palette) style.Color { return p.card }),
								).Children(func() {
									ui.Text(locales.Cached()).Style(style.FontSize(11), liveTextColor(c, func(p palette) style.Color { return p.muted }))
								})
							})
						}
						ui.DynamicOn(ck, func(regionKey) {
							a.pageArea(c)
						})
						if phone {
							// Solid bottom backing under the floating player bar so
							// scrolled covers never ghost behind it, with a short fade
							// above the bar.
							ui.Box().Style(style.Dynamic(func() style.Attr {
								bgCol := paletteFor(c.Theme()).bg
								return style.Of(
									style.Position(style.Absolute), style.Bottom(0), style.Left(0), style.Right(0),
									style.Height(mobilePlayerHeight+mobilePlayerBottom+26),
									ui.GradientFill(ui.LinearGradient{
										Angle: 180,
										Oklab: true,
										Stops: []ui.GradientStop{
											{Color: style.Transparent, At: 0},
											{Color: bgCol, At: 0.28},
											{Color: bgCol, At: 1},
										},
									}),
								)
							})).Hidden(func() bool { return keyboardOpen(c) }).PassThrough(true)
						}
						if phone {
							a.mobileNavMenu(c)
						}
						// Docked bottom player bar (floating cover-tinted capsule on phones)
						playerBarBox := ui.Box().Style(style.Dynamic(func() style.Attr {
							if phone {
								_ = a.chromeSig.Get()
								_ = a.gen.Get()
								p := paletteFor(c.Theme())
								bgCol := p.card
								if a.pl != nil && a.art != nil {
									if cur := a.pl.Current(); cur != nil && cur.Thumbnail != "" {
										for _, side := range []int{artSmallSide, artMediumSide, artLargeSide} {
											if tint, ok := a.art.colorFor(artworkCacheKey(cur.Thumbnail, side)); ok {
												if c.Theme().Dark {
													bgCol = p.card.MixOklab(tint, 0.28)
												} else {
													bgCol = p.sidebar.MixOklab(tint, 0.14)
												}
												break
											}
										}
									}
								}
								return style.Of(
									style.Position(style.Absolute),
									style.Bottom(mobilePlayerBottom),
									style.Left(mobilePlayerInset), style.Right(mobilePlayerInset),
									style.Height(mobilePlayerHeight),
									style.Radius(mobilePlayerHeight/2),
									style.Overflow(style.Clip),
									style.Background(bgCol),
									style.BorderWidth(1),
									style.BorderColor(p.outlineVariant),
									style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: -4, Color: style.RGBA(0, 0, 0, 0.28)}),
								)
							}
							p := paletteFor(c.Theme())
							return style.Of(
								style.Position(style.Absolute), style.Bottom(0), style.Left(0), style.Right(0),
								style.Height(playerHeight),
								style.Background(p.sidebar),
								style.BorderWidth(1, 0, 0, 0),
								style.BorderColor(p.hairline),
							)
						}))
						if narrow {
							playerBarBox.Hidden(func() bool { return keyboardOpen(c) })
						}
						playerBarBox.Children(func() {
							ui.DynamicOn(func() playerBarKey {
								// Reading the state's signal subscribes the bar
								// to a play or a pause, which rebuilds it alone.
								_ = a.chromeSig.Get()
								k := a.playerBarKey()
								k.Theme = a.regionKey(c)()
								return k
							}, func(playerBarKey) {
								a.refreshPalette(c)
								a.playerBar()
							})
						})
					})
				})
			})
		})

		// The phone's header runs under the status bar; this strip carries
		// its color up behind the system's icons.
		a.statusBarBackdrop(c)

		ui.DynamicOn(rk, func(regionKey) {
			// The window builds once, so the toasts an error leaves for it
			// are raised by a region that rebuilds, not by the view itself.
			a.raiseToasts(c)
			a.overlays(c)
		})

		// Settings stays mounted across internal a.touch() updates (update
		// checks, download progress, theme toggles) so its enter/exit spring
		// runs only once when opening or closing rather than flashing.
		ui.Show(func() bool {
			_ = a.gen.Get()
			return a.settingsModalOpen
		}, func() {
			a.settingsModalView()
		})

		// Now Playing sits over everything and is built once: opening or
		// closing it moves it on its own signal, and a rebuild of the window
		// under it never restarts its slide.
		a.nowPlayingLayer(c)
		ui.DynamicOn(rk, func(regionKey) {
			a.playlistPickerLayer(c)
		})
	})
}

// raiseToasts shows what went wrong since the last build: signing in or out,
// or a track that did not play.
func (a *app) raiseToasts(c *ui.Context) {
	if a.authErr != "" {
		c.Toast(a.authErr)
		a.authErr = ""
	}
	if a.playbackErr != "" {
		c.Toast(a.playbackErr)
		a.playbackErr = ""
	}
	if a.notice != "" {
		c.Toast(a.notice)
		a.notice = ""
	}
}

// sidebarPlaylist is one entry under 我的歌单: its page opens on a click.
func (a *app) sidebarPlaylist(key, label string, active bool, open, play, cache func()) {
	p := a.pal
	bg, col := style.Transparent, p.muted
	weight := style.Regular
	if active {
		bg, col, weight = p.hover, p.text, style.Bold
	}
	attrs := []style.Attr{
		style.Width(style.Fill), style.Height(34), style.Radius(6),
		style.Background(bg), style.Align(style.Center), style.Padding(0, 10),
		style.Gap(8), style.Cursor(style.CursorPointer),
	}
	if !active {
		attrs = append(attrs, style.Hover(style.Background(p.hover)))
	}
	b := ui.Row().Key(key).Style(attrs...).Unselectable().ContextMenu(a.playlistMenu(label, play, cache))
	b.OnClick(func() {
		open()
		a.touch()
	})
	b.Children(func() {
		ui.Icon(iconQueue).Style(style.Width(15), style.Height(15), style.TextColor(col))
		ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(weight), style.TextColor(col), style.SingleLine(true)).Tooltip(label)
	})
}

// togglePlay starts or stops playback, unless an overlay holds the keys.
func (a *app) togglePlay() {
	if a.nowPlayingOpen || a.navMenuOpen || a.settingsModalOpen || a.accountModalOpen || a.playlistPickerOpen {
		return
	}
	if a.pl == nil {
		return
	}
	a.pl.TogglePlay()
	a.touch()
}

func (a *app) goBack(c *ui.Context) {
	switch {
	case a.navMenuOpen:
		a.setNavMenu(false)
	case a.playlistPickerOpen:
		a.closePlaylistPicker()
		a.touch()
	case a.nowPlayingOpen:
		if c != nil && a.narrow(c) && a.npMobileExpanded {
			a.npMobileExpanded = false
			a.touch()
			return
		}
		a.closeNowPlaying()
	case a.settingsModalOpen:
		a.settingsModalOpen = false
		a.touch()
	case a.accountModalOpen:
		a.accountModalOpen = false
		a.touch()
	case c != nil && a.searchInput.Focused():
		// Back leaves the keyboard that the search box raised before it
		// leaves the page: on Android closing the keyboard is the first
		// Back the user expects.
		c.Blur()
		a.touch()
	case len(a.history) > 0:
		a.back()
		a.touch()
	case appcontrol.Available():
		// Back on the app's first page leaves its screen, as Android
		// expects, without ending the process or its playback.
		_ = appcontrol.Background()
	default:
		a.back()
		a.touch()
	}
}

func (a *app) goForward() {
	a.forward()
	a.touch()
}

func (a *app) refreshShortcut() {
	if a.nowPlayingOpen || a.settingsModalOpen || a.accountModalOpen || a.playlistPickerOpen {
		return
	}
	a.refreshCurrentRoute()
	a.touch()
}

// sidebarPane is the sidebar as the app's state has it: its column, and what
// the state puts in it.
func (a *app) sidebarPane(c *ui.Context) {
	p := a.refreshPalette(c)
	side := ui.Column().Style(style.Width(sidebarWidth), style.Height(style.Fill), style.Background(p.sidebar), style.BorderColor(p.hairline), style.PaddingTop(func() float32 { return sidebarTopInset(c.TitleBar().Get()) }), style.BorderWidth(0, 1, 0, 0))
	side.Children(func() {
		a.sidebar(c, true)
	})
}

// pullRefresher is a scroll container that can take a finger's pull to
// refresh: a ScrollView or a List.
type pullRefresher interface {
	PullToRefresh(*ui.Signal[bool], func()) ui.Element
}

// touchPullToRefresh lets a finger pull the scroll container down to refresh
// the page, as phones do. The desktop wheel's pull is pullScroll's.
func (a *app) touchPullToRefresh(el pullRefresher) {
	if a.pullSig != nil && a.canRefreshCurrentRoute() {
		el.PullToRefresh(a.pullSig, a.touchPullRefresh)
	}
}

var pageSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.04}}

// pageArea is the page under the header: what a pull to refresh shows, and the
// page itself, scrolling or listing its tracks.
func (a *app) pageArea(c *ui.Context) {
	a.refreshPalette(c)
	narrow := a.narrow(c)
	a.shelfEls = a.shelfEls[:0]
	key := a.routeKey()
	page := ui.Box().Key("page-"+key).Style(style.Grow(1), style.Width(style.Fill))
	if a.lastPageKey != "" && a.lastPageKey != key && a.navDir != 0 {
		enterX := float32(24)
		if a.navDir < 0 {
			enterX = -24
		}
		page.Style(
			ui.Animate(&ui.Transition{Animation: pageSpring, Pose: true, Opacity: true}),
			style.Enter(style.X(enterX), style.Opacity(0)),
		)
	}
	a.lastPageKey = key
	a.navDir = 0
	page.Ref(&a.pageEl)

	page.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			a.pullBanner()
			padding := style.Dynamic(func() style.Attr {
				if narrow {
					if keyboardOpen(c) {
						return style.Padding(12, 16, 16, 16)
					}
					if a.isPhone(c) {
						return style.Padding(12, 16, mobilePlayerHeight+mobilePlayerBottom+20, 16)
					}
					return style.Padding(12, 16, playerHeight+16, 16)
				}
				return style.Padding(24, 32, playerHeight+24, 32)
			})
			if a.pageUsesTrackList() {
				ui.Box().Style(style.Grow(1), style.Width(style.Fill), padding).Children(func() {
					a.content()
				})
				a.scheduleListPaging(c)
				return
			}
			scroll := a.scrollView().Style(style.Grow(1), style.Width(style.Fill)).TrackScroll(a.contentScroll)
			a.touchPullToRefresh(scroll)
			if a.route.page == pageHome {
				scroll.OnScroll(func(ev ui.ScrollEvent) bool {
					a.maybeLoadMoreHome(ev.DY, true)
					return false
				})
				a.scheduleHomePaging(c)
			}
			scroll.Children(func() {
				ui.Column().Style(style.Width(style.Fill), padding).Children(func() {
					a.content()
				})
			})
		})
	})
}

// scheduleHomePaging asks for the home feed's next page once the layout is
// known, for a page short enough that it fits the window and never scrolls.
func (a *app) scheduleHomePaging(c *ui.Context) {
	if a.homeContinuation == "" || a.homeLoading || a.homeMoreLoading || a.homeMoreFailed {
		return
	}
	c.After(300*time.Millisecond, func() {
		a.maybeLoadMoreHome(0, false)
	})
}

// maybeLoadMoreHome asks for the next page of the home feed as the page nears
// its end. dy is how far a scroll event is about to move it, so a page flung
// to the end loads without waiting for the next event.
func (a *app) maybeLoadMoreHome(dy float32, retry bool) {
	if a.route.page != pageHome || a.homeContinuation == "" || a.homeLoading || a.homeMoreLoading {
		return
	}
	if a.homeMoreFailed && !retry {
		return
	}
	const ahead = float32(700)
	if a.contentScroll.Y()+max(0, dy) >= a.contentScroll.MaxY()-ahead {
		a.homeMoreFailed = false
		a.loadMoreHome()
	}
}

// scheduleListPaging loads what follows a song list whose rows fit the window,
// as the immediate view kept asking for the next page while the end showed.
func (a *app) scheduleListPaging(c *ui.Context) {
	key := a.pagingListKey()
	if key == "" || a.loadingMore[key] {
		return
	}
	if pl := a.playlists[key]; pl == nil || pl.Continuation == "" {
		return
	}
	c.After(300*time.Millisecond, func() {
		if st := a.currentTrackListScroll(); st != nil && st.MaxY() <= 0 {
			a.loadMoreCurrentList()
		}
	})
}

// overlays are the layers above the page: the now playing view, and the
// settings and account modals.
func (a *app) overlays(c *ui.Context) {
	a.refreshPalette(c)
	if a.accountModalOpen {
		a.accountModalView()
	}
	if a.cacheResume {
		a.cacheResumeView()
	}
}

// navScroll turns a horizontal trackpad gesture into back or forward, as a
// browser's swipe does. A gesture over a horizontal shelf or an overlay is
// left alone.
func (a *app) navScroll(ev ui.ScrollEvent) bool {
	if !ev.Precise || ev.Momentum || ev.Mods != 0 {
		a.navDX, a.navDY = 0, 0
		a.navFired = false
		return false
	}
	overShelf := false
	for _, el := range a.shelfEls {
		r := el.Bounds()
		if ev.X >= r.X && ev.X <= r.X+r.W && ev.Y >= r.Y && ev.Y <= r.Y+r.H+12 {
			overShelf = true
			break
		}
	}
	if overShelf || a.nowPlayingOpen || a.settingsModalOpen || a.accountModalOpen || a.playlistPickerOpen {
		a.navDX, a.navDY = 0, 0
		a.navFired = false
		return false
	}
	now := time.Now()
	if now.Sub(a.navAt) > 250*time.Millisecond {
		a.navDX, a.navDY = 0, 0
		a.navFired = false
	}
	a.navAt = now
	a.navDX += ev.DX
	a.navDY += ev.DY
	dx := a.navDX
	if dx < 0 {
		dx = -dx
	}
	dy := a.navDY
	if dy < 0 {
		dy = -dy
	}
	if a.navFired || dx < 60 || dx < 2*dy {
		return false
	}
	a.navFired = true
	if a.navDX < 0 {
		a.back()
	} else {
		a.forward()
	}
	a.touch()
	return true
}

const (
	pullRefreshThreshold float32 = 90
	pullResetDelay               = 260 * time.Millisecond
	pullTopCooldown              = 300 * time.Millisecond
)

func (a *app) isAtPageTop() bool {
	if a.pageUsesTrackList() {
		s := a.currentTrackListScroll()
		return s == nil || s.Y() <= 0.5
	}
	return a.contentScroll.Y() <= 0.5
}

func (a *app) pullScroll(ev ui.ScrollEvent) bool {
	if ev.Mods != 0 {
		return false
	}
	if a.nowPlayingOpen || a.settingsModalOpen || a.accountModalOpen || a.playlistPickerOpen || !a.canRefreshCurrentRoute() {
		return false
	}
	if r := a.pageEl.Bounds(); r.W > 0 && r.H > 0 {
		if ev.X < r.X || ev.X > r.X+r.W || ev.Y < r.Y || ev.Y > r.Y+r.H-playerHeight {
			return false
		}
	}
	dx, dy := ev.DX, ev.DY
	if dx < 0 {
		dx = -dx
	}
	absDY := dy
	if absDY < 0 {
		absDY = -absDY
	}
	if dx > absDY {
		return false
	}

	now := time.Now()
	if now.Sub(a.pullAt) > pullResetDelay {
		a.pullRaw = 0
		a.pullFired = false
	}

	if !a.isAtPageTop() {
		a.pullRaw = 0
		a.pullFired = false
		a.pullWasDownAt = now
		return false
	}

	if a.pullFired {
		if dy < 0 {
			a.pullAt = now
			return true
		}
		return false
	}

	if dy > 0 {
		if a.pullRaw > 0 {
			a.pullRaw = max(0, a.pullRaw-dy)
			a.pullAt = now
			a.touch()
			return true
		}
		return false
	}
	if dy >= 0 {
		return false
	}
	if ev.Momentum {
		return a.pullRaw > 0
	}
	if !a.pullWasDownAt.IsZero() && now.Sub(a.pullWasDownAt) < pullTopCooldown {
		return false
	}
	if a.isCurrentRouteRefreshing() {
		return false
	}

	a.pullAt = now
	a.pullRaw += -dy
	if a.pullRaw >= pullRefreshThreshold {
		a.pullRaw = 0
		a.pullFired = true
		a.pullRefreshing = true
		a.pullRoute = a.route
		a.refreshCurrentRoute()
	}
	a.touch()
	return true
}

func (a *app) pullBanner() {
	c := ui.Current()
	if a.pullRefreshing && (a.pullRoute != a.route || !a.isCurrentRouteRefreshing()) {
		a.pullRefreshing = false
	}
	if !a.pullRefreshing && a.pullRaw <= 0 {
		return
	}
	p := a.pal
	if a.pullRefreshing {
		ui.Row().Key("pull-refresh-bar").Style(style.Width(style.Fill), style.Height(44), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
			ui.Spinner()
			ui.Text(locales.Refreshing()).Style(style.FontSize(12.5), style.TextColor(p.muted))
		})
		return
	}
	if left := pullResetDelay - time.Since(a.pullAt); left > 0 {
		c.After(left, func() { a.touch() })
	} else {
		a.pullRaw = 0
		return
	}
	frac := min(float32(1), a.pullRaw/pullRefreshThreshold)
	h := min(float32(48), max(float32(22), a.pullRaw*0.55))
	col := p.muted
	if frac >= 0.85 {
		col = p.accent
	}
	ui.Row().Key("pull-refresh-bar").Style(style.Width(style.Fill), style.Height(h), style.NoShrink(true), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Opacity(0.45+0.55*frac)).Children(func() {
		ui.Icon(iconRefresh).Style(style.Width(15), style.Height(15), style.TextColor(col), style.Rotate(frac*180))
		ui.Text(locales.PullToRefresh()).Style(style.FontSize(12.5), style.TextColor(col))
	})
}

func (a *app) sidebar(c *ui.Context, drag bool) {
	p := a.pal
	narrow := a.narrow(c)

	// Draggable area above the navigation rows. It is a bare drag region: a
	// click handler here would take the pointer, and mygo moves the window
	// only for a press that a drag region alone takes. A double click on it
	// zooms the window, as mygo does for every drag region.
	if drag {
		ui.Box().Key("sidebar-top-drag").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(func() float32 { return sidebarTopInset(c.TitleBar().Get()) })).DragWindow()
	}

	rowHeight := float32(navRowHeight)
	fontSize := float32(13.5)
	iconSize := float32(18)
	if narrow {
		rowHeight = 44
		fontSize = 14.5
		iconSize = 20
	}

	// Middle scrollable area for navigation & playlists
	a.scrollView().Key("sidebar-scroll").Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
			navItem := func(label string, icon *ui.SVG, page pageKind) {
				active := a.route.page == page && a.route.query == ""
				bg, col := style.Transparent, p.muted
				weight := style.Regular
				if active {
					bg, col, weight = p.hover, p.text, style.Bold
				}
				attrs := []style.Attr{
					style.Width(style.Fill), style.Height(rowHeight), style.Radius(8),
					style.Background(bg), style.Align(style.Center), style.Padding(0, 12),
					style.Gap(12), style.Cursor(style.CursorPointer),
				}
				if !active {
					attrs = append(attrs, style.Hover(style.Background(p.hover)))
				}
				b := ui.Row().Key(label).Style(attrs...)
				b.OnClick(func() {
					a.open(route{page: page})
					a.touch()
				})
				b.Children(func() {
					ui.Icon(icon).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(col))
					ui.Text(label).Style(style.FontSize(fontSize), style.FontWeight(weight), style.TextColor(col))
				})
			}

			navItem(locales.Home(), iconHome, pageHome)
			navItem(locales.Explore(), iconExplore, pageExplore)
			navItem(locales.Library(), iconLibrary, pageLibrary)

			// User's playlists, and the liked songs with them: an account
			// that syncs none of its own still has those, as the web app
			// shows them for a listener without a subscription.
			if len(a.libraryPlaylists) > 0 || a.profile != nil {
				ui.Box().Style(style.Height(10))
				ui.Text(locales.MyPlaylists()).Style(style.FontSize(11.5), style.FontWeight(style.Bold), style.TextColor(p.faint), style.Margin(0, 12, 6, 12))
				if a.profile != nil {
					a.sidebarPlaylist("side-liked", locales.LikedMusicCached(), a.route.page == pageLiked, func() {
						a.open(route{page: pageLiked})
					}, func() {
						a.playPlaylistByID("LM")
					}, func() {
						a.cachePlaylistByID("LM")
					})
				}
				for _, pl := range a.libraryPlaylists {
					item := pl
					if isLikedPlaylistID(item.ID) {
						continue
					}
					a.sidebarPlaylist("side-pl-"+item.ID, item.Title, a.route.page == pagePlaylist && a.route.id == item.ID, func() {
						a.open(route{page: pagePlaylist, id: item.ID})
					}, func() {
						a.playPlaylistByID(item.ID)
					}, func() {
						a.cachePlaylistByID(item.ID)
					})
				}
				if a.libraryLoading {
					ui.Row().Style(style.Padding(6, 12), style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Spinner()
						ui.Text(locales.SyncingPlaylists()).Style(style.FontSize(11), style.TextColor(p.muted))
					})
				}
			}
		})
	})

	// Foot of sidebar: clean, continuous sidebar without dividing line
	ui.Column().Key("sidebar-foot").Style(style.Width(style.Fill), style.Padding(0, 10, 6, 10), style.Gap(6), style.Justify(style.End)).Children(func() {
		if v := a.offeredUpdate(); v != "" {
			a.updateBadge(v)
		}
		userRow := ui.Row().Key("sidebar-user-row").Style(style.Width(style.Fill), style.Height(44), style.Radius(8), style.Padding(0, 8), style.Align(style.Center), style.Gap(10), style.Cursor(style.CursorPointer), style.Hover(style.Background(p.hover)))

		if a.profile == nil {
			userRow.Label(locales.SignIn())
			userRow.OnClick(func() {
				a.openLogin()
				a.touch()
			})
			userRow.Children(func() {
				ui.Box().Style(style.Width(28), style.Height(28), style.Radius(14), style.Background(p.card), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(iconUser).Style(style.Width(16), style.Height(16), style.TextColor(p.muted))
				})
				ui.Text(locales.SignInWithGoogle()).Style(style.FontSize(13), style.TextColor(p.muted))
			})
			return
		}

		userRow.Label(a.profile.Name)
		userRow.OnClick(func() {
			a.openSettings()
			a.touch()
		})
		userRow.Children(func() {
			if a.profile.Avatar != "" {
				a.coverImage(a.profile.Avatar, 28, 14)
			} else {
				ui.Box().Style(style.Width(28), style.Height(28), style.Radius(14), style.Background(p.card), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(iconUser).Style(style.Width(16), style.Height(16), style.TextColor(p.accent))
				})
			}
			ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
				ui.Text(a.profile.Name).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(p.text), style.SingleLine(true)).Tooltip(a.profile.Name)
				if a.profile.Handle != "" {
					ui.Text(a.profile.Handle).Style(style.FontSize(11), style.TextColor(p.muted), style.SingleLine(true)).Tooltip(a.profile.Handle)
				}
			})
		})
	})
}

// updateBadge points at the version a background check found. Clicking it
// opens the update window, which checks again and offers to install it.
func (a *app) updateBadge(version string) {
	p := a.pal
	badge := ui.Row().Key("sidebar-update").Style(style.Width(style.Fill), style.Height(28), style.Radius(8), style.Background(p.card), style.Hover(style.Background(p.press)), style.Padding(0, 10), style.Align(style.Center), style.Gap(7), style.Cursor(style.CursorPointer)).Tooltip(locales.UpdateBadgeTooltip())
	badge.OnClick(func() {
		a.checkUpdates()
		a.touch()
	})
	badge.Children(func() {
		ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(p.accent))
		ui.Text(locales.UpdateBadgePrefix()+version).Style(style.FontSize(12), style.TextColor(p.accent), style.SingleLine(true))
	})
}

// header is the window's top bar: the navigation controls the app's state
// rebuilds, and the search box, which keeps its element as the page changes.
func (a *app) header(c *ui.Context) {
	// A bare drag region: a click handler here would take the pointer and
	// the window would never move (see the sidebar's drag region).
	narrow := a.narrow(c)
	headerBar := ui.Row().Key("header-bar").Style(style.Width(style.Fill), style.Height(headerHeight), style.Align(style.Center), style.Gap(12)).DragWindow()
	if narrow {
		headerBar.Style(style.Padding(0, 12), liveBackground(c, func(p palette) style.Color { return p.sidebar }))
	} else {
		headerBar.Style(style.Padding(0, 12, 0, 24))
	}
	headerBar.Children(func() {
		if narrow {
			// The account avatar takes the slot the brand mark used to
			// occupy on a phone, with the back button following it on
			// pages opened from a list or a search.
			ui.DynamicOn(a.regionKey(c), func(regionKey) {
				a.mobileAccountButton()
			})
		}
		ui.DynamicOn(a.regionKey(c), func(regionKey) {
			a.navButtons()
		})
		a.searchBar(c)
		if !narrow {
			ui.Spacer()
			if ownWindowButtons() {
				// The buttons follow the window's state as the region rebuilds.
				ui.DynamicOn(a.regionKey(c), func(regionKey) {
					a.windowButtons()
				})
			}
		}
	})
}

// statusBarBackdrop paints the strip the system's icons stand on with the
// phone header's color, so the header appears to go on under them.
func (a *app) statusBarBackdrop(c *ui.Context) {
	// Make the layer now, in the window's own order, rather than inside the
	// reactive branch: a branch that opens later would put this strip above
	// Now Playing's layer and cover its top with the page's color.
	ui.Overlay(func() {
		ui.DynamicOn(func() bool { return a.narrow(c) }, func(narrow bool) {
			if !narrow {
				return
			}
			ui.DynamicOn(c.SafeArea().Get, func(safe ui.Insets) {
				if safe.Top <= 0 {
					return
				}
				ui.Box().Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
					style.Height(safe.Top),
					liveBackground(c, func(p palette) style.Color { return p.sidebar }),
				).PassThrough(true)
			})
		})
	})
}

// mobileAccountButton opens Settings (where account login and app options
// live) from the top-right corner on mobile and compact tablet layouts.
func (a *app) mobileAccountButton() {
	p := a.pal
	btn := ui.Box().Key("mobile-account").Label(locales.Settings()).Style(style.Width(40), style.Height(40), style.Radius(20), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.Hover(style.Background(p.hover)), style.NoShrink(true))
	btn.OnClick(func() {
		a.openSettings()
		a.touch()
	})
	btn.Children(func() {
		if a.profile != nil && a.profile.Avatar != "" {
			a.coverImage(a.profile.Avatar, 30, 15)
			return
		}
		ui.Box().Style(style.Width(30), style.Height(30), style.Radius(15), style.Background(p.card), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(iconUser).Style(style.Width(17), style.Height(17), style.TextColor(p.text))
		})
	})
}

// mobileNavItem is one destination of the phone's turntable menu.
type mobileNavItem struct {
	key   string
	page  pageKind
	icon  *ui.SVG
	label string
}

func mobileNavItems() []mobileNavItem {
	return []mobileNavItem{
		{"home", pageHome, iconHome, locales.Home()},
		{"explore", pageExplore, iconExplore, locales.Explore()},
		{"library", pageLibrary, iconLibrary, locales.Library()},
	}
}

// mobileNavPage maps a page to the destination whose entry it belongs to.
// Liked Music lives under Library; pages opened from content keep no entry
// highlighted.
func mobileNavPage(page pageKind) pageKind {
	if page == pageLiked {
		return pageLibrary
	}
	return page
}

// mobileNavIcon is the icon that names the page the listener is on.
func mobileNavIcon(page pageKind) *ui.SVG {
	switch mobileNavPage(page) {
	case pageHome:
		return iconHome
	case pageExplore:
		return iconExplore
	case pageLibrary:
		return iconLibrary
	case pageCharts:
		return iconTrending
	default:
		return iconMusic
	}
}

// mobileNavItemOffset is the final centre of a menu item from the fan's
// centre: dx to the right and up above it, following a fan from left to
// right. Explore sits at the top, with the others spread evenly around it
// so a fan of any count stays centred.
func mobileNavItemOffset(i int) (dx, up float32) {
	angle := -90 - 20*float64(len(mobileNavItems())-1) + 40*float64(i)
	rad := angle * math.Pi / 180
	return mobileNavFanRadius * float32(math.Cos(rad)), -mobileNavFanRadius * float32(math.Sin(rad))
}

var mobileNavSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}}

// setNavMenu opens or closes the phone's turntable destinations.
func (a *app) setNavMenu(open bool) {
	if a.navMenuOpen == open {
		return
	}
	if open {
		if a.nowPlayingOpen || a.settingsModalOpen || a.accountModalOpen || a.playlistPickerOpen {
			return
		}
		appcontrol.Haptic("tick")
	}
	a.navMenuOpen = open
	if a.navShown != nil {
		a.navShown.Set(open)
	}
	a.syncPredictiveBack()
}

// selectMobileNav leaves the fan and opens a destination.
func (a *app) selectMobileNav(page pageKind) {
	a.setNavMenu(false)
	appcontrol.Haptic("tick")
	a.open(route{page: page})
	a.touch()
}

// mobileNavMenu is the fan of destinations that opens above the phone's
// player bar when the disc at the left of the bar is tapped. The scrim stops
// above the bar so playback controls stay live while the fan is open.
func (a *app) mobileNavMenu(c *ui.Context) {
	ui.Show(a.navShown, func() {
		p := a.refreshPalette(c)
		layer := ui.Box().Key("mnp-nav-layer").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
			style.Bottom(mobilePlayerBottom+mobilePlayerHeight),
		).Hidden(func() bool { return keyboardOpen(c) })
		layer.Children(func() {
			scrim := ui.Box().Key("mnp-nav-scrim").Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Background(style.RGBA(0, 0, 0, 0.5)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true}),
				style.Enter(style.Opacity(0)),
				style.Exit(style.Opacity(0)),
			)
			scrim.OnClick(func() {
				a.setNavMenu(false)
			})
			fan := ui.Box().Key("mnp-nav-fan").Style(
				style.Position(style.Absolute), style.Bottom(0),
				style.Left(style.Percent(50)), style.Translate(-mobileNavFanWidth/2, 0),
				style.Width(mobileNavFanWidth), style.Height(mobileNavFanHeight),
			).PassThrough(true)
			fan.Children(func() {
				for i, item := range mobileNavItems() {
					dx, up := mobileNavItemOffset(i)
					active := mobileNavPage(a.route.page) == item.page
					bg := p.surfaceHigh
					iconCol := p.muted
					labelCol := p.muted
					weight := style.Regular
					if active {
						bg = p.secondaryContainer
						iconCol = p.onSecondaryContainer
						labelCol = p.text
						weight = style.Medium
					}
					btn := ui.Box().Key("mnp-nav-"+item.key).Label(item.label).Style(
						style.Position(style.Absolute),
						style.Left(mobileNavFanWidth/2+dx-mobileNavItemWidth/2),
						style.Bottom(up-mobilePlayerHeight/2-mobileNavItemHeight/2),
						style.Width(mobileNavItemWidth), style.Height(mobileNavItemHeight),
						style.Radius(m3RadiusCard), style.Background(bg),
						style.BorderWidth(1), style.BorderColor(p.outlineVariant),
						style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -6, Color: style.RGBA(0, 0, 0, 0.35)}),
						style.Align(style.Center), style.Justify(style.Center), style.Gap(4),
						style.Cursor(style.CursorPointer),
						ui.Animate(&ui.Transition{Animation: mobileNavSpring, Pose: true, Opacity: true}),
						style.Enter(style.Translate(-dx, up), style.Scale(0.72), style.Opacity(0)),
						style.Exit(style.Translate(-dx, up), style.Scale(0.72), style.Opacity(0)),
					)
					btn.OnClick(func() {
						a.selectMobileNav(item.page)
					})
					if item.page == pageExplore {
						// Kept from the old bottom bar: holding Explore puts the
						// cursor in the header's search field.
						btn.OnLongPress(func() {
							a.setNavMenu(false)
							a.searchInput.Focus()
						})
					}
					btn.Children(func() {
						ui.Icon(item.icon).Style(style.Width(20), style.Height(20), style.TextColor(iconCol))
						ui.Text(item.label).Style(style.FontSize(12), style.FontWeight(weight), style.TextColor(labelCol), style.SingleLine(true))
					})
				}
			})
		})
	})
}

// navigationRail renders a compact 72dp side rail on foldable and portrait
// tablet widths between phoneBreakpoint and mobileBreakpoint.
func (a *app) navigationRail(c *ui.Context) {
	p := a.refreshPalette(c)
	items := []struct {
		key   string
		page  pageKind
		icon  *ui.SVG
		label string
	}{
		{"rail-home", pageHome, iconHome, locales.Home()},
		{"rail-explore", pageExplore, iconExplore, locales.Explore()},
		{"rail-library", pageLibrary, iconLibrary, locales.Library()},
		{"rail-charts", pageCharts, iconTrending, locales.Charts()},
	}
	ui.Column().Key("navigation-rail").Style(
		style.Padding(8, 0, 8, 0),
		style.Width(railWidth), style.Height(style.Fill), style.Background(p.sidebar), style.BorderColor(p.hairline), style.BorderWidth(0, 1, 0, 0), style.Align(style.Center), style.Gap(8),
	).Children(func() {
		for _, item := range items {
			active := a.route.page == item.page
			iconCol := p.muted
			labelCol := p.muted
			pillBg := style.Transparent
			weight := style.Regular
			if active {
				iconCol = p.onSecondaryContainer
				labelCol = p.text
				pillBg = p.secondaryContainer
				weight = style.Medium
			}
			tab := ui.Column().Key(item.key).Label(item.label).Style(
				style.Width(60), style.Height(56),
				style.Align(style.Center), style.Justify(style.Center), style.Gap(4),
				style.Cursor(style.CursorPointer),
			)
			tab.OnClick(func() {
				a.open(route{page: item.page})
				a.touch()
			})
			tab.Children(func() {
				ui.Box().Style(style.Width(56), style.Height(32), style.Radius(16), style.Background(pillBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(item.icon).Style(style.Width(22), style.Height(22), style.TextColor(iconCol))
				})
				ui.Text(item.label).Style(style.FontSize(12), style.FontWeight(weight), style.TextColor(labelCol), style.SingleLine(true))
			})
		}
		ui.Spacer()
		settingsBtn := ui.Box().Key("rail-settings").Label(locales.Settings()).Style(
			style.Width(48), style.Height(48), style.Radius(24),
			style.Align(style.Center), style.Justify(style.Center),
			style.Cursor(style.CursorPointer), style.Hover(style.Background(p.hover)),
		)
		settingsBtn.OnClick(func() {
			a.openSettings()
			a.touch()
		})
		settingsBtn.Children(func() {
			ui.Icon(iconUser).Style(style.Width(20), style.Height(20), style.TextColor(p.muted))
		})
	})
}

// navButtons are the history and refresh controls, drawn where the app's
// history and the page's loading have them.
func (a *app) navButtons() {
	p := a.pal
	narrow := a.narrow(ui.Current())
	if narrow && len(a.history) == 0 {
		// The phone header shows only the account avatar on a page with
		// nowhere to go back to.
		return
	}

	backSize := float32(32)
	if narrow {
		backSize = 40
	}
	backBtn := ui.Box().Key("nav-back").Label(locales.Back()).Style(style.Width(backSize), style.Height(backSize), style.Radius(backSize/2), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
	if len(a.history) == 0 {
		backBtn.Style(style.Opacity(0.3))
	} else {
		backBtn.Style(style.Hover(style.Background(p.hover)))
		backBtn.OnClick(func() {
			a.back()
			a.touch()
		})
	}
	backBtn.Children(func() {
		ui.Icon(iconBack).Style(style.Width(18), style.Height(18), style.TextColor(p.text))
	})
	if narrow {
		return
	}

	fwdBtn := ui.Box().Key("nav-forward").Label(locales.Forward()).Style(style.Width(32), style.Height(32), style.Radius(16), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
	if len(a.forwardHistory) == 0 {
		fwdBtn.Style(style.Opacity(0.3))
	} else {
		fwdBtn.Style(style.Hover(style.Background(p.hover)))
		fwdBtn.OnClick(func() {
			a.forward()
			a.touch()
		})
	}
	fwdBtn.Children(func() {
		ui.Icon(iconForward).Style(style.Width(18), style.Height(18), style.TextColor(p.text))
	})

	refreshing := a.isCurrentRouteRefreshing()
	canRefresh := a.canRefreshCurrentRoute()
	refreshBtn := ui.Box().Key("nav-refresh").Label(locales.Refresh()).Style(style.Width(32), style.Height(32), style.Radius(16), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
	if !canRefresh {
		refreshBtn.Style(style.Opacity(0.3))
	} else {
		refreshBtn.Tooltip(locales.Refresh())
		if !refreshing {
			refreshBtn.Style(style.Hover(style.Background(p.hover)))
		}
		refreshBtn.OnClick(func() {
			a.refreshCurrentRoute()
			a.touch()
		})
	}
	refreshBtn.Children(func() {
		if refreshing {
			ui.Spinner()
		} else {
			ui.Icon(iconRefresh).Style(style.Width(16), style.Height(16), style.TextColor(p.text))
		}
	})
}

// searchBar is the search box: its text lives in the app's signal, so typing
// follows no rebuild of the page behind it.
func (a *app) searchBar(c *ui.Context) {
	narrow := a.narrow(c)
	height := float32(36)
	if narrow {
		height = 44
	}
	searchWrap := ui.Row().Key("search-bar").Style(style.Height(height), style.Radius(height/2), liveBackground(c, func(p palette) style.Color { return p.surfaceHigh }), style.Align(style.Center), style.Gap(8))
	if narrow {
		searchWrap.Style(style.Grow(1), style.MinWidth(0), style.Padding(0, 16))
	} else {
		searchWrap.Style(style.Width(360), style.Padding(0, 14))
	}
	searchWrap.Children(func() {
		ui.Icon(iconSearch).Style(style.Width(18), style.Height(18), liveTextColor(c, func(p palette) style.Color { return p.muted }))
		input := ui.TextInput(a.searchQuery).Placeholder(locales.SearchPlaceholder())
		input.Ref(&a.searchInput)
		input.OnSubmit(func() {
			a.search(a.searchQuery.Peek())
			// A search's result is the page now, not the field: leave the
			// keyboard so it can be read.
			c.Blur()
			a.touch()
		})
		input.Style(style.Grow(1), style.FontSize(14), liveTextColor(c, func(p palette) style.Color { return p.text }), style.BorderWidth(0), style.Background(style.Transparent))
	})
}

func (a *app) content() {
	switch a.route.page {
	case pageHome:
		a.viewHome()
	case pageExplore:
		a.viewExplore()
	case pageLibrary:
		a.viewLibrary()
	case pageCharts:
		a.viewCharts()
	case pageSearch:
		a.viewSearch()
	case pagePlaylist:
		a.viewPlaylist()
	case pageAlbum:
		a.viewAlbum()
	case pageArtist:
		a.viewArtist()
	case pageArtistSongs:
		a.viewArtistSongs()
	case pageLiked:
		a.viewLiked()
	case pageCategory:
		a.viewCategory()
	case pageSection:
		a.viewSection()
	default:
		a.viewHome()
	}
}
