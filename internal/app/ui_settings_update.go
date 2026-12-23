package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

// settingsUpdateChecks is the part of the update settings a build with
// MyGo's updater shows: automatic checks and a manual check with its status.
func (a *app) settingsUpdateChecks(p palette) {
	ui.Checkbox(a.checkUpdatesSig, locales.AutoChecksToggle()).OnChange(func() {
		a.setUpdateChecks(a.checkUpdatesSig.Peek())
		a.touch()
	})
	ui.Text(locales.AutoChecksHint()).Style(s.FontSize(11), s.TextColor(p.muted))

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(a.updateStatusLine()).Style(s.FontSize(11), s.TextColor(p.muted))
		ui.Spacer()
		checkBtn := ui.Row().Key("check-updates").Style(s.Height(30), s.Radius(15), s.Background(p.card), s.Padding(0, 14), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
		checkBtn.OnClick(func() {
			a.checkUpdates()
		})
		checkBtn.Children(func() {
			ui.Text(locales.CheckForUpdates()).Style(s.FontSize(12), s.TextColor(p.accent))
		})
	})
}
