package reader

import (
	"container/list"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"strings"
	"sync"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	_ "golang.org/x/image/webp"
)

type lruEntry[K comparable, V any] struct {
	key   K
	value V
	cost  int64
}

type lruCache[K comparable, V any] struct {
	mu         sync.Mutex
	maxEntries int
	maxBytes   int64
	usedBytes  int64
	order      *list.List
	items      map[K]*list.Element
}

func newLRU[K comparable, V any](maxEntries int, maxBytes int64) *lruCache[K, V] {
	return &lruCache[K, V]{
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
		order:      list.New(),
		items:      make(map[K]*list.Element),
	}
}

func (c *lruCache[K, V]) get(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.items[key]; ok {
		c.order.MoveToFront(elem)
		return elem.Value.(*lruEntry[K, V]).value, true
	}
	var zero V
	return zero, false
}

func (c *lruCache[K, V]) put(key K, value V, cost int64) {
	if cost < 0 {
		cost = 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.items[key]; ok {
		entry := elem.Value.(*lruEntry[K, V])
		c.usedBytes += cost - entry.cost
		entry.value = value
		entry.cost = cost
		c.order.MoveToFront(elem)
	} else {
		elem := c.order.PushFront(&lruEntry[K, V]{key: key, value: value, cost: cost})
		c.items[key] = elem
		c.usedBytes += cost
	}
	for (c.maxEntries > 0 && c.order.Len() > c.maxEntries) ||
		(c.maxBytes > 0 && c.usedBytes > c.maxBytes && c.order.Len() > 1) {
		back := c.order.Back()
		if back == nil {
			break
		}
		entry := back.Value.(*lruEntry[K, V])
		c.order.Remove(back)
		delete(c.items, entry.key)
		c.usedBytes -= entry.cost
	}
}

func (c *lruCache[K, V]) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}

type color struct{ s.Color }

func (c *color) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '[' {
		var pair [2]color
		if err := json.Unmarshal(b, &pair); err != nil {
			return err
		}
		c.Color = s.LightDark(pair[0].Color, pair[1].Color)
		return nil
	}
	var str string
	if err := json.Unmarshal(b, &str); err != nil {
		return err
	}
	if strings.HasPrefix(str, "rgba(") {
		var r, g, b uint8
		var alpha float32
		if _, err := fmt.Sscanf(strings.ReplaceAll(str, " ", ""), "rgba(%d,%d,%d,%f)", &r, &g, &b, &alpha); err != nil {
			return err
		}
		c.Color = s.RGBA(r, g, b, alpha)
		return nil
	}
	if strings.HasPrefix(str, "hsl(") {
		var h, sat, l float64
		if _, err := fmt.Sscanf(str, "hsl(%f %f%% %f%%)", &h, &sat, &l); err != nil {
			return err
		}
		l /= 100
		a := sat / 100 * min(l, 1-l)
		rgb := func(n float64) uint8 {
			k := math.Mod(n+h/30, 12)
			return uint8(math.Round((l - a*max(-1, min(k-3, 9-k, 1))) * 255))
		}
		c.Color = s.RGBA(rgb(0), rgb(8), rgb(4), 1)
		return nil
	}
	v, err := s.ParseHex(str)
	c.Color = v
	return err
}

type Theme struct {
	PrimaryAction struct {
		Background, Foreground, Border, HoverBackground color
		DisabledBackground, DisabledForeground          color
	}
	FieldBottom                                                                              color
	Card, Raised, Distill                                                                    struct{ Top, Bottom, Edge color }
	Background, Foreground, MutedForeground, Border                                          color
	BubbleMe, BubbleThem                                                                     struct{ Top, Bottom, Edge, Foreground color }
	Crate                                                                                    struct{ Top, Bottom, Edge, Inner color }
	CodeBackground, CodeForeground                                                           color
	Chart                                                                                    [3]color
	HalftonePaper, HalftoneInk                                                               color
	SurfaceTop, SurfaceBottom, Well, WellBottom, Field, Stroke, Faint, ShelfTop, ShelfBottom color
	InkTop, Contrast, OnContrast, Scrim, Danger                                              color
	Serif, UI                                                                                string
	Desk, Panel, Ink, Muted, Primary, Link, Edge, Selection                                  color
	Paper, Accent, AccentStrong, Selected, SelectedBorder                                    color
	Progress, Shadow                                                                         color
	DangerSurface, DangerLine, BrandSurface, Warning, Success, Error                         color
}

type paperColor struct {
	Value, Ink, Muted color
	Tone              string
}

