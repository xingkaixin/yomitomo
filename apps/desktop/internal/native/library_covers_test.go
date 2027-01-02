package native

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func TestRemoteWeReadCoverLoadsAndCachesOnShelfAndPicker(t *testing.T) {
	coverPNG := makeSampleCoverPNG(t, 120, 180)
	var fetches atomic.Int32
	gate := make(chan struct{})

	resources := pickerTestResources()
	resources.Books.Shell.Color = s.Hex("#111111")
	resources.Light.Panel.Color = s.Hex("#ffffff")
	resources.Light.Desk.Color = s.Hex("#f5f3ef")
	resources.Light.Ink.Color = s.Hex("#1c1a17")
	resources.Light.Muted.Color = s.Hex("#6e6961")
	resources.Light.Progress.Color = s.Hex("#1c1a17")
	resources.Light.ShelfTop.Color = s.Hex("#e7dfd2")
	resources.Light.ShelfBottom.Color = s.Hex("#d8cdb9")
	resources.Light.Crate.Inner.Color = s.Hex("#5a4430")
	resources.Light.Crate.Top.Color = s.Hex("#d4b88f")
	resources.Light.Crate.Bottom.Color = s.Hex("#bb9a70")
	resources.Light.Crate.Edge.Color = s.Hex("#9c7c55")

	settings := store.DefaultSettings()
	settings.UILanguage = "zh-CN"
	settings.ThemeID = "light"
	now := "2026-04-01T00:00:00Z"
	settings.OnboardingCompletedAt = &now

	coverURL := "https://cdn.weread.qq.com/weread/cover/demo-book.png"
	weReadBook := store.WeReadBookRecord{
		BookID: "wr-1",
		Title:  "李诞工作手册",
		Author: "李诞",
		Cover:  coverURL,
	}
	col := store.Collection{ID: "col-wr", Name: "有趣的书"}
	entities := []store.LibraryCatalogEntity{
		{
			Kind: "item", Source: "weread", SortTime: "2026-04-12T10:00:00Z",
			Weread: &weReadBook,
		},
		{
			Kind: "col", Collection: &col, SortTime: "2026-04-11T10:00:00Z",
			CoverMembers: []store.LibraryCatalogEntity{{Kind: "item", Source: "weread", Weread: &weReadBook}},
		},
	}

	app := New(Options{
		ReadOnly:  true,
		Resources: resources,
		Store: store.DesktopStore{
			Settings:    settings,
			Collections: []store.Collection{col},
		},
		FetchImage: func(_ context.Context, rawURL string) ([]byte, string) {
			if rawURL == coverURL {
				fetches.Add(1)
				<-gate
				return coverPNG, "image/png"
			}
			return nil, ""
		},
		Invoke: func(_ context.Context, channel string, input ...any) (any, error) {
			switch channel {
			case "library-catalog:list":
				return store.LibraryCatalogListResult{
					Entities:   entities,
					ItemCounts: store.LibraryCatalogItemCounts{Weread: 1},
					Page:       1,
					PageSize:   12,
					TotalCount: len(entities),
				}, nil
			case "weread:get-settings":
				return store.WeReadSettings{Configured: true}, nil
			default:
				return map[string]any{}, nil
			}
		},
	})

	w := ui.NewTester(app.Show, 1080, 720)
	waitPickerText(t, w, "李诞工作手册")
	before := w.Image()

	// Both the shelf book and the collection crate member share one deduplicated fetch.
	close(gate)
	deadline := time.Now().Add(2 * time.Second)
	var after []byte
	for time.Now().Before(deadline) {
		w.Frame()
		cur := w.Image().Pix
		if !bytes.Equal(before.Pix, cur) {
			after = cur
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if after == nil {
		t.Fatal("expected shelf and crate covers to repaint after remote WeRead cover loaded")
	}
	if got := fetches.Load(); got != 1 {
		t.Fatalf("expected 1 deduplicated fetch for shared WeRead cover URL, got %d", got)
	}
}

func makeSampleCoverJPEGDataURL(t *testing.T, seed, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x*3 + seed*37) % 256),
				G: uint8((y*5 + seed*53) % 256),
				B: uint8(((x^y)*7 + seed*97) % 256),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestDataCoverScalesDownCachesAndBoundsLRU(t *testing.T) {
	largeDataURL := makeSampleCoverJPEGDataURL(t, 1, 900, 1200)
	var coverInvokes atomic.Int32
	app := New(Options{
		ReadOnly:  true,
		Resources: pickerTestResources(),
		Invoke: func(_ context.Context, channel string, input ...any) (any, error) {
			if channel == "article:get-cover" {
				coverInvokes.Add(1)
				return largeDataURL, nil
			}
			return "", nil
		},
	})

	img1 := app.coverImage(largeDataURL)
	if img1 == nil {
		t.Fatal("expected decoded scaled cover image")
	}
	w, h := ui.ImageSize(img1)
	if w <= 0 || h <= 0 || w > defaultCoverMaxDim || h > defaultCoverMaxDim {
		t.Fatalf("expected cover scaled within %dpx, got %.0fx%.0f", defaultCoverMaxDim, w, h)
	}

	// Second lookup must return the exact cached ImageSource instance.
	img2 := app.coverImage(largeDataURL)
	if img1 != img2 {
		t.Fatal("expected repeated coverImage lookup to hit LRU cache")
	}

	// Article cover source IPC lookup is cached and invalidated on article update/delete.
	if got := app.articleCoverSource("ebook", "art-1"); got != largeDataURL {
		t.Fatalf("expected cached article cover source, got len=%d", len(got))
	}
	_ = app.articleCoverSource("ebook", "art-1")
	if got := coverInvokes.Load(); got != 1 {
		t.Fatalf("expected 1 article:get-cover invoke while cached, got %d", got)
	}
	app.invalidateArticleCover("art-1")
	_ = app.articleCoverSource("ebook", "art-1")
	if got := coverInvokes.Load(); got != 2 {
		t.Fatalf("expected re-fetch after invalidateArticleCover, got %d", got)
	}

	// Bitmap cache stays strictly bounded at maxCoverBitmapEntries.
	app.coverBitmaps = newCoverBitmapCache(8)
	for i := range 20 {
		src := makeSampleCoverJPEGDataURL(t, i+10, 40, 60)
		if app.coverImage(src) == nil {
			t.Fatalf("failed to decode cover %d", i)
		}
	}
	app.coverBitmaps.mu.Lock()
	gotLen := len(app.coverBitmaps.items)
	app.coverBitmaps.mu.Unlock()
	if gotLen > 8 {
		t.Fatalf("expected coverBitmaps LRU capped at 8, got %d", gotLen)
	}
}

func TestRemoteCoversCancelOnPageFlipAndStayBounded(t *testing.T) {
	fastPNG := makeSampleCoverPNG(t, 80, 120)
	var page1Canceled atomic.Int32
	var page2Loaded atomic.Int32
	blockSlow := make(chan struct{})
	defer close(blockSlow)

	makePage := func(page int) []store.LibraryCatalogEntity {
		out := make([]store.LibraryCatalogEntity, 12)
		for i := range 12 {
			host := "slow"
			if page == 2 {
				host = "fast"
			}
			out[i] = store.LibraryCatalogEntity{
				Kind: "item", Source: "weread", SortTime: "2026-04-12T10:00:00Z",
				Weread: &store.WeReadBookRecord{
					BookID: fmt.Sprintf("wr-%d-%d", page, i),
					Title:  fmt.Sprintf("Page%d Book %02d", page, i),
					Cover:  fmt.Sprintf("https://%s.example.com/c-%d-%d.png", host, page, i),
				},
			}
		}
		return out
	}
	p1 := makePage(1)
	p2 := makePage(2)

	resources := pickerTestResources()
	settings := store.DefaultSettings()
	settings.UILanguage = "zh-CN"
	now := "2026-04-01T00:00:00Z"
	settings.OnboardingCompletedAt = &now

	app := New(Options{
		ReadOnly:  true,
		Resources: resources,
		Store:     store.DesktopStore{Settings: settings},
		FetchImage: func(ctx context.Context, rawURL string) ([]byte, string) {
			if rawURL[:19] == "https://slow.exampl" {
				select {
				case <-ctx.Done():
					page1Canceled.Add(1)
					return nil, ""
				case <-blockSlow:
					return nil, ""
				}
			}
			page2Loaded.Add(1)
			return fastPNG, "image/png"
		},
		Invoke: func(_ context.Context, channel string, input ...any) (any, error) {
			switch channel {
			case "library-catalog:list":
				req, _ := input[0].(store.LibraryCatalogListInput)
				ents := p1
				if req.Page == 2 {
					ents = p2
				}
				return store.LibraryCatalogListResult{
					Entities:   ents,
					Page:       req.Page,
					PageSize:   12,
					TotalCount: 24,
				}, nil
			case "weread:get-settings":
				return store.WeReadSettings{Configured: true}, nil
			default:
				return map[string]any{}, nil
			}
		},
	})

	w := ui.NewTester(app.Show, 1080, 720)
	defer w.Close()
	waitPickerText(t, w, "Page1 Book 00")
	time.Sleep(30 * time.Millisecond)

	// Flip to Page 2 while all 6 remoteImageSem slots are occupied by blocked Page 1 fetches.
	app.changeCatalog(func(q *catalogQuery) { q.Page = 2 })
	waitPickerText(t, w, "Page2 Book 00")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		w.Frame()
		if page2Loaded.Load() == 12 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if page2Loaded.Load() != 12 {
		t.Fatalf("expected all 12 Page 2 covers to load without head-of-line blocking, got %d (page1Canceled=%d)", page2Loaded.Load(), page1Canceled.Load())
	}
	if page1Canceled.Load() == 0 {
		t.Fatal("expected blocked Page 1 remote cover fetches to be canceled on page flip")
	}

	// Verify remoteImages cache enforces LRU capacity bound.
	cache := newRemoteImageCache(16)
	for i := range 50 {
		cache.getOrCreate(fmt.Sprintf("https://cdn.example.com/%d.png", i))
	}
	if cache.len() > 16 {
		t.Fatalf("expected remoteImages LRU capped at 16, got %d", cache.len())
	}
}

func TestLibrarySearchDebouncesAndClearIsImmediate(t *testing.T) {
	var mu sync.Mutex
	var queries []string

	settings := store.DefaultSettings()
	settings.UILanguage = "zh-CN"
	now := "2026-04-01T00:00:00Z"
	settings.OnboardingCompletedAt = &now

	app := New(Options{
		ReadOnly:  true,
		Resources: pickerTestResources(),
		Store:     store.DesktopStore{Settings: settings},
		Invoke: func(_ context.Context, channel string, input ...any) (any, error) {
			switch channel {
			case "library-catalog:list":
				req, _ := input[0].(store.LibraryCatalogListInput)
				mu.Lock()
				queries = append(queries, req.Query)
				mu.Unlock()
				return store.LibraryCatalogListResult{Page: 1, PageSize: 12}, nil
			case "weread:get-settings":
				return store.WeReadSettings{}, nil
			default:
				return map[string]any{}, nil
			}
		},
	})

	w := ui.NewTester(app.Show, 1080, 720)
	defer w.Close()
	w.Frame()
	time.Sleep(20 * time.Millisecond)
	w.Frame()

	mu.Lock()
	queries = nil
	mu.Unlock()

	// Rapid typing must coalesce into a single debounced query.
	for _, q := range []string{"l", "lo", "loc", "loca", "local"} {
		app.query.Set(q)
		w.Advance(30 * time.Millisecond)
	}
	mu.Lock()
	duringTyping := len(queries)
	mu.Unlock()
	if duringTyping != 0 {
		t.Fatalf("expected 0 catalog queries during rapid typing before debounce settles, got %d", duringTyping)
	}

	w.Advance(searchDebounceDelay + 20*time.Millisecond)
	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		w.Frame()
		mu.Lock()
		n := len(queries)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	gotAfterDebounce := append([]string(nil), queries...)
	queries = nil
	mu.Unlock()
	if len(gotAfterDebounce) != 1 || gotAfterDebounce[0] != "local" {
		t.Fatalf("expected single debounced query [local], got %v", gotAfterDebounce)
	}

	// Clearing search takes effect immediately without waiting for debounce.
	app.query.Set("")
	w.Frame()
	deadline = time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		w.Frame()
		mu.Lock()
		n := len(queries)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	gotClear := append([]string(nil), queries...)
	mu.Unlock()
	if len(gotClear) != 1 || gotClear[0] != "" {
		t.Fatalf("expected immediate empty query on clear, got %v", gotClear)
	}
}

func TestLibraryRecentBannerLoadsAsyncWithoutBlockingShelf(t *testing.T) {
	releaseRecent := make(chan struct{})
	var recentReleased atomic.Bool
	defer func() {
		if recentReleased.CompareAndSwap(false, true) {
			close(releaseRecent)
		}
	}()

	art := store.ArticleSummaryRecord{
		ID:         "art-1",
		SourceType: "ebook",
		Title:      "Shelf Book Ready Immediately",
		CreatedAt:  "2026-04-12T10:00:00Z",
	}
	recentArt := store.ArticleSummaryRecord{
		ID:         "art-recent",
		SourceType: "web",
		Title:      "Continue Reading Article",
		CreatedAt:  "2026-04-12T10:00:00Z",
	}
	resources := pickerTestResources()
	resources.Words["zh"]["library.continueReading"] = "继续阅读"
	settings := store.DefaultSettings()
	settings.UILanguage = "zh-CN"
	now := "2026-04-01T00:00:00Z"
	settings.OnboardingCompletedAt = &now

	app := New(Options{
		ReadOnly:  true,
		Resources: resources,
		Store:     store.DesktopStore{Settings: settings},
		Invoke: func(_ context.Context, channel string, _ ...any) (any, error) {
			switch channel {
			case "library-catalog:list":
				return store.LibraryCatalogListResult{
					Entities:   []store.LibraryCatalogEntity{{Kind: "item", Source: "article", Article: &art, SortTime: art.CreatedAt}},
					Page:       1,
					PageSize:   12,
					TotalCount: 1,
				}, nil
			case "library-catalog:recent-reading":
				<-releaseRecent
				return &recentArt, nil
			case "reading-memory:review:queue":
				<-releaseRecent
				return map[string]any{}, nil
			case "weread:get-settings":
				return store.WeReadSettings{}, nil
			default:
				return map[string]any{}, nil
			}
		},
	})

	w := ui.NewTester(app.Show, 1080, 720)
	defer w.Close()

	// Shelf must render while recent-reading and review:queue are still blocked off-thread.
	waitPickerText(t, w, "Shelf Book Ready Immediately")
	if _, found := w.Find("Continue Reading Article"); found {
		t.Fatal("recent banner should not appear before async query resolves")
	}

	if recentReleased.CompareAndSwap(false, true) {
		close(releaseRecent)
	}
	waitPickerText(t, w, "Continue Reading Article")
}
