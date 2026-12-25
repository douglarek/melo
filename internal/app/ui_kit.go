package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Material 3 shape, height, and typography tokens shared across the Android
// and compact layouts.
const (
	m3RadiusChip   float32 = 8
	m3RadiusCard   float32 = 16
	m3RadiusDialog float32 = 28
	m3ButtonHeight float32 = 40
	m3ChipHeight   float32 = 34
)

// marqueeGap, marqueeSpeed and the holds are the player bar's scrolling
// title's, shared with the larger detail headers.
const (
	marqueeGap       = float32(48)
	marqueeSpeed     = float32(28) // DIPs per second
	marqueeHoldStart = 1200 * time.Millisecond
	marqueeHoldEnd   = 700 * time.Millisecond
)

type palette struct {
	dark                 bool
	bg                   style.Color
	sidebar              style.Color
	card                 style.Color
	surfaceHigh          style.Color
	surfaceHighest       style.Color
	text                 style.Color
	muted                style.Color
	faint                style.Color
	hairline             style.Color
	outlineVariant       style.Color
	hover                style.Color
	press                style.Color
	accent               style.Color
	onAccent             style.Color
	secondaryContainer   style.Color
	onSecondaryContainer style.Color
	cardShade            style.Color
}

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:                 true,
			bg:                   style.Hex("#0b0b0e"),
			sidebar:              style.Hex("#131317"),
			card:                 style.Hex("#1c1c22"),
			surfaceHigh:          style.Hex("#24242c"),
			surfaceHighest:       style.Hex("#2e2e38"),
			text:                 style.Hex("#f2f2f5"),
			muted:                style.Hex("#b0b0b8"),
			faint:                style.RGBA(255, 255, 255, 0.30),
			hairline:             style.RGBA(255, 255, 255, 0.08),
			outlineVariant:       style.RGBA(255, 255, 255, 0.16),
			hover:                style.RGBA(255, 255, 255, 0.08),
			press:                style.RGBA(255, 255, 255, 0.14),
			accent:               style.Hex("#e53935"),
			onAccent:             style.Hex("#ffffff"),
			secondaryContainer:   style.RGBA(229, 57, 53, 0.22),
			onSecondaryContainer: style.Hex("#ffb4ab"),
			cardShade:            style.RGBA(0, 0, 0, 0.6),
		}
	}
	return palette{
		bg:                   style.Hex("#fdfcfd"),
		sidebar:              style.Hex("#f6f5f7"),
		card:                 style.Hex("#efedf1"),
		surfaceHigh:          style.Hex("#e9e6ec"),
		surfaceHighest:       style.Hex("#e1dde5"),
		text:                 style.Hex("#1b1b1f"),
		muted:                style.Hex("#5c5c66"),
		faint:                style.RGBA(0, 0, 0, 0.28),
		hairline:             style.RGBA(0, 0, 0, 0.08),
		outlineVariant:       style.RGBA(0, 0, 0, 0.14),
		hover:                style.RGBA(0, 0, 0, 0.05),
		press:                style.RGBA(0, 0, 0, 0.10),
		accent:               style.Hex("#c62828"),
		onAccent:             style.Hex("#ffffff"),
		secondaryContainer:   style.Hex("#fde7e7"),
		onSecondaryContainer: style.Hex("#8c1d18"),
		cardShade:            style.RGBA(0, 0, 0, 0.15),
	}
}

type m3SegmentOption struct {
	key    string
	label  string
	active bool
	onTap  func()
}

