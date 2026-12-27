package reader

import (
	"context"
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"slices"
	"sort"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/pdfium"
)

type pdfTextRange struct{ start, end int }

type pdfView struct {
	*View
	file           *pdfium.Document
	geometry       map[int]pdfium.Text
	searchText     *ui.Signal[[]pdfTextRange]
	pendingPassage func()
	indexing       bool
	layout         *ui.Memo[*pdfLayout]
	current        *ui.Signal[int]
	zoom           *ui.Signal[float32]
	eye            *ui.Signal[bool]
	closed         bool
}

type pdfLayout struct {
	pages                                  []ui.Rect
	width, height, scale, railX, railWidth float32
}

func (p *pdfView) load() (*pdfium.Document, error) {
	wasm, err := fs.ReadFile(p.resources.Files, "pdfium/pdfium.wasm")
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p.sourcePath)
	if err != nil {
		return nil, err
	}
	return pdfium.Open(context.Background(), wasm, data)
}

func (p *pdfView) open() {
	ctx := ui.Current()
	ready, failed := ui.NewSignal(false), ui.NewSignal(false)
	p.closed = false
	ui.OnCleanup(func() {
		p.closed = true
		if p.file != nil {
			go p.file.Close()
		}
	})
	go func() {
		file, err := p.load()
		ctx.Post(func() {
			if p.closed {
				if file != nil {
					file.Close()
				}
				return
			}
			if err != nil {
				failed.Set(true)
				return
			}
			p.file = file
			ready.Set(true)
			p.cacheThumbnailIfMissing(file)
		})
	}()
	ui.Dynamic(func() {
		if ready.Get() {
			p.showReader()
			return
		}
		t := p.theme
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(t.Desk.Color), s.TextColor(t.Muted.Color), s.Font(t.UI), s.FontSize(14), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			left, _ := HeaderInsets()
			p.backButton(66, left)
			if failed.Get() {
				ui.Text(p.words.T("pdfReader.readFailed"))
			} else {
				ui.Text(p.words.T("pdfReader.initializing"))
			}
		})
	})
}

func (p *pdfView) setup(ctx *ui.Context, finding *ui.Signal[bool]) {
	var saved struct {
		Kind      string
		PageIndex int
	}
	_ = json.Unmarshal(p.opts.Article.ReadingProgress, &saved)
	p.current = ui.NewSignal(min(len(p.file.Pages)-1, max(0, saved.PageIndex)))
	p.zoom = ui.NewSignal(float32(0))
	p.eye = ui.NewSignal(p.opts.Preferences.PDFEyeCare)
	p.geometry = map[int]pdfium.Text{}
	p.searchText = ui.NewSignalFunc[[]pdfTextRange](nil, nil)
	if p.opts.Invoke != nil {
		cached, _ := p.opts.Invoke(context.Background(), "assistant:has-article-text", p.opts.Article.ID)
		if cached != true {
			p.indexText()
		}
	}
	ui.Watch(finding.Get, func(open, _ bool) {
		if open {
			p.indexText()
		}
	})
	p.pageTranslation()
	size := ctx.Size()
	p.layout = ui.NewMemo(func() *pdfLayout {
		width := size.Get().Width
		scale := p.zoom.Get()
		if scale == 0 {
			// Reserve a 220px note, 20px gutter and the rail's 80px outer guard.
			scale = min(2, max(.5, (width-320)/p.file.Pages[0].Width))
			scale = float32(math.Round(float64(scale)*1000) / 1000)
		}
		layout := &pdfLayout{width: width, height: 10, scale: scale}
		for _, size := range p.file.Pages {
			w, h := layoutUnit(scale*size.Width), layoutUnit(scale*size.Height)
			layout.width = max(layout.width, w+20)
			layout.pages = append(layout.pages, ui.Rect{Y: layout.height, W: w, H: h})
			layout.height += h + 24*scale
		}
		layout.height += 10 - 24*scale
		space := width - float32(math.Round(float64(layout.pages[0].W)))
		for i, r := range layout.pages {
			layout.pages[i].X = 10
			if space < 320 || space >= 640 {
				layout.pages[i].X = (layout.width - r.W) / 2
			}
		}
		if space >= 320 {
			if space >= 640 {
				space /= 2
			}
			layout.railX = width - space + 20
			layout.railWidth = min(420, max(220, space-100))
		}
		return layout
	})
	ui.Watch(p.current.Get, func(page, _ int) {
		if saved.Kind == "page" && page == saved.PageIndex {
			return
		}
		if err := p.opts.SaveProgress(map[string]any{"kind": "page", "pageIndex": page, "pageCount": len(p.file.Pages)}); err != nil {
			p.saveFailed.Set(true)
			return
		}
		saved.Kind, saved.PageIndex = "page", page
	})
	ui.Shortcut(ui.Cmd, ui.KeyEqual, func() { p.stepZoom(.1) })
	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() { p.stepZoom(-.1) })
	ui.Shortcut(ui.Cmd, ui.Key0, func() { p.setZoom(1) })
}

