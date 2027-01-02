package native

import (
	"bytes"
	"cmp"
	"container/list"
	"context"
	"encoding/base64"
	"encoding/json"
	"hash/maphash"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	defaultCoverMaxDim        = 400
	maxCoverBitmapEntries     = 256
	maxRemoteImageEntries     = 256
	maxArticleCoverSrcEntries = 512
)

type coverBitmapKey struct {
	h1, h2 uint64
	length int
	maxDim int
}

type coverBitmapEntry struct {
	key coverBitmapKey
	img ui.ImageSource
}

type coverBitmapCache struct {
	mu    sync.Mutex
	cap   int
	seed1 maphash.Seed
	seed2 maphash.Seed
	items map[coverBitmapKey]*list.Element
	order *list.List
}

func newCoverBitmapCache(capacity int) *coverBitmapCache {
	return &coverBitmapCache{
		cap:   capacity,
		seed1: maphash.MakeSeed(),
		seed2: maphash.MakeSeed(),
		items: make(map[coverBitmapKey]*list.Element, capacity),
		order: list.New(),
	}
}

func (c *coverBitmapCache) key(src string, maxDim int) coverBitmapKey {
	return coverBitmapKey{
		h1:     maphash.String(c.seed1, src),
		h2:     maphash.String(c.seed2, src),
		length: len(src),
		maxDim: maxDim,
	}
}

func (c *coverBitmapCache) get(key coverBitmapKey) (ui.ImageSource, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		c.order.MoveToFront(el)
		return el.Value.(*coverBitmapEntry).img, true
	}
	return nil, false
}

func (c *coverBitmapCache) put(key coverBitmapKey, img ui.ImageSource) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		el.Value.(*coverBitmapEntry).img = img
		c.order.MoveToFront(el)
		return
	}
	el := c.order.PushFront(&coverBitmapEntry{key: key, img: img})
	c.items[key] = el
	for c.order.Len() > c.cap {
		oldest := c.order.Back()
		if oldest == nil {
			break
		}
		c.order.Remove(oldest)
		delete(c.items, oldest.Value.(*coverBitmapEntry).key)
	}
}

type articleCoverSrcEntry struct {
	key string
	src string
}

type articleCoverSrcCache struct {
	mu    sync.Mutex
	cap   int
	items map[string]*list.Element
	order *list.List
}

func newArticleCoverSrcCache(capacity int) *articleCoverSrcCache {
	return &articleCoverSrcCache{
		cap:   capacity,
		items: make(map[string]*list.Element, capacity),
		order: list.New(),
	}
}

func (c *articleCoverSrcCache) get(key string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		c.order.MoveToFront(el)
		return el.Value.(*articleCoverSrcEntry).src, true
	}
	return "", false
}

func (c *articleCoverSrcCache) put(key, src string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		el.Value.(*articleCoverSrcEntry).src = src
		c.order.MoveToFront(el)
		return
	}
	el := c.order.PushFront(&articleCoverSrcEntry{key: key, src: src})
	c.items[key] = el
	for c.order.Len() > c.cap {
		oldest := c.order.Back()
		if oldest == nil {
			break
		}
		c.order.Remove(oldest)
		delete(c.items, oldest.Value.(*articleCoverSrcEntry).key)
	}
}

func (c *articleCoverSrcCache) deleteKey(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		c.order.Remove(el)
		delete(c.items, key)
	}
}

func (c *articleCoverSrcCache) clearEmpty() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, el := range c.items {
		if el.Value.(*articleCoverSrcEntry).src == "" {
			c.order.Remove(el)
			delete(c.items, key)
		}
	}
}

type remoteImageEntry struct {
	url      string
	sig      *ui.Signal[ui.ImageSource]
	refs     int
	loading  bool
	done     bool
	fetchGen uint64
	cancel   context.CancelFunc
}

type remoteImageCache struct {
	cap   int
	items map[string]*list.Element
	order *list.List
}

func newRemoteImageCache(capacity int) *remoteImageCache {
	return &remoteImageCache{
		cap:   capacity,
		items: make(map[string]*list.Element, capacity),
		order: list.New(),
	}
}

func (c *remoteImageCache) len() int {
	if c == nil {
		return 0
	}
	return len(c.items)
}

