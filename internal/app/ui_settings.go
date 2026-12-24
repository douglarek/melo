package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

func (a *app) settingsModalView() {
	c := ui.Current()
	narrow := a.narrow(c)
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.settingsModalOpen = false
		a.touch()
	})

	renderBody := func(p palette) {
		// Header
		gap := float32(8)
		if narrow {
			gap = 2
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(gap)).Children(func() {
			if narrow {
				// Align the visible chevron stroke (~16.5dp inside the 40dp box)
				// flush with the 16dp left edge of the cards below.
				backBtn := ui.Box().Key("set-close").Label(locales.Back()).Style(
					s.Width(40), s.Height(40), s.Radius(20), s.Margin(0, 0, 0, -16),
					s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)),
				)
				backBtn.OnClick(func() {
					a.settingsModalOpen = false
					a.touch()
				})
				backBtn.Children(func() {
					ui.Icon(iconBack).Style(s.Width(22), s.Height(22), s.TextColor(p.text))
				})
			}
			ui.Text(locales.Settings()).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(p.text))
			if !narrow {
				ui.Spacer()
				closeBtn := ui.Box().Key("set-close").Style(s.Width(36), s.Height(36), s.Radius(18), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
				closeBtn.OnClick(func() {
					a.settingsModalOpen = false
					a.touch()
				})
				closeBtn.Children(func() {
					ui.Icon(iconClose).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
				})
			}
		})
	}

	if narrow {
		page := ui.Column().Key("settings-backdrop").Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Width(s.Fill), s.Height(s.Fill),
			liveBackground(c, func(p palette) s.Color { return p.sidebar }),
			s.Padding(4, 16, 16, 16),
			s.Gap(12),
			ui.Animate(&ui.Transition{Animation: npStateSpring, Pose: true, Opacity: true}),
			s.Enter(s.Y(36), s.Opacity(0)),
			s.Exit(s.Y(36), s.Opacity(0)),
		)
		page.Children(func() {
			ui.Column().Key("settings-dialog").Style(s.Width(s.Fill), s.Grow(1), s.Gap(14)).Children(func() {
				ui.DynamicOn(a.regionKey(c), func(regionKey) {
					p := a.refreshPalette(c)
					renderBody(p)
					a.settingsScrollBody(c, p)
				})
			})
		})
		return
	}

	backdrop := ui.Box().Key("settings-backdrop").Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(0, 0, 0, 0.65)), s.Align(s.Center), s.Justify(s.Center))
	backdrop.OnClick(func() {
		a.settingsModalOpen = false
		a.touch()
	})

	backdrop.Children(func() {
		dialog := ui.Column().Key("settings-dialog").Style(s.Width(460), s.MaxHeight(s.Percent(94)), s.Radius(m3RadiusDialog), liveBackground(c, func(p palette) s.Color { return p.surfaceHigh }), s.Padding(24), s.Gap(18), s.Shadow(s.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -8, Color: s.RGBA(0, 0, 0, 0.5)}))
		dialog.OnClick(func() {
			// Prevent event propagation to backdrop
		})

		dialog.Children(func() {
			ui.DynamicOn(a.regionKey(c), func(regionKey) {
				p := a.refreshPalette(c)
				renderBody(p)
				a.settingsScrollBody(c, p)
			})
		})
	})
}

