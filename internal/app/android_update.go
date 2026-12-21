package app

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/douglarek/melo/locales"
)

// The Android build updates through its APK, which MyGo's updater cannot
// replace. Melo reads the releases of the repository itself and hands the
// APK download to the browser.
const (
	updateChannelStable = "stable"
	updateChannelCanary = "canary"

	androidReleaseRepo = "douglarek/melo"
)

// Replaced by tests.
var (
	androidAPIBaseURL    = "https://api.github.com"
	androidReleaseHTTP   = &http.Client{Timeout: 15 * time.Second}
	androidReleaseClient = fetchAndroidRelease
)

// androidUpdate is a release whose APK can replace the running one.
type androidUpdate struct {
	Version     string
	Channel     string
	DownloadURL string
	PageURL     string
}

// androidUpdateCheck is what the settings page says about the Android
// update check.
type androidUpdateCheck struct {
	checking  bool
	err       string
	available *androidUpdate
	lastCheck time.Time
	opened    bool
}

// githubRelease is the part of a GitHub release that the update check reads.
type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Draft   bool   `json:"draft"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// normalizeUpdateChannel makes the unknown channels the default one, so a
// setting written by another version cannot ask for a channel that is gone.
func normalizeUpdateChannel(channel string) string {
	if channel == updateChannelCanary {
		return updateChannelCanary
	}
	return updateChannelStable
}

// updateChannel is the channel the Android update check follows.
func (a *app) updateChannel() string {
	return normalizeUpdateChannel(a.settings.UpdateChannel)
}

// setUpdateChannel chooses the channel, and drops a result of the channel
// the user just left. A check in flight posts its result under the old
// number and is dropped.
func (a *app) setUpdateChannel(channel string) {
	channel = normalizeUpdateChannel(channel)
	if a.updateChannel() == channel {
		return
	}
	a.settings.UpdateChannel = channel
	a.settings.save()
	a.androidCheckSeq++
	a.androidCheck = androidUpdateCheck{}
	a.touch()
}

// androidReleaseURL is the GitHub API resource of a channel: the latest
// stable release, or the rolling prerelease that every push to master
// replaces under the "latest" tag.
func androidReleaseURL(channel string) string {
	if channel == updateChannelCanary {
		return androidAPIBaseURL + "/repos/" + androidReleaseRepo + "/releases/tags/latest"
	}
	return androidAPIBaseURL + "/repos/" + androidReleaseRepo + "/releases/latest"
}

// androidUserAgent names the app and its version to GitHub's API, which
// refuses a request without a User-Agent.
func androidUserAgent(version string) string {
	if version == "" {
		return "Melo"
	}
	return "Melo/" + version
}

// fetchAndroidRelease reads a channel's release and the APK it offers.
func fetchAndroidRelease(ctx context.Context, channel, userAgent string) (*androidUpdate, error) {
	channel = normalizeUpdateChannel(channel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, androidReleaseURL(channel), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", userAgent)

	resp, err := androidReleaseHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub returned %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	var release githubRelease
	if err := json.Unmarshal(data, &release); err != nil {
		return nil, err
	}
	if release.Draft {
		return nil, errors.New("the release is a draft")
	}

	apk := -1
	for i := range release.Assets {
		if strings.HasSuffix(release.Assets[i].Name, ".apk") {
			apk = i
			break
		}
	}
	if apk == -1 {
		return nil, errors.New("the release has no APK")
	}
	version := strings.TrimPrefix(release.TagName, "v")
	if channel == updateChannelCanary {
		// A canary is tagged "latest": its version is the name of its APK.
		if v, ok := strings.CutPrefix(release.Assets[apk].Name, "melo-"); ok {
			if v, ok := strings.CutSuffix(v, ".apk"); ok && v != "" {
				version = v
			}
		}
	}
	if version == "" {
		return nil, errors.New("the release does not say its version")
	}
	downloadURL := release.Assets[apk].BrowserDownloadURL
	if downloadURL == "" {
		downloadURL = release.HTMLURL
	}
	if !strings.HasPrefix(downloadURL, "https://") {
		return nil, fmt.Errorf("the release has no HTTPS download URL")
	}
	return &androidUpdate{
		Version:     version,
		Channel:     channel,
		DownloadURL: downloadURL,
		PageURL:     release.HTMLURL,
	}, nil
}

// meloVersion is a Melo version: three numbers, and for a canary the commit
// stamp and hash of the build of that base.
type meloVersion struct {
	major, minor, patch int
	canary              bool
	stamp               string
	commit              string
}

// parseAppVersion reads a release version (0.7.0) and a canary version
// (0.7.0.20261221103755git.76d8cf7).
func parseAppVersion(s string) (meloVersion, error) {
	s = strings.TrimPrefix(s, "v")
	parts := strings.SplitN(s, ".", 4)
	if len(parts) < 3 {
		return meloVersion{}, fmt.Errorf("version %q: want x.y.z", s)
	}
	var nums [3]int
	for i := range 3 {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return meloVersion{}, fmt.Errorf("version %q: %q is not a number", s, parts[i])
		}
		nums[i] = n
	}
	v := meloVersion{major: nums[0], minor: nums[1], patch: nums[2]}
	if len(parts) == 3 {
		return v, nil
	}
	stamp, commit, ok := strings.Cut(parts[3], "git.")
	if !ok || len(stamp) != 14 || commit == "" {
		return meloVersion{}, fmt.Errorf("version %q: want the canary form x.y.z.YYYYMMDDHHMMSSgit.commit", s)
	}
	for _, c := range stamp {
		if c < '0' || c > '9' {
			return meloVersion{}, fmt.Errorf("version %q: %q is not a canary stamp", s, stamp)
		}
	}
	for _, c := range commit {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return meloVersion{}, fmt.Errorf("version %q: %q is not a commit hash", s, commit)
		}
	}
	v.canary = true
	v.stamp = stamp
	v.commit = commit
	return v, nil
}

// compareAppVersion orders two versions: by the three numbers first, then
// a canary after the stable release of the same base, then by its stamp.
func compareAppVersion(a, b meloVersion) int {
	if c := cmp.Compare(a.major, b.major); c != 0 {
		return c
	}
	if c := cmp.Compare(a.minor, b.minor); c != 0 {
		return c
	}
	if c := cmp.Compare(a.patch, b.patch); c != 0 {
		return c
	}
	if a.canary != b.canary {
		if a.canary {
			return 1
		}
		return -1
	}
	if !a.canary {
		return 0
	}
	if c := strings.Compare(a.stamp, b.stamp); c != 0 {
		return c
	}
	return strings.Compare(a.commit, b.commit)
}

// newerAppVersion reports whether candidate is newer than current. A canary
// of a base is newer than that base's stable release, and canaries of the
// same base are ordered by their build stamp. A stable release is never
// offered over a canary of the same base.
func newerAppVersion(candidate, current string) (bool, error) {
	cv, err := parseAppVersion(candidate)
	if err != nil {
		return false, err
	}
	cur, err := parseAppVersion(current)
	if err != nil {
		return false, err
	}
	return compareAppVersion(cv, cur) > 0, nil
}

// checkAndroidUpdate asks the selected channel for its release on its own
// goroutine, and posts the outcome to the window.
func (a *app) checkAndroidUpdate() {
	if a.androidCheck.checking {
		return
	}
	a.androidCheckSeq++
	seq := a.androidCheckSeq
	channel := a.updateChannel()
	version := a.update.version
	a.androidCheck = androidUpdateCheck{checking: true}
	a.touch()

	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	userAgent := androidUserAgent(version)
	go func() {
		release, err := androidReleaseClient(ctx, channel, userAgent)
		if err == nil {
			var newer bool
			newer, err = newerAppVersion(release.Version, version)
			if err != nil || !newer {
				release = nil
			}
		}
		a.post(func() {
			a.finishAndroidUpdate(seq, release, err)
		})
	}()
}

// finishAndroidUpdate records what a check found. It runs on the window's
// thread; a result of a channel the user has left is dropped.
func (a *app) finishAndroidUpdate(seq uint64, release *androidUpdate, err error) {
	if seq != a.androidCheckSeq {
		return
	}
	a.androidCheck = androidUpdateCheck{
		available: release,
		lastCheck: time.Now(),
	}
	if err != nil {
		a.androidCheck.err = err.Error()
	}
}

// androidUpdateStatusLine summarizes the Android check for the settings page.
func (a *app) androidUpdateStatusLine() string {
	switch {
	case a.androidCheck.checking:
		return locales.CheckingForUpdates()
	case a.androidCheck.err != "":
		return locales.UpdateCheckFailedPrefix() + a.androidCheck.err
	case a.androidCheck.available != nil:
		return locales.NewVersionPrefix() + a.androidCheck.available.Version + locales.IsAvailableWordSuffix()
	case a.androidCheck.lastCheck.IsZero():
		return locales.NotCheckedYet()
	default:
		return locales.UpToDate()
	}
}
