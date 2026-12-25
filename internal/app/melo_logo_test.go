package app

import "testing"

// MyGo's SVG renderer silently leaves out some SVG features; the phone
// header mark is embedded in the binary, so keep it within the supported
// subset rather than letting it fall back to a partial drawing.
func TestMeloLogoUsesSupportedSVG(t *testing.T) {
	if got := iconMeloLogo.Unsupported(); len(got) != 0 {
		t.Fatalf("iconMeloLogo contains unsupported SVG features: %v", got)
	}
}
