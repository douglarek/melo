package app

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/douglarek/melo/internal/ytmusic"
)

type artwork struct {
	bmp      *ui.Bitmap
	data     []byte
	color    s.Color
	failed   bool
	size     int64
	lastUsed time.Time
}

type mosaicEntry struct {
	bmp      *ui.Bitmap
	size     int64
	lastUsed time.Time
}

const (
	artSmallSide     = 96
	artMediumSide    = 192
	artLargeSide     = 384
	artNotification  = 96
	artMosaicSide    = 192
	maxArtEntries    = 1024
	maxArtBytes      = 96 << 20
	maxMosaicEntries = 64
	maxMosaicBytes   = 32 << 20
	artLoadWorkers   = 4
)

var artworkSizePattern = regexp.MustCompile(`=w\d+-h\d+`)

type artCache struct {
	mu      sync.Mutex
	art     map[string]*artwork
	busy    map[string]bool
	mosaics map[string]*mosaicEntry
	pinned  map[string]bool
	colors  map[string]s.Color
	post    func(func())
	dir     string

	postPending bool
	artBytes    int64
	mosaicBytes int64
	mosaicLimit int64
	maxArt      int
	maxMosaic   int
	// The covers on disk share the cache's limit, which prunes them as the
	// files used longest ago: this cache keeps them in memory only.
	sem chan struct{}
}

func newArtCache(post func(func()), dir string) *artCache {
	return &artCache{
		art:         map[string]*artwork{},
		busy:        map[string]bool{},
		mosaics:     map[string]*mosaicEntry{},
		pinned:      map[string]bool{},
		colors:      map[string]s.Color{},
		post:        post,
		dir:         dir,
		maxArt:      maxArtEntries,
		maxMosaic:   maxMosaicEntries,
		mosaicLimit: maxMosaicBytes,
		sem:         make(chan struct{}, artLoadWorkers),
	}
}

func artworkSideFor(size float32) int {
	pixels := int(size * 2)
	switch {
	case pixels <= artSmallSide:
		return artSmallSide
	case pixels <= artMediumSide:
		return artMediumSide
	default:
		return artLargeSide
	}
}

func artworkCacheKey(u string, side int) string {
	return u + "|" + strconv.Itoa(side)
}

func sizedArtworkURL(u string, side int) string {
	if !strings.Contains(u, "=w") {
		return u
	}
	return artworkSizePattern.ReplaceAllString(u, fmt.Sprintf("=w%d-h%d", side, side))
}

func (c *artCache) get(u string, side int) *artwork {
	if u == "" {
		return nil
	}
	if side <= 0 {
		side = artMediumSide
	}
	key := artworkCacheKey(u, side)

	c.mu.Lock()
	if a, ok := c.art[key]; ok {
		a.lastUsed = time.Now()
		c.mu.Unlock()
		return a
	}
	if c.busy[key] {
		c.mu.Unlock()
		return nil
	}
	c.busy[key] = true
	c.mu.Unlock()

	go func(targetURL string, targetSide int, cacheKey string) {
		c.sem <- struct{}{}
		bmp, data, size, avg, err := loadArtwork(targetURL, targetSide, c.dir)
		<-c.sem
		c.mu.Lock()
		delete(c.busy, cacheKey)
		if err != nil {
			c.art[cacheKey] = &artwork{failed: true, lastUsed: time.Now()}
		} else {
			c.art[cacheKey] = &artwork{bmp: bmp, data: data, color: avg, size: size, lastUsed: time.Now()}
			c.colors[cacheKey] = avg
			c.artBytes += size
		}
		before := c.artBytes
		c.evictArtLocked()
		evicted := before - c.artBytes
		c.mu.Unlock()
		if evicted > 8<<20 {
			go debug.FreeOSMemory()
		}

		c.schedulePost()
	}(u, side, key)

	return nil
}