func (c *remoteImageCache) getOrCreate(rawURL string) (*remoteImageEntry, context.CancelFunc) {
	if el, ok := c.items[rawURL]; ok {
		c.order.MoveToFront(el)
		return el.Value.(*remoteImageEntry), nil
	}
	entry := &remoteImageEntry{
		url: rawURL,
		sig: ui.NewSignalFunc[ui.ImageSource](nil, nil),
	}
	el := c.order.PushFront(entry)
	c.items[rawURL] = el
	var evictedCancel context.CancelFunc
	for c.order.Len() > c.cap {
		oldest := c.order.Back()
		if oldest == nil {
			break
		}
		evicted := oldest.Value.(*remoteImageEntry)
		c.order.Remove(oldest)
		delete(c.items, evicted.url)
		if evicted.cancel != nil {
			evictedCancel = evicted.cancel
			evicted.cancel = nil
			evicted.loading = false
		}
	}
	return entry, evictedCancel
}

func decodeCoverImage(raw []byte, contentType string) ui.ImageSource {
	return decodeCoverImageScaled(raw, contentType, defaultCoverMaxDim)
}

func decodeCoverImageScaled(raw []byte, contentType string, maxDim int) ui.ImageSource {
	if len(raw) == 0 {
		return nil
	}
	trimmed := bytes.TrimSpace(raw)
	if strings.Contains(strings.ToLower(contentType), "svg") || bytes.HasPrefix(trimmed, []byte("<svg")) || (bytes.HasPrefix(trimmed, []byte("<?xml")) && bytes.Contains(trimmed, []byte("<svg"))) {
		if svg, err := ui.ParseSVG(raw); err == nil {
			if w, h := svg.Size(); w > 0 && h > 0 {
				return svg
			}
		}
		return nil
	}
	if maxDim > 0 {
		if bmp, err := ui.DecodeBitmapScaled(raw, maxDim); err == nil {
			return bmp
		}
	}
	img, _ := ui.DecodeImage(raw)
	return img
}

func decodeDataImageScaled(src string, maxDim int) ui.ImageSource {
	if !strings.HasPrefix(src, "data:image/") {
		return nil
	}
	meta, data, ok := strings.Cut(src, ",")
	if !ok {
		return nil
	}
	if strings.HasSuffix(meta, ";base64") {
		raw, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return nil
		}
		return decodeCoverImageScaled(raw, meta, maxDim)
	}
	if strings.HasPrefix(meta, "data:image/svg+xml") {
		if decoded, err := url.PathUnescape(data); err == nil {
			if svg, err := ui.ParseSVG([]byte(decoded)); err == nil {
				if w, h := svg.Size(); w > 0 && h > 0 {
					return svg
				}
			}
		}
	}
	return nil
}

func (a *App) ensureCoverCaches() {
	if a.coverBitmaps == nil {
		a.coverBitmaps = newCoverBitmapCache(maxCoverBitmapEntries)
	}
	if a.articleCoverSrcs == nil {
		a.articleCoverSrcs = newArticleCoverSrcCache(maxArticleCoverSrcEntries)
	}
}

func (a *App) articleCoverSource(kind, articleID string) string {
	return a.articleCoverSourceCtx(context.Background(), kind, articleID)
}

func (a *App) articleCoverSourceCtx(ctx context.Context, kind, articleID string) string {
	if articleID == "" {
		return ""
	}
	a.ensureCoverCaches()
	cacheKey := kind + ":" + articleID
	if src, ok := a.articleCoverSrcs.get(cacheKey); ok {
		return src
	}
	channel := "article:get-cover"
	if kind == "pdf" {
		channel = "pdf:get-thumbnail"
	}
	out, _ := a.opts.Invoke(ctx, channel, articleID)
	if ctx.Err() != nil {
		return ""
	}
	src, _ := out.(string)
	a.articleCoverSrcs.put(cacheKey, src)
	return src
}

