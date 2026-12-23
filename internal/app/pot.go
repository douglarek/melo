package app

import (
	"context"
	"embed"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/douglarek/melo/internal/ytmusic"
)

//go:embed pot_page.html yt.solver.lib.js yt.solver.core.js
var potFS embed.FS

// PotFetchRequest asks the solver page for an HTTP response it cannot fetch
// itself across origins.
type PotFetchRequest struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

// PotFetchResponse is the response of Pot.Fetch.
type PotFetchResponse struct {
	OK     bool   `json:"ok"`
	Status int    `json:"status"`
	Body   string `json:"body"`
}

// Pot is the bridge the hidden solver page uses to load YouTube's player JS.
type Pot struct {
	client *http.Client
}

// potHosts are the origins the solver page may reach through Fetch.
var potHosts = map[string]bool{
	"www.youtube.com": true,
}

func checkPotURL(u *url.URL) error {
	if u == nil || u.Scheme != "https" {
		return errors.New("pot: fetch needs an https url")
	}
	if u.User != nil {
		return errors.New("pot: fetch url must not carry a user")
	}
	if port := u.Port(); port != "" && port != "443" {
		return errors.New("pot: fetch url must use the default port")
	}
	if !potHosts[strings.ToLower(u.Hostname())] {
		return errors.New("pot: fetch host is not allowed")
	}
	return nil
}

// newPotClient is the HTTP client of the solver page, which follows redirects
// only within the allowed hosts.
func newPotClient() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			return checkPotURL(req.URL)
		},
	}
}

// Fetch performs an HTTP request for the solver page.
func (p *Pot) Fetch(ctx context.Context, req PotFetchRequest) (PotFetchResponse, error) {
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	if method != http.MethodGet && method != http.MethodPost {
		return PotFetchResponse{}, errors.New("pot: fetch method is not allowed")
	}
	u, err := url.Parse(req.URL)
	if err != nil {
		return PotFetchResponse{}, err
	}
	if err := checkPotURL(u); err != nil {
		return PotFetchResponse{}, err
	}
	var body io.Reader
	if req.Body != "" {
		body = strings.NewReader(req.Body)
	}
	r, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return PotFetchResponse{}, err
	}
	for k, v := range req.Headers {
		r.Header.Set(k, v)
	}
	if r.Header.Get("User-Agent") == "" {
		r.Header.Set("User-Agent", solverPageUserAgent)
	}
	resp, err := p.client.Do(r)
	if err != nil {
		return PotFetchResponse{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return PotFetchResponse{}, err
	}
	return PotFetchResponse{
		OK:     resp.StatusCode >= 200 && resp.StatusCode < 300,
		Status: resp.StatusCode,
		Body:   string(data),
	}, nil
}

const solverPageUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"

// potProvider runs YouTube's EJS player-script solver in a hidden page. The
// TVHTML5 audio client needs its signatureTimestamp, signatureCipher and n
// solved; a page is kept only while it is solving, a session's tracks sharing it.
type potProvider struct {
	// mu guards the window state, closed flag, and idle timer. Never hold mu
	// while calling synchronous mygo.Window / mygo.Page methods.
	mu     sync.Mutex
	win    *mygo.Window
	page   *mygo.Page
	ready  bool
	closed bool
	idle   *time.Timer
	// used is when the page last solved something, for the timer that closes
	// a window that has served its solve.
	used time.Time
	// solveMu holds the one solve at a time a session does.
	solveMu sync.Mutex
}

const (
	// potIdle is how long the window stays after a solve, for a session whose
	// tracks solve again soon.
	potIdle = 30 * time.Second
	// potReadyLimit is how long the page may take to be ready.
	potReadyLimit = 5 * time.Second
	// potSolveLimit is how long loading the player script and solving its
	// challenges may take.
	potSolveLimit = 20 * time.Second
)

func newPOTProvider() *potProvider { return &potProvider{} }

// potPage returns the solver page with the EJS scripts inlined: the page
// loads with no request of its own.
func potPage() string {
	page, _ := potFS.ReadFile("pot_page.html")
	html := string(page)
	for _, s := range []struct{ file, id string }{
		{"yt.solver.lib.js", "melo-solver-lib"},
		{"yt.solver.core.js", "melo-solver-core"},
	} {
		script, _ := potFS.ReadFile(s.file)
		// The solver carries the player with it; text/plain holds its source
		// without running it on this page.
		old := `<script type="text/plain" id="` + s.id + `" src="` + s.file + `"></script>`
		html = strings.Replace(html, old,
			`<script type="text/plain" id="`+s.id+`">`+string(script)+`</script>`, 1)
	}
	return html
}

func (p *potProvider) isClosed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

