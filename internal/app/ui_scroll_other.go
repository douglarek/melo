//go:build !android && !androidtest

package app

import "github.com/egoist/mygo/ui"

func (a *app) scrollView() ui.Element {
	return ui.ScrollView()
}

func (a *app) hideScrollbars(ui.Element) {}