// schedulePost coalesces the redraws caused by many covers finishing at once.
func (c *artCache) schedulePost() {
	if c.post == nil {
		return
	}
	c.mu.Lock()
	if c.postPending {
		c.mu.Unlock()
		return
	}
	c.postPending = true
	c.mu.Unlock()

	time.AfterFunc(80*time.Millisecond, func() {
		c.mu.Lock()
		c.postPending = false
		c.mu.Unlock()
		c.post(func() {})
	})
}

func (c *artCache) setPinned(pins map[string]bool) {
	c.mu.Lock()
	c.pinned = pins
	c.mu.Unlock()
}

func (c *artCache) evictArtLocked() {
	for len(c.art) > c.maxArt || (maxArtBytes > 0 && c.artBytes > maxArtBytes) {
		var oldestKey string
		var oldest time.Time
		for key, art := range c.art {
			if c.pinned[key] {
				continue
			}
			if oldestKey == "" || art.lastUsed.Before(oldest) {
				oldestKey = key
				oldest = art.lastUsed
			}
		}
		if oldestKey == "" {
			return
		}
		c.artBytes -= c.art[oldestKey].size
		delete(c.art, oldestKey)
		delete(c.colors, oldestKey)
	}
	if c.artBytes < 0 {
		c.artBytes = 0
	}
}

func (c *artCache) evictMosaicLocked() {
	for len(c.mosaics) > c.maxMosaic || (c.mosaicLimit > 0 && c.mosaicBytes > c.mosaicLimit) {
		var oldestKey string
		var oldest time.Time
		for key, entry := range c.mosaics {
			if oldestKey == "" || entry.lastUsed.Before(oldest) {
				oldestKey = key
				oldest = entry.lastUsed
			}
		}
		if oldestKey == "" {
			return
		}
		c.mosaicBytes -= c.mosaics[oldestKey].size
		delete(c.mosaics, oldestKey)
	}
	if c.mosaicBytes < 0 {
		c.mosaicBytes = 0
	}
}

func loadArtwork(u string, side int, dir string) (*ui.Bitmap, []byte, int64, s.Color, error) {
	cacheKey := artworkCacheKey(u, side)
	if dir != "" {
		if data, err := os.ReadFile(artworkDiskPath(dir, cacheKey)); err == nil {
			if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
				img = fitArtwork(img, side)
				bmp := ui.NewBitmap(img)
				bounds := img.Bounds()
				size := int64(bounds.Dx()*bounds.Dy()*4) + int64(len(data))
				return bmp, data, size, averageColor(img), nil
			}
		}
	}

	fetchURL := sizedArtworkURL(u, side)
	bmp, data, size, avg, err := downloadArtwork(fetchURL, side)
	if err != nil && fetchURL != u {
		bmp, data, size, avg, err = downloadArtwork(u, side)
	}
	if err != nil {
		return nil, nil, 0, s.Color{}, err
	}
	if dir != "" {
		_ = writeArtworkDisk(dir, cacheKey, data)
	}
	return bmp, data, size, avg, nil
}

func downloadArtwork(u string, side int) (*ui.Bitmap, []byte, int64, s.Color, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, 0, s.Color{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, 0, s.Color{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, 0, s.Color{}, fmt.Errorf("artwork HTTP %d", resp.StatusCode)
	}

	img, _, err := image.Decode(resp.Body)
	if err != nil {
		return nil, nil, 0, s.Color{}, err
	}
	img = fitArtwork(img, side)
	bounds := img.Bounds()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		return nil, nil, 0, s.Color{}, err
	}
	data := buf.Bytes()
	size := int64(bounds.Dx()*bounds.Dy()*4) + int64(len(data))
	return ui.NewBitmap(img), data, size, averageColor(img), nil
}

