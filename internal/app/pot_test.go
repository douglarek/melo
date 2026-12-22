package app

import (
	"net/url"
	"strings"
	"testing"
)

// TestSolverPageCarriesItsEJS checks that the hidden page carries the EJS
// challenge solver inlined and exposes the TV solver functions.
func TestSolverPageCarriesItsEJS(t *testing.T) {
	page := potPage()
	if strings.Contains(page, "mintPoToken") {
		t.Fatal("the page still carries the BotGuard minter")
	}
	if strings.Contains(page, `src="yt.solver`) {
		t.Fatal("the page requests its solver rather than carrying it")
	}
	for _, want := range []string{
		"window.__meloTVSignatureTimestamp",
		"window.__meloTVSolveN",
		"window.__meloTVSolveSig",
		"window.potReady = true",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page is missing %q", want)
		}
	}
}

func TestCheckPotURL(t *testing.T) {
	allowed := []string{
		"https://www.youtube.com/s/player/e03ac44d/player_ias_tcl.vflset/en_US/base.js",
		"https://WWW.YOUTUBE.COM:443/tv",
	}
	for _, raw := range allowed {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		if err := checkPotURL(u); err != nil {
			t.Errorf("checkPotURL(%q) = %v, want nil", raw, err)
		}
	}

	denied := []string{
		"http://www.youtube.com/",
		"https://127.0.0.1/",
		"https://localhost/",
		"https://evil.example/",
		"https://www.youtube.com.evil.example/",
		"https://www.youtube.com:8443/",
		"https://user@www.youtube.com/",
		"https://jnn-pa.googleapis.com@evil.example/",
		"https://www.google.com/js/th/challenge.js",
		"https://jnn-pa.googleapis.com/$rpc/google.internal.waa.v1.Waa/Create",
	}
	for _, raw := range denied {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		if err := checkPotURL(u); err == nil {
			t.Errorf("checkPotURL(%q) = nil, want an error", raw)
		}
	}
}
