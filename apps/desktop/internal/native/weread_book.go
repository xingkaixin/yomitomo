package native

import (
	"cmp"
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/weread"
)

type weReadBook struct {
	*App
	book     store.WeReadBookRecord
	notes    weReadNotes
	chapter  *ui.Signal[*weReadChapter]
	selected *ui.Signal[*weReadNote]
	syncing  *ui.Signal[bool]
	method   string
	mode     *ui.Signal[string]
}

func (a *App) openWeRead(id, kind, item string) {
	result, err := a.invoke("weread:get-book", id)
	detail, _ := result.(*store.WeReadBookDetail)
	if err != nil || detail == nil {
		a.notify(noticeError, a.t("library.articleLoadFailed"))
		return
	}
	out, err := a.invoke("weread:get-settings")
	if err != nil {
		a.notify(noticeError, a.t("library.articleLoadFailed"))
		return
	}
	method := out.(store.WeReadSettings).OpenMethod
	if kind == "source" && method != "in-app" {
		a.openWeReadTarget(method, weread.OpenTarget{BookID: id})
		return
	}
	// Only an explicit shelf open with the embedded reader enabled loads
	// the official site. A search result jumps straight to cached notes.
	resume := method == "in-app" && kind == "shelf" && a.parkedWeRead == id
	if !resume {
		a.closeParkedWeRead()
	}
	b := a.showWeRead(detail, method, kind, item)
	if resume {
		a.parkedWeRead = ""
		b.mode.Set("compact")
	} else if kind == "source" {
		b.openTarget(weread.OpenTarget{}, "full")
	} else if method == "in-app" && kind == "shelf" {
		b.openTarget(weread.OpenTarget{}, "compact")
	}
	if len(b.notes.chapters) == 0 {
		b.sync()
	}
}

func (a *App) showWeRead(detail *store.WeReadBookDetail, method, kind, item string) *weReadBook {
	notes := groupWeReadNotes(detail, kind, item, a.words)
	b := &weReadBook{App: a, book: detail.Book, notes: notes, chapter: ui.NewSignal(notes.first), selected: ui.NewSignal(notes.focus), syncing: ui.NewSignal(false), method: method, mode: ui.NewSignal("")}
	a.current.Set(b)
	return b
}

func (b *weReadBook) sync() {
	if b.syncing.Peek() {
		return
	}
	b.syncing.Set(true)
	go func() {
		result, err := b.invoke("weread:sync-book", b.book.BookID)
		b.ctx.Post(func() {
			if b.current.Peek() != b {
				return
			}
			b.syncing.Set(false)
			detail, _ := result.(*store.WeReadBookDetail)
			if err != nil || detail == nil {
				b.notify(noticeError, b.t("library.weReadSyncFailed"))
				return
			}
			next := b.showWeRead(detail, b.method, "", "")
			next.mode.Set(b.mode.Peek())
			b.mode.Set("")
			if current := b.chapter.Peek(); current != nil {
				for _, ch := range next.notes.chapters {
					if ch.uid == current.uid {
						next.chapter.Set(ch)
						break
					}
				}
			}
			b.sound("sync.complete")
		})
	}()
}

func (b *weReadBook) ResumeAfterUnlock() { b.mode.Set("") }

