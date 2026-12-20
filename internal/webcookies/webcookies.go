// Package webcookies reads and clears the cookies of the Android WebView.
//
// On a phone MyGo has no separate WebView session and no cookie API: every
// window shares Android's one cookie jar. The login window needs what Google
// set there, and the app must not leave its login cookies behind, so this
// package brings a small plugin that reaches Android's CookieManager.
package webcookies

import (
	"context"
	"errors"
	"runtime"

	"github.com/egoist/mygo"
)

const pluginID = "webcookies"

// Available reports whether the platform's cookie jar can be reached here.
// It is Android only; desktops use MyGo's own sessions and cookies.
func Available() bool { return runtime.GOOS == "android" }

// Cookies returns the Cookie header the WebView sends to url.
func Cookies(ctx context.Context, url string) (string, error) {
	if !Available() {
		return "", errors.ErrUnsupported
	}
	var r struct {
		Cookies string `json:"cookies"`
	}
	if err := mygo.Native(pluginID).Call(ctx, "cookies", map[string]string{"url": url}, &r); err != nil {
		return "", err
	}
	return r.Cookies, nil
}

// Clear removes the cookies and website storage the WebView windows share.
func Clear(ctx context.Context) error {
	if !Available() {
		return errors.ErrUnsupported
	}
	return mygo.Native(pluginID).Call(ctx, "clear", nil, nil)
}
