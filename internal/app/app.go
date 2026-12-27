package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/appcontrol"
	"github.com/douglarek/melo/internal/player"
	"github.com/douglarek/melo/internal/widget"
	"github.com/douglarek/melo/internal/ytmusic"
)

type pageKind int

const (
	pageHome pageKind = iota
	pageExplore
	pageLibrary
	pageCharts
	pagePlaylist
	pageAlbum
	pageArtist
	pageArtistSongs
	pageSearch
	pageLiked
	pageCategory
	pageSection
)

// paneKind is a tab of the Now Playing view: the pane it shows beside the
// cover.
type paneKind int

const (
	paneLyrics paneKind = iota
	paneQueue
	paneRelated
)

type route struct {
	page   pageKind
	id     string
	params string
	query  string
	kind   ytmusic.SearchType
}

// listPager is what a song list gives the app: where it shows its rows, and
// how to scroll them.
type listPager interface {
	ScrollTo(i int, align style.Alignment, a ...ui.Animation)
	ScrollToEnd()
	Visible() (first, last int)
}

type app struct {
	win    *mygo.Window
	postFn func(func())
	// gen versions what the window shows: the regions the view builds inside
	// ui.DynamicOn read it, and are made anew when touch bumps it. The model
	// stays in the plain fields below, as the immediate view read it.
	gen      *ui.Signal[uint64]
	listEl   listPager
	posSig   *ui.Signal[float64]
	volSig   *ui.Signal[float64]
	seekHeld bool
	// mnpTitle is the song the phone's player bar shows, and mnpTitleStart
	// when its title began to scroll: a rebuild keeps the scroll in step.
	mnpTitle      string
	mnpTitleStart time.Time
	// detailTitle is the title the current detail header scrolls, and
	// detailTitleStart when that scroll began.
	detailTitle      string
	detailTitleStart time.Time
	shelfEls         []ui.Element
	pageEl           ui.Element
	pl               *player.Player
	art              *artCache
	artPins          map[string]bool
	pal              palette
	settings         settings
	update           updateStatus
	// androidCheck is the state of the Android release check, and
	// androidCheckSeq tells a finished check apart from one whose channel
	// has changed since it started.
	androidCheck    androidUpdateCheck
	androidCheckSeq uint64
	// updateOn mirrors settings.CheckUpdates for updateLoop, which reads it
	// from its own goroutine; updateWake pokes that loop when the switch
	// moves.
	updateOn       atomic.Bool
	updateWake     chan struct{}
	route          route
	history        []route
	forwardHistory []route

	// Profile & Auth
	profile          *ytmusic.Profile
	accountModalOpen bool
	loginWin         *mygo.Window
	loginSession     *mygo.Session
	authMu           sync.Mutex
	authAttempt      uint64
	authErr          string
	playbackErr      string
	notice           string

	// Persistence
	saveMu    sync.Mutex
	saveTimer *time.Timer

	// Application lifetime
	ctx           context.Context
	cancel        context.CancelFunc
	accountMu     sync.Mutex
	accountGen    uint64
	accountCtx    context.Context
	accountCancel context.CancelFunc
	pot           *potProvider

	// Settings modal
	settingsModalOpen bool
	settingsScroll    *ui.ScrollState
	trackNotifSig     *ui.Signal[bool]
	checkUpdatesSig   *ui.Signal[bool]

	// Playlist picker modal
	playlistPickerOpen     bool
	playlistPickerTrack    ytmusic.Track
	playlistPickerBusy     bool
	playlistPickerBusyText string
	playlistPickerErr      string
	playlistPickerSeq      uint64
	playlistName           *ui.Signal[string]
	playlistPickerScroll   *ui.ScrollState

	// Caching queue: what the user asked to keep, the songs downloading
	// now, and the ones waiting their turn.
	cacheMu      sync.Mutex
	cacheSaveMu  sync.Mutex
	cacheWait    []ytmusic.Track
	cacheQueued  map[string]bool
	cacheActive  map[string]*cacheJob
	cacheRunning int
	cacheResume  bool
	cacheSig     *ui.Signal[uint64]
	// cacheAudioSet caches the set of track IDs whose .mp4 file exists on disk
	// so song-row badges do one os.ReadDir per cache mutation instead of os.Stat per row.
	cacheAudioSet map[string]struct{}
	cacheAudioSig uint64
	cacheAudioGen uint64
	cacheNote     *mygo.Notification
	cacheNoteKey  string

	// Content data
	homeSections     []ytmusic.Section
	homeChips        []ytmusic.HomeChip
	homeParams       string
	homeContinuation string
	homeLoading      bool
	homeMoreLoading  bool
	homeMoreFailed   bool
	homeGen          uint64
	exploreSections  []ytmusic.Section
	exploreLoading   bool
	chartsSections   []ytmusic.Section
	chartsLoading    bool
	chartCountries   []ytmusic.ChartCountry
	chartCountry     *ui.Signal[string]
	chartsGen        int

	playlists       map[string]*ytmusic.Playlist
	albums          map[string]*ytmusic.Album
	albumLoading    map[string]bool
	artists         map[string]*ytmusic.Artist
	artistLoading   map[string]bool
	searches        map[route]*ytmusic.SearchResult
	searchLoading   map[route]bool
	categories      map[string]*ytmusic.Category
	categoryLoading map[string]bool
	more            map[string]ytmusic.Section
	scrolled        map[string]*ui.ScrollState
	listScrolls     map[string]*ui.ScrollState
	moodPages       map[string]int
	loadingMore     map[string]bool
	contentScroll   *ui.ScrollState

	pullRaw        float32
	pullAt         time.Time
	pullWasDownAt  time.Time
	pullFired      bool
	pullRefreshing bool
	pullRoute      route
	// pullSig is the native pull-to-refresh indicator on touch screens, as
	// MyGo's PullToRefresh binds it; pullTouch says a finger's pull started
	// the refresh it shows. The desktop wheel's pull is pullScroll's.
	pullSig   *ui.Signal[bool]
	pullTouch bool

	// navDX and navDY accumulate a horizontal trackpad gesture; navAt is its
	// last event, and navFired keeps one gesture to one navigation.
	navDX, navDY  float32
	navAt         time.Time
	navFired      bool
	liked         []ytmusic.Track
	likedSet      map[string]struct{}
	likedSetLen   int
	likedSetFirst string
	// likedLoading says the liked songs are being fetched, so a page
	// waiting for them shows a spinner rather than an empty list.
	likedLoading bool
	// The loads count themselves, so a callback of an account that moved on
	// clears the flag it set without touching a newer load's.
	libraryLoad uint64
	likedLoad   uint64
	tray        *mygo.Tray
	trayErr     error
	quitting    bool

	libraryPlaylists   []ytmusic.PlaylistItem
	playlistRefreshing map[string]bool
	playlistFilling    map[string]bool
	playlistGen        map[string]uint64
	playlistSeq        uint64
	libraryItems       []ytmusic.CardItem
	libraryLoading     bool
	libraryFilter      string

	// Search UI
	searchInput  ui.Element
	searchQuery  *ui.Signal[string]
	searchFilter ytmusic.SearchType

	// Now Playing UI
	nowPlayingOpen    bool
	navMenuOpen       bool
	lyrics            *ytmusic.Lyrics
	lyricsLoading     bool
	lyricsLastVideoID string
	npLyricScroll     *ui.ScrollState
	npQueueScroll     *ui.ScrollState
	npRelatedScroll   *ui.ScrollState
	npLyricsManual    bool
	npPane            paneKind
	npMobileExpanded  bool
	npPaneDir         int
	navDir            int
	lastPageKey       string
	npShown           *ui.Signal[bool]
	navShown          *ui.Signal[bool]
	pageSig           *ui.Signal[uint64]
	lyricSig          *ui.Signal[uint64]
	npQueueJump       bool
	relatedVideoID    string
	relatedSections   []ytmusic.Section
	relatedLoading    bool
	relatedLoaded     bool
	npButtonTheme     mygo.ThemeSource
	mediaTrackID      string
	mediaArtwork      string
	mediaDuration     time.Duration
	mediaLiked        bool
	mediaSuppressed   bool
	widgets           widget.Widgets
	widgetInitDone    bool
	widgetsReady      bool
	widgetTrackID     string
	widgetArtwork     string
	widgetPlaying     bool
	widgetLiked       bool
	widgetDurMs       int64
	widgetPosMs       int64
	chromeSig         *ui.Signal[uint64]
	offline           *ui.Signal[bool]
	appInactive       bool
	// The mini player's album disc turns only while the app shows and the
	// music plays.
	discSpinAngle  float32
	discSpinAt     time.Time
	discSpinTrack  string
	discSpinning   bool
	resumeOnOnline bool
	// npDrag is where a pull-down has moved Now Playing from its place.
	npDrag        *ui.Signal[ui.Point]
	uiActive      bool
	uiLoading     bool
	uiTrackID     string
	uiQueueKey    uint64
	memoryTimer   *time.Timer
	notifyTrackID string
	notifySeq     atomic.Int64
}