func (p *pdfView) progress() float64 {
	if len(p.file.Pages) == 1 {
		return 1
	}
	return float64(p.current.Get()) / float64(len(p.file.Pages)-1)
}

func (p *pdfView) box(page int) ui.Rect {
	r := p.layout.Get().pages[page]
	b := p.paper.scope.Bounds()
	r.X += b.X
	r.Y += b.Y
	return r
}

// Measured from desktop page turns. Slider and search jumps are instant.
var pdfTurn = ui.Animation{Duration: 800 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, 0, 1)}

func (p *pdfView) jump(page int, animation ...ui.Animation) {
	if page < 0 || page >= len(p.file.Pages) {
		return
	}
	p.dismiss()
	p.active.Set("")
	p.scroll.ScrollTo(0, p.layout.Peek().pages[page].Y, animation...)
}

func (p *pdfView) canvas(match *ui.Memo[Anchor]) {
	ctx := ui.Current()
	size := ctx.Size()
	p.viewport = ui.ScrollView().TabStop(false).AutoFocus().TrackScroll(p.scroll).Style(
		s.Overflow(s.ScrollBoth), s.MarginTop(60), s.MarginBottom(12), s.Grow(1), s.MinHeight(0), s.Width(s.Fill),
	).OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch k.Key {
		case ui.KeyLeft, ui.KeyPageUp:
			p.jump(p.current.Peek()-1, pdfTurn)
		case ui.KeyRight, ui.KeyPageDown:
			p.jump(p.current.Peek()+1, pdfTurn)
		default:
			return false
		}
		return true
	})
	p.viewport.Children(func() {
		scope := ui.Box().Style(s.Width(func() float32 { return p.layout.Get().width }), s.Height(func() float32 { return p.layout.Get().height }), s.NoShrink(true))
		p.paper = &paper{ctx: ctx, scope: scope, doc: p.doc}
		scope.Children(func() {
			visible := ui.NewMemoFunc(func() []int {
				pages := p.layout.Get().pages
				top := p.scroll.Y()
				bottom := top + size.Get().Height - 138
				i := sort.Search(len(pages), func(i int) bool { return pages[i].Y+pages[i].H >= top })
				var indices []int
				for j := max(0, i-1); j < len(pages); j++ {
					indices = append(indices, j)
					if pages[j].Y > bottom {
						break
					}
				}
				return indices
			}, slices.Equal[[]int])
			ui.For(visible, func(i int) int { return i }, func(i int) { p.pageElement(i, match) })
		})
		p.pointer(scope)
		p.paintMarks(match)
	})
	ui.Dynamic(func() {
		rail := p.layout.Get()
		if rail.railWidth == 0 {
			return
		}
		ui.Row().Style(s.Position(s.Absolute), s.Top(126), s.Bottom(12), s.Left(rail.railX), s.Width(rail.railWidth), s.Align(s.Start)).Children(func() { p.rail(nil) })
	})
	restored := false
	ui.OnFrame(func(ui.Frame) bool {
		if p.viewport.Bounds().H <= 0 {
			return true
		}
		if id := p.initialAnnotation; id != "" {
			if i := slices.IndexFunc(p.marks.Peek(), func(m mark) bool { return m.record.ID == id }); i >= 0 {
				p.navigate(i)
				restored = true
				return false
			}
		}
		if page := p.current.Peek(); page > 0 {
			p.jump(page)
		}
		restored = true
		return false
	})
	ui.Watch(func() int {
		pages := p.layout.Get().pages
		_, y, moving := p.scroll.Target()
		if !moving {
			y = p.scroll.Y()
		}
		y += (size.Get().Height - 138) / 2
		return min(len(pages)-1, sort.Search(len(pages), func(i int) bool { return pages[i].Y+pages[i].H >= y }))
	}, func(page, _ int) {
		if restored {
			p.current.Set(page)
		}
	})
}

type pdfBitmap struct {
	width, height int
	paper         s.Color
	eye           bool
}

