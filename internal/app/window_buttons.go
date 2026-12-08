package app

import (
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

// ownWindowButtons reports whether the app draws the window's buttons itself.
// GTK takes the button layout and the icon theme from the desktop's settings
// portal, and one that names neither, as COSMIC's does, leaves the buttons
// from another theme: different weights, different colours, sometimes close
// alone. Drawing them here keeps the three alike.
func ownWindowButtons() bool {
	return runtime.GOOS == "linux"
}

// windowButtons are minimize, maximize or restore, and close at the end of
// the header, drawn from one set of icons so the three weigh the same.
func (a *app) windowButtons() {
	p := a.pal
	button := func(key, label string, icon *ui.SVG, click func()) {
		b := ui.Box().Key(key).Label(label).Tooltip(label).
			Style(style.Width(30), style.Height(30), style.Radius(15),
				style.Align(style.Center), style.Justify(style.Center),
				style.Cursor(style.CursorPointer),
				style.Hover(style.Background(p.hover)))
		b.OnClick(click)
		b.Children(func() {
			ui.Icon(icon).Style(style.Width(15), style.Height(15), style.TextColor(p.text))
		})
	}

	ui.Row().Key("window-buttons").Style(style.Gap(2)).Children(func() {
		button("window-minimize", locales.Minimize(), iconWindowMinimize, func() {
			if a.win != nil {
				a.win.Minimize()
			}
		})
		if a.win != nil && a.win.IsMaximized() {
			button("window-restore", locales.RestoreWindow(), iconWindowRestore, func() {
				if a.win != nil {
					a.win.Unmaximize()
				}
				a.touch()
			})
		} else {
			button("window-maximize", locales.Maximize(), iconWindowMaximize, func() {
				if a.win != nil {
					a.win.Maximize()
				}
				a.touch()
			})
		}
		button("window-close", locales.CloseWindow(), iconWindowClose, func() {
			if a.win != nil {
				a.win.Close()
			}
		})
	})
}