func (a *App) collectEntityDataCovers(ctx context.Context, entities []store.LibraryCatalogEntity, out *[]string) {
	for _, e := range entities {
		if ctx.Err() != nil {
			return
		}
		if e.Collection != nil {
			a.collectEntityDataCovers(ctx, e.CoverMembers, out)
			continue
		}
		if e.Weread != nil {
			if src := strings.TrimSpace(e.Weread.Cover); strings.HasPrefix(src, "data:image/") {
				*out = append(*out, src)
			}
			continue
		}
		if e.Article == nil {
			continue
		}
		switch e.Article.SourceType {
		case "pdf":
			if src := strings.TrimSpace(a.articleCoverSourceCtx(ctx, "pdf", e.Article.ID)); strings.HasPrefix(src, "data:image/") {
				*out = append(*out, src)
			}
		case "ebook":
			src := strings.TrimSpace(e.Article.LeadImageURL)
			if src == "" {
				src = strings.TrimSpace(a.articleCoverSourceCtx(ctx, "ebook", e.Article.ID))
			}
			if strings.HasPrefix(src, "data:image/") {
				*out = append(*out, src)
			}
		case "web":
			if src := strings.TrimSpace(e.Article.SiteIconURL); strings.HasPrefix(src, "data:image/") {
				*out = append(*out, src)
			}
		}
	}
}

func (a *App) warmDataCovers(ctx context.Context, entities []store.LibraryCatalogEntity) {
	var pending []string
	a.collectEntityDataCovers(ctx, entities, &pending)
	if len(pending) == 0 || ctx.Err() != nil {
		return
	}
	a.ensureCoverCaches()

	type decodeJob struct {
		src string
		key coverBitmapKey
	}
	var jobs []decodeJob
	seen := make(map[coverBitmapKey]struct{}, len(pending))
	for _, src := range pending {
		key := a.coverBitmaps.key(src, defaultCoverMaxDim)
		if _, dup := seen[key]; dup {
			continue
		}
		if _, ok := a.coverBitmaps.get(key); ok {
			continue
		}
		seen[key] = struct{}{}
		jobs = append(jobs, decodeJob{src: src, key: key})
	}
	if len(jobs) == 0 {
		return
	}

	workers := min(len(jobs), max(1, min(runtime.GOMAXPROCS(0), 6)))
	if workers == 1 {
		for _, j := range jobs {
			if ctx.Err() != nil {
				return
			}
			img := decodeDataImageScaled(j.src, defaultCoverMaxDim)
			if ctx.Err() != nil {
				return
			}
			a.coverBitmaps.put(j.key, img)
		}
		return
	}

	var next atomic.Int64
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				i := int(next.Add(1) - 1)
				if i >= len(jobs) {
					return
				}
				j := jobs[i]
				img := decodeDataImageScaled(j.src, defaultCoverMaxDim)
				if ctx.Err() != nil {
					return
				}
				a.coverBitmaps.put(j.key, img)
			}
		}()
	}
	wg.Wait()
}

func (a *App) invalidateArticleCover(articleID string) {
	if articleID == "" || a.articleCoverSrcs == nil {
		return
	}
	a.articleCoverSrcs.deleteKey("pdf:" + articleID)
	a.articleCoverSrcs.deleteKey("ebook:" + articleID)
}

func (a *App) clearEmptyArticleCoverSrcs() {
	if a.articleCoverSrcs == nil {
		return
	}
	a.articleCoverSrcs.clearEmpty()
}

func (a *App) coverImage(src string) ui.ImageSource {
	return a.coverImageScaled(src, defaultCoverMaxDim)
}