func (a *app) currentAccount() (uint64, context.Context) {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	if a.accountCtx == nil {
		parent := a.ctx
		if parent == nil {
			parent = context.Background()
		}
		a.accountCtx, a.accountCancel = context.WithCancel(parent)
	}
	return a.accountGen, a.accountCtx
}

func (a *app) isAccountCurrent(gen uint64) bool {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	return a.accountGen == gen
}

func (a *app) advanceAccount() uint64 {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.accountGen++
	if a.accountCancel != nil {
		a.accountCancel()
	}
	parent := a.ctx
	if parent == nil {
		parent = context.Background()
	}
	a.accountCtx, a.accountCancel = context.WithCancel(parent)
	return a.accountGen
}

func (a *app) nextPlaylistGen(key string) uint64 {
	if a.playlistGen == nil {
		a.playlistGen = map[string]uint64{}
	}
	a.playlistSeq++
	a.playlistGen[key] = a.playlistSeq
	return a.playlistSeq
}

func (a *app) currentPlaylistGen(key string) uint64 {
	return a.playlistGen[key]
}

func (a *app) isPlaylistGenCurrent(key string, gen uint64) bool {
	return a.playlistGen[key] == gen
}

// bindPlayer wires the player to the app: a change of what it plays or of the
// sound, a move of the sound alone, a failure, and a duration it resolved.
func (a *app) bindPlayer() {
	a.pl.Changed = func() {
		cur := a.pl.Current()
		active := a.pl.Active()
		loading := a.pl.Loading()
		trackID := ""
		if cur != nil {
			trackID = cur.ID
		}
		qk := queueKey(a.pl.Queue())
		a.postQuiet(func() {
			if active != a.uiActive || loading != a.uiLoading {
				// The bar draws its play button and its loading line from
				// these, so it redraws alone when either moves.
				a.uiActive, a.uiLoading = active, loading
				a.chromeSig.Update(func(n uint64) uint64 { return n + 1 })
			}
			a.syncPlayerSignals()
			a.publishNowPlaying()
			if trackID == a.uiTrackID && qk == a.uiQueueKey {
				// A track that started, ended or failed to load moved the
				// sound, not the layout: the bar follows its signal.
				return
			}
			a.uiTrackID, a.uiQueueKey = trackID, qk
			a.maybeNotifyTrack(cur)
			a.syncNowPlayingLyrics()
			a.touch()
		})
		a.scheduleSavePlayerSession()
	}
	a.pl.Progress = func() {
		// A seek or a volume moves the sound alone: no layout follows it.
		a.postQuiet(func() {
			a.syncPlayerSignals()
			a.publishNowPlaying()
		})
	}
	a.pl.Error = func(id string, err error) {
		// Posted, so the bar leaves the state the load put it in and the
		// window shows why the track did not play.
		a.post(func() {
			slog.Error("playback failed", "track", id, "error", err)
			if errors.Is(err, ytmusic.ErrUnavailable) {
				a.playbackErr = locales.PlaybackUnavailable()
			} else {
				a.playbackErr = locales.PlaybackFailed()
			}
		})
	}
	a.pl.DurationResolved = func(id string, durationMs int64) {
		a.post(func() {
			a.applyResolvedDuration(id, durationMs)
		})
	}
}

func (a *app) post(fn func()) {
	wrapped := func() {
		fn()
		a.touch()
	}
	if a.postFn != nil {
		a.postFn(wrapped)
		return
	}
	if a.win == nil {
		return
	}
	a.win.Update(wrapped)
}

// initView makes the state the window's regions read: the version they follow,
// the player's position, and the choices its widgets bind.
func (a *app) initView() {
	a.gen = ui.NewSignal(uint64(0))
	a.posSig = ui.NewSignal(float64(0))
	a.npShown = ui.NewSignal(false)
	a.navShown = ui.NewSignal(false)
	a.pageSig = ui.NewSignal(uint64(0))
	a.lyricSig = ui.NewSignal(uint64(0))
	a.chromeSig = ui.NewSignal(uint64(0))
	a.cacheSig = ui.NewSignal(uint64(0))
	if a.cacheQueued == nil {
		a.cacheQueued = map[string]bool{}
	}
	if a.cacheActive == nil {
		a.cacheActive = map[string]*cacheJob{}
	}
	a.volSig = ui.NewSignal(float64(0))
	a.offline = ui.NewSignal(false)
	a.npDrag = ui.NewSignal(ui.Point{})
	a.chartCountry = ui.NewSignal("")
	a.searchQuery = ui.NewSignal("")
	a.trackNotifSig = ui.NewSignal(a.settings.TrackNotifications)
	a.checkUpdatesSig = ui.NewSignal(a.settings.CheckUpdates)
	a.contentScroll = ui.NewScrollState()
	a.playlistName = ui.NewSignal("")
	a.playlistPickerScroll = ui.NewScrollState()
	a.settingsScroll = ui.NewScrollState()
	a.pullSig = ui.NewSignal(false)
	a.npLyricScroll = ui.NewScrollState()
	a.npQueueScroll = ui.NewScrollState()
	a.npRelatedScroll = ui.NewScrollState()
	if a.scrolled == nil {
		a.scrolled = map[string]*ui.ScrollState{}
	}
	if a.listScrolls == nil {
		a.listScrolls = map[string]*ui.ScrollState{}
	}
	if a.moodPages == nil {
		a.moodPages = map[string]int{}
	}
}

