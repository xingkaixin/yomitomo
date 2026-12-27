package native

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const maxBookBatch = 10
const importCoverLimit = 5

type bookItem struct {
	path, id, title, by, cover, failure string
	size                                int64
	bg, fg                              s.Color
	duplicate                           bool
}

func bookFile(kind, path string) bookItem {
	f := bookItem{path: path, title: filepath.Base(path)}
	limit := int64(80 << 20)
	if kind == "pdf" {
		limit = 120 << 20
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || fileType(path) != kind {
		f.failure = "invalidFile"
	} else if f.size = info.Size(); f.size > limit {
		f.failure = "oversize"
	}
	return f
}

func (a *App) readBook(kind string, f *bookItem, withCover bool) {
	if f.failure != "" {
		return
	}
	data, err := os.ReadFile(f.path)
	if err != nil {
		f.failure = "errorFallback"
		return
	}
	result, err := a.invoke(kind+":import-file", map[string]any{"fileName": filepath.Base(f.path), "data": data})
	if err != nil {
		f.failure = bookFailure(err.Error())
		return
	}
	out := result.(map[string]any)
	article := out["article"].(*store.ArticleRecord)
	f.id, f.title, f.by = article.ID, article.DisplayTitle(), article.Byline
	f.duplicate = out["status"] == "duplicate"
	if !withCover {
		return
	}
	f.cover = article.LeadImageURL
	if kind == "pdf" {
		thumb, _ := a.invoke("pdf:get-thumbnail", f.id)
		f.cover, _ = thumb.(string)
	} else {
		f.bg, f.fg = a.resources.BookColors(f.id, article.CanonicalURL, f.title, article.ContentHash)
	}
}

func bookFailure(code string) string {
	switch code {
	case "EBOOK_IMPORT_INVALID_FILE", "PDF_IMPORT_INVALID_FILE":
		return "invalidFile"
	case "EBOOK_IMPORT_FILE_TOO_LARGE", "PDF_IMPORT_FILE_TOO_LARGE":
		return "oversize"
	case "EBOOK_IMPORT_ENTRY_TOO_LARGE":
		return "entryTooLarge"
	case "EBOOK_IMPORT_NO_READABLE_CHAPTERS":
		return "noReadableChapters"
	case "EBOOK_IMPORT_MISSING_CONTAINER":
		return "missingContainer"
	case "EBOOK_IMPORT_MISSING_OPF":
		return "missingOpf"
	case "EBOOK_IMPORT_OPF_UNREADABLE":
		return "opfUnreadable"
	case "EBOOK_IMPORT_DRM_PROTECTED":
		return "drmProtected"
	case "EBOOK_IMPORT_UNSUPPORTED_COMPRESSION":
		return "unsupportedCompression"
	case "EBOOK_IMPORT_INVALID_HUFF", "EBOOK_IMPORT_INVALID_CDIC":
		return "corruptedFile"
	case "EBOOK_IMPORT_TIMEOUT":
		return "timeout"
	}
	return "errorFallback"
}

type bookBatch struct {
	items                            []bookItem
	added, duplicates, failed, total int
	overLimit                        bool
}

func (b bookBatch) busy() bool {
	return b.added+b.duplicates+b.failed < len(b.items)
}

func (b bookBatch) success() bool { return b.added+b.duplicates > 0 && !b.busy() }

func (a *App) batchMessage(b bookBatch, kind string, w func(string) string) string {
	n := b.added + b.duplicates
	switch {
	case b.overLimit:
		return a.t("library.import."+kind+".tooManyFiles", "count", maxBookBatch)
	case len(b.items) == 0:
		return a.t("library.import."+kind+".idle", "count", maxBookBatch)
	case b.total == 0:
		return a.t("library.import.noFiles")
	case b.busy():
		return a.t("library.import.importing", "current", b.total-len(b.items)+n+b.failed+1, "total", b.total)
	case n == 0:
		return a.t("library.import.failed")
	case b.failed > 0 && b.added == 0:
		return a.t("library.import.duplicateAndFailed", "duplicates", b.duplicates, "failed", b.failed)
	case b.failed > 0:
		return a.t("library.import.importedAndFailed", "imported", n, "failed", b.failed)
	case b.added > 0:
		return a.t("library.import.importedFiles", "count", n)
	case b.duplicates == 1:
		return w("duplicate")
	default:
		return a.t("library.import.duplicateFiles", "count", b.duplicates)
	}
}

func (a *App) bookImport(kind string, w func(string) string, panel ui.Element) func() bool {
	ctx, t := ui.Current(), a.theme
	state := ui.NewSignal(&bookBatch{})
	walk := ui.NewAnimated(0, ui.Animation{Duration: 2 * time.Second, Ease: ui.CubicBezier(0, 0, 1, 1)})
	busy := func() bool { return state.Get().busy() }
	settled := func() bool { return !busy() && walk.Settled() }
	dragging := ui.NewSignal(false)
	process := func(paths []string) {
		if len(paths) == 0 || busy() {
			return
		}
		walk.Jump(0)
		if len(paths) > maxBookBatch {
			state.Set(&bookBatch{overLimit: true})
			return
		}
		b := bookBatch{}
		for _, path := range paths {
			f := bookFile(kind, path)
			if f.failure != "" {
				b.failed++
			} else {
				b.total++
			}
			b.items = append(b.items, f)
		}
		state.Set(&b)
		go func() {
			for i, item := range b.items {
				if item.failure != "" {
					continue
				}
				a.readBook(kind, &item, len(b.items) <= importCoverLimit)
				ctx.Post(func() {
					next := *state.Peek()
					next.items = slices.Clone(next.items)
					next.items[i] = item
					switch {
					case item.failure != "":
						next.failed++
					case item.duplicate:
						next.duplicates++
					default:
						next.added++
					}
					state.Set(&next)
					if !next.busy() {
						if next.added > 0 {
							ui.Refresh(a.catalogResults)
							walk.Set(1)
						}
						a.importSound(next.added)
					}
				})
			}
		}()
	}
	panel.OnFileDrop(process).OnFileDragOver(dragging.Set)
	panel.Style(s.BorderColor(func() s.Color {
		b := state.Get()
		if b.overLimit || b.failed > 0 && !b.busy() {
			return t.DangerLine.Color
		}
		if b.success() {
			return t.SelectedBorder.Color
		}
		return t.Stroke.Color
	})).Draw(func(p *ui.Painter, r ui.Rect) {
		b := state.Peek()
		bounds := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
		switch {
		case b.overLimit || b.failed > 0 && !b.busy():
			p.Fill(bounds, t.DangerSurface.Color, 15)
		case b.success() && b.added == 0:
			p.Fill(bounds, t.BrandSurface.Color, 15)
		default:
			p.FillGradient(bounds, ui.LinearGradient{From: t.Card.Top.Color, To: t.Card.Bottom.Color, Angle: 180}, 15)
		}
	})
	a.importHeader(w("close"), func() string {
		if settled() && state.Get().success() {
			return w("importedDropTitle")
		}
		return w("title")
	}, func() string { return a.batchMessage(*state.Get(), kind, w) }, func() bool { return !state.Get().overLimit && len(state.Get().items) == 0 }).Disabled(busy)

	open := func(id string) { a.close(); a.open(id, "") }
	reset := func() { state.Set(&bookBatch{}) }
	ui.DynamicOn(state.Get, func(b *bookBatch) {
		if len(b.items) == 0 {
			ui.ButtonBase().Label(w("idleDropTitle")).Style(s.Height(236.8), s.Direction(s.Vertical), s.Overflow(s.Clip), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.PaddingBottom(8), s.Radius(12), s.FocusVisible(s.BorderColor(t.Link.Color), s.BorderWidth(2))).Draw(func(p *ui.Painter, r ui.Rect) {
				if b.overLimit {
					p.StrokeDashed(r, t.DangerLine.Color, 12, 1)
				} else {
					a.dropArea(p, r)
				}
			}).OnClick(func() { process(a.chooseFiles(kind)) }).Children(func() {
				a.importCrate(kind, dragging)
				ui.Column().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(func() string {
						if dragging.Get() {
							return w("draggingDropTitle")
						}
						return w("idleDropTitle")
					}).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.FixedLineHeight(18))
					ui.Text(w("dropHint")).Style(s.FontSize(12), s.FixedLineHeight(16.8), s.TextColor(t.MutedForeground.Color))
				})
			})
		} else {
			a.bookShelf(*b, w("progress"), walk, open)
			if b.failed+b.duplicates > 0 || b.busy() {
				ui.ScrollView().Style(s.MaxHeight(168), s.Gap(8), s.PaddingRight(2)).Children(func() {
					for _, f := range b.items {
						if f.id != "" && !f.duplicate {
							continue
						}
						a.bookResult(f, settled, w, open)
					}
				})
			}
		}
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.Align(s.Center)).Children(func() {
			if b.busy() || len(b.items) == 0 && !b.overLimit {
				ui.Text(w("footerHint")).Style(s.Grow(1), s.FontSize(12), s.FixedLineHeight(17.4), s.TextColor(t.MutedForeground.Color))
			} else {
				ui.Show(settled, func() {
					if b.success() {
						ui.Button(a.t("library.import.addMore")).Style(dialogButton(a.raised()), s.FontSize(12), s.PaddingX(12)).OnClick(reset)
						ui.Button(a.t("library.import.done")).Style(dialogButton(a.primary()), s.FontSize(12), s.PaddingX(12)).OnClick(a.close)
					} else {
						ui.Button(w("reselect")).Style(a.raised(), s.Height(32), s.FontSize(12), s.FontWeight(s.Medium)).OnClick(reset)
					}
				})
			}
		})
	})
	return busy
}