func (a *App) coverImageScaled(src string, maxDim int) ui.ImageSource {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil
	}
	if strings.HasPrefix(src, "data:image/") {
		a.ensureCoverCaches()
		key := a.coverBitmaps.key(src, maxDim)
		if img, ok := a.coverBitmaps.get(key); ok {
			return img
		}
		img := decodeDataImageScaled(src, maxDim)
		a.coverBitmaps.put(key, img)
		return img
	}
	if strings.HasPrefix(src, "//") {
		src = "https:" + src
	}
	if !strings.HasPrefix(src, "http://") && !strings.HasPrefix(src, "https://") {
		return nil
	}

	inView := ui.Current() != nil
	var fetchCtx context.Context
	var fetchGen uint64
	var startFetch bool

	a.remoteImageMu.Lock()
	if a.remoteImages == nil {
		a.remoteImages = newRemoteImageCache(maxRemoteImageEntries)
	}
	entry, evictedCancel := a.remoteImages.getOrCreate(src)
	if inView {
		entry.refs++
	}
	if !entry.done && !entry.loading {
		entry.loading = true
		entry.fetchGen++
		fetchGen = entry.fetchGen
		var cancel context.CancelFunc
		fetchCtx, cancel = context.WithCancel(context.Background())
		entry.cancel = cancel
		startFetch = true
	}
	sig := entry.sig
	a.remoteImageMu.Unlock()

	if evictedCancel != nil {
		evictedCancel()
	}

	if inView {
		ui.OnCleanup(func() {
			var cancelToRun context.CancelFunc
			a.remoteImageMu.Lock()
			if entry.refs > 0 {
				entry.refs--
			}
			// Cancel in-flight fetches once no mounted widget still displays this URL,
			// immediately freeing remoteImageSem slots for the new page/view.
			if entry.refs == 0 && entry.loading && entry.cancel != nil {
				cancelToRun = entry.cancel
				entry.cancel = nil
				entry.loading = false
			}
			a.remoteImageMu.Unlock()
			if cancelToRun != nil {
				cancelToRun()
			}
		})
	}

	if startFetch {
		ctx := ui.Current()
		if ctx == nil {
			ctx = a.ctx
		}
		fetch := a.opts.FetchImage
		sem := a.remoteImageSem
		go func() {
			if sem != nil {
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-fetchCtx.Done():
					return
				}
			}
			if fetchCtx.Err() != nil {
				return
			}
			var raw []byte
			var ct string
			if fetch != nil {
				raw, ct = fetch(fetchCtx, src)
			} else {
				raw, ct = importer.FetchImageBytes(fetchCtx, src, "", 4<<20, 12*time.Second)
			}
			if fetchCtx.Err() != nil {
				return
			}
			img := decodeCoverImageScaled(raw, ct, maxDim)
			a.remoteImageMu.Lock()
			if entry.fetchGen != fetchGen || fetchCtx.Err() != nil {
				a.remoteImageMu.Unlock()
				return
			}
			entry.loading = false
			entry.cancel = nil
			entry.done = true
			a.remoteImageMu.Unlock()
			if img == nil || ctx == nil {
				return
			}
			ctx.Post(func() {
				sig.Set(img)
			})
		}()
	}
	return sig.Get()
}

func (a *App) smallCover(e store.LibraryCatalogEntity, width, height float32) {
	t := a.theme
	bg, fg := t.Panel.Color, t.Ink.Color
	src, title := "", e.Title()
	if e.Weread != nil {
		bg, fg = a.resources.Books.Shell.Color, s.Hex("#ffffff")
		src = e.Weread.Cover
		letters := []rune(title)
		title = string(letters[:min(6, len(letters))])
	} else if e.Article != nil {
		src = e.Article.LeadImageURL
	}
	ui.Box().Style(s.Width(width), s.Height(height), s.NoShrink(true), s.Radius(3), s.Background(bg), s.TextColor(fg), s.Overflow(s.Clip), s.Shadow(s.BoxShadow{Y: 2, Blur: 5, Color: t.Shadow.Alpha(.16)})).Children(func() {
		ui.Dynamic(func() {
			if img := a.coverImage(src); img != nil {
				reader.Image(img).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(3))
			} else {
				ui.Text(title).Style(s.Margin(max(3, width/10)), s.FontSize(max(6, width/8)), s.FontWeight(s.Semibold), s.MaxLines(4))
			}
		})
	})
}

func (a *App) collectionCover(members []store.LibraryCatalogEntity, emptyView bool) {
	t := a.theme
	scale := float32(1)
	if emptyView {
		scale = 1.4
	}
	box := ui.Box().Style(s.Width(140*scale), s.Height(128*scale))
	if emptyView {
		box.Style(s.Margin(28, 0, 19.6))
	}
	box.Children(func() {
		if emptyView {
			for _, v := range []struct{ x, y, angle float32 }{{13, 6, -10}, {51, -14, 3}, {90, 9, 11}} {
				ui.Box().Style(s.Position(s.Absolute), s.Left(scale*v.x), s.Top(scale*v.y), s.Rotate(v.angle), s.Width(scale*37), s.Height(scale*51), s.Radius(4), s.Background(t.SurfaceTop.Alpha(.6))).Draw(func(p *ui.Painter, r ui.Rect) { p.StrokeDashed(r, t.Muted.Alpha(.4), 4, 1.5) })
			}
		}
		ui.Box().Style(s.Position(s.Absolute), s.Bottom(8*scale), s.Left(5*scale), s.Right(5*scale), s.Height(68*scale), s.Radius(3*scale), s.Background(t.Crate.Inner.Color), s.BorderColor(t.Crate.Edge.Color), s.BorderWidth(2*scale, 0, 0, 0))
		n := min(len(members), 3)
		for i := n - 1; i >= 0; i-- {
			offset := float32(i) - float32(n-1)/2
			ui.Box().Style(s.Position(s.Absolute), s.Bottom(14), s.Left(34+24*offset), s.Rotate(5*offset)).Children(func() { a.smallCover(members[i], 72, 100) })
		}
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(52*scale), s.Radius(3*scale), s.Shadow(s.BoxShadow{Y: 10, Blur: 14, Spread: -10, Color: t.Shadow.Alpha(.24)})).Draw(gradient(t.Crate.Top.Color, t.Crate.Bottom.Color, 3*scale)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(26*scale), s.Left(0), s.Right(0), s.Height(1), s.Background(t.Crate.Edge.Alpha(.6)))
			ui.Box().Style(s.Position(s.Absolute), s.Top(9*scale), s.Left(55*scale), s.Width(30*scale), s.Height(8*scale), s.Radius(4*scale), s.Background(t.Crate.Inner.Color))
		})
	})
}