// postQuiet runs fn on the window's thread, without marking what it shows
// out of date: for what a signal carries on its own.
func (a *app) postQuiet(fn func()) {
	if a.postFn != nil {
		a.postFn(fn)
		return
	}
	if a.win == nil {
		return
	}
	a.win.Update(fn)
}

// touch makes the regions the window builds anew: they read gen, so the next
// frame rebuilds them. It runs on the window's thread.
func (a *app) touch() {
	if a.gen == nil {
		a.initView()
	}
	a.syncTouchPull()
	a.syncNowPlayingWindowButtons()
	a.syncMediaArtwork()
	a.gen.Update(func(n uint64) uint64 { return n + 1 })
	// What Now Playing covers waits: the page and the sidebar follow this
	// signal, which catches up when the layer leaves.
	if !a.nowPlayingOpen {
		a.pageSig.Set(a.gen.Peek())
	}
	a.syncPredictiveBack()
}

// newApp makes the app, and reads the settings before the window's signals
// take their values from them: a signal made first would say the defaults,
// as the notification checkbox did over a setting that was already on.
func newApp(ctx context.Context, cancel context.CancelFunc) *app {
	a := &app{
		ctx:             ctx,
		cancel:          cancel,
		updateWake:      make(chan struct{}, 1),
		playlists:       map[string]*ytmusic.Playlist{},
		albums:          map[string]*ytmusic.Album{},
		albumLoading:    map[string]bool{},
		artists:         map[string]*ytmusic.Artist{},
		artistLoading:   map[string]bool{},
		searches:        map[route]*ytmusic.SearchResult{},
		searchLoading:   map[route]bool{},
		categories:      map[string]*ytmusic.Category{},
		categoryLoading: map[string]bool{},
		more:            map[string]ytmusic.Section{},
		scrolled:        map[string]*ui.ScrollState{},
		listScrolls:     map[string]*ui.ScrollState{},
		moodPages:       map[string]int{},
		loadingMore:     map[string]bool{},
		route:           route{page: pageHome},
	}
	a.settings = loadSettings()
	a.initView()
	return a
}

// Run boots the application and launches the main window.
func Run() error {
	// claim the lock before initialising plugins, services or UI so a second
	// launch hands over and exits fast
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	useUpdatePlugin()
	mygo.Bind(&Pot{client: newPotClient()})
	ctx, cancel := context.WithCancel(context.Background())
	a := newApp(ctx, cancel)

	// runs on the main thread inside WithActivationToken, so raising here
	// keeps the launcher's Wayland focus token
	mygo.App.OnSecondInstance(func([]string, string) {
		a.raiseWindow()
	})

	mygo.App.WhenReady(func() {
		secureUserDataDir()
		// Drop cookies that older builds left in the persistent WebView
		// session, once: the app's own session lives in session.json, and the
		// clear opens WebKit's network process, which stays for the run.
		if !webViewCleared() {
			go func() {
				if err := mygo.DefaultSession().ClearData(mygo.SiteDataAll); err != nil {
					return
				}
				secureUserDataDir()
				markWebViewCleared()
			}()
		}
		a.applyLanguage()
		a.settings.applyAppearance()

		// Cache setup
		cacheDir, _ := mygo.App.Path(mygo.PathCache)
		if cacheDir == "" {
			cacheDir = "/tmp/melo-cache"
		} else {
			cacheDir = filepath.Join(cacheDir, "melo")
		}
		limit := cacheLimitBytes(a.settings.CacheMB)
		songCache := player.NewCache(cacheDir, limit)
		if freed := songCache.Migrate(); freed > 0 {
			slog.Debug("removed stale cache files", "freed", formatBytes(freed))
		}
		if limit == 0 {
			songCache.Clear()
		} else {
			songCache.Prune()
		}

		a.art = newArtCache(a.post, songCache.ArtworkDir())
		a.pot = newPOTProvider()
		ytmusic.DefaultClient.SetTVPlayerSolver(a.pot)
		a.pl = player.New(a.post)
		a.pl.SetContext(a.ctx)
		a.pl.Cache = songCache
		a.bindPlayer()

		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:          "Melo",
			Width:          1200,
			Height:         800,
			MinWidth:       920,
			MinHeight:      620,
			StateKey:       "main",
			TitleBarStyle:  mygo.TitleBarHidden,
			TitleBarHeight: 52,
			// The desktop's own buttons come from another icon theme than
			// the rest of COSMIC here, so the header draws one set itself.
			HideWindowButtons:    ownWindowButtons(),
			TrafficLightPosition: &mygo.Point{X: 18, Y: 18},
			Vibrancy:             mygo.VibrancySidebar,
			BackgroundColor:      "light-dark(#ffffff, #030303)",
			Content:              ui.View(a.view),
		})
		a.setupAndroidHooks()

		// Updates first: the menus drop their check item for a build that
		// cannot install one, and need to know which build this is.
		a.setupUpdates()
		a.setMenu()
		a.setupMediaKeys()
		a.setupTray()
		// The drawn buttons show the window's state: redraw them when it
		// changes by another way, as a double click or the menu.
		a.win.OnMaximize(func() { a.post(func() {}) })
		a.win.OnUnmaximize(func() { a.post(func() {}) })
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.settings.CloseToTray && a.tray != nil && !a.quitting {
				e.PreventDefault()
				a.win.Hide()
				a.releaseMemorySoon()
				return
			}
			if a.pot != nil {
				a.pot.close()
			}
		})
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
			a.quitting = true
		})
		mygo.App.OnActivate(func(hasVisibleWindows bool) {
			if a.win == nil || a.win.IsDestroyed() || hasVisibleWindows {
				return
			}
			if a.win.IsMinimized() {
				a.win.Restore()
			}
			a.win.Show()
			a.win.Focus()
		})
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			if a.cancel != nil {
				a.cancel()
			}
			a.advanceAccount()
			if a.pl != nil {
				a.pl.CloseAsync()
			}
			if a.tray != nil {
				a.tray.Destroy()
			}
			if a.pot != nil {
				a.pot.close()
			}
			mygo.NowPlaying.Clear()
			a.savePlayerSession()
			if a.pl != nil && a.pl.Cache != nil && a.pl.Cache.Limit() == 0 {
				a.pl.Cache.Clear()
			}
		})
		a.restoreCacheQueue()
		a.restorePlayerSession()
		a.boot()
		go a.playerTickerLoop(a.ctx)
		go a.maintenanceLoop(a.ctx)
		go a.updateLoop(a.ctx)
	})

	err := mygo.App.Run()
	if a.pl != nil {
		a.pl.Wait()
		if a.pl.Cache != nil && a.pl.Cache.Limit() == 0 {
			a.pl.Cache.Clear()
		}
	}
	return err
}

// raiseWindow brings the window the user was last in back into view, without
// touching playback or navigation: the login window while it is the one open,
// the main window otherwise.
func (a *app) raiseWindow() {
	w := a.loginWin
	if w == nil || w.IsDestroyed() || !w.IsVisible() {
		w = a.win
	}
	if w == nil || w.IsDestroyed() {
		return
	}
	if !w.IsVisible() {
		w.Show()
	}
	if w.IsMinimized() {
		w.Restore()
	}
	w.Focus()
}