func (a *App) bookResult(f bookItem, settled func() bool, w func(string) string, open func(string)) {
	t := a.theme
	fill, edge := t.Panel.Color, t.Stroke.Color
	message, state := "", "pending"
	if f.failure != "" {
		fill, edge, message, state = t.DangerSurface.Color, t.DangerLine.Color, w(f.failure), "error"
	} else if f.duplicate {
		message, state = w("duplicate"), "duplicate"
	}
	ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.MinHeight(48), s.Gap(10), s.BorderWidth(1), s.BorderColor(edge), s.Background(fill), s.Radius(10), s.Padding(8, 10)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(f.title).Tooltip(f.title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.MaxLines(1), s.FixedLineHeight(16.25))
			if message != "" {
				ui.Text(message).Tooltip(message).Style(s.FontSize(11), s.TextColor(t.MutedForeground.Color), s.FixedLineHeight(13.75), s.MaxLines(2))
			}
		})
		ui.DynamicOn(settled, func(ready bool) {
			if f.duplicate && ready {
				ui.Button(w("openDuplicate")).Style(dialogButton(a.flat()), s.FontSize(12), s.PaddingX(12)).OnClick(func() { open(f.id) })
			} else {
				ui.Text(a.t("library.import.itemState."+state)).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(t.MutedForeground.Color))
			}
		})
	})
}

