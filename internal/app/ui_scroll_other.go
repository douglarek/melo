//go:build !android && !androidtest

package app

import "github.com/egoist/mygo/ui"

// androidUI is true in the Android build, including tests tagged androidtest.
const androidUI = false

func (a *app) scrollView() ui.Element {
	return ui.ScrollView()
}

func (a *app) hideScrollbars(ui.Element) {}
