package app

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/douglarek/melo/locales"

	"github.com/douglarek/melo/internal/webcookies"
	"github.com/douglarek/melo/internal/ytmusic"
)

var (
	openWebLoginWindow = func(a *app) { a.openWebLogin() }
)

const (
	googleLoginURL = "https://accounts.google.com/ServiceLogin?service=youtube&continue=https%3A%2F%2Fmusic.youtube.com%2F"
	// The YouTube Music login flow. The template and the redirect through
	// YouTube's signin handler are what the YouTube Music web client uses;
	// the generic ServiceLogin flow does not reliably complete in a phone
	// WebView.
	googleLoginURLMobile = "https://accounts.google.com/ServiceLogin?ltmpl=music&service=youtube&passive=true&continue=https%3A%2F%2Fwww.youtube.com%2Fsignin%3Faction_handle_signin%3Dtrue%26next%3Dhttps%253A%252F%252Fmusic.youtube.com%252F"
	googleLoginUA        = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Safari/605.1.15"
	// Google's sign-in page passes Request objects to fetch. mygo's Android
	// body script wraps fetch and builds a Request from the one the page
	// passed, using up its body before fetch gets it. The login page then
	// fails with "Cannot construct a Request with a Request object that has
	// already been used". Keep the native fetch for this window; it makes no
	// app-scheme requests that need mygo's body handling.
	loginFetchGuard = `(() => {
		const nativeFetch = window.fetch.bind(window);
		try {
			Object.defineProperty(window, 'fetch', {
				configurable: true,
				enumerable: true,
				get() { return nativeFetch; },
				set() {},
			});
		} catch (e) {}
	})();`
)

func (a *app) beginAuthAttempt() uint64 {
	a.authMu.Lock()
	defer a.authMu.Unlock()
	a.authAttempt++
	if ytmusic.CurrentSession() == nil {
		ytmusic.DefaultClient.SetAuth("")
	}
	return a.authAttempt
}

func (a *app) authAttemptIsCurrent(attempt uint64) bool {
	a.authMu.Lock()
	defer a.authMu.Unlock()
	return a.authAttempt == attempt
}

func (a *app) openLogin() {
	a.closeMobileMenu()
	a.accountModalOpen = true
	a.touch()
}

func (a *app) accountModalView() {
	p := a.pal
	c := ui.Current()
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.accountModalOpen = false
		a.touch()
	})
	dialogWidth := func() float32 {
		if a.narrow(c) {
			return max(float32(280), c.Size().Get().Width-32)
		}
		return 440
	}

	// Backdrop modal
	backdrop := ui.Box().Key("account-backdrop").Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(0, 0, 0, 0.65)), s.Align(s.Center), s.Justify(s.Center))
	backdrop.OnClick(func() {
		a.accountModalOpen = false
		a.touch()
	})

	backdrop.Children(func() {
		// Dialog Card
		dialog := ui.Column().Key("account-dialog").Style(s.Width(dialogWidth), s.MaxHeight(s.Percent(94)), s.Radius(16), s.Background(p.sidebar), s.BorderWidth(1), s.BorderColor(p.hairline), s.Padding(24), s.Gap(20), s.Shadow(s.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -8, Color: s.RGBA(0, 0, 0, 0.5)}))
		dialog.OnClick(func() {
			// Stop backdrop click propagation
		})

		dialog.Children(func() {
			// Dialog Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				title := locales.SignInToYouTubeMusic()
				if a.profile != nil {
					title = locales.MyAccount()
				}
				ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(p.text))
				ui.Spacer()
				closeBtn := ui.Box().Key("acc-close").Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover)))
				closeBtn.OnClick(func() {
					a.accountModalOpen = false
					a.touch()
				})
				closeBtn.Children(func() {
					ui.Icon(iconClose).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
				})
			})

			// Content based on whether user is logged in
			if a.profile != nil {
				// User Profile & Sign Out
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14), s.Margin(10, 0)).Children(func() {
					ui.Box().Style(s.Width(72), s.Height(72), s.Radius(36), s.Background(p.card), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(iconUser).Style(s.Width(36), s.Height(36), s.TextColor(p.accent))
					})
					ui.Text(a.profile.Name).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(p.text))
					if a.profile.Handle != "" {
						ui.Text(a.profile.Handle).Style(s.FontSize(13), s.TextColor(p.muted))
					}
					ui.Text(locales.SignedIn()).Style(s.FontSize(12), s.TextColor(p.faint))

					signOutBtn := ui.Row().Key("sign-out-btn").Style(s.Height(38), s.Radius(19), s.Background(p.card), s.Padding(0, 24), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.press)))
					signOutBtn.OnClick(func() {
						a.signOut()
					})
					signOutBtn.Children(func() {
						ui.Text(locales.SignOut()).Style(s.FontSize(13), s.TextColor(p.accent))
					})
				})
			} else {
				a.renderWebLoginFlow()
			}
		})
	})
}

