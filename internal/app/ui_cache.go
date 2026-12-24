package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

// cacheBadgeWidth is the room every song row gives its cache state, empty or
// not. Keeping the slot makes the rows' like buttons and durations line up
// however some of their cache marks do.
const cacheBadgeWidth = 36

// cacheBadge shows what the cache is doing with a song: a check once its
// audio is fully on disk, a spinner while it downloads, and a wait label
// while it waits its turn. A song the cache has never touched shows nothing,
// but still holds the slot its column takes.
func (a *app) cacheBadge(id string, ink style.Color) {
	slot := ui.Box().Style(style.Width(cacheBadgeWidth), style.Height(20), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true))
	slot.Children(func() {
		ui.DynamicOn(func() cacheState {
			return a.cacheBadgeStateOf(id, a.cacheSig.Get())
		}, func(st cacheState) {
			switch st {
			case cacheCached:
				badge := ui.Icon(iconCached).Label(locales.Cached()).Style(style.Width(15), style.Height(15), style.TextColor(ink), style.NoShrink(true))
				badge.Tooltip(locales.Cached())
			case cacheCaching:
				spinner := ui.Spinner().Label(locales.Caching()).Style(style.Width(14), style.Height(14), style.TextColor(ink), style.NoShrink(true))
				spinner.Tooltip(locales.Caching())
			case cacheWaiting:
				ui.Text(locales.CacheWaiting()).Style(style.FontSize(11), style.TextColor(ink), style.NoShrink(true))
			}
		})
	})
}

// cacheResumeView asks whether to continue the cache queue a previous run
// left. It sits above the window like the settings modal.
func (a *app) cacheResumeView() {
	p := a.pal
	ui.Shortcut(0, ui.KeyEscape, func() { a.declineCacheResume() })

	a.cacheMu.Lock()
	pending := len(a.cacheWait)
	a.cacheMu.Unlock()

	backdrop := ui.Box().Key("cache-resume-backdrop").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(0, 0, 0, 0.65)), style.Align(style.Center), style.Justify(style.Center))
	backdrop.OnClick(func() {})
	backdrop.Children(func() {
		dialog := ui.Column().Key("cache-resume-dialog").Style(style.Width(360), style.MaxWidth(style.Percent(92)), style.Background(p.surfaceHigh), style.Radius(m3RadiusDialog), style.Padding(24), style.Gap(16), style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -8, Color: style.RGBA(0, 0, 0, 0.5)}))
		dialog.OnClick(func() {})
		dialog.Children(func() {
			ui.Text(locales.CacheResumeTitle()).Style(style.FontSize(20), style.FontWeight(style.Medium), style.TextColor(p.text))
			ui.Text(fmt.Sprintf(locales.CacheResumeBody(), pending)).Style(style.FontSize(14), style.TextColor(p.muted), style.LineHeight(1.5))
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(8), style.Padding(8, 0, 0, 0)).Children(func() {
				discard := ui.Box().Key("cache-resume-discard").Style(style.Height(m3ButtonHeight), style.Radius(m3ButtonHeight/2), style.Padding(0, 16), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Hover(style.Background(p.hover)))
				discard.OnClick(func() { a.declineCacheResume() })
				discard.Children(func() {
					ui.Text(locales.CacheResumeDiscard()).Style(style.FontSize(14), style.FontWeight(style.Medium), style.TextColor(p.accent))
				})
				cont := ui.Box().Key("cache-resume-continue").Style(style.Height(m3ButtonHeight), style.Radius(m3ButtonHeight/2), style.Background(p.accent), style.Padding(0, 20), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Hover(style.Opacity(0.92)))
				cont.OnClick(func() { a.acceptCacheResume() })
				cont.Children(func() {
					ui.Text(locales.CacheResumeContinue()).Style(style.FontSize(14), style.FontWeight(style.Medium), style.TextColor(p.onAccent))
				})
			})
		})
	})
}