func (p *pdfView) pageElement(page int, match *ui.Memo[Anchor]) {
	ctx := ui.Current()
	rect := func() ui.Rect { return p.layout.Get().pages[page] }
	bitmap := ui.NewAsync(func() pdfBitmap {
		r := rect()
		scale := min(ctx.Scale().Get(), 4096/max(r.W, r.H))
		paper := p.paperTone.Get()
		bg := paper.Value.Color
		if paper.Tone == "dark" {
			bg = s.Hex("#ffffff")
		}
		return pdfBitmap{max(1, int(math.Round(float64(r.W*scale)))), max(1, int(math.Round(float64(r.H*scale)))), bg, p.eye.Get()}
	}, func(ctx context.Context, key pdfBitmap) (*ui.Bitmap, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		img, err := p.file.Render(page, key.width, key.height)
		if err != nil {
			return nil, err
		}
		key.tint(img.Pix)
		return ui.NewBitmap(img), nil
	})
	ui.OnCleanup(func() { delete(p.geometry, page) })
	ui.Box().Style(
		s.Position(s.Absolute), s.Left(func() float32 { return rect().X }), s.Top(func() float32 { return rect().Y }),
		s.Width(func() float32 { return rect().W }), s.Height(func() float32 { return rect().H }), s.Radius(6), s.Background(func() s.Color { return p.paperTone.Get().Value.Color }),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: p.theme.Shadow.Alpha(.06)}, s.BoxShadow{Y: 10, Blur: 28, Spread: -10, Color: p.theme.Shadow.Alpha(.18)}),
	).Children(func() {
		ui.Errored(func(err error, retry func()) { ui.Button(p.words.T("pdfReader.readFailed")).OnClick(retry) }, func() {
			ui.Loading(func() {}, func() {
				image := ui.Image(func() ui.ImageSource { return bitmap.Get() }).Fit(ui.FillBox).Label(p.words.T("pdfReader.pageLabel", "page", page+1)).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(6))
				image.DrawOver(func(painter *ui.Painter, _ ui.Rect) {
					if a := match.Peek(); a.PDFAnchor != nil && a.PageIndex == page {
						p.paintMatch(painter, a)
					}
				})
				ui.Effect(func() { match.Get(); image.Repaint() })
			})
		})
		p.translationOverlay(page)
	})
}

func (key pdfBitmap) tint(pixels []byte) {
	c := key.paper
	if !key.eye && c.R == 255 && c.G == 255 && c.B == 255 {
		return
	}
	for i := 0; i+3 < len(pixels); i += 4 {
		if !key.eye {
			pixels[i] = uint8((uint32(pixels[i])*uint32(c.R) + 127) / 255)
			pixels[i+1] = uint8((uint32(pixels[i+1])*uint32(c.G) + 127) / 255)
			pixels[i+2] = uint8((uint32(pixels[i+2])*uint32(c.B) + 127) / 255)
			continue
		}
		// CSS invert(.88) hue-rotate(180deg) brightness(.95) contrast(.92).
		r, g, b := 224.4-.76*float64(pixels[i]), 224.4-.76*float64(pixels[i+1]), 224.4-.76*float64(pixels[i+2])
		middle := 2 * (.213*r + .715*g + .072*b)
		filtered := func(x float64) byte { return byte(min(255, max(0, math.Round(.874*(middle-x)+10.2)))) }
		pixels[i], pixels[i+1], pixels[i+2] = filtered(r), filtered(g), filtered(b)
	}
}

func (p *pdfView) pointer(scope ui.Element) {
	page, start := -1, -1
	var origin ui.Point
	scope.Style(s.Cursor(s.CursorText)).OnPointer(func(e ui.PointerEvent) {
		if e.Button != 0 {
			return
		}
		switch e.Kind {
		case ui.PointerPress:
			p.dismiss()
			origin = e.Window
			page = p.pageAt(origin)
			if page >= 0 {
				start = p.offsetAt(page, origin, false)
				if e.Clicks >= 2 && start >= 0 {
					p.expand(page, start, e.Clicks > 2)
					page = -1
				}
			}
		case ui.PointerCancel:
			page = -1
			p.selection.Set(nil)
		case ui.PointerMove, ui.PointerRelease:
			if page < 0 {
				return
			}
			if e.Kind == ui.PointerRelease {
				defer func() { page = -1 }()
			}
			if math.Abs(float64(e.Window.X-origin.X))+math.Abs(float64(e.Window.Y-origin.Y)) < 3 {
				if e.Kind == ui.PointerRelease {
					p.hitMark(e.Window)
				}
				return
			}
			if start < 0 {
				return
			}
			if i := p.pageAt(e.Window); i != -1 && i != page {
				p.selection.Set(nil)
				if e.Kind == ui.PointerRelease {
					p.message.Set(p.words.T("pdfReader.crossPageSelectionUnsupported"))
				}
				return
			}
			end := p.offsetAt(page, e.Window, false)
			if end < 0 {
				return
			}
			if a, ok := p.anchor(page, min(start, end), max(start, end)+1); ok {
				p.selection.Set(&a)
			} else {
				p.selection.Set(nil)
			}
		}
	})
}

func (p *pdfView) cacheThumbnailIfMissing(file *pdfium.Document) {
	if p.opts.Invoke == nil || p.opts.Article == nil || file == nil {
		return
	}
	articleID := p.opts.Article.ID
	go func() {
		existing, err := p.opts.Invoke(context.Background(), "pdf:get-thumbnail", articleID)
		if err != nil {
			return
		}
		if s, _ := existing.(string); s != "" {
			return
		}
		thumb, _ := importer.RenderPDFThumbnailFromDocument(file)
		if len(thumb) == 0 {
			return
		}
		_, _ = p.opts.Invoke(context.Background(), "pdf:cache-thumbnail", articleID, thumb)
	}()
}
