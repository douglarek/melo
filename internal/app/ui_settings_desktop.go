//go:build !android && !androidtest

package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

// settingsPlatformSections is the desktop's part of the settings dialog:
// window-close behavior, track notifications, and MyGo's update window.
func (a *app) settingsPlatformSections(_ *ui.Context, p palette) {
	// 4. Close behavior
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Text(locales.WhenTheWindowCloses()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))
		ui.Text(locales.CloseToTrayHint()).Style(s.FontSize(12), s.TextColor(p.muted))

		options := []struct {
			key   string
			label string
			tray  bool
		}{
			{"exit", locales.QuitTheApp(), false},
			{"tray", locales.KeepInTheMenuBar(), true},
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			for _, opt := range options {
				active := a.settings.CloseToTray == opt.tray
				bg := p.card
				txtCol := p.muted
				weight := s.Regular
				if active {
					bg = p.accent
					txtCol = p.onAccent
					weight = s.Bold
				}
				btn := ui.Box().Key("close-"+opt.key).Style(s.Grow(1), s.Height(36), s.Radius(8), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
				btn.OnClick(func() {
					a.settings.CloseToTray = opt.tray
					a.settings.save()
					a.touch()
				})
				btn.Children(func() {
					ui.Text(opt.label).Style(s.FontSize(13), s.FontWeight(weight), s.TextColor(txtCol))
				})
			}
		})
		if a.settings.CloseToTray && a.trayErr != nil {
			ui.Text(locales.TrayUnavailableHint()).Style(s.FontSize(11), s.TextColor(p.muted))
		}
	})

	// 5. Track notifications
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(locales.SongNotifications()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))
		ui.Checkbox(a.trackNotifSig, locales.NotificationsToggle()).OnChange(func() {
			a.settings.TrackNotifications = a.trackNotifSig.Peek()
			a.settings.save()
			a.touch()
		})
		ui.Text(locales.NotificationsHint()).Style(s.FontSize(11), s.TextColor(p.muted))
	})

	// 6. Software updates: none for a development build, which cannot
	// install one, and whose reader builds it.
	if a.update.dev {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(locales.SoftwareUpdate()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))
		if a.update.supported {
			a.settingsUpdateChecks(p)
			return
		}
		// 装成了自己替换不了的样子，无论是包管理器装的、只读的位置，
		// 还是构建时没带更新配置：只说这一点，没有手动检查。
		ui.Text(locales.UpdatesUnavailableHint()).Style(s.FontSize(11), s.TextColor(p.muted))
	})
}
