package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseAppVersion(t *testing.T) {
	for _, in := range []string{"0.7.0", "v0.7.0", "0.7.0.20261221103755git.76d8cf7"} {
		if _, err := parseAppVersion(in); err != nil {
			t.Errorf("parseAppVersion(%q): %v", in, err)
		}
	}
	for _, in := range []string{
		"",
		"0.7",
		"0.7.0.0",
		"0.7.x.0",
		"0.7.0.2026git.76d8cf7",
		"0.7.0.20261221103755git.",
		"0.7.0.20261221103755git.76d8cf7.extra",
		"0.7.0.2026122110375xgit.76d8cf7",
	} {
		if _, err := parseAppVersion(in); err == nil {
			t.Errorf("parseAppVersion(%q) accepted an invalid version", in)
		}
	}
}

func TestNewerAppVersion(t *testing.T) {
	const canary = "0.7.0.20261221103755git.76d8cf7"
	cases := []struct {
		candidate, current string
		want               bool
	}{
		{"0.7.0", "0.7.0", false},
		{"0.7.1", "0.7.0", true},
		{"0.8.0", "0.7.9", true},
		{"0.6.9", "0.7.0", false},
		{canary, "0.7.0", true},
		{canary, canary, false},
		{"0.7.0.20261221103756git.abc0000", canary, true},
		{"0.7.0.20261221103755git.0000000", canary, false},
		{"0.7.0", canary, false},
		{"0.8.0", canary, true},
		{canary, "0.8.0", false},
	}
	for _, tc := range cases {
		got, err := newerAppVersion(tc.candidate, tc.current)
		if err != nil {
			t.Errorf("newerAppVersion(%q, %q): %v", tc.candidate, tc.current, err)
			continue
		}
		if got != tc.want {
			t.Errorf("newerAppVersion(%q, %q) = %v, want %v", tc.candidate, tc.current, got, tc.want)
		}
	}
	if _, err := newerAppVersion("0.8.0", "not a version"); err == nil {
		t.Error("a malformed running version was accepted")
	}
}

func TestFetchAndroidRelease(t *testing.T) {
	oldBase, oldClient := androidAPIBaseURL, androidReleaseHTTP
	t.Cleanup(func() {
		androidAPIBaseURL, androidReleaseHTTP = oldBase, oldClient
	})

	agent := ""
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/douglarek/melo/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		agent = r.Header.Get("User-Agent")
		if got := r.Header.Get("Accept"); got != "application/vnd.github+json" {
			t.Errorf("Accept = %q", got)
		}
		io.WriteString(w, `{
			"tag_name": "v0.8.0",
			"html_url": "https://github.com/douglarek/melo/releases/tag/v0.8.0",
			"draft": false,
			"assets": [
				{"name": "melo-0.8.0.tar.gz", "browser_download_url": "https://example.com/melo-0.8.0.tar.gz"},
				{"name": "melo-0.8.0.apk", "browser_download_url": "https://example.com/melo-0.8.0.apk"}
			]
		}`)
	})
	mux.HandleFunc("/repos/douglarek/melo/releases/tags/latest", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{
			"tag_name": "latest",
			"html_url": "https://github.com/douglarek/melo/releases/tag/latest",
			"draft": false,
			"assets": [
				{"name": "melo-0.7.0.20261221103755git.76d8cf7.apk", "browser_download_url": "https://example.com/canary.apk"}
			]
		}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	androidAPIBaseURL = srv.URL
	androidReleaseHTTP = srv.Client()

	stable, err := fetchAndroidRelease(t.Context(), updateChannelStable, "Melo/0.7.0")
	if err != nil {
		t.Fatalf("fetch stable: %v", err)
	}
	if stable.Version != "0.8.0" || stable.Channel != updateChannelStable {
		t.Fatalf("stable release = %+v", stable)
	}
	if stable.DownloadURL != "https://example.com/melo-0.8.0.apk" {
		t.Fatalf("stable download URL = %q", stable.DownloadURL)
	}
	if stable.PageURL != "https://github.com/douglarek/melo/releases/tag/v0.8.0" {
		t.Fatalf("stable page URL = %q", stable.PageURL)
	}
	if agent != "Melo/0.7.0" {
		t.Fatalf("User-Agent = %q", agent)
	}

	canary, err := fetchAndroidRelease(t.Context(), updateChannelCanary, "Melo/0.7.0")
	if err != nil {
		t.Fatalf("fetch canary: %v", err)
	}
	if canary.Version != "0.7.0.20261221103755git.76d8cf7" || canary.Channel != updateChannelCanary {
		t.Fatalf("canary release = %+v", canary)
	}
	if canary.DownloadURL != "https://example.com/canary.apk" {
		t.Fatalf("canary download URL = %q", canary.DownloadURL)
	}
}

func TestFetchAndroidReleaseErrors(t *testing.T) {
	oldBase, oldClient := androidAPIBaseURL, androidReleaseHTTP
	t.Cleanup(func() {
		androidAPIBaseURL, androidReleaseHTTP = oldBase, oldClient
	})
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"no APK", http.StatusOK, `{"tag_name":"v0.8.0","assets":[{"name":"melo-0.8.0.tar.gz"}]}`, "no APK"},
		{"no HTTPS URL", http.StatusOK, `{"tag_name":"v0.8.0","html_url":"http://example.com","assets":[{"name":"melo-0.8.0.apk","browser_download_url":"http://example.com/melo.apk"}]}`, "HTTPS"},
		{"API error", http.StatusForbidden, `{}`, "403"},
		{"bad JSON", http.StatusOK, `not JSON`, "jsontext"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			t.Cleanup(srv.Close)
			androidAPIBaseURL = srv.URL
			androidReleaseHTTP = srv.Client()
			_, err := fetchAndroidRelease(t.Context(), updateChannelStable, "Melo/0.7.0")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("fetch error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

// A result that arrives after the user changed the channel is dropped.
func TestAndroidUpdateStaleResultIsDropped(t *testing.T) {
	a := newTestApp(t)
	a.update = updateStatus{version: "0.7.0"}
	a.setUpdateChannel(updateChannelCanary)
	seq := a.androidCheckSeq
	a.finishAndroidUpdate(seq+1, &androidUpdate{Version: "0.7.1"}, nil)
	if !a.androidCheck.lastCheck.IsZero() || a.androidCheck.available != nil {
		t.Fatalf("a stale check filled the state: %+v", a.androidCheck)
	}
}
