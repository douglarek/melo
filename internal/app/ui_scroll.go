package app

import "github.com/egoist/mygo/ui"

// scrollView is a vertical or horizontal scrolling container. A phone's list
// is scrolled by finger, so Android shows no scrollbar over it.
func (a *app) scrollView() ui.Element {
	v := ui.ScrollView()
	if a.update.android {
		v.Scrollbars(false)
	}
	return v
}
