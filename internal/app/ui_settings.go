package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

func (a *app) settingsModalView() {
	p := a.pal
	c := ui.Current()
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.settingsModalOpen = false
		a.touch()
	})
	dialogWidth := func() float32 {
		if a.narrow(c) {
			return max(float32(280), c.Size().Get().Width-32)
		}
		return 460
	}

	backdrop := ui.Box().Key("settings-backdrop").Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(0, 0, 0, 0.65)), s.Align(s.Center), s.Justify(s.Center))
	backdrop.OnClick(func() {
		a.settingsModalOpen = false
		a.touch()
	})

	backdrop.Children(func() {
		dialog := ui.Column().Key("settings-dialog").Style(s.Width(dialogWidth), s.MaxHeight(s.Percent(94)), s.Radius(16), s.Background(p.sidebar), s.BorderWidth(1), s.BorderColor(p.hairline), s.Padding(20), s.Gap(18), s.Shadow(s.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -8, Color: s.RGBA(0, 0, 0, 0.5)}))
		dialog.OnClick(func() {
			// Prevent event propagation to backdrop
		})

		dialog.Children(func() {
			// Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(locales.Settings()).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(p.text))
				ui.Spacer()
				closeBtn := ui.Box().Key("set-close").Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
				closeBtn.OnClick(func() {
					a.settingsModalOpen = false
					a.touch()
				})
				closeBtn.Children(func() {
					ui.Icon(iconClose).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
				})
			})

			// The sections scroll when they do not fit the window, as at
			// the smallest window size.
			ui.ScrollView().Key("settings-scroll").Style(s.Width(s.Fill), s.Grow(1)).TrackScroll(a.settingsScroll).Children(func() {
				// The right inset keeps the scroll bar clear of the sections.
				ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(0, 10, 0, 0)).Children(func() {
					// 0. Account Info Section
					if a.profile != nil {
						ui.Column().Style(s.Width(s.Fill), s.Background(p.card), s.Radius(12), s.Padding(16), s.Gap(10)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
								if a.profile.Avatar != "" {
									a.coverImage(a.profile.Avatar, 44, 22)
								} else {
									ui.Box().Style(s.Width(44), s.Height(44), s.Radius(22), s.Background(p.sidebar), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
										ui.Icon(iconUser).Style(s.Width(22), s.Height(22), s.TextColor(p.accent))
									})
								}
								ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
									ui.Text(a.profile.Name).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(p.text))
									if a.profile.Handle != "" {
										ui.Text(a.profile.Handle).Style(s.FontSize(12), s.TextColor(p.muted))
									}
								})
								signOutBtn := ui.Row().Key("set-sign-out").Style(s.Height(30), s.Radius(15), s.Background(p.sidebar), s.Padding(0, 14), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.press)))
								signOutBtn.OnClick(func() {
									a.signOut()
								})
								signOutBtn.Children(func() {
									ui.Text(locales.SignOut()).Style(s.FontSize(12), s.TextColor(p.accent))
								})
							})
						})
					} else {
						ui.Column().Style(s.Width(s.Fill), s.Background(p.card), s.Radius(12), s.Padding(16), s.Gap(10)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
									ui.Text(locales.GoogleAccount()).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(p.text))
									ui.Text(locales.SignInHint()).Style(s.FontSize(12), s.TextColor(p.muted))
								})
								loginBtn := ui.Row().Key("set-login-btn").Style(s.Height(32), s.Radius(16), s.Background(p.accent), s.Padding(0, 16), s.Align(s.Center), s.Cursor(s.CursorPointer))
								loginBtn.OnClick(func() {
									a.settingsModalOpen = false
									a.openLogin()
								})
								loginBtn.Children(func() {
									ui.Text(locales.SignInButton()).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(p.onAccent))
								})
							})
						})
					}

					// 1. Appearance / Theme
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.Text(locales.Appearance()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))

						themes := []struct {
							key   string
							label string
						}{
							{"system", locales.LanguageSystem()},
							{"dark", locales.Dark()},
							{"light", locales.Light()},
						}

						ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							for _, item := range themes {
								t := item
								active := a.settings.Appearance == t.key
								bg := p.card
								txtCol := p.muted
								weight := s.Regular
								if active {
									bg = p.accent
									txtCol = p.onAccent
									weight = s.Bold
								}

								btn := ui.Box().Key("theme-"+t.key).Style(s.Grow(1), s.Height(36), s.Radius(8), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
								btn.OnClick(func() {
									a.settings.Appearance = t.key
									a.settings.applyAppearance()
									a.settings.save()
									a.touch()
								})
								btn.Children(func() {
									ui.Text(t.label).Style(s.FontSize(13), s.FontWeight(weight), s.TextColor(txtCol))
								})
							}
						})
					})

					// 2. Language
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.Text(locales.Language()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))

						// Each language is named in itself, as a language menu does.
						languages := []struct {
							tag   string
							label string
						}{
							{"", locales.LanguageSystem()},
							{"zh-Hans", "简体中文"},
							{"en", "English"},
						}

						ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							for _, language := range languages {
								language := language
								active := a.settings.Language == language.tag
								bg := p.card
								txtCol := p.muted
								weight := s.Regular
								if active {
									bg = p.accent
									txtCol = p.onAccent
									weight = s.Bold
								}

								btn := ui.Box().Key("language-"+language.tag).Style(s.Grow(1), s.Height(36), s.Radius(8), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
								btn.OnClick(func() {
									a.setLanguage(language.tag)
									a.touch()
								})
								btn.Children(func() {
									ui.Text(language.label).Style(s.FontSize(13), s.FontWeight(weight), s.TextColor(txtCol))
								})
							}
						})
					})

					// 3. Audio quality
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text(locales.AudioQuality()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))
						ui.Text(locales.AudioQualityHint()).Style(s.FontSize(12), s.TextColor(p.muted))
					})

					// 4. Cache
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Text(locales.Cache()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))
							ui.Spacer()
							ui.Text(locales.CacheInUsePrefix()+formatBytes(a.pl.Cache.Size())).Style(s.FontSize(11), s.TextColor(p.muted))
						})
						ui.Text(locales.CacheHint()).Style(s.FontSize(12), s.TextColor(p.muted))

						cacheOptions := []struct {
							mb    int64
							label string
						}{
							{0, locales.Off()},
							{1024, "1G"},
							{2048, "2G"},
							{4096, "4G"},
							{-1, locales.Unlimited()},
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							for _, opt := range cacheOptions {
								opt := opt
								active := a.settings.CacheMB == opt.mb
								bg := p.card
								txtCol := p.muted
								weight := s.Regular
								if active {
									bg = p.accent
									txtCol = p.onAccent
									weight = s.Bold
								}
								btn := ui.Box().Key("cache-"+opt.label).Style(s.Grow(1), s.Height(32), s.Radius(8), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
								btn.OnClick(func() {
									a.settings.CacheMB = opt.mb
									a.settings.save()
									a.applyCacheLimit()
									a.touch()
								})
								btn.Children(func() {
									ui.Text(opt.label).Style(s.FontSize(12), s.FontWeight(weight), s.TextColor(txtCol))
								})
							}
						})

						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Text(locales.CacheLimitHint()).Style(s.FontSize(11), s.TextColor(p.muted))
							ui.Spacer()
							clearBtn := ui.Row().Key("clear-cache-btn").Style(s.Height(30), s.Radius(15), s.Background(p.card), s.Padding(0, 12), s.Align(s.Center), s.Cursor(s.CursorPointer))
							clearBtn.OnClick(func() {
								if a.pl != nil && a.pl.Cache != nil {
									keep := ""
									if cur := a.pl.Current(); cur != nil {
										keep = cur.ID
									}
									a.pl.Cache.ClearExcept(keep)
								}
								if a.art != nil {
									a.art.Clear()
								}
								a.releaseMemoryNow()
								a.touch()
							})
							clearBtn.Children(func() {
								ui.Text(locales.ClearCache()).Style(s.FontSize(12), s.TextColor(p.text))
							})
						})
					})

					// 5. Close behavior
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
								opt := opt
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

					// 6. Track notifications
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						ui.Text(locales.SongNotifications()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))
						if a.update.android {
							ui.Text(locales.AndroidMediaNotificationHint()).Style(s.FontSize(11), s.TextColor(p.muted))
							return
						}
						ui.Checkbox(a.trackNotifSig, locales.NotificationsToggle()).OnChange(func() {
							a.settings.TrackNotifications = a.trackNotifSig.Peek()
							a.settings.save()
							a.touch()
						})
						ui.Text(locales.NotificationsHint()).Style(s.FontSize(11), s.TextColor(p.muted))
					})

					// 7. Software updates: none for a development build,
					// which cannot install one, and whose reader builds it.
					if !a.update.dev {
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
								ui.Text(locales.SoftwareUpdate()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))
								ui.Spacer()
								ui.Text(a.versionLabel()).Style(s.FontSize(11), s.TextColor(p.muted))
							})

							if a.update.supported {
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
							} else if a.update.android {
								// Android owns the APK: Melo checks its
								// releases and lets the browser update it.
								a.androidUpdateBody(c, p)
							} else {
								// 装成了自己替换不了的样子，无论是包管理器
								// 装的、只读的位置，还是构建时没带更新配置：
								// 只说这一点，没有手动检查。
								ui.Text(locales.UpdatesUnavailableHint()).Style(s.FontSize(11), s.TextColor(p.muted))
							}
						})
					}

					// 8. About
					ui.Column().Style(s.Width(s.Fill), s.Background(p.card), s.Radius(10), s.Padding(12), s.Gap(4)).Children(func() {
						ui.Text("Melo").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(p.text))
						ui.Text(a.versionLabel()+locales.ThirdPartyClientSuffix()).Style(s.FontSize(11), s.TextColor(p.muted))
					})
				})
			})
		})
	})
}
