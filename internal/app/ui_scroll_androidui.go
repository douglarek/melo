//go:build android || androidtest

package app

import "github.com/egoist/mygo/ui"

// scrollView is a phone's scrolling container: a finger scrolls it, so no
// scrollbar is drawn over the content.
func (a *app) scrollView() ui.Element {
	return ui.ScrollView().Scrollbars(false)
}

func (a *app) hideScrollbars(v ui.Element) {
	v.Scrollbars(false)
}
