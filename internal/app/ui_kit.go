package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type palette struct {
	dark      bool
	bg        style.Color
	sidebar   style.Color
	card      style.Color
	text      style.Color
	muted     style.Color
	faint     style.Color
	hairline  style.Color
	hover     style.Color
	press     style.Color
	accent    style.Color
	onAccent  style.Color
	cardShade style.Color
}

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:      true,
			bg:        style.Hex("#030303"),
			sidebar:   style.Hex("#0f0f0f"),
			card:      style.Hex("#1c1c1f"),
			text:      style.Hex("#f1f1f1"),
			muted:     style.Hex("#aaaaaa"),
			faint:     style.RGBA(255, 255, 255, 0.25),
			hairline:  style.RGBA(255, 255, 255, 0.08),
			hover:     style.RGBA(255, 255, 255, 0.08),
			press:     style.RGBA(255, 255, 255, 0.15),
			accent:    style.Hex("#ff0000"),
			onAccent:  style.Hex("#ffffff"),
			cardShade: style.RGBA(0, 0, 0, 0.6),
		}
	}
	return palette{
		bg:        style.Hex("#ffffff"),
		sidebar:   style.Hex("#f8f8f8"),
		card:      style.Hex("#f0f0f2"),
		text:      style.Hex("#0f0f0f"),
		muted:     style.Hex("#606060"),
		faint:     style.RGBA(0, 0, 0, 0.25),
		hairline:  style.RGBA(0, 0, 0, 0.08),
		hover:     style.RGBA(0, 0, 0, 0.05),
		press:     style.RGBA(0, 0, 0, 0.10),
		accent:    style.Hex("#cc0000"),
		onAccent:  style.Hex("#ffffff"),
		cardShade: style.RGBA(0, 0, 0, 0.15),
	}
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