func (a *app) boot() {
	gen, acctCtx := a.currentAccount()
	a.homeLoading = true
	a.homeGen++
	homeGen := a.homeGen
	go func() {
		// Restore user session
		ctx, cancel := context.WithTimeout(acctCtx, 10*time.Second)
		defer cancel()

		sess, err := ytmusic.LoadSession()
		var prof *ytmusic.Profile
		if err == nil && sess != nil {
			if sess.Profile != nil {
				prof = sess.Profile
			} else {
				p, _ := ytmusic.DefaultClient.Account(ctx)
				prof = p
			}
		}
		// A home-screen widget may have queued a play/pause/like control
		// while the process was gone. Run it only now that the player
		// session and account are both restored.
		a.post(func() {
			a.widgetsReady = true
			a.applyPendingWidgetAction()
		})

		// Load home sections
		home, _ := ytmusic.DefaultClient.BrowseHomePage(ctx, "")

		a.post(func() {
			if !a.isAccountCurrent(gen) || homeGen != a.homeGen {
				return
			}
			a.profile = prof
			if a.profile != nil {
				a.restoreLibraryCache()
				a.loadLibrary()
			}
			if home != nil {
				a.homeSections = home.Sections
				a.homeContinuation = home.Continuation
				a.homeChips = home.Chips
				a.homeParams = selectedHomeChipParams(home.Chips)
			}
			a.homeLoading = false
			if a.homeContinuation != "" {
				a.loadMoreHome()
			}
		})
	}()
}

// The library's fetches, seams the tests stub.
var (
	browseLibraryPlaylists = func(ctx context.Context) ([]ytmusic.PlaylistItem, error) {
		return ytmusic.DefaultClient.BrowseLibraryPlaylists(ctx)
	}
	browseLibraryItems = func(ctx context.Context) ([]ytmusic.CardItem, error) {
		return ytmusic.DefaultClient.BrowseLibrary(ctx)
	}
	browseLikedPlaylist = func(ctx context.Context) (*ytmusic.Playlist, error) {
		return ytmusic.DefaultClient.BrowseLikedSongs(ctx)
	}
)

func (a *app) loadLibrary() {
	if a.profile == nil || a.libraryLoading {
		return
	}
	gen, acctCtx := a.currentAccount()
	a.libraryLoading = true
	a.libraryLoad++
	load := a.libraryLoad
	// Read the fetches before the goroutine starts: a test that puts them
	// back when the test ends must not race the load it started.
	playlistsFn, itemsFn, likedFn := browseLibraryPlaylists, browseLibraryItems, browseLikedPlaylist
	go func() {
		ctx, cancel := context.WithTimeout(acctCtx, 15*time.Second)
		defer cancel()

		playlists, _ := playlistsFn(ctx)
		items, _ := itemsFn(ctx)
		liked, _ := likedFn(ctx)

		a.post(func() {
			// The load that set the flag clears it, even when the account
			// moved on meanwhile: a sign-in during the sync must not leave
			// the sidebar saying it syncs for good.
			if a.libraryLoad == load {
				a.libraryLoading = false
			}
			if !a.isAccountCurrent(gen) || a.profile == nil {
				return
			}
			updated := false
			if len(playlists) > 0 {
				a.libraryPlaylists = playlists
				updated = true
			}
			if len(items) > 0 {
				a.libraryItems = items
				updated = true
			}
			if liked != nil {
				a.playlists["LM"] = liked
				if len(liked.Tracks) > 0 {
					a.liked = append([]ytmusic.Track(nil), liked.Tracks...)
					a.likedSet = nil
				}
				updated = true
			}
			if updated {
				a.saveLibraryCache()
			}
		})
	}()
}

func (a *app) open(r route) {
	if a.route == r {
		return
	}
	a.navDir = 1
	a.history = append(a.history, a.route)
	a.forwardHistory = nil
	a.route = r
	a.resetPull()
	a.contentScroll.ScrollTo(0, 0)
	a.loadCurrentRoute()
	a.releaseMemorySoon()
}

func (a *app) back() {
	if len(a.history) == 0 {
		return
	}
	a.navDir = -1
	prev := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.forwardHistory = append(a.forwardHistory, a.route)
	a.route = prev
	a.resetPull()
	a.contentScroll.ScrollTo(0, 0)
	a.loadCurrentRoute()
	a.releaseMemorySoon()
}

func (a *app) forward() {
	if len(a.forwardHistory) == 0 {
		return
	}
	a.navDir = 1
	next := a.forwardHistory[len(a.forwardHistory)-1]
	a.forwardHistory = a.forwardHistory[:len(a.forwardHistory)-1]
	a.history = append(a.history, a.route)
	a.route = next
	a.resetPull()
	a.contentScroll.ScrollTo(0, 0)
	a.loadCurrentRoute()
	a.releaseMemorySoon()
}

// routeKey identifies a page for its enter and exit transition.
func (a *app) routeKey() string {
	r := a.route
	return fmt.Sprintf("%d-%s-%s-%s-%d", r.page, r.id, r.params, r.query, r.kind)
}

// reconcileQueue replaces queue entries a playlist no longer lists with the
// playlist's current entry of the same song, as when a removed upload is
// replaced, and takes that entry's kind, so a queue stored before a podcast
// was known as one plays it from the show's feed. It leaves a queue that came
// from elsewhere alone.
func (a *app) reconcileQueue(pl *ytmusic.Playlist) {
	queue := a.pl.Queue()
	if len(queue) == 0 {
		return
	}
	inPlaylist := make(map[string]bool, len(pl.Tracks))
	for _, t := range pl.Tracks {
		inPlaylist[t.ID] = true
	}
	matched := 0
	for _, t := range queue {
		if inPlaylist[t.ID] {
			matched++
		}
	}
	if matched*2 < len(pl.Tracks) {
		return
	}
	changed := false
	for i := range queue {
		t := playlistEntry(pl.Tracks, queue[i])
		if t == nil {
			continue
		}
		if t.ID != queue[i].ID {
			queue[i].ID = t.ID
			changed = true
		}
		if t.Podcast != queue[i].Podcast || t.Video != queue[i].Video {
			queue[i].Podcast = t.Podcast
			queue[i].Video = t.Video
			changed = true
		}
		if len(queue[i].Artists) == 0 && len(t.Artists) > 0 {
			queue[i].Artists = t.Artists
			changed = true
		}
	}
	if changed {
		a.pl.UpdateTracks(queue)
	}
}

// playlistEntry returns the playlist track a queue entry is, by video ID or
// by the song it names, and nil when the playlist has neither.
func playlistEntry(tracks []ytmusic.Track, q ytmusic.Track) *ytmusic.Track {
	for i := range tracks {
		if tracks[i].ID == q.ID {
			return &tracks[i]
		}
	}
	for i := range tracks {
		if sameSong(tracks[i], q) {
			return &tracks[i]
		}
	}
	return nil
}

func sameSong(a, b ytmusic.Track) bool {
	return strings.EqualFold(strings.TrimSpace(a.Title), strings.TrimSpace(b.Title)) &&
		strings.EqualFold(strings.TrimSpace(a.ArtistNames()), strings.TrimSpace(b.ArtistNames()))
}

