package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Menu icons go through a bitmap for the native menus, so make each one
// once rather than building it every time its menu opens.
var (
	menuIconPlay        = mustMenuIcon(iconPlay)
	menuIconQueue       = mustMenuIcon(iconQueue)
	menuIconPlaylistAdd = mustMenuIcon(iconPlaylistAdd)
	menuIconDownload    = mustMenuIcon(iconDownload)
	menuIconTrash       = mustMenuIcon(iconTrash)
	menuIconUser        = mustMenuIcon(iconUser)
	menuIconDisc        = mustMenuIcon(iconDisc)
	menuIconCopy        = mustMenuIcon(iconCopy)
)

func mustMenuIcon(svg *ui.SVG) *mygo.MenuIcon {
	icon, err := mygo.NewMenuIconSVG(svg, true)
	if err != nil {
		panic(err)
	}
	return icon
}

// touchMenuStyle gives a menu drawn in the window the size Android's own
// popup menu had: rows tall enough for a thumb and larger text. MyGo's
// drawn menu is sized like a desktop menu. System menus ignore these.
func touchMenuStyle(m *ui.Menu) {
	m.Style(style.MinWidth(180), style.Padding(4), style.Radius(14))
	m.ItemStyle(style.MinHeight(40), style.Padding(0, 10), style.Gap(8), style.Radius(8), style.FontSize(13.5))
	m.SeparatorStyle(style.Margin(2, 10))
}

// npDarkMenuStyle matches menus opened over the dark Now Playing backdrop so
// they do not flash as a stark white card over album artwork.
func npDarkMenuStyle(m *ui.Menu) {
	touchMenuStyle(m)
	m.Style(
		style.Background(style.Hex("#1e1b20")),
		style.BorderWidth(1),
		style.BorderColor(style.RGBA(255, 255, 255, 0.12)),
	)
	focusedBg := style.RGBA(255, 255, 255, 0.10)
	if androidUI {
		focusedBg = style.Transparent
	}
	m.ItemStyle(
		style.TextColor(style.Hex("#f2f2f5")),
		style.Hover(style.Background(style.RGBA(255, 255, 255, 0.10))),
		style.Focused(style.Background(focusedBg)),
	)
	m.SeparatorStyle(style.Background(style.RGBA(255, 255, 255, 0.10)))
}