type labels struct {
	RelativeTime                                                             map[string]string
	Search, CloseSearch, PreviousMatch, NextMatch                            string
	Cancel, SaveFailed, Library, Copy, Highlight, Thought, Post, Placeholder string
	Previous, Next, FontSize, Width, Paper                                   string
	EmptyTitle, EmptyDescription, EmptyGesture                               string
	AdjustStart, AdjustEnd                                                   string
	PaperNames                                                               []string
}

type icon struct{ *ui.SVG }

func (i *icon) UnmarshalJSON(data []byte) error {
	var svg string
	if err := json.Unmarshal(data, &svg); err != nil {
		return err
	}
	parsed, err := ui.ParseSVG([]byte(svg))
	i.SVG = parsed
	return err
}

type Preferences struct {
	PDFEyeCare        bool    `json:"pdfEyeCare"`
	FontSize          float64 `json:"fontSize"`
	ContentWidth      float64 `json:"contentWidth"`
	BackgroundColor   string  `json:"backgroundColor"`
	DistillationColor string  `json:"distillationColor"`
}

type Words map[string]string

func (w Words) T(key string, fields ...any) string {
	text := w[key]
	for i := 0; i+1 < len(fields); i += 2 {
		text = strings.ReplaceAll(text, "{{"+fmt.Sprint(fields[i])+"}}", fmt.Sprint(fields[i+1]))
	}
	return text
}

func (r *Resources) Locale(lang string) Words {
	key, _, _ := strings.Cut(lang, "-")
	if w := r.Words[key]; w != nil {
		return w
	}
	return r.Words["en"]
}

type Persona struct {
	ID, Kind, Name, Username, Pinyin, Role, Description, Introduction string
}

type LicensePackage struct {
	Name, Versions, License, Homepage string
}

type Resources struct {
	Books struct {
		Generated             []struct{ Color, Text color }
		Shell, Text, Markdown color
	}
	Logos               map[string]string
	Licenses            []LicensePackage
	Files               fs.FS `json:"-"`
	Providers           []store.LlmProvider
	Personas            map[string][]Persona
	Covers              map[string]string
	Media               map[string]string
	Sounds              map[string]*soundEffect
	Words               map[string]Words
	Symbols             map[string]icon
	Colors              []string
	Icons               struct{ Back, Previous, Next, FontSize, Width, Paper, Copy, Highlight, Thought, Search, Close icon }
	Defaults            Preferences
	LineHeight          float32
	Line                color
	Papers              []paperColor
	Light, Dark, System Theme
	Labels              map[string]labels

	readerFontsOnce   sync.Once
	readerFontsErr    error
	platformFontsOnce sync.Once
	platformFontsErr  error
	pdfiumWasmMu      sync.Mutex
	pdfiumWasmData    []byte
	mediaMu           sync.Mutex
	mediaCache        *lruCache[string, *ui.Bitmap]
}

func (r *Resources) BookColors(id, canonical, title, contentHash string) (s.Color, s.Color) {
	if len(r.Books.Generated) == 0 {
		return r.Books.Shell.Color, s.Hex("#ffffff")
	}
	// The renderer seeds its generated cover with UTF-16 code units.
	hash := uint32(2166136261)
	for _, u := range utf16.Encode([]rune(strings.Join([]string{id, canonical, title, contentHash}, "|"))) {
		hash = (hash ^ uint32(u)) * 16777619
	}
	palette := r.Books.Generated[hash%uint32(len(r.Books.Generated))]
	return palette.Color.Color, palette.Text.Color
}

func (r *Resources) Theme(preference string) Theme {
	switch preference {
	case "system":
		return r.System
	case "dark":
		return r.Dark
	default:
		return r.Light
	}
}

func (r *Resources) paper(tone, current, previous string) paperColor {
	selected, _ := s.ParseHex(current)
	saved, _ := s.ParseHex(previous)
	fallback := r.Papers[0]
	for _, p := range r.Papers {
		if p.Tone != tone {
			continue
		}
		if p.Value.Color == selected {
			return p
		}
		if fallback.Tone != tone || p.Value.Color == saved {
			fallback = p
		}
	}
	return fallback
}

func Load(files fs.FS) (*Resources, error) {
	data, err := fs.ReadFile(files, "native-reader.json")
	if err != nil {
		return nil, err
	}
	r := Resources{Files: files}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	if len(r.Papers) == 0 || r.Defaults.FontSize == 0 || r.Defaults.ContentWidth == 0 || r.LineHeight == 0 {
		return nil, errors.New("missing native reader settings")
	}
	for _, l := range r.Labels {
		if len(l.PaperNames) != len(r.Papers) {
			return nil, errors.New("missing paper names")
		}
	}
	if err := r.loadFonts(files); err != nil {
		return nil, err
	}
	r.System.Serif, r.System.UI = r.Light.Serif, r.Light.UI
	return &r, nil
}