func (a *app) renderWebLoginFlow() {
	p := a.pal

	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16), s.Padding(8, 0)).Children(func() {
		ui.Text(locales.SignInWindowHint()).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(p.text), s.TextAlign(s.Center))
		ui.Text(locales.SignInDialogDetail()).Style(s.FontSize(12), s.TextColor(p.muted), s.TextAlign(s.Center), s.LineHeight(1.4))

		if a.loginWin != nil {
			ui.Column().Style(s.Height(120), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner()
					ui.Text(locales.SignInWindowOpened()).Style(s.FontSize(12.5), s.TextColor(p.text))
				})

				reopenBtn := ui.Row().Key("reopen-login-win").Style(s.Height(32), s.Radius(16), s.Background(p.card), s.Padding(0, 16), s.Align(s.Center), s.Cursor(s.CursorPointer))
				reopenBtn.OnClick(func() {
					a.loginWin.Focus()
				})
				reopenBtn.Children(func() {
					ui.Text(locales.SignInWindowOnTop()).Style(s.FontSize(12), s.TextColor(p.muted))
				})
			})
		} else {
			ui.Column().Style(s.Height(120), s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
				loginBtn := ui.Row().Key("open-web-login-btn").Style(s.Height(44), s.Radius(22), s.Background(p.accent), s.Padding(0, 24), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.9)))
				loginBtn.OnClick(func() {
					openWebLoginWindow(a)
					a.touch()
				})
				loginBtn.Children(func() {
					ui.Icon(iconExternal).Style(s.Width(16), s.Height(16), s.TextColor(p.onAccent))
					ui.Text(locales.SignInWindowOpen()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(p.onAccent))
				})

				ui.Text(locales.SignInWindowDetail()).Style(s.FontSize(11), s.TextColor(p.faint))
			})
		}
	})
}

func (a *app) openWebLogin() {
	if a.loginWin != nil {
		a.loginWin.Focus()
		return
	}

	attempt := a.beginAuthAttempt()
	done := make(chan struct{})
	var doneOnce sync.Once
	stop := func() { doneOnce.Do(func() { close(done) }) }

	loginURL := googleLoginURL
	ua := googleLoginUA
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		// Phones use the WebView's own UA; Google's sign-in page behaves
		// differently when a desktop Safari UA is presented by a phone
		// WebView.
		loginURL = googleLoginURLMobile
		ua = ""
	}

	usePlugin := webcookies.Available()
	var loginSession *mygo.Session
	if runtime.GOOS != "android" && runtime.GOOS != "ios" {
		// Keep Google's login cookies in memory instead of the persistent
		// WebKit cookie database. Phones have neither the sessions this needs
		// nor the cookie API, so Android reads its WebView's one cookie jar
		// through internal/webcookies instead.
		loginSession = mygo.NewEphemeralSession()
		a.loginSession = loginSession
	} else {
		a.loginSession = nil
	}
	page := mygo.PageOptions{UserAgent: ua}
	if runtime.GOOS == "android" {
		page.PreloadScript = loginFetchGuard
		page.PreloadAllFrames = true
	}
	if loginSession != nil {
		page.Session = loginSession
	}

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     locales.SignInToYouTubeMusic(),
		Width:     540,
		Height:    720,
		MinWidth:  400,
		MinHeight: 500,
		URL:       loginURL,
		Page:      page,
	})
	a.loginWin = win

	checkCookies := func() bool {
		select {
		case <-done:
			return true
		default:
		}
		if !a.authAttemptIsCurrent(attempt) {
			return true
		}

		var cookieStr string
		switch {
		case usePlugin:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			cookies, err := webcookies.Cookies(ctx, "https://music.youtube.com/")
			cancel()
			if err != nil || cookies == "" {
				return false
			}
			cookieStr = cookies
		case loginSession != nil:
			cookies, err := loginSession.Cookies.List(mygo.CookieFilter{URL: "https://music.youtube.com"})
			if err != nil || len(cookies) == 0 {
				return false
			}
			parts := make([]string, 0, len(cookies))
			for _, c := range cookies {
				parts = append(parts, c.Name+"="+c.Value)
			}
			cookieStr = strings.Join(parts, "; ")
		default:
			return false
		}
		if !loginCookiesComplete(cookieStr) {
			return false
		}
		stop()
		a.post(func() {
			if !a.authAttemptIsCurrent(attempt) {
				return
			}
			if a.loginWin == win {
				a.loginWin.Close()
				a.loginWin = nil
			}
			if a.loginSession == loginSession {
				a.loginSession = nil
			}
			a.saveCookieSession(cookieStr, attempt)
		})
		return true
	}

	go func() {
		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if !a.authAttemptIsCurrent(attempt) {
					return
				}
				if checkCookies() {
					return
				}
			}
		}
	}()

	win.OnClose(func(e *mygo.CloseEvent) {
		stop()
		a.post(func() {
			if a.loginWin == win {
				a.loginWin = nil
			}
			if a.loginSession == loginSession {
				a.loginSession = nil
			}
		})
	})
}

