//go:build android || androidtest

package app

import (
	"context"
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"
)

func TestAndroidUpdateSettings(t *testing.T) {
	origClient := androidReleaseClient
	t.Cleanup(func() { androidReleaseClient = origClient })

	a := newTestApp(t)
	a.update = updateStatus{version: "0.7.0"}
	a.settingsModalOpen = true
	uiQ := queueOnTest(t, a)

	tt := ui.NewTester(a.view, 390, 2400)
	tt.Frame()
	for _, want := range []string{
		locales.SoftwareUpdate(),
		locales.UpdateChannel(),
		locales.UpdateChannelStable(),
		locales.UpdateChannelCanary(),
		locales.CheckForUpdates(),
		locales.NotCheckedYet(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("settings show no %q, texts: %v", want, tt.Texts())
		}
	}
	if tt.HasText(locales.UpdatesUnavailableHint()) {
		t.Fatal("an Android build offers its own update check, not the unavailable hint")
	}
	if _, ok := tt.Find(locales.AutoChecksToggle()); ok {
		t.Fatal("an Android build offers no automatic check it cannot run")
	}
	if tt.HasExactText(a.versionLabel()) {
		t.Fatal("the software update section repeats the static version shown in About")
	}

	if err := tt.Click(locales.UpdateChannelCanary()); err != nil {
		t.Fatalf("choose the canary channel: %v", err)
	}
	if a.settings.UpdateChannel != updateChannelCanary {
		t.Fatalf("UpdateChannel = %q, want canary", a.settings.UpdateChannel)
	}
	if got := loadSettings().UpdateChannel; got != updateChannelCanary {
		t.Fatalf("saved UpdateChannel = %q, want canary", got)
	}

	const canaryVersion = "0.7.0.20261221103755git.76d8cf7"
	checkedChannel := ""
	androidReleaseClient = func(ctx context.Context, channel, agent string) (*androidUpdate, error) {
		checkedChannel = channel
		return &androidUpdate{
			Version:     canaryVersion,
			Channel:     channel,
			DownloadURL: "https://example.com/melo-canary.apk",
			PageURL:     "https://github.com/douglarek/melo/releases/tag/latest",
		}, nil
	}

	tt.Frame()
	if err := tt.Click(locales.CheckForUpdates()); err != nil {
		t.Fatalf("check for updates: %v", err)
	}
	if !a.androidCheck.checking {
		t.Fatal("the check did not start")
	}
	tt.Frame()
	if !tt.HasText(locales.CheckingForUpdates()) {
		t.Fatalf("settings do not say the check runs, texts: %v", tt.Texts())
	}
	waitOnTest(t, uiQ, "the Android update check", func() bool { return !a.androidCheck.lastCheck.IsZero() })
	if checkedChannel != updateChannelCanary {
		t.Fatalf("the check read channel %q, want canary", checkedChannel)
	}
	tt.Frame()
	wantStatus := locales.NewVersionPrefix() + canaryVersion + locales.IsAvailableWordSuffix() +
		fmt.Sprintf(locales.CurrentVersionSuffix(), "0.7.0")
	if !tt.HasText(wantStatus) {
		t.Fatalf("settings show no %q, texts: %v", wantStatus, tt.Texts())
	}
	if !tt.HasText(locales.DownloadUpdate()) {
		t.Fatalf("settings offer no download, texts: %v", tt.Texts())
	}

	if err := tt.Click(locales.DownloadUpdate()); err != nil {
		t.Fatalf("download the update: %v", err)
	}
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != "https://example.com/melo-canary.apk" {
		t.Fatalf("opened URLs = %v", got)
	}
	tt.Frame()
	if !tt.HasText(locales.UpdateDownloadOpened()) {
		t.Fatalf("settings do not confirm the browser was opened, texts: %v", tt.Texts())
	}

	// Choosing the stable channel drops the canary result and saves the choice.
	if err := tt.Click(locales.UpdateChannelStable()); err != nil {
		t.Fatalf("choose the stable channel: %v", err)
	}
	if a.settings.UpdateChannel != updateChannelStable {
		t.Fatalf("UpdateChannel = %q, want stable", a.settings.UpdateChannel)
	}
	tt.Frame()
	if tt.HasText(wantStatus) || tt.HasText(locales.DownloadUpdate()) {
		t.Fatalf("the canary result outlived its channel, texts: %v", tt.Texts())
	}
}

func TestAndroidUpdateIsUpToDate(t *testing.T) {
	origClient := androidReleaseClient
	t.Cleanup(func() { androidReleaseClient = origClient })

	a := newTestApp(t)
	a.update = updateStatus{version: "0.7.0"}
	a.settings.UpdateChannel = updateChannelStable
	a.settingsModalOpen = true
	uiQ := queueOnTest(t, a)
	androidReleaseClient = func(ctx context.Context, channel, agent string) (*androidUpdate, error) {
		return &androidUpdate{
			Version:     "0.7.0",
			Channel:     channel,
			DownloadURL: "https://example.com/melo-0.7.0.apk",
		}, nil
	}

	tt := ui.NewTester(a.view, 390, 2400)
	tt.Frame()
	if err := tt.Click(locales.CheckForUpdates()); err != nil {
		t.Fatalf("check for updates: %v", err)
	}
	waitOnTest(t, uiQ, "the Android update check", func() bool { return !a.androidCheck.lastCheck.IsZero() })
	tt.Frame()
	if !tt.HasText(locales.UpToDate()) {
		t.Fatalf("settings do not say the app is current, texts: %v", tt.Texts())
	}
	if tt.HasText(locales.DownloadUpdate()) {
		t.Fatal("an up-to-date app offers a download")
	}
	if a.androidCheck.available != nil {
		t.Fatalf("an update was offered over the running version: %+v", a.androidCheck.available)
	}
}

func TestAndroidUpdateCheckError(t *testing.T) {
	origClient := androidReleaseClient
	t.Cleanup(func() { androidReleaseClient = origClient })

	a := newTestApp(t)
	a.update = updateStatus{version: "0.7.0"}
	a.settingsModalOpen = true
	uiQ := queueOnTest(t, a)
	androidReleaseClient = func(ctx context.Context, channel, agent string) (*androidUpdate, error) {
		return nil, fmt.Errorf("the network is down")
	}

	tt := ui.NewTester(a.view, 390, 2400)
	tt.Frame()
	if err := tt.Click(locales.CheckForUpdates()); err != nil {
		t.Fatalf("check for updates: %v", err)
	}
	waitOnTest(t, uiQ, "the failed Android update check", func() bool { return !a.androidCheck.lastCheck.IsZero() })
	tt.Frame()
	want := locales.UpdateCheckFailedPrefix() + "the network is down"
	if !tt.HasText(want) {
		t.Fatalf("settings show no %q, texts: %v", want, tt.Texts())
	}
	if !tt.HasText(locales.CheckForUpdates()) {
		t.Fatal("a failed check leaves no way to try again")
	}
}
