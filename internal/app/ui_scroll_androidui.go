//go:build android || androidtest

package app

import "github.com/egoist/mygo/ui"

// androidUI is true in the Android build, including tests tagged androidtest.
const androidUI = true

// scrollView is a phone's scrolling container: a finger scrolls it, so no
// scrollbar is drawn over the content.
func (a *app) scrollView() ui.Element {
	// A finger that scrolls has finished with whatever field it was typing
	// in: the keyboard goes as the page moves, as on the system's lists.
	return ui.ScrollView().Scrollbars(false).KeyboardDismiss()
}

func (a *app) hideScrollbars(v ui.Element) {
	v.Scrollbars(false)
}
