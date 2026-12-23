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
	m.Style(style.MinWidth(220), style.Padding(6), style.Radius(12))
	m.ItemStyle(style.MinHeight(46), style.Padding(0, 12), style.Gap(10), style.Radius(8), style.FontSize(15))
	m.SeparatorStyle(style.Margin(4, 12))
}