func sourceHost(article *store.ArticleSummaryRecord) string {
	for _, src := range []string{article.CanonicalURL, article.URL} {
		if u, err := url.Parse(src); err == nil && u.Hostname() != "" {
			return strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	return ""
}

func (a *App) shelfAuthor(e store.LibraryCatalogEntity) string {
	if e.Weread != nil {
		return cmp.Or(e.Weread.Author, a.t("library.fallback.weread"))
	}
	article := e.Article
	if article == nil {
		return ""
	}
	var meta struct{ Author, FileName string }
	switch article.SourceType {
	case "ebook":
		if article.Ebook != nil {
			_ = json.Unmarshal(article.Ebook.Metadata, &meta)
		}
		return cmp.Or(article.Byline, meta.FileName)
	case "pdf":
		if article.Pdf != nil {
			_ = json.Unmarshal(article.Pdf.Metadata, &meta)
		}
		return a.words.PDFAuthors(cmp.Or(article.Byline, meta.Author), 3, 42)
	case "web":
		return cmp.Or(article.Byline, sourceHost(article), article.SiteName, a.t("library.meta.unknownAuthor"))
	default:
		return article.Byline
	}
}

func (a *App) shelfLabel(e store.LibraryCatalogEntity, title string) {
	t := a.theme
	author := a.shelfAuthor(e)
	if e.Collection != nil {
		ui.Text(a.t("library.collection.coverKicker")).Style(s.MarginTop(14), s.LetterSpacing(1.32), s.FontSize(11), s.FontWeight(s.Bold), s.LineHeight(18.0/11), s.TextColor(t.Link.Color))
	} else if author != "" {
		ui.Text(author).Style(s.MarginTop(14), s.FontSize(12), s.FontWeight(s.Medium), s.MaxLines(1), s.TextColor(t.Muted.Color), s.LineHeight(1.5))
	} else {
		ui.Box().Style(s.Height(14))
	}
	ui.Text(title).Style(s.MarginTop(4), s.Font(t.Serif), s.FontWeight(s.Semibold), s.FontSize(15), s.LineHeight(1.35), s.MaxLines(2))
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MarginTop(6), s.Height(20), s.FontSize(12), s.TextColor(t.Muted.Color)).Children(func() {
		if e.MemberCount != nil {
			a.icon("collection", 13)
			ui.Text(strconv.Itoa(*e.MemberCount))
			return
		}
		stamp := e.SortTime
		if e.Article != nil {
			stamp = e.Article.CreatedAt
		}
		if d, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
			ui.Text(d.Local().Format("01/02")).Style(s.FontWeight(s.Medium), s.NoShrink(true))
		}
		ui.Text(a.t("library.sources."+e.CatalogType()+"Short")).Style(s.Padding(2, 7), s.Radius(5), s.Background(t.Desk.Color), s.TextColor(t.Ink.Color), s.FontSize(11), s.LineHeight(16.0/11), s.FontWeight(s.Medium), s.MaxLines(1))
		ui.Spacer()
		if n := e.Annotations(); n > 0 {
			a.icon("edit", 13)
			ui.Text(strconv.Itoa(n))
		}
		if e.Article != nil && e.Article.Counts.DistillationCount > 0 {
			a.icon("bulb", 13)
			ui.Text(strconv.Itoa(e.Article.Counts.DistillationCount))
		}
	})
}