// loginCookiesComplete reports whether a Cookie header carries the Google
// sign-in cookies the app signs its requests with.
func loginCookiesComplete(cookie string) bool {
	var hasSAPISID, hasSession bool
	for part := range strings.SplitSeq(cookie, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || value == "" {
			continue
		}
		switch name {
		case "SAPISID", "__Secure-3PAPISID":
			hasSAPISID = true
		case "SID", "LOGIN_INFO", "__Secure-3PSID":
			hasSession = true
		}
	}
	return hasSAPISID && hasSession
}

func (a *app) saveCookieSession(cookie string, attempt uint64) {
	cookie = strings.TrimSpace(cookie)
	cookie = strings.TrimPrefix(cookie, "Cookie:")
	cookie = strings.TrimPrefix(cookie, "cookie:")
	cookie = strings.TrimSpace(cookie)

	a.authMu.Lock()
	if a.authAttempt != attempt {
		a.authMu.Unlock()
		return
	}
	ytmusic.DefaultClient.SetAuth(cookie)
	a.authMu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		prof, _ := ytmusic.DefaultClient.Account(ctx)
		if prof == nil {
			sapisid := ytmusic.ExtractSAPISID(cookie)
			if sapisid != "" {
				prof = &ytmusic.Profile{Name: locales.SignedInYouTubeUser()}
			} else {
				prof = &ytmusic.Profile{Name: locales.SignedInUser()}
			}
		}

		sess := &ytmusic.SessionData{
			Cookie:  cookie,
			Profile: prof,
		}
		a.authMu.Lock()
		if a.authAttempt != attempt {
			a.authMu.Unlock()
			return
		}
		err := ytmusic.SaveSession(sess)
		a.authMu.Unlock()
		if err != nil {
			a.post(func() {
				if a.authAttemptIsCurrent(attempt) {
					a.authErr = locales.SignInSaveFailed()
				}
			})
			return
		}

		a.post(func() {
			if !a.authAttemptIsCurrent(attempt) {
				return
			}
			a.advanceAccount()
			// What the account before was loading is stale now, and the
			// new account's own load must not wait behind its flag.
			a.libraryLoading = false
			a.likedLoading = false
			a.profile = prof
			a.accountModalOpen = false
			a.clearDefaultBrowserData()

			// Invalidate cached unauthenticated sections so Home, Explore, Charts and all pages reload with user account
			a.homeSections = nil
			a.homeLoading = false
			a.exploreSections = nil
			a.exploreLoading = false
			a.chartsSections = nil
			a.chartsLoading = false
			a.searches = map[route]*ytmusic.SearchResult{}

			a.loadCurrentRoute()
			a.loadLibrary()
		})
	}()
}

func (a *app) signOut() {
	a.authMu.Lock()
	a.authAttempt++
	err := ytmusic.ClearSession()
	a.authMu.Unlock()
	if err != nil {
		a.authErr = locales.SignOutFailed()
	}

	a.advanceAccount()
	if a.pl != nil {
		a.pl.DetachFeed()
	}

	a.clearDefaultBrowserData()
	if a.loginWin != nil {
		a.loginWin.Close()
		a.loginWin = nil
	}
	a.loginSession = nil
	a.profile = nil
	a.accountModalOpen = false
	a.settingsModalOpen = false

	// Clear authenticated library & all account-derived cached data
	a.libraryPlaylists = nil
	a.libraryItems = nil
	a.libraryLoading = false
	a.liked = nil
	a.likedLoading = false
	a.playlists = map[string]*ytmusic.Playlist{}
	a.playlistRefreshing = map[string]bool{}
	a.playlistFilling = map[string]bool{}
	a.loadingMore = map[string]bool{}
	a.deleteLibraryCache()

	// Reset cached sections and pages requested with user session
	a.homeSections = nil
	a.homeLoading = false
	a.exploreSections = nil
	a.exploreLoading = false
	a.chartsSections = nil
	a.chartsLoading = false
	a.chartCountries = nil
	if a.chartCountry != nil {
		a.chartCountry.Set("")
	}
	a.chartsGen++
	a.albums = map[string]*ytmusic.Album{}
	a.albumLoading = map[string]bool{}
	a.artists = map[string]*ytmusic.Artist{}
	a.artistLoading = map[string]bool{}
	a.searches = map[route]*ytmusic.SearchResult{}
	a.searchLoading = map[route]bool{}
	a.categories = map[string]*ytmusic.Category{}
	a.categoryLoading = map[string]bool{}
	a.more = map[string]ytmusic.Section{}
	a.resetPull()
	a.relatedVideoID = ""
	a.relatedSections = nil
	a.relatedLoading = false
	a.relatedLoaded = false

	// Return to clean home view and reload public data
	a.route = route{page: pageHome}
	a.history = nil
	a.forwardHistory = nil
	a.loadCurrentRoute()
	a.touch()
}
