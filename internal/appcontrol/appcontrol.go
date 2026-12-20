// Package appcontrol lets a phone's back leave the app's screen while the
// process, its playback and its media service keep running.
package appcontrol

import (
	"context"
	"runtime"

	"github.com/egoist/mygo"
)

const pluginID = "appcontrol"

// Available reports whether the Android activity can be sent back.
func Available() bool { return runtime.GOOS == "android" }

// Background moves the app's task behind the launcher.
func Background() error {
	if !Available() {
		return nil
	}
	return mygo.Native(pluginID).Call(context.Background(), "background", nil, nil)
}

// SetEdgeSwipe tells the Android activity to watch the phone's left edge for
// a swipe that opens the navigation drawer. It is harmless when disabled.
func SetEdgeSwipe(enabled bool) error {
	if !Available() {
		return nil
	}
	return mygo.Native(pluginID).Call(context.Background(), "edgeSwipe", map[string]any{
		"enabled": enabled,
	}, nil)
}

// OnDrawerOpen hears the edge swipe once it has become a drawer gesture.
func OnDrawerOpen(fn func()) (off func()) {
	if !Available() || fn == nil {
		return func() {}
	}
	return mygo.Native(pluginID).On("drawerOpen", func([]byte) {
		fn()
	})
}
