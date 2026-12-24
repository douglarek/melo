package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/appcontrol"
)

// setupEdgeSwipe connects Android's left-edge drawer gesture. The native side
// only reports the gesture; this keeps its reach to the phone shell and off
// while another screen owns the edge (Now Playing, a dialog, or the drawer).
func (a *app) setupEdgeSwipe() {
	if !appcontrol.Available() {
		return
	}
	appcontrol.OnDrawerDrag(func(progress float32) {
		// Every move of the finger: quiet, so only the drawer's styles
		// follow it rather than a rebuild of the page under it.
		a.postQuiet(func() { a.dragMobileDrawer(progress) })
	})
	appcontrol.OnDrawerOpen(func() {
		a.postQuiet(func() {
			if a.mobileMenuShown == nil {
				return
			}
			if a.edgeSwipeAllowed() {
				a.mobileMenuShown.Set(true)
			} else {
				a.settleMobileDrawerClosed()
			}
		})
	})
	appcontrol.OnDrawerClose(func() {
		a.postQuiet(func() { a.settleMobileDrawerClosed() })
	})
	if a.win != nil {
		a.win.OnResize(func() { a.post(a.syncEdgeSwipe) })
	}
	mygo.App.OnDidBecomeActive(func() {
		a.post(func() {
			a.appInactive = false
			a.syncEdgeSwipeForce()
			a.handleLaunchShortcut()
		})
	})
	mygo.App.OnDidResignActive(func() {
		a.postQuiet(func() {
			a.appInactive = true
		})
	})
	appcontrol.OnNetwork(func(online bool) {
		a.post(func() {
			if a.offline != nil {
				a.offline.Set(!online)
			}
			if !online {
				if a.pl != nil && (a.pl.Playing() || a.pl.Loading()) {
					a.resumeOnOnline = true
				}
				return
			}
			if a.resumeOnOnline && a.pl != nil && !a.pl.Playing() {
				a.resumeOnOnline = false
				a.pl.Play()
			}
		})
	})
	appcontrol.OnBack(func() {
		a.post(func() {
			a.goBack(nil)
		})
	})
	_ = appcontrol.SetShortcuts([]appcontrol.Shortcut{
		{ID: "liked", Label: locales.LikedMusic()},
		{ID: "charts", Label: locales.Charts()},
		{ID: "library", Label: locales.Library()},
	})
	a.post(a.handleLaunchShortcut)
	if a.mobileMenuShown != nil {
		// The drawer closes itself for a tap outside, a drag or back, so
		// watch its signal rather than only its buttons.
		ui.Watch(a.mobileMenuShown.Get, func(open bool, _ bool) {
			a.post(a.syncEdgeSwipe)
		})
	}
	a.post(a.syncEdgeSwipeForce)
}

func (a *app) syncEdgeSwipe() { a.applyEdgeSwipe(false) }

func (a *app) syncEdgeSwipeForce() { a.applyEdgeSwipe(true) }

func (a *app) applyEdgeSwipe(force bool) {
	if !appcontrol.Available() || a.win == nil || a.mobileMenuShown == nil {
		return
	}
	enabled := a.edgeSwipeAllowed()
	if !force && enabled == a.edgeSwipeOn {
		return
	}
	if err := appcontrol.SetEdgeSwipe(enabled, mobileDrawerWidth); err != nil {
		return
	}
	a.edgeSwipeOn = enabled
	// Keep Android predictive Back registered whenever an in-app layer or
	// history entry can consume Back.
	canGoBack := a.playlistPickerOpen || a.nowPlayingOpen || a.settingsModalOpen ||
		a.accountModalOpen || (a.mobileMenuShown != nil && a.mobileMenuShown.Peek()) || len(a.history) > 0
	_ = appcontrol.SetPredictiveBack(canGoBack)
}

func (a *app) handleLaunchShortcut() {
	switch appcontrol.ConsumeLaunchRoute() {
	case "liked":
		a.open(route{page: pageLiked})
		a.touch()
	case "charts":
		a.open(route{page: pageCharts})
		a.touch()
	case "library":
		a.open(route{page: pageLibrary})
		a.touch()
	}
}

func (a *app) edgeSwipeAllowed() bool {
	if a.win == nil || a.mobileMenuShown == nil {
		return false
	}
	width, _ := a.win.Size()
	return a.edgeSwipeAllowedAt(width)
}

// edgeSwipeAllowedAt separates the decision from the window for tests: the
// gesture belongs to the phone shell, not a dialog, Now Playing, or the open
// drawer itself.
func (a *app) edgeSwipeAllowedAt(width int) bool {
	if width >= int(mobileBreakpoint) {
		return false
	}
	if a.nowPlayingOpen || a.settingsModalOpen || a.accountModalOpen {
		return false
	}
	return a.mobileMenuShown == nil || !a.mobileMenuShown.Peek()
}
