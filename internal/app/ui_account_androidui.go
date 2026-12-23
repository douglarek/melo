//go:build android || androidtest

package app

import "github.com/egoist/mygo"

// loginPlatformPage configures the phone login window. Android's web view keeps
// one cookie jar for the app, so the window uses its default session and needs
// the guard that removes the cookie-restoring preload script.
func (a *app) loginPlatformPage() (string, mygo.PageOptions, *mygo.Session) {
	page := mygo.PageOptions{
		PreloadScript:    loginFetchGuard,
		PreloadAllFrames: true,
	}
	return googleLoginURLMobile, page, nil
}