func (a *app) resetPull() {
	a.pullRaw = 0
	a.pullFired = false
	a.pullRefreshing = false
	a.pullWasDownAt = time.Time{}
	a.pullTouch = false
	if a.pullSig != nil {
		a.pullSig.Set(false)
	}
}

// touchPullRefresh starts the current page's refresh for a finger's pull.
// MyGo's PullToRefresh has already set pullSig true; it stays set until the
// route's loading ends, so the native indicator spins while the fetch runs.
// It does not touch the page: rebuilding the scroll container mid-pull would
// drop the indicator MyGo is drawing on it.
func (a *app) touchPullRefresh() {
	if a.pullSig == nil {
		return
	}
	if !a.canRefreshCurrentRoute() {
		a.pullSig.Set(false)
		return
	}
	a.pullTouch = true
	a.pullRoute = a.route
	a.refreshCurrentRoute()
	if !a.isCurrentRouteRefreshing() {
		a.pullTouch = false
		a.pullSig.Set(false)
	}
}

// syncTouchPull sends the native indicator away once the refresh a finger's
// pull started has finished, or the page left.
func (a *app) syncTouchPull() {
	if a.pullSig == nil || !a.pullTouch {
		return
	}
	if a.pullRoute != a.route || !a.isCurrentRouteRefreshing() {
		a.pullTouch = false
		a.pullSig.Set(false)
	}
}

func (a *app) canRefreshCurrentRoute() bool {
	switch a.route.page {
	case pageHome, pageExplore, pageCharts, pagePlaylist, pageAlbum, pageArtist, pageCategory:
		return true
	case pageLibrary, pageLiked:
		return a.profile != nil
	case pageArtistSongs:
		art := a.artists[a.route.id]
		return art != nil && art.SongsID != ""
	case pageSearch:
		return a.route.query != ""
	default:
		return false
	}
}

func (a *app) isCurrentRouteRefreshing() bool {
	switch a.route.page {
	case pageHome:
		return a.homeLoading
	case pageExplore:
		return a.exploreLoading
	case pageLibrary:
		return a.libraryLoading
	case pageCharts:
		return a.chartsLoading
	case pagePlaylist:
		if isLikedPlaylistID(a.route.id) {
			return a.likedLoading
		}
		return a.playlistRefreshing[a.route.id]
	case pageAlbum:
		return a.albumLoading[a.route.id]
	case pageArtist:
		return a.artistLoading[a.route.id]
	case pageArtistSongs:
		return a.loadingMore[artistSongsKey(a.route.id)]
	case pageSearch:
		return a.searchLoading[a.route]
	case pageLiked:
		return a.likedLoading
	case pageCategory:
		return a.categoryLoading[categoryKey(a.route.id, a.route.params)]
	default:
		return false
	}
}

func (a *app) refreshCurrentRoute() {
	if !a.canRefreshCurrentRoute() || a.isCurrentRouteRefreshing() {
		return
	}
	a.loadRoute(true)
}

func (a *app) loadCurrentRoute() {
	a.loadRoute(false)
}

func (a *app) loadRoute(force bool) {
	accGen, ctx := a.currentAccount()
	switch a.route.page {
	case pageHome:
		if (force || len(a.homeSections) == 0) && !a.homeLoading {
			a.homeLoading = true
			a.homeGen++
			a.homeMoreLoading = false
			a.homeMoreFailed = false
			homeGen := a.homeGen
			params := a.homeParams
			go func() {
				page, _ := ytmusic.DefaultClient.BrowseHomePage(ctx, params)
				a.post(func() {
					if !a.isAccountCurrent(accGen) || homeGen != a.homeGen {
						return
					}
					if page != nil && (!force || len(page.Sections) > 0) {
						a.homeSections = page.Sections
						a.homeContinuation = page.Continuation
						a.homeChips = page.Chips
						a.homeParams = selectedHomeChipParams(page.Chips)
					}
					a.homeLoading = false
					if page != nil && a.homeContinuation != "" {
						a.loadMoreHome()
					}
				})
			}()
		}
	case pageExplore:
		if (force || len(a.exploreSections) == 0) && !a.exploreLoading {
			a.exploreLoading = true
			go func() {
				sec, _ := ytmusic.DefaultClient.BrowseExplore(ctx)
				a.post(func() {
					if !a.isAccountCurrent(accGen) {
						return
					}
					if !force || len(sec) > 0 {
						a.exploreSections = sec
					}
					a.exploreLoading = false
				})
			}()
		}
	case pageLibrary:
		if force {
			a.loadLibrary()
		}
	case pageCharts:
		if (force || len(a.chartsSections) == 0) && !a.chartsLoading {
			country := ""
			if force {
				country = a.chartCountry.Peek()
			}
			chartsGen := a.chartsGen
			a.chartsLoading = true
			go func() {
				page, _ := ytmusic.DefaultClient.BrowseChartsPage(ctx, country)
				a.post(func() {
					if !a.isAccountCurrent(accGen) || chartsGen != a.chartsGen {
						return
					}
					if page != nil {
						a.chartsSections = page.Sections
						a.chartCountries = page.Countries
						a.chartCountry.Set(page.Selected)
					}
					a.chartsLoading = false
				})
			}()
		}
	case pagePlaylist:
		id := a.route.id
		if isLikedPlaylistID(id) {
			if force {
				a.refreshLiked()
			} else {
				a.loadLiked()
			}
			return
		}
		if force && a.playlistRefreshing[id] {
			return
		}
		if a.playlistRefreshing == nil {
			a.playlistRefreshing = map[string]bool{}
		}
		if a.playlistFilling == nil {
			a.playlistFilling = map[string]bool{}
		}
		plGen := a.nextPlaylistGen(id)
		a.playlistRefreshing[id] = true
		a.playlistFilling[id] = true
		a.loadingMore[id] = false
		go func() {
			pl, _ := ytmusic.DefaultClient.BrowsePlaylist(ctx, id)
			var cont string
			var seen map[string]bool
			if pl != nil {
				cont = pl.Continuation
				seen = make(map[string]bool, len(pl.Tracks))
				for _, t := range pl.Tracks {
					seen[t.ID] = true
				}
			}
			hasMore := cont != ""
			a.post(func() {
				if !a.isAccountCurrent(accGen) || !a.isPlaylistGenCurrent(id, plGen) {
					return
				}
				a.playlistRefreshing[id] = false
				if !hasMore {
					a.playlistFilling[id] = false
				}
				if pl != nil {
					a.playlists[id] = pl
					a.reconcileQueue(pl)
				}
			})
			if !hasMore {
				return
			}
			for cont != "" && len(seen) < 1000 {
				if !a.isAccountCurrent(accGen) || !a.isPlaylistGenCurrent(id, plGen) {
					return
				}
				more, next, err := ytmusic.DefaultClient.PlaylistTracks(ctx, cont)
				if err != nil {
					break
				}
				added := 0
				for _, t := range more {
					if !seen[t.ID] {
						seen[t.ID] = true
						added++
					}
				}
				if next == cont {
					next = ""
				}
				cont = next
				page := more
				nextTok := next
				a.post(func() {
					if !a.isAccountCurrent(accGen) || !a.isPlaylistGenCurrent(id, plGen) {
						return
					}
					if p := a.playlists[id]; p != nil {
						applyPlaylistPage(p, page, nextTok)
					}
					a.reconcileQueue(&ytmusic.Playlist{Tracks: page})
				})
				if added == 0 {
					break
				}
			}
			a.post(func() {
				if !a.isAccountCurrent(accGen) || !a.isPlaylistGenCurrent(id, plGen) {
					return
				}
				a.playlistFilling[id] = false
			})
		}()
	case pageAlbum:
		id := a.route.id
		if (force || a.albums[id] == nil) && !a.albumLoading[id] {
			if a.albumLoading == nil {
				a.albumLoading = map[string]bool{}
			}
			a.albumLoading[id] = true
			go func() {
				al, _ := ytmusic.DefaultClient.BrowseAlbum(ctx, id)
				a.post(func() {
					if !a.isAccountCurrent(accGen) {
						return
					}
					a.albumLoading[id] = false
					if al != nil {
						a.albums[id] = al
					}
				})
			}()
		}
	case pageArtist:
		id := a.route.id
		if (force || a.artists[id] == nil) && !a.artistLoading[id] {
			if a.artistLoading == nil {
				a.artistLoading = map[string]bool{}
			}
			a.artistLoading[id] = true
			go func() {
				art, _ := ytmusic.DefaultClient.BrowseArtist(ctx, id)
				a.post(func() {
					if !a.isAccountCurrent(accGen) {
						return
					}
					a.artistLoading[id] = false
					if art != nil {
						a.artists[id] = art
					}
				})
			}()
		}
	case pageArtistSongs:
		id := a.route.id
		key := artistSongsKey(id)
		art := a.artists[id]
		if (!force && a.playlists[key] != nil) || a.loadingMore[key] || art == nil || art.SongsID == "" {
			return
		}
		plGen := a.nextPlaylistGen(key)
		a.loadingMore[key] = true
		go func(browseID, params string) {
			songs, _ := ytmusic.DefaultClient.BrowseArtistSongs(ctx, browseID, params)
			a.post(func() {
				if !a.isAccountCurrent(accGen) || !a.isPlaylistGenCurrent(key, plGen) {
					return
				}
				a.loadingMore[key] = false
				if songs == nil {
					if force && a.playlists[key] != nil {
						return
					}
					songs = &ytmusic.Playlist{ID: browseID}
				}
				a.playlists[key] = songs
			})
		}(art.SongsID, art.SongsParams)
	case pageSearch:
		r := a.route
		if (force || a.searches[r] == nil) && r.query != "" && !a.searchLoading[r] {
			if a.searchLoading == nil {
				a.searchLoading = map[route]bool{}
			}
			a.searchLoading[r] = true
			go func() {
				res, _ := ytmusic.DefaultClient.Search(ctx, r.query, r.kind)
				a.post(func() {
					if !a.isAccountCurrent(accGen) {
						return
					}
					a.searchLoading[r] = false
					if res != nil {
						a.searches[r] = res
					}
				})
			}()
		}
	case pageLiked:
		if force {
			a.refreshLiked()
		} else {
			a.loadLiked()
		}
	case pageCategory:
		id, params := a.route.id, a.route.params
		key := categoryKey(id, params)
		if (force || a.categories[key] == nil) && !a.categoryLoading[key] {
			if a.categoryLoading == nil {
				a.categoryLoading = map[string]bool{}
			}
			a.categoryLoading[key] = true
			go func() {
				cat, _ := ytmusic.DefaultClient.BrowseCategory(ctx, id, params)
				a.post(func() {
					if !a.isAccountCurrent(accGen) {
						return
					}
					a.categoryLoading[key] = false
					if cat != nil {
						a.categories[key] = cat
					}
				})
			}()
		}
	}
}

