//go:build android || androidtest

package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

// settingsPlatformSections is the Android part of the settings dialog.
// Android has no desktop window-close behavior and its own media notification
// follows playback, so neither desktop section belongs here.
func (a *app) settingsPlatformSections(c *ui.Context, p palette) {
	if a.update.dev {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(locales.SoftwareUpdate()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))
		if a.update.supported {
			a.settingsUpdateChecks(p)
			return
		}
		// Android owns the APK: Melo checks its releases and lets the browser
		// update it.
		a.androidUpdateBody(c, p)
	})
}
