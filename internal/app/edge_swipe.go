package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/appcontrol"
)

// setupAndroidHooks wires Android lifecycle, connectivity, predictive Back,
// and launcher shortcuts. The left edge is intentionally left to Android's
// system Back gesture without intercepting it for the drawer.
func (a *app) setupAndroidHooks() {
	if !appcontrol.Available() {
		return
	}
	mygo.App.OnDidBecomeActive(func() {
		a.post(func() {
			a.appInactive = false
			a.syncPredictiveBack()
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
			a.post(a.syncPredictiveBack)
		})
	}
	a.post(a.syncPredictiveBack)
}

func (a *app) syncPredictiveBack() {
	if !appcontrol.Available() {
		return
	}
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