// open returns the page of a window that has the solver page ready, opening
// one when none is.
func (p *potProvider) open(ctx context.Context) (*mygo.Page, error) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil, errors.New("pot: provider closed")
	}
	if p.win != nil && p.ready && p.page != nil {
		page := p.page
		p.mu.Unlock()
		return page, nil
	}
	stale := p.win
	p.win = nil
	p.page = nil
	p.ready = false
	p.mu.Unlock()

	if stale != nil {
		stale.Close()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	win := mygo.NewWindow(mygo.WindowOptions{
		Hidden: true,
		Width:  480,
		Height: 360,
		// The page is at YouTube's origin; this lets it reach Pot.Fetch.
		Page: mygo.PageOptions{TrustedOrigins: []string{"https://www.youtube.com"}},
	})
	if p.isClosed() || ctx.Err() != nil {
		win.Close()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("pot: provider closed")
	}
	page := win.Page()
	page.SetUserAgent(solverPageUserAgent)
	page.LoadHTML(potPage(), "https://www.youtube.com/")
	deadline := time.Now().Add(potReadyLimit)
	for {
		if p.isClosed() {
			win.Close()
			return nil, errors.New("pot: provider closed")
		}
		if err := ctx.Err(); err != nil {
			win.Close()
			return nil, err
		}
		if v, err := page.EvalContext(ctx, "document.readyState === 'complete' && window.potReady === true"); err == nil && v == true {
			break
		}
		if time.Now().After(deadline) {
			win.Close()
			return nil, errors.New("pot: page not ready")
		}
		time.Sleep(50 * time.Millisecond)
	}

	p.mu.Lock()
	if p.closed || ctx.Err() != nil {
		p.mu.Unlock()
		win.Close()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("pot: provider closed")
	}
	prev := p.win
	p.win = win
	p.page = page
	p.ready = true
	p.mu.Unlock()
	if prev != nil {
		prev.Close()
	}
	return page, nil
}

// TVSignatureTimestamp returns the signature timestamp of the TCL player
// script the TVHTML5 client expects.
func (p *potProvider) TVSignatureTimestamp(ctx context.Context, playerID string) (int, error) {
	v, err := p.withPage(ctx, "return await window.__meloTVSignatureTimestamp("+strconv.Quote(playerID)+")")
	if err != nil {
		return 0, err
	}
	switch n := v.(type) {
	case int64:
		return int(n), nil
	case int:
		return n, nil
	case float64:
		return int(n), nil
	default:
		return 0, errors.New("pot: no TV signature timestamp")
	}
}

// SolveTVN solves the n challenge with the TV client's TCL player script.
func (p *potProvider) SolveTVN(ctx context.Context, n, playerID string) (string, error) {
	v, err := p.withPage(ctx, "return await window.__meloTVSolveN("+strconv.Quote(n)+", "+strconv.Quote(playerID)+")")
	if err != nil {
		return "", err
	}
	solved, _ := v.(string)
	if solved == "" {
		return "", errors.New("pot: empty TV n solution")
	}
	return solved, nil
}

// SolveTVSignature solves a signatureCipher signature with the TV client's
// TCL player script.
func (p *potProvider) SolveTVSignature(ctx context.Context, s, playerID string) (string, error) {
	v, err := p.withPage(ctx, "return await window.__meloTVSolveSig("+strconv.Quote(s)+", "+strconv.Quote(playerID)+")")
	if err != nil {
		return "", err
	}
	solved, _ := v.(string)
	if solved == "" {
		return "", errors.New("pot: empty TV signature solution")
	}
	return solved, nil
}

// withPage runs one expression on the hidden page, opening the window for it
// and keeping it for the idle period after.
func (p *potProvider) withPage(ctx context.Context, script string) (any, error) {
	if p.isClosed() {
		return nil, errors.New("pot: provider closed")
	}
	p.solveMu.Lock()
	defer p.solveMu.Unlock()
	if p.isClosed() {
		return nil, errors.New("pot: provider closed")
	}
	p.stopIdle()
	page, err := p.open(ctx)
	if err != nil {
		p.closeWindow()
		return nil, err
	}
	defer p.armIdle()
	ctx, cancel := context.WithTimeout(ctx, potSolveLimit)
	defer cancel()
	v, err := page.EvalContext(ctx, script)
	if err != nil {
		return nil, err
	}
	return v, nil
}

// armIdle closes the window once it has served nothing for potIdle.
func (p *potProvider) armIdle() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.win == nil {
		return
	}
	p.used = time.Now()
	if p.idle != nil {
		p.idle.Stop()
	}
	p.idle = time.AfterFunc(potIdle, p.idleClose)
}

// idleClose closes the window if no solve has used it since it was armed: a
// solve that started meanwhile arms another.
func (p *potProvider) idleClose() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	if time.Since(p.used) < potIdle {
		if p.idle != nil {
			p.idle.Stop()
		}
		p.idle = time.AfterFunc(potIdle-time.Since(p.used), p.idleClose)
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	p.solveMu.Lock()
	defer p.solveMu.Unlock()
	if p.isClosed() {
		return
	}
	p.closeWindow()
}

func (p *potProvider) stopIdle() {
	p.mu.Lock()
	if p.idle != nil {
		p.idle.Stop()
		p.idle = nil
	}
	p.mu.Unlock()
}

// closeWindow closes the window the solver page ran in, and WebKit's processes
// with it, a few seconds later.
func (p *potProvider) closeWindow() {
	p.mu.Lock()
	if p.idle != nil {
		p.idle.Stop()
		p.idle = nil
	}
	win := p.win
	p.win = nil
	p.page = nil
	p.ready = false
	p.mu.Unlock()

	if win != nil {
		slog.Debug("solver: closing the hidden window")
		win.Close()
	}
}

// close closes the window for good, as the app quits.
func (p *potProvider) close() {
	p.mu.Lock()
	p.closed = true
	if p.idle != nil {
		p.idle.Stop()
		p.idle = nil
	}
	win := p.win
	p.win = nil
	p.page = nil
	p.ready = false
	p.mu.Unlock()

	if win != nil {
		slog.Debug("solver: closing the hidden window")
		win.Close()
	}
}

var _ ytmusic.TVPlayerSolver = (*potProvider)(nil)