func averageColor(img image.Image) s.Color {
	bounds := img.Bounds()
	step := max(1, max(bounds.Dx(), bounds.Dy())/8)
	var rs, gs, bs, count uint64
	for y := bounds.Min.Y; y < bounds.Max.Y; y += step {
		for x := bounds.Min.X; x < bounds.Max.X; x += step {
			r, g, b, _ := img.At(x, y).RGBA()
			rs += uint64(r)
			gs += uint64(g)
			bs += uint64(b)
			count++
		}
	}
	if count == 0 {
		return s.Color{}
	}
	return s.RGBA(uint8((rs/count)>>8), uint8((gs/count)>>8), uint8((bs/count)>>8), 1)
}

func (c *artCache) colorFor(key string) (s.Color, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	color, ok := c.colors[key]
	return color, ok
}

func (c *artCache) cached(u string, side int) *artwork {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.art[artworkCacheKey(u, side)]
}

func artworkDiskPath(dir, key string) string {
	if dir == "" {
		return ""
	}
	sum := sha1.Sum([]byte(key))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+".jpg")
}

func writeArtworkDisk(dir, key string, data []byte) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".artwork-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, artworkDiskPath(dir, key))
}

func (c *artCache) Clear() {
	c.mu.Lock()
	c.art = map[string]*artwork{}
	c.busy = map[string]bool{}
	c.mosaics = map[string]*mosaicEntry{}
	c.pinned = map[string]bool{}
	c.colors = map[string]s.Color{}
	c.artBytes = 0
	c.mosaicBytes = 0
	c.mu.Unlock()

	if c.dir == "" {
		return
	}
	_ = os.RemoveAll(c.dir)
}

// fitArtwork downscales large covers to the requested cache side.
func fitArtwork(img image.Image, maxSide int) image.Image {
	b := img.Bounds()
	if b.Dx() <= maxSide && b.Dy() <= maxSide {
		return img
	}
	scale := float64(maxSide) / float64(max(b.Dx(), b.Dy()))
	w := max(1, int(float64(b.Dx())*scale))
	h := max(1, int(float64(b.Dy())*scale))
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
	return dst
}

// playlistCover renders a playlist cover, using a 2x2 mosaic of the first
// tracks when YouTube Music does not provide a dedicated cover.
func (a *app) playlistCover(pl *ytmusic.Playlist, size, radius float32) {
	if pl.Thumbnail != "" || len(pl.Tracks) == 0 {
		a.coverImage(pl.Thumbnail, size, radius)
		return
	}

	urls := make([]string, 0, 4)
	key := pl.ID
	hasThumb := false
	for i := 0; i < 4 && i < len(pl.Tracks); i++ {
		u := pl.Tracks[i].Thumbnail
		urls = append(urls, u)
		key += "|" + u
		if u != "" {
			hasThumb = true
		}
	}
	if !hasThumb {
		a.coverImage("", size, radius)
		return
	}
	if bmp := a.art.mosaic(key, urls); bmp != nil {
		a.coverBitmap(bmp, size, radius)
		return
	}

	// Images are still loading; show the individual cells meanwhile.
	p := a.pal
	cellSize := size / 2
	grid := ui.Box().Style(s.Width(size), s.Height(size), s.Radius(radius), s.Background(p.card), s.Overflow(s.Clip))
	grid.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			for row := 0; row < 2; row++ {
				ui.Row().Style(s.Width(s.Fill), s.Height(cellSize)).Children(func() {
					for col := 0; col < 2; col++ {
						idx := row*2 + col
						if idx < len(pl.Tracks) && pl.Tracks[idx].Thumbnail != "" {
							a.coverImage(pl.Tracks[idx].Thumbnail, cellSize, 0)
							continue
						}
						ui.Box().Style(s.Width(cellSize), s.Height(cellSize), s.Background(p.card), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Icon(iconMusic).Style(s.Width(size*0.14), s.Height(size*0.14), s.TextColor(p.muted))
						})
					}
				})
			}
		})
	})
}