func (b *weReadBook) Show() {
	ui.OnCleanup(func() {
		if b.mode.Peek() != "" {
			_, _ = b.invoke("weread:close-reader")
		}
	})
	b.header()
	t := b.theme
	ui.Row().Hidden(func() bool { return b.mode.Get() == "full" }).Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
		ui.ScrollView().Label(b.t("wereadBook.tocLabel")).Style(s.Width(func() float32 {
			if b.mode.Get() == "compact" && b.ctx.Size().Get().Width <= 1020 {
				return 188
			}
			return 248
		}), s.Padding(16, 8, 16, 16), s.NoShrink(true)).Children(func() {
			for _, ch := range b.notes.chapters {
				active := func() bool { return b.chapter.Get() == ch }
				el := ui.Button("").Label(ch.title).Style(b.tab(active), s.Height(34), s.NoShrink(true), s.Padding(0, 10, 0, float32(10+12*max(0, ch.level-1))), s.Justify(s.Start), s.Gap(8), s.FontSize(13), s.FontWeight(s.Medium)).OnClick(func() {
					b.selected.Set(nil)
					b.chapter.Set(ch)
					if b.mode.Peek() == "compact" && ch.uid != math.MaxInt {
						b.openTarget(weread.OpenTarget{ChapterUID: &ch.uid}, "compact")
					}
				}).Children(func() {
					ui.Text(ch.title).Style(s.MaxLines(1), s.Grow(1), s.MinWidth(0))
					if ch.count > 0 {
						ui.Text(strconv.Itoa(ch.count)).Style(s.FontSize(11), s.TextColor(t.Muted.Color))
					}
				})
				if ch == b.notes.first {
					ui.OnFrame(func(ui.Frame) bool { el.ScrollIntoView(ui.ScrollIntoViewOptions{}); return false })
				}
			}
		})
		ui.Dynamic(func() {
			ch := b.chapter.Get()
			ui.ScrollView().Label(b.t("wereadBook.notesLabel")).Style(s.Grow(1), s.MinWidth(0), s.Padding(22, 32, 24, 8), s.PaddingRight(func() float32 {
				if b.mode.Get() != "compact" {
					return 32
				}
				width := b.ctx.Size().Get().Width
				if width <= 1020 {
					return compactWidth(width) + 32
				}
				return compactWidth(width) + 40
			})).Children(func() {
				if ch != nil {
					count := len(ch.notes)
					key := "wereadBook.noteCount"
					if count != 1 && b.words[key+"_other"] != "" {
						key += "_other"
					}
					ui.Row().Style(s.MaxWidth(760), s.PaddingX(14), s.Height(38), s.Align(s.Start), s.Gap(12), s.NoShrink(true)).Children(func() {
						ui.Text(ch.title).Style(s.Font(t.Serif), s.FontWeight(s.Semibold), s.FontSize(18), s.LineHeight(26.0/18), s.Grow(1), s.MaxLines(1))
						ui.Text(b.t(key, "count", count)).Style(s.FontSize(12), s.TextColor(t.Muted.Color), s.MarginTop(6))
					})
					for i, n := range ch.notes {
						b.row(ch, n, i+1)
					}
				}
				if ch == nil || len(ch.notes) == 0 {
					ui.Text(b.t("wereadBook.emptyChapter")).Style(s.MarginTop(40), s.MarginLeft(14), s.FontSize(13), s.TextColor(t.Muted.Color))
				}
			})
		})
	})
	b.webReader()
}

func (b *weReadBook) header() {
	t, book := b.theme, b.book
	left, right := reader.HeaderInsets()
	by := cmp.Or(book.Author, b.t("wereadBook.weReadFallback"))
	if sec := cmp.Or(book.ReadingTime, book.RecordReadingTime); sec != nil && *sec > 0 {
		by += " · " + b.t("wereadBook.readingTime", "minutes", max(1, (*sec+30)/60))
	}
	ui.Row().DragWindow().Style(s.Height(66), s.NoShrink(true), s.Padding(0, right, 0, left), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Dynamic(func() {
			full := b.mode.Get() == "full"
			name, aria := b.t("readerUi.readerLibrary"), b.t("common.backToLibrary")
			if full {
				name, aria = b.t("wereadBook.notesBackLabel"), b.t("wereadBook.readerBackToNotes")
			}
			ui.Button("").Label(aria).Style(b.flat(), s.Position(s.Absolute), s.Left(left), s.Top(13), s.Height(40), s.PaddingX(8), s.Gap(6), s.FontWeight(s.Semibold)).OnClick(func() {
				if full {
					b.setMode("compact")
					return
				}
				if b.mode.Peek() == "compact" {
					b.parkedWeRead = book.BookID
					b.mode.Set("")
				}
				b.current.Set(nil)
				b.refresh()
			}).Children(func() { b.icon("back", 18); ui.Text(name) })
		})
		ui.Row().Style(s.Align(s.Center), s.MaxWidth(s.Percent(46)), s.Gap(12)).Children(func() {
			b.smallCover(store.LibraryCatalogEntity{Weread: &book}, 29, 40)
			ui.Column().Style(s.Gap(2), s.MinWidth(0)).Children(func() {
				ui.Text(book.Title).Style(s.Font(t.Serif), s.FontSize(16), s.LineHeight(22.0/16), s.FontWeight(s.Semibold), s.MaxLines(1))
				ui.Text(by).Style(s.TextColor(t.Muted.Color), s.FontSize(13), s.LineHeight(18.0/13), s.MaxLines(1))
			})
		})
		ui.Row().Hidden(func() bool { return b.mode.Get() == "full" }).Style(s.Position(s.Absolute), s.Right(right), s.Top(17), s.Align(s.Center), s.Gap(4)).Children(func() {
			b.export()
			b.iconButton("external", b.t("wereadBook.openWeRead"), func() {
				if b.mode.Peek() == "compact" {
					b.setMode("full")
					return
				}
				b.openTarget(weread.OpenTarget{}, "full")
			})
			label := func() string {
				if b.syncing.Get() {
					return b.t("wereadBook.syncing")
				}
				return b.t("wereadBook.syncBook")
			}
			ui.Button("").Label(label).Style(b.flat(), s.Gap(6), s.FontSize(13)).Disabled(b.syncing).OnClick(b.sync).Children(func() { b.icon("refresh", 15); ui.Text(label) })
		})
		ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(2), s.Background(t.Faint.Color)).Children(func() {
			ui.Box().Style(s.Width(s.Percent(float32(min(100, max(0, book.ReadingProgress))))), s.Height(2), s.Background(t.Link.Color))
		})
	})
}

