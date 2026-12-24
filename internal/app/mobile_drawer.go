package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/appcontrol"
)

const (
	// mobileDrawerWidth is how wide the phone's navigation drawer is, in
	// DIPs, and how far its panel slides from closed to open.
	mobileDrawerWidth float32 = 300
	// mobileDrawerClosing is how long the drawer takes to slide away before
	// its layer leaves, as ui/mobile.Drawer waits.
	mobileDrawerClosing = 400 * time.Millisecond
)

// drawerSettle is how the drawer moves when no finger holds it: a spring to
// open or closed, as Material's drawer settles.
var drawerSettle = &ui.Transition{Animation: ui.Snappy, Pose: true, Colors: true}

// drawerTransition is the drawer's motion: none while a finger moves it,
// which it follows at once, and the spring as it settles. Reading the signal
// binds the style to it.
func (a *app) drawerTransition() *ui.Transition {
	if a.drawerDrag.Get() {
		return nil
	}
	return drawerSettle
}

// mobileDrawer is the navigation sidebar on a phone: a panel that slides in
// over the page with the finger and settles with a spring, as Material's
// navigation drawer does. It is built away from the desktop column so a
// phone never pays for a second sidebar.
func (a *app) mobileDrawer(c *ui.Context) {
	if a.mobileMenuShown == nil {
		return
	}
	ui.Watch(a.mobileMenuShown.Get, func(open, _ bool) {
		if open {
			a.openMobileDrawer()
		} else if a.drawerShown.Peek() {
			a.closeMobileDrawer()
		}
	})
	ui.Show(a.drawerShown.Get, func() {
		a.mobileDrawerLayer(c, a.drawerDrag.Peek())
	})
}

// openMobileDrawer slides the drawer open. A layer that is already up, under
// a finger or on its way closed, springs to open from where it shows; a new
// one comes in from the window's edge with its Enter.
func (a *app) openMobileDrawer() {
	appcontrol.Haptic("tick")
	a.cancelDrawerClose()
	a.drawerDrag.Set(false)
	a.drawerOpen.Set(1)
	if !a.drawerShown.Peek() {
		a.drawerShown.Set(true)
	}
}

// closeMobileDrawer slides the drawer closed and lets its layer go once it
// has gone. A drawer already shut leaves at once.
func (a *app) closeMobileDrawer() {
	a.cancelDrawerClose()
	a.drawerDrag.Set(false)
	from := a.drawerOpen.Peek()
	a.drawerOpen.Set(0)
	if !a.drawerShown.Peek() {
		return
	}
	if from <= 0.001 {
		a.drawerShown.Set(false)
		return
	}
	a.drawerCloseTimer = time.AfterFunc(mobileDrawerClosing, func() {
		a.postQuiet(a.unmountMobileDrawer)
	})
}

// dragMobileDrawer moves the drawer with a finger at the phone's left edge:
// progress is how far the finger has pulled it open, from 0 to 1. It mounts
// the layer at that point without an Enter, so the panel sits under the
// finger rather than springing after it.
func (a *app) dragMobileDrawer(progress float32) {
	if a.mobileMenuShown == nil || a.mobileMenuShown.Peek() || !a.edgeSwipeAllowed() {
		return
	}
	progress = clamp32(progress, 0, 1)
	a.cancelDrawerClose()
	if !a.drawerShown.Peek() {
		a.drawerDrag.Set(true)
		a.drawerOpen.Set(progress)
		a.drawerShown.Set(true)
		return
	}
	a.drawerDrag.Set(true)
	a.drawerOpen.Set(progress)
}

// settleMobileDrawerClosed lets the drawer go back closed after an edge
// swipe ended short of opening it.
func (a *app) settleMobileDrawerClosed() {
	if a.mobileMenuShown == nil || a.mobileMenuShown.Peek() {
		return
	}
	if !a.drawerShown.Peek() {
		a.drawerDrag.Set(false)
		a.drawerOpen.Set(0)
		return
	}
	a.closeMobileDrawer()
}

// unmountMobileDrawer takes the layer away once the closing spring had its
// time, unless the drawer opened again or a finger holds it by then.
func (a *app) unmountMobileDrawer() {
	if a.drawerShown == nil || !a.drawerShown.Peek() {
		return
	}
	if a.drawerDrag.Peek() || a.mobileMenuShown.Peek() || a.drawerOpen.Peek() > 0 {
		return
	}
	a.drawerShown.Set(false)
}

func (a *app) cancelDrawerClose() {
	if a.drawerCloseTimer != nil {
		a.drawerCloseTimer.Stop()
		a.drawerCloseTimer = nil
	}
}

