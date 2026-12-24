// Package appcontrol lets a phone's back leave the app's screen while the
// process, its playback and its media service keep running.
package appcontrol

import (
	"context"
	"encoding/json"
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
// a swipe that opens the navigation drawer. width is how wide the drawer is
// in DIPs, so the native gesture can tell how far the finger has pulled it.
// It is harmless when disabled.
func SetEdgeSwipe(enabled bool, width float32) error {
	if !Available() {
		return nil
	}
	return mygo.Native(pluginID).Call(context.Background(), "edgeSwipe", map[string]any{
		"enabled": enabled,
		"width":   width,
	}, nil)
}

// OnDrawerDrag hears how far a finger has pulled the drawer open, from 0 to
// 1, as it moves.
func OnDrawerDrag(fn func(progress float32)) (off func()) {
	if !Available() || fn == nil {
		return func() {}
	}
	return mygo.Native(pluginID).On("drawerDrag", func(data []byte) {
		var msg struct {
			Progress float32 `json:"progress"`
		}
		if json.Unmarshal(data, &msg) != nil {
			return
		}
		fn(msg.Progress)
	})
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

// OnDrawerClose hears the edge swipe settle back closed without opening.
func OnDrawerClose(fn func()) (off func()) {
	if !Available() || fn == nil {
		return func() {}
	}
	return mygo.Native(pluginID).On("drawerClose", func([]byte) {
		fn()
	})
}

// Haptic triggers a lightweight native haptic cue ("tick", "confirm", or
// "longPress") on Android. It is a no-op elsewhere.
func Haptic(kind string) {
	if !Available() {
		return
	}
	_ = mygo.Native(pluginID).Call(context.Background(), "haptic", map[string]any{
		"kind": kind,
	}, nil)
}

// OnNetwork reports Android default-network connectivity transitions.
func OnNetwork(fn func(online bool)) (off func()) {
	if !Available() || fn == nil {
		return func() {}
	}
	return mygo.Native(pluginID).On("network", func(data []byte) {
		var msg struct {
			Online bool `json:"online"`
		}
		if json.Unmarshal(data, &msg) != nil {
			return
		}
		fn(msg.Online)
	})
}

// SetPredictiveBack registers or removes the Android 13+/14+ predictive Back
// callback so in-app navigation receives system Back before the activity closes.
func SetPredictiveBack(enabled bool) error {
	if !Available() {
		return nil
	}
	return mygo.Native(pluginID).Call(context.Background(), "predictiveBack", map[string]any{
		"enabled": enabled,
	}, nil)
}

// OnBack listens for Android predictive Back invocations.
func OnBack(fn func()) (off func()) {
	if !Available() || fn == nil {
		return func() {}
	}
	return mygo.Native(pluginID).On("back", func([]byte) {
		fn()
	})
}

// Shortcut describes a dynamic Android launcher shortcut.
type Shortcut struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// SetShortcuts updates Android dynamic launcher shortcuts (long-press icon).
func SetShortcuts(items []Shortcut) error {
	if !Available() {
		return nil
	}
	return mygo.Native(pluginID).Call(context.Background(), "shortcuts", map[string]any{
		"items": items,
	}, nil)
}

// ConsumeLaunchRoute returns a route requested by a launcher shortcut, if any.
func ConsumeLaunchRoute() string {
	if !Available() {
		return ""
	}
	var res struct {
		Route string `json:"route"`
	}
	if err := mygo.Native(pluginID).Call(context.Background(), "launchRoute", nil, &res); err != nil {
		return ""
	}
	return res.Route
}

// InstallAPK streams a verified APK file into Android's PackageInstaller
// session so users can upgrade without leaving the app.
func InstallAPK(path string) error {
	if !Available() {
		return nil
	}
	return mygo.Native(pluginID).Call(context.Background(), "installAPK", map[string]any{
		"path": path,
	}, nil)
}