// m3SegmentedGroup renders a borderless Material 3 Expressive tonal segmented
// pill: a soft outer track with a floating active capsule and no hard dividers.
func m3SegmentedGroup(p palette, options []m3SegmentOption) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Height(42),
		style.Radius(21),
		style.Background(p.card),
		style.Padding(3),
		style.Gap(2),
		style.Align(style.Center),
	).Children(func() {
		for _, opt := range options {
			o := opt
			bg := style.Transparent
			fg := p.muted
			if o.active {
				bg = p.secondaryContainer
				fg = p.onSecondaryContainer
			}
			btn := ui.Row().Key(o.key).Label(o.label).Style(
				style.Grow(1), style.Basis(0), style.Height(style.Fill),
				style.Radius(18),
				style.Background(bg),
				style.Align(style.Center), style.Justify(style.Center), style.Gap(5),
				style.Padding(0, 10), style.Cursor(style.CursorPointer),
				style.Hover(style.Background(p.hover)),
			)
			btn.OnClick(o.onTap)
			btn.Children(func() {
				if o.active {
					ui.Icon(iconCheck).Style(style.Width(16), style.Height(16), style.TextColor(fg), style.NoShrink(true))
				}
				ui.Text(o.label).Style(style.FontSize(14), style.FontWeight(style.Medium), style.TextColor(fg), style.SingleLine(true))
			})
		}
	})
}

// desktopChoiceButtons draws standalone choices the way the desktop drew
// them before Material 3: equal-width buttons with the active one filled in
// the accent color. It is the desktop counterpart of the tonal M3 controls.
func desktopChoiceButtons(p palette, options []m3SegmentOption, height, gap, fontSize float32) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(gap)).Children(func() {
		for _, opt := range options {
			o := opt
			bg, fg := p.card, p.muted
			weight := style.Regular
			if o.active {
				bg, fg = p.accent, p.onAccent
				weight = style.Bold
			}
			btn := ui.Box().Key(o.key).Style(
				style.Grow(1), style.Height(height), style.Radius(8),
				style.Background(bg), style.Align(style.Center), style.Justify(style.Center),
				style.Cursor(style.CursorPointer),
			)
			btn.OnClick(o.onTap)
			btn.Children(func() {
				ui.Text(o.label).Style(style.FontSize(fontSize), style.FontWeight(weight), style.TextColor(fg))
			})
		}
	})
}

// detailMarqueeTitle draws a detail header's title on one line: it stays
// still when it fits and scrolls like the player bar's title when too wide.
func (a *app) detailMarqueeTitle(title string, fontSize float32, color style.Color) ui.Element {
	if a.detailTitle != title {
		a.detailTitle = title
		a.detailTitleStart = ui.Current().Now()
	}
	titleStyle := style.Of(style.FontSize(fontSize), style.FontWeight(style.Bold))
	titleBox := ui.Box().Key("detail-title").Label(title).Tooltip(title).Style(
		style.Width(style.Fill), style.Height(fontSize*1.3), style.MinWidth(0), style.Overflow(style.ClipX),
	)
	titleBox.Draw(func(pt *ui.Painter, r ui.Rect) {
		if pt.ReduceMotion() {
			l := pt.ShapeText(title, style.Of(titleStyle, style.SingleLine(true)), r.W)
			pt.Text(l, r.X, r.Y+(r.H-l.Height)/2, color)
			return
		}
		l := pt.ShapeText(title, titleStyle, 0)
		y := r.Y + (r.H-l.Height)/2
		if l.Width <= r.W {
			pt.Text(l, r.X, y, color)
			return
		}
		offset := marqueeOffset(pt.Now().Sub(a.detailTitleStart), l.Width+marqueeGap, marqueeSpeed, marqueeHoldStart, marqueeHoldEnd)
		pt.Clip(r, 0, func() {
			pt.Text(l, r.X-offset, y, color)
			if offset > 0 {
				pt.Text(l, r.X-offset+l.Width+marqueeGap, y, color)
			}
		})
		if !a.appInactive {
			pt.AnimationFrameRate(30)
		}
	})
	return titleBox
}

// formatTime formats duration as mm:ss or hh:mm:ss.
func formatTime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Seconds())
	m := s / 60
	s = s % 60
	if m >= 60 {
		h := m / 60
		m = m % 60
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}
