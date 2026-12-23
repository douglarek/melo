package app

import (
	"github.com/egoist/mygo"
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
