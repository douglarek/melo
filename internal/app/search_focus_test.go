package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

// TestSearchSubmitDismissesTheKeyboard: a submitted search shows its
// results; the field should not hold the keyboard over them.
func TestSearchSubmitDismissesTheKeyboard(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click(locales.SearchPlaceholder()); err != nil {
		t.Fatalf("focus the search box: %v", err)
	}
	tt.Frame()
	if !tt.TextInputState().Active {
		t.Fatal("the search box did not take the keyboard")
	}
	tt.Type("abc")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	if a.route.page != pageSearch || a.route.query != "abc" {
		t.Fatalf("route = %+v, want a search for abc", a.route)
	}
	if tt.TextInputState().Active {
		t.Fatal("the search box kept the keyboard after the search was submitted")
	}
}

// TestSearchBackDismissesTheKeyboardFirst: Android's Back closes the
// keyboard of the focused search box before it leaves the page.
func TestSearchBackDismissesTheKeyboardFirst(t *testing.T) {
	a := newTestApp(t)
	a.route = route{page: pageHome}
	a.open(route{page: pagePlaylist, id: "pl1"})
	tt := ui.NewTester(a.view, 390, 844)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click(locales.SearchPlaceholder()); err != nil {
		t.Fatalf("focus the search box: %v", err)
	}
	tt.Frame()
	if !tt.TextInputState().Active {
		t.Fatal("the search box did not take the keyboard")
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if tt.TextInputState().Active {
		t.Fatal("Back did not dismiss the search box's keyboard")
	}
	if a.route.page != pagePlaylist {
		t.Fatalf("Back left the page (%+v) while the keyboard was showing", a.route)
	}

	// The next Back, with the keyboard gone, is the one that navigates.
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route.page != pageHome {
		t.Fatalf("route after the second Back = %+v, want home", a.route)
	}
}
