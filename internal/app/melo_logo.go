package app

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// iconMeloLogo is the mark shown in the phone header. It mirrors
// resources/icon.svg, with the drop shadow left out: MyGo's SVG renderer
// does not implement filters.
//
//go:embed melo-logo.svg
var iconMeloLogoSVG []byte

var iconMeloLogo = ui.MustParseSVG(iconMeloLogoSVG)
