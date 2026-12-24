package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/appcontrol"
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
	Notes       string
	SHA256      string
}

// androidUpdateCheck is what the settings page says about the Android
// update check.
type androidUpdateCheck struct {
	checking      bool
	downloading   bool
	progress      int
	err           string
	installStatus string
	apkPath       string
	apkVersion    string
	downloaded    bool
	available     *androidUpdate
	lastCheck     time.Time
	opened        bool
}

// githubRelease is the part of a GitHub release that the update check reads.
type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Body    string `json:"body"`
	Draft   bool   `json:"draft"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Digest             string `json:"digest"`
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
	sha := ""
	if d, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(release.Assets[apk].Digest)), "sha256:"); ok {
		sha = d
	}
	notes := strings.TrimSpace(release.Body)
	if len(notes) > 400 {
		notes = strings.TrimSpace(notes[:400]) + "..."
	}
	return &androidUpdate{
		Version:     version,
		Channel:     channel,
		DownloadURL: downloadURL,
		PageURL:     release.HTMLURL,
		Notes:       notes,
		SHA256:      sha,
	}, nil
}

// downloadAndVerifyAPK downloads an APK to destPath, reporting integer
// percentage progress when Content-Length is known, and verifies its SHA-256
// digest when expectedSHA256 is non-empty.
func downloadAndVerifyAPK(ctx context.Context, downloadURL, expectedSHA256, destPath string, progress func(pct int)) error {
	if !strings.HasPrefix(downloadURL, "https://") && !strings.HasPrefix(downloadURL, "http://127.0.0.1") {
		return errors.New("APK download requires HTTPS")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return err
	}
	resp, err := androidReleaseHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
		return err
	}
	tmp := destPath + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	h := sha256.New()
	buf := make([]byte, 32*1024)
	var written int64
	lastPct := -1
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				_ = f.Close()
				return err
			}
			_, _ = h.Write(buf[:n])
			written += int64(n)
			if progress != nil && resp.ContentLength > 0 {
				pct := int(written * 100 / resp.ContentLength)
				if pct != lastPct {
					lastPct = pct
					progress(pct)
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = f.Close()
			return readErr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if expectedSHA256 != "" {
		got := hex.EncodeToString(h.Sum(nil))
		if !strings.EqualFold(got, expectedSHA256) {
			return fmt.Errorf("SHA-256 mismatch: got %s, want %s", got, expectedSHA256)
		}
	}
	return os.Rename(tmp, destPath)
}

// cleanupStaleAndroidAPKs removes leftover update APK files from previous runs.
func cleanupStaleAndroidAPKs() {
	dir := os.TempDir()
	for _, pat := range []string{"melo-update-*.apk", "melo-update-*.apk.part"} {
		matches, _ := filepath.Glob(filepath.Join(dir, pat))
		for _, path := range matches {
			_ = os.Remove(path)
		}
	}
}

// formatInstallError maps native installer error codes to localized messages.
func formatInstallError(errMsg string) string {
	switch {
	case strings.Contains(errMsg, "NeedInstallPermission"):
		return locales.UpdateInstallPermissionNeeded()
	case strings.Contains(errMsg, "NoConfirmIntent"):
		return locales.UpdateNoConfirmIntent()
	case strings.Contains(errMsg, "OpenInstallerFailed"):
		return locales.UpdateInstallFailedPrefix() + errMsg
	default:
		return errMsg
	}
}

// installAndroidUpdate downloads the available APK into app cache, verifies
// its SHA-256 when provided, and hands it to Android's PackageInstaller.
func (a *app) installAndroidUpdate() {
	update := a.androidCheck.available
	if update == nil || a.androidCheck.downloading {
		return
	}
	dest := filepath.Join(os.TempDir(), "melo-update-"+update.Version+".apk")
	// Reuse an already-downloaded APK for this version (e.g. after returning
	// from System Settings to grant "Install unknown apps").
	if a.androidCheck.apkVersion == update.Version && a.androidCheck.apkPath == dest {
		if info, err := os.Stat(dest); err == nil && info.Size() > 0 {
			a.androidCheck.err = ""
			a.androidCheck.installStatus = locales.UpdateOpeningInstaller()
			a.touch()
			go func() {
				err := appcontrol.InstallAPK(dest)
				a.post(func() {
					if err != nil {
						a.androidCheck.installStatus = ""
						a.androidCheck.err = formatInstallError(err.Error())
					}
				})
			}()
			return
		}
	}
	a.androidCheck.downloading = true
	a.androidCheck.progress = 0
	a.androidCheck.err = ""
	a.androidCheck.installStatus = ""
	a.androidCheck.downloaded = false
	a.androidCheck.opened = false
	a.touch()
	seq := a.androidCheckSeq
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		err := downloadAndVerifyAPK(ctx, update.DownloadURL, update.SHA256, dest, func(pct int) {
			a.post(func() {
				if a.androidCheckSeq == seq {
					a.androidCheck.progress = pct
				}
			})
		})
		downloaded := err == nil
		if err == nil {
			err = appcontrol.InstallAPK(dest)
		}
		a.post(func() {
			if a.androidCheckSeq != seq {
				return
			}
			a.androidCheck.downloading = false
			if downloaded {
				a.androidCheck.downloaded = true
				a.androidCheck.apkPath = dest
				a.androidCheck.apkVersion = update.Version
				a.androidCheck.progress = 100
			}
			if err != nil {
				a.androidCheck.installStatus = ""
				a.androidCheck.err = formatInstallError(err.Error())
				return
			}
			a.androidCheck.installStatus = locales.UpdateDownloadedOpeningInstaller()
		})
	}()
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
		return availableVersionStatus(a.androidCheck.available.Version, a.update.version)
	case a.androidCheck.lastCheck.IsZero():
		return locales.NotCheckedYet()
	default:
		return locales.UpToDate()
	}
}