func (a *App) cover(e store.LibraryCatalogEntity, hovered *ui.Signal[bool], progress shelfPosition) {
	if e.Collection != nil {
		a.collectionCover(e.CoverMembers, false)
		return
	}
	t := a.theme
	motion := ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 280 * time.Millisecond}})
	pose := func(rest, over float32) func() float32 {
		return func() float32 {
			if hovered.Get() {
				return over
			}
			return rest
		}
	}
	kind := e.CatalogType()
	if kind == "ebook" || kind == "weread" {
		a.ebookCover(e, pose, motion)
		return
	}
	article := e.Article
	width, height := float32(84), float32(120)
	if kind == "pdf" {
		width, height = 92.4, 132
	}
	if kind == "web" {
		width, height = 76.16, 112
	}
	ui.Box().Style(s.Width(width), s.Height(height), s.Y(pose(0, -2)), motion).Children(func() {
		if kind == "text" {
			for i := float32(2); i > 0; i-- {
				ui.Box().Style(s.Position(s.Absolute), s.Width(width), s.Height(height), s.Background(t.Panel.Color), s.Radius(6), s.BorderColor(t.Faint.Color), s.BorderWidth(1), s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Shadow.Alpha(.12)}), s.X(pose(2*i, 5*i+1)), s.Y(pose(i, 3*i-1)), s.Rotate(pose(0, 2.5*i)), motion)
			}
		}
		ui.Column().Style(s.Width(width), s.Height(height), s.Background(t.Panel.Color), s.Radius(6), s.Overflow(s.Clip), s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Shadow.Alpha(.08)})).Children(func() {
			switch kind {
			case "text":
				var metadata struct{ Format string }
				_ = json.Unmarshal(article.Text, &metadata)
				tone := a.resources.Books.Text
				if metadata.Format == "markdown" {
					tone = a.resources.Books.Markdown
				}
				ui.Box().Style(s.Position(s.Absolute), s.Width(5), s.Height(height), s.Background(tone.Alpha(.9)))
				ui.Text(article.Title).Style(s.Margin(11, 7, 0, 12), s.FontSize(10.92), s.LineHeight(1.26), s.FontWeight(s.Bold), s.MaxLines(3))
				for n := 0; n < 6; n++ {
					ui.Box().Style(s.Position(s.Absolute), s.Left(12), s.Right(7), s.Top(60+6*n), s.Height(1), s.Background(t.Muted.Alpha(.22)))
				}
				ui.Text(article.Byline).Style(s.Position(s.Absolute), s.Left(12), s.Right(7), s.Bottom(8), s.TextColor(t.Muted.Color), s.FontSize(8), s.MaxLines(1))
			case "pdf":
				src := a.articleCoverSource("pdf", article.ID)
				if img := a.coverImage(src); img != nil {
					reader.Image(img).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				} else {
					for n := 0; n < 9; n++ {
						ui.Box().Style(s.Position(s.Absolute), s.Left(13), s.Right(13), s.Top(18+7*n), s.Height(2), s.Background(t.Muted.Alpha(.16)))
					}
				}
				if progress.PageCount == 0 && article.Pdf != nil {
					_ = json.Unmarshal(article.Pdf.Metadata, &progress)
				}
				ui.Row().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(20), s.Y(pose(-20, 0)), motion, s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color), s.PaddingX(7), s.Align(s.Center), s.FontSize(7), s.FontWeight(s.Semibold)).Children(func() {
					if progress.PageCount > 0 {
						ui.Textf("%d / %d", min(progress.PageIndex+1, progress.PageCount), progress.PageCount)
					} else {
						ui.Text("–")
					}
					ui.Spacer()
					ui.Text("100%")
				})
			case "web":
				domain := sourceHost(article)
				ui.Column().Style(s.Padding(9, 8)).Children(func() {
					ui.Box().Style(s.Width(17), s.Height(17), s.Background(t.Desk.Color), s.Radius(5), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Dynamic(func() {
							if icon := a.coverImage(article.SiteIconURL); icon != nil {
								reader.Image(icon).Fit(ui.Contain).Style(s.Width(16), s.Height(16))
							} else {
								letter, _ := utf8.DecodeRuneInString(cmp.Or(domain, article.Title, "·"))
								ui.Text(strings.ToUpper(string(letter))).Style(s.FontSize(10), s.FontWeight(s.Bold))
							}
						})
					})
					if domain != "" {
						ui.Text(domain).Style(s.FontSize(6), s.MaxLines(1), s.FontWeight(s.Semibold), s.TextColor(t.Muted.Color), s.Margin(5, 0, 3))
					}
					ui.Text(article.Title).Style(s.FontSize(8), s.LineHeight(1.28), s.FontWeight(s.Bold), s.MaxLines(4))
				})
				ui.Row().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(22), s.Y(pose(-22, 0)), motion, s.PaddingX(9), s.Gap(5), s.Align(s.Center), s.Background(t.Desk.Color)).Children(func() {
					for range 3 {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(t.Muted.Alpha(.5)))
					}
					ui.Box().Style(s.Grow(1), s.Height(6), s.Radius(3), s.Background(t.Panel.Color))
				})
			}
		})
	})
}