// loadMoreHome appends the next page of the home feed and keeps going until
// the feed ends. The home response carries a few shelves and a continuation
// token; fetching the rest at once keeps a token from going stale while the
// listener reads the page, and gives them every shelf without extra pulls.
func (a *app) loadMoreHome() {
	if a.homeContinuation == "" || a.homeLoading || a.homeMoreLoading || a.homeMoreFailed {
		return
	}
	token := a.homeContinuation
	homeGen := a.homeGen
	accGen, ctx := a.currentAccount()
	a.homeMoreLoading = true
	a.touch()
	go func() {
		sections, next, err := ytmusic.DefaultClient.HomeContinuation(ctx, token)
		a.post(func() {
			if !a.isAccountCurrent(accGen) || homeGen != a.homeGen {
				return
			}
			a.homeMoreLoading = false
			if err != nil {
				// Keep what is shown and offer a retry at the end of the feed.
				a.homeMoreFailed = true
				a.touch()
				return
			}
			if len(sections) > 0 {
				a.homeSections = append(a.homeSections, sections...)
			}
			if next == token {
				next = ""
			}
			a.homeContinuation = next
			a.touch()
			if next != "" {
				a.loadMoreHome()
			}
		})
	}()
}

// retryHomePaging clears the failed state and asks for the next page again.
func (a *app) retryHomePaging() {
	a.homeMoreFailed = false
	a.loadMoreHome()
}

// selectedHomeChipParams is the filter the feed is showing: the chosen chip's
// params, or none when no chip is chosen, so a refresh starts from the same
// feed a fresh home page would.
func selectedHomeChipParams(chips []ytmusic.HomeChip) string {
	for _, chip := range chips {
		if chip.Selected {
			return chip.Params
		}
	}
	return ""
}

// selectHomeChip switches the home feed to one of its category chips, or back
// to the unfiltered feed when the chosen chip is tapped again.
func (a *app) selectHomeChip(i int) {
	if i < 0 || i >= len(a.homeChips) {
		return
	}
	chip := a.homeChips[i]
	params := chip.Params
	if chip.Selected {
		params = chip.DeselectParams
	}
	prevChips := slices.Clone(a.homeChips)
	prevParams := a.homeParams
	for j := range a.homeChips {
		a.homeChips[j].Selected = false
	}
	if !chip.Selected {
		a.homeChips[i].Selected = true
	}
	a.homeGen++
	homeGen := a.homeGen
	a.homeLoading = true
	a.homeMoreLoading = false
	a.homeMoreFailed = false
	accGen, ctx := a.currentAccount()
	a.contentScroll.ScrollTo(0, 0)
	a.touch()
	go func() {
		page, _ := ytmusic.DefaultClient.BrowseHomePage(ctx, params)
		a.post(func() {
			if !a.isAccountCurrent(accGen) || homeGen != a.homeGen {
				return
			}
			a.homeLoading = false
			if page == nil {
				a.homeChips = prevChips
				a.homeParams = prevParams
				return
			}
			a.homeSections = page.Sections
			a.homeContinuation = page.Continuation
			a.homeChips = page.Chips
			a.homeParams = selectedHomeChipParams(page.Chips)
			if page.Continuation != "" {
				a.loadMoreHome()
			}
		})
	}()
}

func categoryKey(id, params string) string {
	return id + "|" + params
}

func (a *app) search(query string) {
	query = strings.TrimSpace(query)
	if query == "" {
		return
	}
	a.searchQuery.Set(query)
	// Add to history
	if !slices.Contains(a.settings.SearchHistory, query) {
		a.settings.SearchHistory = append([]string{query}, a.settings.SearchHistory...)
		if len(a.settings.SearchHistory) > 10 {
			a.settings.SearchHistory = a.settings.SearchHistory[:10]
		}
		a.settings.save()
	}
	a.open(route{
		page:  pageSearch,
		query: query,
		kind:  a.searchFilter,
	})
	a.touch()
}

