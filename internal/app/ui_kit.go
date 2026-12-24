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
	outline              style.Color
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
			outline:              style.RGBA(255, 255, 255, 0.28),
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
		outline:              style.RGBA(0, 0, 0, 0.28),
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

// m3SegmentedGroup renders a Material 3 connected segmented button row with
// rounded outer corners, an overlaid outline border (so fills never clip the
// corner stroke), uniform 14sp Medium labels, and an 18dp active check icon.
func m3SegmentedGroup(p palette, options []m3SegmentOption) {
	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(m3ButtonHeight),
		style.Radius(m3ButtonHeight/2),
		style.Overflow(style.Clip),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for i, opt := range options {
				o := opt
				bg := style.Transparent
				fg := p.text
				if o.active {
					bg = p.secondaryContainer
					fg = p.onSecondaryContainer
				}
				borderRight := float32(1)
				if i == len(options)-1 {
					borderRight = 0
				}
				btn := ui.Row().Key(o.key).Label(o.label).Style(
					style.Grow(1), style.Basis(0), style.Height(style.Fill),
					style.Background(bg),
					style.BorderWidth(0, borderRight, 0, 0),
					style.BorderColor(p.outline),
					style.Align(style.Center), style.Justify(style.Center), style.Gap(6),
					style.Padding(0, 10), style.Cursor(style.CursorPointer),
					style.Hover(style.Background(p.hover)),
				)
				btn.OnClick(o.onTap)
				btn.Children(func() {
					if o.active {
						ui.Icon(iconCheck).Style(style.Width(18), style.Height(18), style.TextColor(fg), style.NoShrink(true))
					}
					ui.Text(o.label).Style(style.FontSize(14), style.FontWeight(style.Medium), style.TextColor(fg), style.SingleLine(true))
				})
			}
		})
		// Draw the outer capsule outline above child fills to keep corner strokes crisp.
		ui.Box().Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Radius(m3ButtonHeight/2),
			style.BorderWidth(1),
			style.BorderColor(p.outline),
		).PassThrough(true)
	})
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