// mobileDrawerLayer is the drawer over the page: a scrim that dims what is
// under it and closes the drawer on a tap, and the panel that slides in from
// the start edge. dragging says the layer is being mounted under a finger
// already at the edge, which must not play its Enter.
func (a *app) mobileDrawerLayer(c *ui.Context, dragging bool) {
	safe := c.SafeArea()
	ui.Overlay(func() {
		back := ui.Box().Style(style.Dynamic(func() style.Attr {
			frac := clamp32(a.drawerOpen.Get(), 0, 1)
			return style.Of(
				style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.Background(style.RGBA(0, 0, 0, 0.4*frac)),
				ui.Animate(a.drawerTransition()),
			)
		}))
		if !dragging {
			back.Style(style.Enter(style.Background(style.RGBA(0, 0, 0, 0))))
		}
		back.Modal().OverlayShortcut(0, ui.KeyEscape, func() { a.closeMobileMenu() }).OnClick(func() { a.closeMobileMenu() })
		back.Children(func() {
			panel := ui.Column().Style(style.Dynamic(func() style.Attr {
				area := safe.Get()
				x := -(1 - clamp32(a.drawerOpen.Get(), 0, 1)) * mobileDrawerWidth
				return style.Of(
					style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0),
					style.Width(mobileDrawerWidth),
					style.Background(style.Palette.Background),
					style.Shadow(style.BoxShadow{Blur: 16, Color: style.RGBA(0, 0, 0, 0.2)}),
					style.Padding(area.Top, 0, area.Bottom, 0),
					style.X(x), style.Scale(1),
					ui.Animate(a.drawerTransition()),
				)
			})).Role(ui.RoleDialog).OnClick(func() {})
			if !dragging {
				panel.Style(style.Enter(style.X(-mobileDrawerWidth)))
			}
			panel.DragAxis(style.Horizontal).OnPointer(a.drawerPointer(c))
			panel.Children(func() {
				ui.DynamicOn(a.regionKey(c), func(regionKey) {
					p := a.refreshPalette(c)
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.sidebar)).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Height(52), style.Padding(0, 16), style.Align(style.Center), style.Gap(8)).Children(func() {
							ui.Text("Melo").Style(style.FontSize(20), style.FontWeight(style.Bold), style.TextColor(p.text))
							ui.Spacer()
							closeBtn := ui.Box().Key("mobile-nav-close").Label(locales.Close()).Style(style.Width(36), style.Height(36), style.Radius(18), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.Hover(style.Background(p.hover)))
							closeBtn.OnClick(func() {
								a.closeMobileMenu()
							})
							closeBtn.Children(func() {
								ui.Icon(iconClose).Style(style.Width(18), style.Height(18), style.TextColor(p.muted))
							})
						})
						a.sidebar(c, false)
					})
				})
			})
		})
	})
}

// drawerPointer lets a finger drag the open drawer away to close it, or pull
// it back open, following the finger and settling on release as the edge
// swipe does.
func (a *app) drawerPointer(c *ui.Context) func(ui.PointerEvent) {
	var (
		dragging bool
		startX   float32
		from     float32
		lastX    float32
		lastAt   time.Time
		velocity float32 // how fast the drawer opens, per second
	)
	return func(ev ui.PointerEvent) {
		now := c.Now()
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			dragging = true
			startX, from = ev.Window.X, a.drawerOpen.Peek()
			lastX, lastAt, velocity = ev.Window.X, now, 0
			a.drawerDrag.Set(true)
		case ui.PointerMove:
			if !dragging {
				return
			}
			x := ev.Window.X
			if dt := now.Sub(lastAt).Seconds(); dt > 0 {
				inst := float32((x-lastX)/mobileDrawerWidth) / float32(dt)
				velocity = velocity*0.6 + inst*0.4
				lastX, lastAt = x, now
			}
			a.drawerOpen.Set(clamp32(from+(x-startX)/mobileDrawerWidth, 0, 1))
		case ui.PointerRelease, ui.PointerCancel:
			if !dragging {
				return
			}
			dragging = false
			progress := a.drawerOpen.Peek()
			a.drawerDrag.Set(false)
			open := progress > 0.5
			if ev.Kind == ui.PointerRelease {
				// Keep the finger's momentum as the drawer settles: a
				// quick flick opens or closes it from where it is.
				open = progress+velocity*0.15 > 0.5
			}
			if open {
				a.drawerOpen.Set(1)
			} else {
				a.closeMobileMenu()
			}
		}
	}
}