func (a *App) importCrate(kind string, dragging *ui.Signal[bool]) {
	t := a.theme
	label := "EPUB"
	if kind == "pdf" {
		label = "PDF"
	}
	// home-import.css plays two 5.2 second demonstrations and leaves the crate still.
	cycle := ui.NewAnimated(float32(0), ui.Animation{Duration: 10400 * time.Millisecond, Ease: ui.CubicBezier(0, 0, 1, 1)})
	cycle.Set(2)
	part := func(start, end float32) float32 {
		x := cycle.Get()
		if x >= 2 || dragging.Get() {
			return 1
		}
		return min(1, max(0, (x-float32(int(x))-start)/(end-start)))
	}
	ui.Box().AccessHidden(true).Style(s.Width(320), s.Height(148)).Children(func() {
		a.importRabbit(false, s.Left(38.25), s.Top(79), s.Width(57.5), s.Height(55), s.Y(func() float32 { return -10*(part(.57, .63)-part(.63, .7)) - 3*(part(.7, .74)-part(.74, .78)) }))
		ui.Box().Style(s.Position(s.Absolute), s.Left(104), s.Top(70), s.Width(132), s.Height(20), s.Radius(3), s.Background(t.Crate.Inner.Color))
		for i, color := range []s.Color{s.Hex("#34506b"), s.Hex("#d9aa73")} {
			ui.Box().Style(s.Position(s.Absolute), s.Left(float32(124+62*i)), s.Top(74), s.Width(26), s.Height(36), s.Rotate(float32(-8+14*i)), s.Background(color), s.Radius(3))
		}
		ui.Box().Style(s.Position(s.Absolute), s.Left(147), s.Top(8), s.Width(46), s.Height(58),
			s.Opacity(func() float32 { return part(0, .08) - part(.9, .98) }), s.X(func() float32 { return 150 * (1 - part(0, .36)) }),
			s.Y(func() float32 { drop := part(.44, .56); return -10*(1-part(0, .36)) + 66*drop*drop }),
			s.Rotate(func() float32 { return 10 - 13*part(0, .36) + 3*part(.36, .44) })).Children(func() {
			ui.Box().Style(s.Insets(0), s.Position(s.Absolute), s.Radius(4, 12, 4, 4), s.Background(t.Panel.Color), s.BorderColor(t.Stroke.Color), s.BorderWidth(1), s.Padding(7, 6), s.Gap(4), s.Opacity(func() float32 { return 1 - part(.44, .52) })).Children(func() {
				for range 3 {
					ui.Box().Style(s.Height(2), s.Width(28), s.Background(t.Stroke.Color))
				}
				ui.Text(label).Style(s.AlignSelf(s.Start), s.FontSize(8), s.FixedLineHeight(12), s.PaddingX(4), s.Radius(3), s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color))
			})
			ui.Box().Style(s.Position(s.Absolute), s.Insets(0, 3), s.Radius(3), s.Background(t.Primary.Color), s.Opacity(func() float32 { return part(.44, .52) }))
		})
		cursor := ui.MustParseSVG([]byte(`<svg viewBox="0 0 18 22"><path fill="#fff" stroke="#1c1a17" stroke-linejoin="round" stroke-width="1.4" d="M2 2v15.5l4.1-3.9 2.6 6.1 2.7-1.2-2.6-6h5.8z"/></svg>`))
		ui.Image(cursor).Style(s.Position(s.Absolute), s.Left(178), s.Top(42), s.Width(18), s.Height(22),
			s.Opacity(func() float32 { return part(0, .08) - part(.44, .58) }),
			s.X(func() float32 { return 150*(1-part(0, .36)) + 36*part(.44, .58) }),
			s.Y(func() float32 { return -10*(1-part(0, .36)) - 26*part(.44, .58) }))
		ui.Box().Style(s.Position(s.Absolute), s.Left(100), s.Top(84), s.Width(140), s.Height(50), s.Radius(3), s.Shadow(s.BoxShadow{Y: 10, Blur: 14, Spread: -10, Color: t.Shadow.Alpha(.24)})).Draw(gradient(t.Crate.Top.Color, t.Crate.Bottom.Color, 3)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(25), s.Height(1), s.Background(t.Crate.Edge.Alpha(.5)))
			ui.Box().Style(s.Position(s.Absolute), s.Left(54), s.Top(10), s.Width(32), s.Height(8), s.Radius(4), s.Background(t.Crate.Inner.Color))
		})
	})
}