func (a *app) settingsScrollBody(c *ui.Context, p palette) {

	// The sections scroll when they do not fit the window, as at
	// the smallest window size.
	a.scrollView().Key("settings-scroll").Style(s.Width(s.Fill), s.Grow(1)).TrackScroll(a.settingsScroll).Children(func() {
		// On desktop, the right inset keeps the scroll bar clear of the sections.
		rightPad := float32(10)
		if a.narrow(c) {
			rightPad = 0
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(0, rightPad, 0, 0)).Children(func() {
			// 0. Account Info Section
			if a.profile != nil {
				ui.Column().Style(s.Width(s.Fill), s.Background(p.card), s.Radius(m3RadiusCard), s.Padding(16), s.Gap(10)).Children(func() {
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
						signOutBtn := ui.Row().Key("set-sign-out").Style(s.Height(m3ButtonHeight), s.Radius(m3ButtonHeight/2), s.Background(p.surfaceHigh), s.BorderWidth(1), s.BorderColor(p.outlineVariant), s.Padding(0, 18), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.press)))
						signOutBtn.OnClick(func() {
							a.signOut()
						})
						signOutBtn.Children(func() {
							ui.Text(locales.SignOut()).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(p.accent))
						})
					})
				})
			} else {
				ui.Column().Style(s.Width(s.Fill), s.Background(p.card), s.Radius(m3RadiusCard), s.Padding(16), s.Gap(10)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
							ui.Text(locales.GoogleAccount()).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(p.text))
							ui.Text(locales.SignInHint()).Style(s.FontSize(12), s.TextColor(p.muted))
						})
						loginBtn := ui.Row().Key("set-login-btn").Style(s.Height(m3ButtonHeight), s.Radius(m3ButtonHeight/2), s.Background(p.accent), s.Padding(0, 20), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.92)))
						loginBtn.OnClick(func() {
							a.settingsModalOpen = false
							a.openLogin()
						})
						loginBtn.Children(func() {
							ui.Text(locales.SignInButton()).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(p.onAccent))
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

				opts := make([]m3SegmentOption, len(themes))
				for i, item := range themes {
					t := item
					opts[i] = m3SegmentOption{
						key:    "theme-" + t.key,
						label:  t.label,
						active: a.settings.Appearance == t.key,
						onTap: func() {
							a.settings.Appearance = t.key
							a.settings.applyAppearance()
							a.settings.save()
							a.touch()
						},
					}
				}
				m3SegmentedGroup(p, opts)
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

				opts := make([]m3SegmentOption, len(languages))
				for i, language := range languages {
					lang := language
					opts[i] = m3SegmentOption{
						key:    "language-" + lang.tag,
						label:  lang.label,
						active: a.settings.Language == lang.tag,
						onTap: func() {
							a.setLanguage(lang.tag)
							a.touch()
						},
					}
				}
				m3SegmentedGroup(p, opts)
			})

			// 3. Cache
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(locales.Cache()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))
					ui.Spacer()
					ui.Text(locales.CacheInUsePrefix()+formatBytes(a.pl.Cache.Size())).Style(s.FontSize(12), s.TextColor(p.muted))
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
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
					for _, opt := range cacheOptions {
						o := opt
						active := a.settings.CacheMB == o.mb
						bg := s.Transparent
						fg := p.text
						borderW := float32(1)
						if active {
							bg = p.secondaryContainer
							fg = p.onSecondaryContainer
							borderW = 0
						}
						chip := ui.Row().Key("cache-"+o.label).Label(o.label).Style(
							s.Height(36), s.Radius(m3RadiusChip),
							s.Background(bg),
							s.BorderWidth(borderW), s.BorderColor(p.outline),
							s.Padding(0, 14), s.Align(s.Center), s.Gap(6),
							s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)),
						)
						chip.OnClick(func() {
							a.settings.CacheMB = o.mb
							a.settings.save()
							a.applyCacheLimit()
							a.touch()
						})
						chip.Children(func() {
							if active {
								ui.Icon(iconCheck).Style(s.Width(18), s.Height(18), s.TextColor(fg), s.NoShrink(true))
							}
							ui.Text(o.label).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(fg), s.SingleLine(true))
						})
					}
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(locales.CacheLimitHint()).Style(s.FontSize(12), s.TextColor(p.muted))
					ui.Spacer()
					clearBtn := ui.Row().Key("clear-cache-btn").Style(s.Height(m3ButtonHeight), s.Radius(m3ButtonHeight/2), s.BorderWidth(1), s.BorderColor(p.outlineVariant), s.Padding(0, 16), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
					clearBtn.OnClick(func() {
						a.cancelCacheQueue()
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
						ui.Text(locales.ClearCache()).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(p.text))
					})
				})
			})

			a.settingsPlatformSections(c, p)

			// 7. About
			ui.Column().Style(s.Width(s.Fill), s.Background(p.card), s.Radius(m3RadiusCard), s.Padding(16), s.Gap(4)).Children(func() {
				ui.Text("Melo").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.text))
				ui.Text(a.versionLabel()+locales.ThirdPartyClientSuffix()).Style(s.FontSize(12), s.TextColor(p.muted))
			})
		})
	})
}