func (a *app) syncNowPlayingLyrics() {
	cur := a.pl.Current()
	if cur == nil || cur.ID == a.lyricsLastVideoID {
		return
	}
	a.lyricsLastVideoID = cur.ID
	a.lyrics = nil
	// A podcast episode has no lyrics, and no page to ask for them: skip the
	// search rather than spend a request per episode on finding none.
	a.lyricsLoading = !cur.Podcast
	a.npLyricScroll.ScrollTo(0, 0)
	// The queue keeps its place when the song changes: choosing a row
	// must not throw the visible list back to its top.
	a.npLyricsManual = false
	a.npRelatedScroll.ScrollTo(0, 0)
	a.relatedVideoID = ""
	a.relatedSections = nil
	a.relatedLoading = false
	a.relatedLoaded = false
	if a.showingPane() == paneRelated && a.nowPlayingOpen {
		a.loadRelated()
	}
	if cur.Podcast {
		return
	}

	accGen, accCtx := a.currentAccount()
	go func(t ytmusic.Track) {
		ctx, cancel := context.WithTimeout(accCtx, 12*time.Second)
		defer cancel()

		setLyrics := func(l *ytmusic.Lyrics) {
			a.post(func() {
				if a.isAccountCurrent(accGen) && a.lyricsLastVideoID == t.ID {
					a.lyrics = l
					a.lyricsLoading = false
				}
			})
		}

		// 1. YouTube Android timed lyrics.
		var browseID string
		_, browseID, _ = ytmusic.DefaultClient.GetNext(ctx, t.ID, "")
		if browseID != "" {
			timed, err := ytmusic.DefaultClient.GetTimedLyrics(ctx, browseID)
			if err == nil && timed != nil && len(timed.Lines) > 0 {
				setLyrics(timed)
				return
			}
		}

		// 2. LRCLIB lyrics.
		var plain *ytmusic.Lyrics
		lrc, err := ytmusic.FetchLrcLibLyrics(ctx, t.Title, t.ArtistNames(), int(t.DurationMs/1000))
		if err == nil && lrc != nil && len(lrc.Lines) > 0 {
			if lrc.Synced {
				setLyrics(lrc)
				return
			}
			plain = lrc
		}

		// 3. YouTube Music plain lyrics.
		if browseID != "" {
			lyrics, err := ytmusic.DefaultClient.GetLyrics(ctx, browseID, t.DurationMs)
			if err == nil && lyrics != nil && len(lyrics.Lines) > 0 {
				setLyrics(lyrics)
				return
			}
		}

		// 4. LRCLIB plain lyrics.
		if plain != nil {
			setLyrics(plain)
			return
		}
		a.post(func() {
			if a.isAccountCurrent(accGen) && a.lyricsLastVideoID == t.ID {
				a.lyricsLoading = false
			}
		})
	}(*cur)
}

func (a *app) toggleLike(track ytmusic.Track) {
	appcontrol.Haptic("confirm")
	_, accCtx := a.currentAccount()
	for i, t := range a.liked {
		if t.ID == track.ID {
			a.liked = append(a.liked[:i], a.liked[i+1:]...)
			a.likedSet = nil
			a.saveLibraryCache()
			if a.profile != nil {
				go func(id string) {
					ctx, cancel := context.WithTimeout(accCtx, 8*time.Second)
					defer cancel()
					_ = ytmusic.DefaultClient.UnlikeSong(ctx, id)
				}(track.ID)
			}
			return
		}
	}
	track.Liked = true
	if track.DurationMs <= 0 {
		if cur := a.pl.Current(); cur != nil && cur.ID == track.ID {
			track.DurationMs = a.pl.Duration().Milliseconds()
		}
	}
	a.liked = append([]ytmusic.Track{track}, a.liked...)
	a.likedSet = nil
	a.saveLibraryCache()
	if a.profile != nil {
		go func(id string) {
			ctx, cancel := context.WithTimeout(accCtx, 8*time.Second)
			defer cancel()
			_ = ytmusic.DefaultClient.LikeSong(ctx, id)
		}(track.ID)
	}
}

// applyResolvedDuration fills a liked track's duration once playback resolves
// it, covering likes made before the stream finished loading.
func (a *app) applyResolvedDuration(id string, durationMs int64) {
	if durationMs <= 0 {
		return
	}
	changed := false
	for i := range a.liked {
		if a.liked[i].ID == id && a.liked[i].DurationMs <= 0 {
			a.liked[i].DurationMs = durationMs
			changed = true
		}
	}
	if changed {
		a.saveLibraryCache()
	}
}

// likedTracks backfills metadata on locally liked tracks from the last
// synced liked-songs playlist, then returns the shared liked list.
func (a *app) likedTracks() []ytmusic.Track {
	if pl := a.playlists["LM"]; pl != nil {
		byID := make(map[string]ytmusic.Track, len(pl.Tracks))
		for _, t := range pl.Tracks {
			byID[t.ID] = t
		}
		for i := range a.liked {
			cached, ok := byID[a.liked[i].ID]
			if !ok {
				continue
			}
			if a.liked[i].DurationMs <= 0 {
				a.liked[i].DurationMs = cached.DurationMs
			}
			if len(a.liked[i].Artists) == 0 {
				a.liked[i].Artists = cached.Artists
			}
			if a.liked[i].Thumbnail == "" {
				a.liked[i].Thumbnail = cached.Thumbnail
			}
		}
	}
	return a.liked
}

// pagingListKey is the cached playlist the current page pages through, empty
// when it shows none.
func (a *app) pagingListKey() string {
	switch a.route.page {
	case pagePlaylist:
		return playlistKey(a.route.id)
	case pageLiked:
		return "LM"
	case pageArtistSongs:
		return artistSongsKey(a.route.id)
	}
	return ""
}

// loadMoreCurrentList asks for the next page of the list the current page
// shows, once its rows reach the end.
func (a *app) loadMoreCurrentList() {
	key := a.pagingListKey()
	if key == "" {
		return
	}
	pl := a.playlists[key]
	if pl == nil || pl.Continuation == "" || a.loadingMore[key] || a.playlistFilling[key] {
		return
	}
	loaded := len(pl.Tracks)
	if key == "LM" {
		loaded = len(a.liked)
	}
	if pl.TrackCount > 0 && loaded >= pl.TrackCount {
		pl.Continuation = ""
		return
	}

	token := pl.Continuation
	accGen, accCtx := a.currentAccount()
	plGen := a.currentPlaylistGen(key)
	a.loadingMore[key] = true
	a.touch()

	go func() {
		tracks, next, err := ytmusic.DefaultClient.PlaylistTracks(accCtx, token)
		a.post(func() {
			if !a.isAccountCurrent(accGen) || !a.isPlaylistGenCurrent(key, plGen) {
				return
			}
			a.loadingMore[key] = false
			if err != nil {
				return
			}
			added := 0
			if p := a.playlists[key]; p != nil {
				added = applyPlaylistPage(p, tracks, next)
			}
			a.reconcileQueue(&ytmusic.Playlist{Tracks: tracks})
			if key == "LM" {
				before := len(a.liked)
				a.liked = appendUniqueTracks(a.liked, tracks)
				a.likedSet = nil
				if len(a.liked) > before {
					added++
					if p := a.playlists[key]; p != nil {
						if p.Continuation == "" {
							if p.TrackCount == 0 || p.TrackCount < len(a.liked) {
								p.TrackCount = len(a.liked)
							}
						} else if p.TrackCount > 0 && len(a.liked) >= p.TrackCount {
							p.TrackCount = 0
						}
					}
				}
			}
			if added == 0 {
				if p := a.playlists[key]; p != nil {
					p.Continuation = ""
				}
			}
		})
	}()
}