func (a *App) ebookCover(e store.LibraryCatalogEntity, pose func(float32, float32) func() float32, motion s.Attr) {
	t, colors := a.theme, a.resources.Books
	ratio := float32(.72)
	bg, fg := colors.Shell.Color, s.Hex("#ffffff")
	title, by, src := e.Title(), "", ""
	if e.Weread != nil {
		src = e.Weread.Cover
		letters := []rune(title)
		title = string(letters[:min(6, len(letters))])
	} else {
		article := e.Article
		src = article.LeadImageURL
		if src == "" {
			src = a.articleCoverSource("ebook", article.ID)
		}
		by = article.Byline
	}
	ui.Dynamic(func() {
		coverRatio := ratio
		coverBg, coverFg := bg, fg
		img := a.coverImage(src)
		if img != nil {
			if w, h := ui.ImageSize(img); w > 0 && h > 0 {
				coverRatio = max(.45, min(1.5, w/h))
			}
		} else if e.Article != nil {
			coverRatio = .8167
			article := e.Article
			coverBg, coverFg = a.resources.BookColors(article.ID, article.CanonicalURL, title, article.ContentHash)
		}
		height := min(152, max(128, 100/coverRatio))
		width := height * coverRatio
		ui.Box().Style(s.Width(width), s.MaxWidth(s.Percent(100)), s.AspectRatio(coverRatio), s.Perspective(920), s.RotateY(pose(0, -20)), s.Scale(pose(1, 1.066)), s.Y(pose(0, -2)), s.X(pose(0, -8)), motion,
			s.Shadow(s.BoxShadow{Y: 2, Blur: 4, Color: t.Shadow.Alpha(.12)}, s.BoxShadow{X: 3, Y: 8, Blur: 12, Spread: -4, Color: t.Shadow.Alpha(.22)}),
			s.Background(coverBg), s.TextColor(coverFg), s.Radius(6, 4, 4, 6), s.Overflow(s.Clip)).Children(func() {
			if img != nil {
				reader.Image(img).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			} else {
				generatedCover(title, by, width)
			}
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(4), s.Width(4), s.Background(t.Shadow.Alpha(.14)), s.BorderWidth(0, 1, 0, 1), s.BorderColor(s.Hex("#ffffff28")))
		})
	})
}

func generatedCover(title, by string, width float32) {
	scale := float32(.062)
	switch length := utf8.RuneCountInString(title); {
	case length <= 6:
		scale = .16
	case length <= 12:
		scale = .12
	case length <= 20:
		scale = .095
	case length <= 30:
		scale = .078
	}
	ui.Text(title).Style(s.Margin(width*.08, width*.07, 0, width*.14), s.FontSize(max(6, width*scale)), s.LineHeight(1.2), s.FontWeight(s.Bold), s.MaxLines(6))
	if by == "" {
		return
	}
	scale = .039
	switch length := utf8.RuneCountInString(by); {
	case length <= 10:
		scale = .06
	case length <= 20:
		scale = .052
	case length <= 36:
		scale = .046
	}
	ui.Text(by).Style(s.Position(s.Absolute), s.Bottom(s.Percent(7)), s.Left(width*.14), s.Right(width*.07), s.FontSize(max(4, width*scale)), s.FontWeight(s.Semibold), s.LineHeight(1.25), s.Opacity(.68), s.MaxLines(2))
}