// mosaic composes up to four square-cropped artworks into one rounded image.
func (c *artCache) mosaic(key string, urls []string) *ui.Bitmap {
	c.mu.Lock()
	if entry, ok := c.mosaics[key]; ok {
		entry.lastUsed = time.Now()
		c.mu.Unlock()
		return entry.bmp
	}
	c.mu.Unlock()

	arts := make([]*artwork, len(urls))
	for i, u := range urls {
		if u == "" {
			continue
		}
		art := c.get(u, artMosaicSide)
		if art == nil {
			return nil
		}
		arts[i] = art
	}

	const mosaicPixels = 320
	cell := mosaicPixels / 2
	dst := image.NewRGBA(image.Rect(0, 0, mosaicPixels, mosaicPixels))
	for i, art := range arts {
		if art == nil || len(art.data) == 0 {
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(art.data))
		if err != nil {
			continue
		}
		rect := image.Rect((i%2)*cell, (i/2)*cell, (i%2)*cell+cell, (i/2)*cell+cell)
		xdraw.ApproxBiLinear.Scale(dst, rect, img, squareCrop(img), xdraw.Src, nil)
	}
	bmp := ui.NewBitmap(dst)

	c.mu.Lock()
	entry := &mosaicEntry{bmp: bmp, size: int64(mosaicPixels * mosaicPixels * 4), lastUsed: time.Now()}
	c.mosaics[key] = entry
	c.mosaicBytes += entry.size
	before := c.mosaicBytes
	c.evictMosaicLocked()
	evicted := before - c.mosaicBytes
	c.mu.Unlock()
	if evicted > 8<<20 {
		go debug.FreeOSMemory()
	}
	return bmp
}

func squareCrop(img image.Image) image.Rectangle {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	side := min(w, h)
	x := b.Min.X + (w-side)/2
	y := b.Min.Y + (h-side)/2
	return image.Rect(x, y, x+side, y+side)
}

func (a *app) coverBitmap(bmp *ui.Bitmap, size, radius float32) {
	p := a.pal
	box := ui.Box().Style(s.Width(size), s.Height(size), s.Radius(radius), s.Background(p.card))
	box.Children(func() {
		ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(radius))
	})
}

// coverImage renders an artwork image or a graceful placeholder if still loading.
func (a *app) coverImage(u string, size float32, radius float32) {
	a.coverImageTinted(u, size, radius, true, a.pal.card, a.pal.muted)
}

func (a *app) coverImageCached(u string, size float32, radius float32) {
	a.coverImageTinted(u, size, radius, false, a.pal.card, a.pal.muted)
}

// coverImageTinted renders an artwork, and the colors its placeholder has
// until it loads, for a view of a background other than the pages'.
func (a *app) coverImageTinted(u string, size, radius float32, load bool, card, faint s.Color) {
	box := ui.Box().Style(s.Width(size), s.Height(size), s.Radius(radius), s.Background(card), s.Align(s.Center), s.Justify(s.Center))
	if u == "" {
		box.Children(func() {
			ui.Icon(iconMusic).Style(s.Width(size*0.4), s.Height(size*0.4), s.TextColor(faint))
		})
		return
	}

	side := artworkSideFor(size)
	if color, ok := a.art.colorFor(artworkCacheKey(u, side)); ok {
		box.Style(s.Background(color))
	}
	if a.pl != nil {
		if cur := a.pl.Current(); cur != nil && cur.Thumbnail == u {
			if a.artPins == nil {
				a.artPins = map[string]bool{}
			}
			a.artPins[artworkCacheKey(u, side)] = true
		}
	}

	var art *artwork
	if load {
		art = a.art.get(u, side)
	} else {
		art = a.art.cached(u, side)
	}
	if art != nil && art.bmp != nil {
		box.Children(func() {
			ui.Image(art.bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(radius))
		})
	} else {
		box.Children(func() {
			ui.Icon(iconMusic).Style(s.Width(size*0.4), s.Height(size*0.4), s.TextColor(faint))
		})
	}
}
