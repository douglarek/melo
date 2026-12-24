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
	m3SegmentedGroup(p, []m3SegmentOption{
		{
			key:    "update-channel-" + updateChannelStable,
			label:  locales.UpdateChannelStable(),
			active: channel == updateChannelStable,
			onTap:  func() { a.setUpdateChannel(updateChannelStable) },
		},
		{
			key:    "update-channel-" + updateChannelCanary,
			label:  locales.UpdateChannelCanary(),
			active: channel == updateChannelCanary,
			onTap:  func() { a.setUpdateChannel(updateChannelCanary) },
		},
	})
	ui.Text(locales.UpdateChannelHint()).Style(s.FontSize(12), s.TextColor(p.muted), s.LineHeight(1.4))

	ui.Text(a.androidUpdateStatusLine()).Style(s.FontSize(12), s.TextColor(p.muted), s.LineHeight(1.5))
	if a.androidCheck.downloading {
		ui.Text(fmt.Sprintf("%d%%", a.androidCheck.progress)).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(p.accent))
	}
	if a.androidCheck.installStatus != "" {
		ui.Text(a.androidCheck.installStatus).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(p.accent))
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		if !a.androidCheck.checking && !a.androidCheck.downloading {
			settingsActionButton(p, "android-check-updates", locales.CheckForUpdates(), func() {
				a.checkAndroidUpdate()
			})
		}
		if update := a.androidCheck.available; update != nil && !a.androidCheck.downloading {
			if appcontrol.Available() {
				settingsActionButton(p, "android-install-update", locales.InstallNow(), func() {
					a.installAndroidUpdate()
				})
				if a.androidCheck.err != "" {
					settingsActionButton(p, "android-download-update", locales.DownloadUpdate(), func() {
						c.OpenURL(update.DownloadURL)
						a.androidCheck.opened = true
						a.touch()
					})
				}
			} else {
				settingsActionButton(p, "android-download-update", locales.DownloadUpdate(), func() {
					c.OpenURL(update.DownloadURL)
					a.androidCheck.opened = true
					a.touch()
				})
			}
		}
	})

	if a.androidCheck.available != nil && a.androidCheck.opened {
		ui.Text(locales.UpdateDownloadOpened()).Style(s.FontSize(12), s.TextColor(p.muted))
	}
}

// settingsActionButton is a Material 3 tonal pill button of the settings page.
func settingsActionButton(p palette, key, label string, onClick func()) ui.Element {
	btn := ui.Row().Key(key).Style(s.Height(m3ButtonHeight), s.Radius(m3ButtonHeight/2), s.Background(p.secondaryContainer), s.Padding(0, 20), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.92)))
	btn.OnClick(onClick)
	btn.Children(func() {
		ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(p.onSecondaryContainer))
	})
	return btn
}
