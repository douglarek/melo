package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/internal/player"
	"github.com/douglarek/melo/internal/ytmusic"
	"github.com/douglarek/melo/locales"
)

func TestCloseToTraySetting(t *testing.T) {
	a := newTestApp(t)
	a.settingsModalOpen = true
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()

	if err := tt.Click("保持在菜单栏"); err != nil {
		t.Fatalf("select tray mode: %v", err)
	}
	if !a.settings.CloseToTray {
		t.Fatal("CloseToTray was not enabled")
	}
	if err := tt.Click("退出应用"); err != nil {
		t.Fatalf("select exit mode: %v", err)
	}
	if a.settings.CloseToTray {
		t.Fatal("CloseToTray was not disabled")
	}
}

// The desktop settings keep the solid accent-filled choices they had before
// Material 3; the tonal controls are Android's.
func TestDesktopSettingsUseAccentChoices(t *testing.T) {
	if androidUI {
		t.Skip("Android settings use the material tonal choices")
	}
	a := newTestApp(t)
	a.settingsModalOpen = true
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()

	want := a.pal.accent
	for _, label := range []string{locales.LanguageSystem(), "1G"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("settings are missing %q", label)
		}
		got := tt.Image().RGBAAt(int(r.X-20), int(r.Y+r.H/2))
		if got.R != want.R || got.G != want.G || got.B != want.B || got.A != want.A {
			t.Fatalf("the selected %q choice is %v, want the desktop accent %v", label, got, want)
		}
	}
}

func TestWriteFileAtomicReplacesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"old":true}`), 0o600); err != nil {
		t.Fatalf("write old: %v", err)
	}
	if err := writeFileAtomic(path, []byte(`{"new":true}`)); err != nil {
		t.Fatalf("atomic write: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) != `{"new":true}` {
		t.Fatalf("file = %q, want the new contents", data)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temporary file left: %v", err)
	}
}

func TestDefaultSettings(t *testing.T) {
	s := defaultSettings()
	if !s.CloseToTray {
		t.Fatal("CloseToTray should default to true")
	}
	if s.CacheMB != 1024 {
		t.Fatalf("CacheMB = %d, want 1024", s.CacheMB)
	}
	if !s.TrackNotifications {
		t.Fatal("TrackNotifications should default to true")
	}
}

func TestCacheSizeSetting(t *testing.T) {
	a := newTestApp(t)
	a.settingsModalOpen = true
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()

	if err := tt.Click("2G"); err != nil {
		t.Fatalf("select 2G: %v", err)
	}
	if a.settings.CacheMB != 2048 {
		t.Fatalf("CacheMB = %d, want 2048", a.settings.CacheMB)
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("select off: %v", err)
	}
	if a.settings.CacheMB != 0 {
		t.Fatalf("CacheMB = %d, want 0", a.settings.CacheMB)
	}
}

func TestTrackNotificationsSetting(t *testing.T) {
	a := newTestApp(t)
	a.settingsModalOpen = true
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()

	if err := tt.Click("切歌时显示桌面通知"); err != nil {
		t.Fatalf("toggle notifications: %v", err)
	}
	if a.settings.TrackNotifications {
		t.Fatal("notifications were not disabled")
	}
	if err := tt.Click("切歌时显示桌面通知"); err != nil {
		t.Fatalf("toggle notifications back: %v", err)
	}
	if !a.settings.TrackNotifications {
		t.Fatal("notifications were not enabled")
	}
}

// TestOpenSettingsCountsTheWholeCache checks that the size the settings window
// reports is what the disk holds: the audio of tracks, the covers and what a
// download left behind, not the audio alone.
func TestClearCacheKeepsPlayingTrack(t *testing.T) {
	a := newTestApp(t)
	dir := filepath.Join(t.TempDir(), "cache")
	cache := player.NewCache(dir, 1<<30)
	a.pl.Cache = cache
	started := make(chan struct{})
	a.pl.Resolve = func(ctx context.Context, _ ytmusic.Track) (*ytmusic.StreamInfo, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	a.pl.SetQueue([]ytmusic.Track{{ID: "active", Title: "Active"}}, 0)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the player did not try to resolve the active track")
	}

	active := []string{
		filepath.Join(dir, "active.mp4"),
	}
	dropped := []string{
		filepath.Join(dir, "other.mp4"),
	}
	for _, path := range append(append([]string{}, active...), dropped...) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	a.settingsModalOpen = true
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("清理缓存"); err != nil {
		t.Fatalf("clear cache: %v", err)
	}

	for _, path := range active {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("kept file %s: %v", path, err)
		}
	}
	for _, path := range dropped {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("file %s was kept", path)
		}
	}
}

func TestOpenSettingsCountsTheWholeCache(t *testing.T) {
	a := newTestApp(t)
	cacheDir := filepath.Join(t.TempDir(), "cache")
	cache := player.NewCache(cacheDir, 1<<30)
	files := map[string]int{
		filepath.Join(cacheDir, "a.mp4"):           3,
		filepath.Join(cache.ArtworkDir(), "c.jpg"): 7,
		filepath.Join(cacheDir, "d.mp4.part"):      11,
	}
	for path, size := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	a.pl.Cache = cache

	a.openSettings()

	if !a.settingsModalOpen {
		t.Fatal("the settings window was not opened")
	}
	if got, want := cache.Size(), int64(21); got != want {
		t.Fatalf("the cache reports %d bytes, want %d", got, want)
	}
}

// TestBootTakesSavedSettings: the window's signals start from the file, not
// from the defaults they would hold if they were made before it is read.
func TestBootTakesSavedSettings(t *testing.T) {
	dir := t.TempDir()
	oldUserDataDir := userDataDir
	userDataDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { userDataDir = oldUserDataDir })

	saved := defaultSettings()
	saved.TrackNotifications = true
	saved.CheckUpdates = true
	saved.Language = "en"
	saved.save()

	a := newApp(t.Context(), func() {})
	if !a.trackNotifSig.Peek() {
		t.Fatal("the notification checkbox started off over a setting that is on")
	}
	if !a.checkUpdatesSig.Peek() {
		t.Fatal("the update checkbox started off over a setting that is on")
	}
	if a.settings.Language != "en" {
		t.Fatalf("language = %q, want the saved one", a.settings.Language)
	}
}

// TestNotificationCheckboxSavesChoice: toggling the checkbox keeps the
// choice in the file the next launch reads.
func TestNotificationCheckboxSavesChoice(t *testing.T) {
	a := newTestApp(t)
	a.settings.TrackNotifications = true
	a.trackNotifSig.Set(true)

	tt := ui.NewTester(a.view, 1200, 800)
	for range 3 {
		tt.Frame()
	}
	a.openSettings()
	for range 3 {
		tt.Frame()
	}
	if err := tt.Click(locales.NotificationsToggle()); err != nil {
		t.Fatalf("click the notification checkbox: %v", err)
	}
	tt.Frame()
	if a.settings.TrackNotifications {
		t.Fatal("the checkbox did not turn the setting off")
	}
	saved := loadSettings()
	if saved.TrackNotifications {
		t.Fatal("the choice did not reach the file")
	}
}

// TestSidebarShowsLikedSongsWithoutPlaylists: an account that syncs no
// playlists of its own still has the liked songs the web app shows.
func TestSidebarShowsLikedSongsWithoutPlaylists(t *testing.T) {
	old := browseLikedSongs
	browseLikedSongs = func(ctx context.Context) (*ytmusic.Playlist, error) {
		return &ytmusic.Playlist{ID: "LM", Title: "赞过的音乐"}, nil
	}
	t.Cleanup(func() { browseLikedSongs = old })

	a := newTestApp(t)
	a.profile = &ytmusic.Profile{Name: "xin"}
	a.libraryPlaylists = nil

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click(locales.LikedMusicCached()); err != nil {
		t.Fatalf("click the liked songs: %v", err)
	}
	tt.Frame()
	if a.route.page != pageLiked {
		t.Fatalf("route = %+v, want the liked songs page", a.route)
	}
}

// TestSignInDoesNotWaitOnTheAccountBeforesLoad: a library load in flight
// when another account signs in neither leaves the sidebar syncing nor
// replaces what the new account loaded.
func TestSignInDoesNotWaitOnTheAccountBeforesLoad(t *testing.T) {
	firstStarted := make(chan struct{})
	release := make(chan struct{})
	var calls int

	oldPlaylists, oldItems, oldLiked := browseLibraryPlaylists, browseLibraryItems, browseLikedPlaylist
	t.Cleanup(func() {
		browseLibraryPlaylists, browseLibraryItems, browseLikedPlaylist = oldPlaylists, oldItems, oldLiked
	})
	browseLibraryPlaylists = func(ctx context.Context) ([]ytmusic.PlaylistItem, error) {
		calls++
		if calls == 1 {
			close(firstStarted)
			<-release
			return []ytmusic.PlaylistItem{{ID: "old", Title: "旧账号"}}, nil
		}
		return []ytmusic.PlaylistItem{{ID: "new", Title: "新账号"}}, nil
	}
	browseLibraryItems = func(ctx context.Context) ([]ytmusic.CardItem, error) { return nil, nil }
	browseLikedPlaylist = func(ctx context.Context) (*ytmusic.Playlist, error) { return nil, nil }

	a := newTestApp(t)
	uiQ := queueOnTest(t, a)
	a.profile = &ytmusic.Profile{Name: "old"}
	a.loadLibrary()
	<-firstStarted

	// The user signs in as another account while the first load is out.
	a.advanceAccount()
	a.libraryLoading = false
	a.likedLoading = false
	a.profile = &ytmusic.Profile{Name: "new"}
	a.loadLibrary()

	waitOnTest(t, uiQ, "the new account's library", func() bool {
		return !a.libraryLoading && len(a.libraryPlaylists) == 1 && a.libraryPlaylists[0].ID == "new"
	})

	// The stale load comes back: it must leave the new one alone.
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for len(uiQ) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	drainOnTest(t, uiQ)
	if got := a.libraryPlaylists[0].ID; got != "new" {
		t.Fatalf("the account before replaced the library: %q", got)
	}
	if a.libraryLoading {
		t.Fatal("the sidebar keeps syncing")
	}
}