func (b *weReadBook) row(ch *weReadChapter, n *weReadNote, i int) {
	t := b.theme
	active := func() bool { return b.selected.Get() == n }
	box := ui.ButtonBase().Style(s.Justify(s.Start), s.FocusVisible(s.BorderColor(t.Link.Color)),
		s.MaxWidth(760), s.NoShrink(true), s.Gap(12), s.Align(s.Start), s.Padding(14), s.MarginBottom(6), s.Radius(10), s.Cursor(s.CursorPointer), s.BorderWidth(1),
		s.BorderColor(func() s.Color {
			if active() {
				return t.Faint.Color
			}
			return s.Transparent
		}),
		s.Background(func() s.Color {
			if active() {
				return t.Panel.Color
			}
			return s.Transparent
		}), s.Hover(s.Background(t.Ink.Alpha(.04)))).OnClick(func() {
		target := weread.OpenTarget{Range: n.position, Text: n.quote, UserVID: b.notes.userVID}
		if ch.uid != math.MaxInt {
			target.ChapterUID = &ch.uid
		}
		if len(n.thoughts) > 0 && n.thoughts[0].UserVID != nil {
			target.UserVID = n.thoughts[0].UserVID
		}
		if b.openTarget(target, "compact") && b.method == "in-app" {
			b.selected.Set(n)
		}
	}).Children(func() {
		ui.Text(strconv.Itoa(i)).Style(s.Width(28), s.LineHeight(24.0/14), s.TextColor(t.Muted.Color))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			if n.quote != "" {
				ui.Text(n.quote).Style(s.Font(t.Serif), s.FontSize(15), s.LineHeight(1.6))
			}
			for _, thought := range n.thoughts {
				ui.RichText(func() {
					ui.Text(b.t("wereadBook.thoughtLabel") + "  ").Style(s.FontWeight(s.Medium))
					ui.Text(thought.Content)
				}).Style(s.TextColor(t.Muted.Color), s.FontSize(13), s.LineHeight(20.0/13))
			}
		})
		ui.Text(n.date(b.data.Peek().Settings.UILanguage)).Style(s.TextColor(t.Muted.Color), s.FontSize(12), s.LineHeight(2), s.NoShrink(true))
	})
	if n == b.notes.focus {
		ui.OnFrame(func(ui.Frame) bool { box.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center}); return false })
	}
}

func (b *weReadBook) export() {
	open := ui.NewSignal(false)
	button := b.iconButton("export", b.t("markdownExport.menuAria"), func() { open.Set(!open.Peek()) }).Disabled(b.notes.first == nil || b.notes.first.count == 0)
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Style(b.panel())
		b.menuItem("copy", b.t("markdownExport.copyAction"), func() {
			open.Set(false)
			ui.Current().Clipboard().SetText(b.notes.markdown(b.book, b.words))
			b.sound("action.copy_success")
			b.notify(noticeSuccess, b.t("markdownExport.copied"))
		})
		b.menuItem("export", b.t("markdownExport.saveAction"), func() {
			open.Set(false)
			saved, err := reader.SaveMarkdown(b.opts.Invoke, cmp.Or(b.book.Title, b.t("discussion.untitledArticle")), b.notes.markdown(b.book, b.words))
			if err != nil {
				b.notify(noticeError, b.t("markdownExport.saveFailed"))
			} else if saved {
				b.sound("sync.complete")
				b.notify(noticeSuccess, b.t("markdownExport.saved"))
			}
		})
	})
}