// EnsureReaderFonts registers bundled reader fonts once on demand so app
// startup does not pay to decompress multi-megabyte WOFF2 files before a
// document is opened.
func (r *Resources) EnsureReaderFonts() error {
	if r == nil || r.Files == nil {
		return nil
	}
	r.readerFontsOnce.Do(func() {
		r.readerFontsErr = registerFonts(r.Files,
			"SourceSerif4-Regular", "SourceSerif4-Bold", "SourceSerif4-Italic",
			"NotoSerifSC-Regular", "JetBrainsMono-Regular", "JetBrainsMono-Bold",
		)
		if r.readerFontsErr == nil {
			r.readerFontsErr = r.ensurePlatformFonts()
		}
	})
	return r.readerFontsErr
}

func registerFonts(files fs.FS, names ...string) error {
	for _, name := range names {
		font, err := fs.ReadFile(files, "styles/assets/fonts/"+name+".woff2")
		if err != nil {
			return err
		}
		if err := ui.RegisterFont(font, ""); err != nil {
			return fmt.Errorf("register %s: %w", name, err)
		}
	}
	return nil
}

func (r *Resources) pdfiumWasm() ([]byte, error) {
	r.pdfiumWasmMu.Lock()
	if len(r.pdfiumWasmData) > 0 {
		data := r.pdfiumWasmData
		r.pdfiumWasmMu.Unlock()
		return data, nil
	}
	r.pdfiumWasmMu.Unlock()
	data, err := fs.ReadFile(r.Files, "pdfium/pdfium.wasm")
	if err != nil {
		return nil, err
	}
	r.pdfiumWasmMu.Lock()
	r.pdfiumWasmData = data
	r.pdfiumWasmMu.Unlock()
	return data, nil
}

func (r *Resources) mediaLRU() *lruCache[string, *ui.Bitmap] {
	r.mediaMu.Lock()
	defer r.mediaMu.Unlock()
	if r.mediaCache == nil {
		r.mediaCache = newLRU[string, *ui.Bitmap](64, 64<<20)
	}
	return r.mediaCache
}

func (r *Resources) MediaImage(name string) *ui.Bitmap {
	if r == nil || r.Files == nil {
		return nil
	}
	rel := r.Media[name]
	if rel == "" {
		return nil
	}
	cache := r.mediaLRU()
	if img, ok := cache.get(rel); ok {
		return img
	}
	raw, err := fs.ReadFile(r.Files, rel)
	if err != nil {
		return nil
	}
	img, err := ui.DecodeBitmap(raw)
	if err != nil || img == nil {
		return nil
	}
	w, h := img.Size()
	cache.put(rel, img, max(int64(4096), int64(w)*int64(h)*4))
	return img
}

func Image(src ui.ImageSource) *ui.ImageElement {
	// MyGo only accepts the common ImageSource interface through a binding.
	return ui.Image(func() ui.ImageSource { return src })
}

type dataImageKey struct {
	hash   [32]byte
	maxDim int
}

var dataImageCache = newLRU[dataImageKey, ui.ImageSource](64, 64<<20)

func imageSourceCost(img ui.ImageSource) int64 {
	if bmp, ok := img.(*ui.Bitmap); ok {
		w, h := bmp.Size()
		return max(int64(4096), int64(w)*int64(h)*4)
	}
	return 4096
}

func DataImage(src string) ui.ImageSource {
	return DataImageScaled(src, 0)
}

func DataImageScaled(src string, maxDim int) ui.ImageSource {
	if !strings.HasPrefix(src, "data:image/") {
		return nil
	}
	meta, data, ok := strings.Cut(src, ",")
	if !ok {
		return nil
	}
	key := dataImageKey{hash: sha256.Sum256([]byte(src)), maxDim: maxDim}
	if cached, hit := dataImageCache.get(key); hit {
		return cached
	}
	var img ui.ImageSource
	if strings.HasSuffix(meta, ";base64") {
		raw, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return nil
		}
		if maxDim > 0 {
			if bmp, err := ui.DecodeBitmapScaled(raw, maxDim); err == nil {
				img = bmp
			}
		}
		if img == nil {
			img, _ = ui.DecodeImage(raw)
		}
	} else if strings.HasPrefix(meta, "data:image/svg+xml") {
		if decoded, err := url.PathUnescape(data); err == nil {
			if svg, err := ui.ParseSVG([]byte(decoded)); err == nil {
				img = svg
			}
		}
	}
	if img == nil {
		return nil
	}
	dataImageCache.put(key, img, imageSourceCost(img))
	return img
}
