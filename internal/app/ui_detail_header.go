package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// detailHeaderCompactHeight is the compact window-height class. A phone in
// landscape is wide enough for a desktop-sized cover but too short for it.
const detailHeaderCompactHeight = float32(480)

// compactDetailHeader is the short-window version of a detail page's intro:
// a small cover, one line of title, and one line with the play action so the
// list below keeps enough room to read and scroll.
type compactDetailHeader struct {
	cover       func(size float32)
	title       string
	meta        string
	subheading  string
	actionKey   string
	actionIcon  *ui.SVG
	actionLabel string
	onAction    func()
}

func (a *app) renderCompactDetailHeader(h compactDetailHeader) {
	p := a.pal
	ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, 8, 0), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
			h.cover(56)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Text(h.title).Style(style.FontSize(20), style.FontWeight(style.Bold), style.TextColor(p.text), style.SingleLine(true)).Tooltip(h.title)
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
					if h.meta != "" {
						ui.Text(h.meta).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Grow(1), style.MinWidth(0)).Tooltip(h.meta)
					} else {
						ui.Spacer()
					}
					if h.onAction != nil && h.actionLabel != "" {
						actionH, actionPad := float32(32), float32(12)
						actionIconSize, actionFont := float32(14), float32(12)
						actionWeight := style.Bold
						if androidUI {
							actionH, actionPad = m3ButtonHeight, 16
							actionIconSize, actionFont = 16, 13
							actionWeight = style.Medium
						}
						btn := ui.Row().Key(h.actionKey).Style(style.Height(actionH), style.Radius(actionH/2), style.Background(p.accent), style.Padding(0, actionPad), style.Align(style.Center), style.Gap(6), style.Cursor(style.CursorPointer), style.NoShrink(true))
						btn.OnClick(func() {
							h.onAction()
							a.touch()
						})
						btn.Children(func() {
							ui.Icon(h.actionIcon).Style(style.Width(actionIconSize), style.Height(actionIconSize), style.TextColor(p.onAccent))
							ui.Text(h.actionLabel).Style(style.FontSize(actionFont), style.FontWeight(actionWeight), style.TextColor(p.onAccent))
						})
					}
				})
			})
		})
		if h.subheading != "" {
			ui.Text(h.subheading).Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(p.text))
		}
	})
}