func (a *App) bookShelf(b bookBatch, label string, walk *ui.Animated, open func(string)) {
	t := a.theme
	spines := len(b.items) > importCoverLimit
	gap := float32(18)
	if spines {
		gap = 6
	}
	slots := make([]ui.Rect, len(b.items))
	total := -gap
	for i, f := range b.items {
		width, height := float32(44), float32(62)
		if spines {
			width = 14 + float32(math.Round(12*min(1, math.Sqrt(float64(f.size)/(40<<20)))))
			height = []float32{78, 72, 82, 76, 84, 74, 80}[i%7]
		}
		slots[i] = ui.Rect{X: total + gap, Y: 112 - height, W: width, H: height}
		total += gap + width
	}
	// The walker visits each new book at the stops used by tripTimeline in the renderer.
	walkX := func() float32 {
		if b.busy() {
			return -36
		}
		if walk.Settled() {
			return (440+total)/2 + 8
		}
		x := walk.Get()*(592+float32(b.added)*67.6) - 96
		for i, slot := range slots {
			if b.items[i].id == "" || b.items[i].duplicate {
				continue
			}
			stop := (440-total)/2 + slot.X + slot.W/2 - 30
			if x <= stop {
				break
			}
			x = max(stop, x-67.6)
		}
		return x
	}
	ui.Box().Label(label).Style(s.Height(152), s.Align(s.Center), s.NoShrink(true), s.Overflow(s.Clip), s.Radius(12), s.BorderWidth(1), s.BorderColor(t.Stroke.Color)).Draw(gradient(t.Well.Color, t.WellBottom.Color, 12)).Children(func() {
		ui.Box().Style(s.Width(440), s.Height(150)).Children(func() {
			for i, f := range b.items {
				slot := slots[i]
				x := slot.X + (440-total)/2
				var img ui.ImageSource
				if f.id != "" && !spines {
					img = reader.DataImage(f.cover)
					ratio := float32(.8167)
					if !f.bg.IsSet() {
						ratio = .7
					} else if img != nil {
						w, h := ui.ImageSize(img)
						ratio = w / h
					}
					width := min(slot.H*ratio, 56)
					x += (slot.W - width) / 2
					slot.W = width
				}
				pos := s.Of(s.Position(s.Absolute), s.Left(x), s.Top(slot.Y), s.Width(slot.W), s.Height(slot.H), s.Radius(3))
				if f.id == "" {
					ui.Box().Style(pos, s.Align(s.Center), s.Justify(s.Center), s.TextColor(t.Danger.Color)).Draw(func(p *ui.Painter, r ui.Rect) {
						ink := t.Stroke.Color
						if f.failure != "" {
							ink = t.DangerLine.Color
						}
						p.StrokeDashed(r, ink, 3, 1)
					}).Children(func() {
						if f.failure != "" {
							a.icon("close", 14)
						}
					})
					continue
				}
				bg, fg := f.bg, f.fg
				if !bg.IsSet() {
					bg, fg = t.Panel.Color, t.Ink.Color
				}
				if spines {
					tone := []struct{ cover, text string }{{"#66775c", "#fff"}, {"#9a4f33", "#fff"}, {"#2b4570", "#fff"}, {"#d9aa73", "#2f2720"}, {"#2f2a26", "#f3ece3"}}[i%5]
					bg, fg = s.Hex(tone.cover), s.Hex(tone.text)
				}
				if f.duplicate {
					gray := uint8(.2126*float32(bg.R) + .7152*float32(bg.G) + .0722*float32(bg.B))
					bg = s.RGB(gray, gray, gray)
				}
				ui.ButtonBase().Label(a.t("library.import.openBook", "title", f.title)).Tooltip(f.title).Disabled(func() bool { return b.busy() || !walk.Settled() }).OnClick(func() { open(f.id) }).
					Style(pos, s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Start), s.Padding(0), s.Overflow(s.Clip), s.Cursor(s.CursorPointer), s.Background(bg), s.TextColor(fg),
						s.Opacity(func() float32 {
							if f.duplicate {
								return .45
							}
							if b.busy() || !walk.Settled() && walkX() < x+slot.W/2-32 {
								return 0
							}
							return 1
						}), s.Hover(s.Y(-4)), s.FocusVisible(s.Y(-4))).Children(func() {
					switch {
					case spines:
						importSpine(f.title, t.Serif, slot)
					case img != nil:
						reader.Image(img).Grayscale(f.duplicate).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					default:
						generatedCover(f.title, f.by, slot.W)
					}
				})
			}
			ui.Box().Style(s.Position(s.Absolute), s.Left(-24), s.Right(-24), s.Top(112), s.Height(12), s.Shadow(s.BoxShadow{Y: 10, Blur: 14, Spread: -8, Color: t.Shadow.Alpha(.14)})).Draw(gradient(t.ShelfTop.Color, t.ShelfBottom.Color, 0))
			ui.DynamicOn(walk.Settled, func(rest bool) {
				a.importRabbit(!rest, s.Width(57.5), s.Height(55), s.Top(57), s.Left(-5.75), s.X(walkX))
			})
		})
	})
}

func importSpine(title, font string, slot ui.Rect) {
	for _, y := range []float32{5, slot.H - 7} {
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(y), s.Height(1), s.Background(s.Hex("#ffffff38")))
	}
	ui.Box().Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Width(2), s.Background(s.Hex("#00000029")))
	label := ui.Text(title).Style(s.Position(s.Absolute), s.Font(font), s.FontSize(9), s.FixedLineHeight(10))
	if strings.ContainsFunc(title, func(r rune) bool { return r >= 0x3000 }) {
		label.Style(s.Width(10), s.Top(10), s.Left((slot.W-10)/2))
		return
	}
	width := slot.H - 10
	label.Style(s.Rotate(90), s.Top(10+(width-10)/2), s.Left((slot.W-width)/2), s.Width(width), s.MaxLines(1))
}