// applyPlaylistPage merges a fetched page of tracks into p while preserving
// unknown (0) vs known (>0) total semantics: an unknown total stays 0 until
// the continuation runs out, an understated positive total falls back to 0 when
// more pages remain, and completing pagination settles TrackCount to the actual
// loaded count.
func applyPlaylistPage(p *ytmusic.Playlist, tracks []ytmusic.Track, next string) int {
	before := len(p.Tracks)
	p.Tracks = appendUniqueTracks(p.Tracks, tracks)
	added := len(p.Tracks) - before
	p.Continuation = next
	if added == 0 {
		p.Continuation = ""
	}
	if p.Continuation == "" {
		if p.TrackCount == 0 || p.TrackCount < len(p.Tracks) {
			p.TrackCount = len(p.Tracks)
		}
	} else if p.TrackCount > 0 && len(p.Tracks) >= p.TrackCount {
		p.TrackCount = 0
	}
	return added
}

func appendUniqueTracks(dst, src []ytmusic.Track) []ytmusic.Track {
	seen := make(map[string]bool, len(dst))
	for _, t := range dst {
		seen[t.ID] = true
	}
	for _, t := range src {
		if !seen[t.ID] {
			dst = append(dst, t)
			seen[t.ID] = true
		}
	}
	return dst
}

// playAllPlaylist starts playing the first page immediately and feeds
// further pages to the player as the queue nears its end.
func (a *app) playAllPlaylist(key string, tracks []ytmusic.Track) {
	a.playListAt(key, tracks, 0)
}

// playTrackNow plays a clicked track without replacing a queue already built:
// it goes right after the current track, and the rest of the queue follows it.
// With no queue it starts the track alone, as before.
func (a *app) playTrackNow(track ytmusic.Track) {
	if len(a.pl.Queue()) > 0 {
		a.pl.PlayNow(track)
		return
	}
	a.pl.PlayTrack(track)
}

// playListAt starts a list of tracks at at, and keeps feeding its queue while
// the list has more pages: the episodes of a show arrive a page at a time, so
// clicking the last one of the page would otherwise end the queue there.
func (a *app) playListAt(key string, tracks []ytmusic.Track, at int) {
	if len(tracks) == 0 {
		return
	}
	a.pl.SetQueue(tracks, at)
	pl := a.playlists[key]
	if pl == nil || pl.Continuation == "" {
		return
	}
	token := pl.Continuation
	accGen, accCtx := a.currentAccount()
	plGen := a.currentPlaylistGen(key)
	a.pl.AttachFeed(func(got func([]ytmusic.Track)) {
		if token == "" || !a.isAccountCurrent(accGen) {
			got(nil)
			return
		}
		more, next, err := ytmusic.DefaultClient.PlaylistTracks(accCtx, token)
		if err != nil || !a.isAccountCurrent(accGen) {
			got(nil)
			return
		}
		token = next
		got(more)
		a.post(func() {
			if !a.isAccountCurrent(accGen) || !a.isPlaylistGenCurrent(key, plGen) {
				return
			}
			if p := a.playlists[key]; p != nil {
				applyPlaylistPage(p, more, next)
			}
			if key == "LM" {
				a.liked = appendUniqueTracks(a.liked, more)
				a.likedSet = nil
			}
		})
	})
}

// isLikedPlaylistID reports whether a playlist is the auto-generated liked
// songs list, which shares its state with a.liked.
func isLikedPlaylistID(id string) bool {
	return id == "LM" || id == "VLLM"
}

func (a *app) isLiked(videoID string) bool {
	n := len(a.liked)
	if n == 0 {
		a.likedSet = nil
		a.likedSetLen = 0
		a.likedSetFirst = ""
		return false
	}
	first := a.liked[0].ID
	if a.likedSet == nil || a.likedSetLen != n || a.likedSetFirst != first {
		set := make(map[string]struct{}, n)
		for i := range a.liked {
			set[a.liked[i].ID] = struct{}{}
		}
		a.likedSet = set
		a.likedSetLen = n
		a.likedSetFirst = first
	}
	_, ok := a.likedSet[videoID]
	return ok
}

// cachedTracks returns unique known tracks whose audio file is fully cached
// on disk, allowing offline browsing and playback without network calls.
func (a *app) cachedTracks() []ytmusic.Track {
	if a.pl == nil || a.pl.Cache == nil {
		return nil
	}
	ids := a.pl.Cache.CachedAudioIDs()
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	var out []ytmusic.Track
	add := func(tracks []ytmusic.Track) {
		for i := range tracks {
			id := tracks[i].ID
			if id == "" {
				continue
			}
			if _, ok := ids[id]; !ok {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, tracks[i])
		}
	}
	add(a.liked)
	for _, pl := range a.playlists {
		if pl != nil {
			add(pl.Tracks)
		}
	}
	if cur := a.pl.Current(); cur != nil {
		add([]ytmusic.Track{*cur})
	}
	return out
}

// browseLikedSongs fetches the liked songs, a seam the tests stub.
var browseLikedSongs = func(ctx context.Context) (*ytmusic.Playlist, error) {
	return ytmusic.DefaultClient.BrowseLikedSongs(ctx)
}

// loadLiked fetches the liked songs when nothing holds them yet, as a first
// run or a cache an earlier session left empty does. The library and the
// liked playlist both open it, and a page waiting shows a spinner while it
// is fetched.
func (a *app) loadLiked() {
	a.fetchLiked(false)
}

func (a *app) refreshLiked() {
	a.fetchLiked(true)
}

func (a *app) fetchLiked(force bool) {
	if a.profile == nil || a.likedLoading {
		return
	}
	if !force {
		if len(a.liked) > 0 {
			return
		}
		if pl := a.playlists["LM"]; pl != nil && len(pl.Tracks) > 0 {
			return
		}
	}
	accGen, accCtx := a.currentAccount()
	a.likedLoading = true
	a.likedLoad++
	load := a.likedLoad
	fetch := browseLikedSongs
	go func() {
		ctx, cancel := context.WithTimeout(accCtx, 15*time.Second)
		defer cancel()
		liked, _ := fetch(ctx)
		a.post(func() {
			if a.likedLoad == load {
				a.likedLoading = false
			}
			if !a.isAccountCurrent(accGen) || a.profile == nil {
				return
			}
			if liked == nil {
				return
			}
			a.playlists["LM"] = liked
			if len(liked.Tracks) > 0 || force {
				a.liked = append([]ytmusic.Track(nil), liked.Tracks...)
				a.likedSet = nil
			}
			a.saveLibraryCache()
		})
	}()
}
