//go:build android || androidtest

package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/appcontrol"
)

// androidUpdateBody is the software update block of an Android build: MyGo
// cannot replace its APK, so Melo checks the releases of its repository and
// opens the APK download in the browser.
func (a *app) androidUpdateBody(c *ui.Context, p palette) {
	channel := a.updateChannel()

	ui.Text(locales.UpdateChannel()).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(p.text))
	ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		for _, option := range []struct {
			id    string
			label string
		}{
			{updateChannelStable, locales.UpdateChannelStable()},
			{updateChannelCanary, locales.UpdateChannelCanary()},
		} {
			active := option.id == channel
			bg := p.card
			txt := p.muted
			weight := s.Regular
			if active {
				bg = p.accent
				txt = p.onAccent
				weight = s.Bold
			}
			btn := ui.Box().Key("update-channel-"+option.id).Style(s.Grow(1), s.Height(34), s.Radius(8), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
			btn.OnClick(func() {
				a.setUpdateChannel(option.id)
			})
			btn.Children(func() {
				ui.Text(option.label).Style(s.FontSize(13), s.FontWeight(weight), s.TextColor(txt))
			})
		}
	})
	ui.Text(locales.UpdateChannelHint()).Style(s.FontSize(11), s.TextColor(p.muted))

	ui.Text(a.androidUpdateStatusLine()).Style(s.FontSize(11), s.TextColor(p.muted))
	if update := a.androidCheck.available; update != nil && update.Notes != "" {
		ui.Text(update.Notes).Style(s.FontSize(11), s.TextColor(p.muted), s.MaxLines(4), s.LineHeight(1.4))
	}
	if a.androidCheck.downloading {
		ui.Text(fmt.Sprintf("%d%%", a.androidCheck.progress)).Style(s.FontSize(11), s.TextColor(p.accent))
	}
	if a.androidCheck.installStatus != "" {
		ui.Text(a.androidCheck.installStatus).Style(s.FontSize(11), s.TextColor(p.accent))
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		if !a.androidCheck.checking && !a.androidCheck.downloading {
			settingsActionButton(p, "android-check-updates", locales.CheckForUpdates(), func() {
				a.checkAndroidUpdate()
			})
		}
		if update := a.androidCheck.available; update != nil && !a.androidCheck.downloading {
			settingsActionButton(p, "android-download-update", locales.DownloadUpdate(), func() {
				c.OpenURL(update.DownloadURL)
				a.androidCheck.opened = true
				a.touch()
			})
			if appcontrol.Available() {
				label := locales.InstallInApp()
				if a.androidCheck.downloaded && a.androidCheck.apkVersion == update.Version {
					label = locales.InstallNow()
				}
				settingsActionButton(p, "android-install-update", label, func() {
					a.installAndroidUpdate()
				})
			}
		}
	})

	if a.androidCheck.available != nil {
		switch {
		case a.androidCheck.opened:
			ui.Text(locales.UpdateDownloadOpened()).Style(s.FontSize(11), s.TextColor(p.muted))
		case !a.androidCheck.downloaded && a.androidCheck.err == "":
			ui.Text(locales.UpdateDownloadHint()).Style(s.FontSize(11), s.TextColor(p.muted))
		}
	}
}

// settingsActionButton is a pill button of the settings page.
func settingsActionButton(p palette, key, label string, onClick func()) ui.Element {
	btn := ui.Row().Key(key).Style(s.Height(30), s.Radius(15), s.Background(p.card), s.Padding(0, 14), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
	btn.OnClick(onClick)
	btn.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(p.accent))
	})
	return btn
}
