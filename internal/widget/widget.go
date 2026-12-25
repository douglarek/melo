// Package widget updates Melo's Android home-screen widgets (4x1, 4x2, 2x2).
package widget

// State holds what Melo's home-screen widgets show.
type State struct {
	Title      string
	Artist     string
	Artwork    []byte
	Playing    bool
	Liked      bool
	DurationMs int64
	PositionMs int64
}

// Widgets controls Melo's Android home-screen widgets.
//
//mygo:native
type Widgets interface {
	Update(state State) error
	Clear() error
	// TakePendingAction returns and clears the control a home-screen widget
	// queued while the app was not running. It is empty when there is none.
	TakePendingAction() (string, error)
}
