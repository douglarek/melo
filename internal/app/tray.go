package app

import (
	_ "embed"
	"runtime"

	"github.com/egoist/mygo"

	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

const (
	trayItemShowHide   = "show-hide"
	trayItemNowPlaying = "now-playing"
	trayItemPlayPause  = "play-pause"
	trayItemPrevious   = "previous"
	trayItemNext       = "next"
	trayItemUpdate     = "update"
	trayItemQuit       = "quit"
)

// macOS tints the black-and-transparent template image to match the menu
// bar; Linux and Windows use the color image.
//
// Edit tray/tray-template.svg and tray/tray-color.svg, then regenerate the
// PNGs with the command in tray/README.md.
//
//go:embed tray/tray-template.png
var trayTemplate []byte

//go:embed tray/tray-color.png
var trayColor []byte

func (a *app) setupTray() {
	icon := trayColor
	template := false
	if runtime.GOOS == "darwin" {
		icon = trayTemplate
		template = true
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "melo",
		Icon:           icon,
		IconIsTemplate: template,
		ToolTip:        "Melo",
	})
	if err != nil {
		a.trayErr = err
		return
	}
	a.tray = tray

	refreshMenu := func() { tray.SetMenu(a.trayMenu()) }
	if runtime.GOOS == "linux" {
		// AppIndicator only exposes menus.
		refreshMenu()
	} else {
		tray.OnClick(a.toggleWindow)
		tray.OnRightClick(func() {
			refreshMenu()
			defer tray.SetMenu(nil)
			tray.PopUpMenu()
		})
	}
	// Rebuild the menu as it opens, so live state such as the track and
	// play/pause label never goes stale. Linux panels ask through
	// AboutToShow; macOS and Windows rebuild it just above before showing it.
	tray.OnMenuWillOpen(refreshMenu)
}

// trayMenu is the menu of the tray icon, built as it opens: it shows what
// plays and its state, and its update item names the version a background
// check found, when there is one. The action items keep their IDs so the
// backends can update the menu without moving them.
func (a *app) trayMenu() *mygo.Menu {
	items := []*mygo.MenuItem{
		{ID: trayItemShowHide, Label: locales.ShowHideApp(), Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleWindow() }},
		mygo.Separator(),
	}
	if cur := a.currentTrack(); cur != nil {
		items = append(items,
			&mygo.MenuItem{
				ID:       trayItemNowPlaying,
				Label:    locales.NowPlayingPrefix() + cur.Title,
				Subtitle: cur.ArtistNames(),
				Disabled: true,
			},
			mygo.Separator(),
		)
	}
	items = append(items,
		&mygo.MenuItem{ID: trayItemPlayPause, Label: a.playbackToggleLabel(), Click: func(*mygo.MenuItem, *mygo.Window) { a.togglePlayback() }},
		&mygo.MenuItem{ID: trayItemPrevious, Label: locales.Previous(), Click: func(*mygo.MenuItem, *mygo.Window) { a.playerPrev() }},
		&mygo.MenuItem{ID: trayItemNext, Label: locales.Next(), Click: func(*mygo.MenuItem, *mygo.Window) { a.playerNext() }},
		mygo.Separator(),
	)
	// A build that cannot install an update offers no check for one, as its
	// settings page hides the update section.
	if a.update.supported {
		items = append(items,
			&mygo.MenuItem{ID: trayItemUpdate, Label: a.updateMenuLabel(), Click: func(*mygo.MenuItem, *mygo.Window) { a.checkUpdates() }},
			mygo.Separator(),
		)
	}
	items = append(items, &mygo.MenuItem{ID: trayItemQuit, Label: locales.QuitApp(), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }})
	return mygo.NewMenu(items)
}

func (a *app) currentTrack() *ytmusic.Track {
	if a.pl == nil {
		return nil
	}
	return a.pl.Current()
}

// updateMenuLabel names the update item after what a background check found.
func (a *app) updateMenuLabel() string {
	if v := a.offeredUpdate(); v != "" {
		return locales.UpdateToPrefix() + v + "…"
	}
	return locales.CheckForUpdatesMenu()
}

// offeredUpdate is the version the app points at: none for a build that
// cannot install one. Such a build says nothing about updates anywhere — the
// sidebar, the menus and the tray included.
func (a *app) offeredUpdate() string {
	if !a.update.supported {
		return ""
	}
	return a.settings.UpdateAvailable
}

// refreshTray points the tooltip at a version a background check found. The
// menu is built again each time it opens. It runs on the main thread.
func (a *app) refreshTray() {
	if a.tray == nil {
		return
	}
	tip := "Melo"
	if v := a.offeredUpdate(); v != "" {
		tip = "Melo " + v + locales.IsAvailableSuffix()
	}
	a.tray.SetToolTip(tip)
}

func (a *app) toggleWindow() {
	if a.win == nil || a.win.IsDestroyed() {
		return
	}
	if a.win.IsVisible() && !a.win.IsMinimized() {
		a.win.Hide()
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
}

func (a *app) togglePlayback() {
	if a.pl != nil {
		a.pl.TogglePlay()
		a.touch()
	}
}

func (a *app) playerNext() {
	if a.pl != nil {
		a.pl.Next()
		a.touch()
	}
}

func (a *app) playerPrev() {
	if a.pl != nil {
		a.pl.Prev()
		a.touch()
	}
}
