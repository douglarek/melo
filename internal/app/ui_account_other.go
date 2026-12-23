//go:build !android && !androidtest

package app

import (
	"runtime"

	"github.com/egoist/mygo"
)

// loginPlatformPage configures the desktop login window. Its cookies stay in
// memory instead of the persistent cookie store. Phones other than Android
// present the WebView's own user agent and use the mobile sign-in page.
func (a *app) loginPlatformPage() (string, mygo.PageOptions, *mygo.Session) {
	loginURL := googleLoginURL
	ua := googleLoginUA
	if runtime.GOOS == "ios" {
		loginURL = googleLoginURLMobile
		ua = ""
	}
	session := mygo.NewEphemeralSession()
	return loginURL, mygo.PageOptions{UserAgent: ua, Session: session}, session
}
