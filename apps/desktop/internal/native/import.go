package native

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
)

var formats = map[string][]string{
	"text":  {"txt", "md", "markdown"},
	"pdf":   {"pdf"},
	"ebook": {"epub", "mobi", "azw3"},
}

func fileType(path string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	for kind, extensions := range formats {
		if slices.Contains(extensions, ext) {
			return kind
		}
	}
	return ""
}

func (a *App) dropFiles(paths []string) {
	var text, books []string
	for _, path := range paths {
		switch fileType(path) {
		case "text":
			text = append(text, path)
		case "pdf", "ebook":
			books = append(books, path)
		}
	}
	if len(books) > 0 {
		a.importBooks(books)
	}
	if len(text) > 0 {
		a.files = text
		a.textSource = ""
		a.dialog.Set("import-text")
	} else if len(books) == 0 {
		a.notice.Set(a.t("library.import.dropUnsupported"))
	}
}

func (a *App) chooseFiles(kind string) []string {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.opts.Window(), Multiple: true, Filters: []mygo.FileFilter{{Name: a.addTitle(kind), Extensions: formats[kind]}}})
	if err != nil {
		a.notice.Set(a.t("library.import.noFiles"))
	}
	return paths
}

func (a *App) importForm(kind string, panel ui.Element) {
	t := a.theme
	panel.Style(s.Width(560), s.Gap(16), s.Radius(16), s.BorderColor(t.Stroke.Color)).Draw(gradient(t.Card.Top.Color, t.Card.Bottom.Color, 16))
	w := func(key string) string { return a.t("library.import." + kind + "." + key) }
	switch kind {
	case "text":
		a.textImport(w, panel)
	default:
		a.importHeader(w("close"), func() string { return w("title") }, func() string { return a.t("library.import."+kind+".idle", "count", 10) }, func() bool { return true })
		process := func(paths []string) {
			if len(paths) > 0 {
				a.close()
				a.dropFiles(paths)
			}
		}
		panel.OnFileDrop(process)
		ui.Button("").Label(w("idleDropTitle")).Style(a.raised(), s.Height(220), s.Background(t.Field.Color)).OnClick(func() { process(a.chooseFiles(kind)) }).Children(func() {
			ui.Column().Style(s.Align(s.Center), s.Gap(12)).Children(func() { a.icon("upload", 38); ui.Text(w("idleDropTitle")); a.hint(w("dropHint")) })
		})
	}
}

func (a *App) importHeader(closeLabel string, title, hint func() string, local func() bool) ui.Element {
	t := a.theme
	var closeButton ui.Element
	ui.Row().Style(s.Align(s.Start), s.Gap(14)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			ui.Text(title).Style(s.Font(t.Serif), s.FontSize(22), s.FontWeight(s.Regular), s.FixedLineHeight(25.52))
			copyStyle := s.Of(s.FontSize(13), s.FixedLineHeight(18.85), s.TextColor(t.MutedForeground.Color), s.FontWeight(s.Medium))
			ui.Text(hint).Style(copyStyle)
			if local != nil {
				ui.Show(local, func() { ui.Text(a.t("library.import.localOnlyNotice")).Style(copyStyle) })
			}
		})
		closeButton = a.iconButton("close", closeLabel, a.close)
	})
	return closeButton
}

func (a *App) importSound(added int) {
	if added > 1 {
		a.sound("library.import_success_multiple")
	} else if added == 1 {
		a.sound("library.import_success_single")
	}
}

func (a *App) importBooks(paths []string) {
	ctx := ui.Current()
	a.notice.Set(a.t("library.import.dropImporting", "count", len(paths)))
	go func() {
		added, duplicates, failed := 0, 0, 0
		for _, path := range paths {
			kind := fileType(path)
			limit := int64(80 << 20)
			if kind == "pdf" {
				limit = 120 << 20
			}
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > limit {
				failed++
				continue
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				failed++
				continue
			}
			result, err := a.invoke(kind+":import-file", map[string]any{"fileName": filepath.Base(path), "data": raw})
			if err != nil {
				failed++
				continue
			}
			if result.(map[string]any)["status"] == "duplicate" {
				duplicates++
			} else {
				added++
			}
		}
		ctx.Post(func() {
			var summary []string
			for _, r := range []struct {
				n   int
				key string
			}{{added, "dropSuccess"}, {duplicates, "dropDuplicateCount"}, {failed, "dropFailedCount"}} {
				if r.n > 0 {
					summary = append(summary, a.t("library.import."+r.key, "count", r.n))
				}
			}
			if a.dialog.Peek() == "" {
				a.refresh()
			}
			a.notice.Set(strings.Join(summary, " · "))
			a.importSound(added)
		})
	}()
}

type textDraft struct {
	item      importer.PreparedTextItem
	title, by *ui.Signal[string]
}

func (a *App) textImport(w func(string) string, panel ui.Element) {
	t := a.theme
	content, failed := ui.NewSignal(""), ui.NewSignal("")
	upload, md := ui.NewSignal(len(a.files) > 0), ui.NewSignal(false)
	files := ui.NewSignalFunc(a.files, nil)
	drafts := ui.NewSignalFunc[[]textDraft](nil, nil)
	a.importHeader(w("close"), func() string { return w("title") }, func() string {
		if len(drafts.Get()) != 0 {
			return w("confirmHint")
		}
		return w("hint")
	}, func() bool { return true })
	panel.OnFileDrop(func(paths []string) { files.Set(paths); upload.Set(true); drafts.Set(nil) })
	prepare := func() {
		failed.Set("")
		var items []importer.PreparedTextItem
		tooLarge := func() { failed.Set(a.t("library.import.text.batchTooLarge", "count", 50, "megabytes", 64)) }
		if !upload.Peek() {
			format := "plain"
			if md.Peek() {
				format = "markdown"
			}
			if len(content.Peek()) > 20_000_000 && len(utf16.Encode([]rune(content.Peek()))) > 20_000_000 {
				tooLarge()
				return
			}
			item := importer.PrepareTextPaste(content.Peek(), format)
			if a.textSource != "" && !slices.ContainsFunc(item.FrontMatter, func(f importer.Field) bool { return f.Key == "source" }) {
				url := []rune(a.textSource)
				item.FrontMatter = append(importer.FrontMatter{{Key: "source", Value: string(url[:min(2000, len(url))])}}, item.FrontMatter...)
			}
			items = append(items, item)
		} else {
			if len(files.Peek()) > 50 {
				tooLarge()
				return
			}
			var total int64
			for _, path := range files.Peek() {
				info, err := os.Stat(path)
				if err != nil || !info.Mode().IsRegular() || fileType(path) != "text" {
					failed.Set(w("prepareFailed"))
					return
				}
				total += info.Size()
				if info.Size() > 20<<20 || total > 64<<20 {
					tooLarge()
					return
				}
				data, err := os.ReadFile(path)
				if err != nil {
					failed.Set(w("prepareFailed"))
					return
				}
				items = append(items, importer.PrepareTextItem(filepath.Base(path), data))
			}
		}
		var rows []textDraft
		for _, item := range items {
			if !item.OK {
				failed.Set(a.t("library.import.text.reason."+item.Reason, "fileName", item.FileName))
				continue
			}
			rows = append(rows, textDraft{item, ui.NewSignal(item.SuggestedTitle), ui.NewSignal(item.SuggestedAuthor)})
		}
		if len(rows) > 0 {
			drafts.Set(rows)
		}
	}
	commit := func() {
		var items []map[string]any
		for _, row := range drafts.Peek() {
			title := strings.TrimSpace(row.title.Peek())
			if title == "" {
				return
			}
			items = append(items, map[string]any{"title": title, "author": strings.TrimSpace(row.by.Peek()), "body": row.item.Body, "format": row.item.Format, "frontMatter": row.item.FrontMatter})
		}
		if _, err := a.invoke("text:import-commit", map[string]any{"items": items}); err != nil {
			failed.Set(w("commitFailed"))
			return
		}
		a.close()
		a.collection("")
		a.refresh()
		a.notice.Set(a.t("library.import.dropSuccess", "count", len(items)))
		a.importSound(len(items))
	}
	field := func(name string, value *ui.Signal[string]) {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(w(name+"Label")).Style(s.FontSize(12), s.FixedLineHeight(18), s.FontWeight(s.Semibold), s.TextColor(t.MutedForeground.Color))
			ui.Box().Style(s.Height(37.5)).Draw(a.fieldSurface(8)).Children(func() {
				a.input(value, w(name+"Label"), w(name+"Placeholder"), commit).Style(s.Width(s.Fill), s.Height(s.Fill), s.FontSize(13), s.Padding(8, 10), s.Radius(8), s.Background(s.Transparent))
			})
		})
	}
	ui.Dynamic(func() {
		if rows := drafts.Get(); len(rows) > 0 {
			ui.ScrollView().Style(s.MaxHeight(360), s.Gap(14)).Children(func() {
				for _, row := range rows {
					ui.Column().Style(a.panel(), s.Padding(12), s.Gap(8), s.BorderColor(t.Stroke.Color), s.NoShrink(true)).Draw(gradient(t.Card.Top.Color, t.Card.Bottom.Color, 12)).Children(func() {
						if row.item.FileName != "" {
							ui.Text(row.item.FileName).Style(s.FontSize(12), s.TextColor(t.MutedForeground.Color))
						}
						field("title", row.title)
						field("author", row.by)
					})
				}
			})
			return
		}
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Row().Style(s.AlignSelf(s.Start), s.Padding(3), s.Gap(2), s.Radius(10)).Draw(gradient(t.Well.Color, t.WellBottom.Color, 10)).Children(func() {
				for i, key := range []string{"modePaste", "modeUpload"} {
					ui.Button("").Label(w(key)).Style(a.tab(func() bool { return upload.Get() == (i == 1) }), s.Height(28), s.Gap(6), s.FontSize(12), s.FontWeight(s.Medium), s.Padding(0, 12)).
						OnClick(func() { upload.Set(i == 1) }).Children(func() { a.icon([]string{"paste", "upload"}[i], 15); ui.Text(w(key)) })
				}
			})
			ui.Dynamic(func() {
				if upload.Get() {
					ui.Button("").Label(w("dropTitle")).Style(a.raised(), s.Height(220), s.Radius(12)).Draw(a.dropArea).OnClick(func() {
						if picked := a.chooseFiles("text"); len(picked) > 0 {
							files.Set(picked)
						}
					}).Children(func() {
						ui.Column().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Box().Style(a.raised(), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Width(58), s.Height(58), s.MarginBottom(34), s.TextColor(t.MutedForeground.Color)).Children(func() { a.icon("upload", 24) })
							ui.Text(func() string {
								if n := len(files.Get()); n > 0 {
									return a.t("library.import.text.filesSelected", "count", n)
								}
								return w("dropTitle")
							}).Style(s.FontSize(15), s.FixedLineHeight(18), s.FontWeight(s.Semibold))
							ui.Text(w("dropHint")).Style(s.FontSize(12), s.FixedLineHeight(16.8), s.TextColor(t.MutedForeground.Color))
						})
					})
					return
				}
				if a.textSource != "" {
					ui.Row().Style(s.Gap(6), s.Padding(8, 10), s.Align(s.Center), s.FontSize(12), s.Radius(10), s.TextColor(t.MutedForeground.Color)).Draw(gradient(t.Well.Color, t.WellBottom.Color, 10)).Children(func() {
						a.icon("web", 14)
						ui.Text(w("sourceUrlLabel"))
						ui.Text(a.textSource).Tooltip(a.textSource).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.TextColor(t.Ink.Color))
					})
				}
				a.pasteField(panel, content, w("pasteLabel"), w("pastePlaceholder"))
				ui.Checkbox(md, w("asMarkdown")).Style(s.Height(19.5), s.FontSize(13), s.TextColor(t.MutedForeground.Color))
			})
		})
	})
	ui.Show(func() bool { return failed.Get() != "" }, func() { ui.Text(failed.Get).Style(s.FontSize(12), s.TextColor(t.Danger.Color)) })
	ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Dynamic(func() {
			if rows := drafts.Get(); len(rows) > 0 {
				ui.Button(w("back")).Style(dialogButton(a.flat()), s.BorderWidth(1), s.BorderColor(s.Transparent)).OnClick(func() { drafts.Set(nil) })
				ui.Button(w("import")).Style(dialogButton(a.primary())).Disabled(func() bool {
					return slices.ContainsFunc(rows, func(row textDraft) bool { return strings.TrimSpace(row.title.Get()) == "" })
				}).OnClick(commit)
				return
			}
			ui.Button(w("cancel")).Style(dialogButton(a.flat()), s.BorderWidth(1), s.BorderColor(s.Transparent)).OnClick(a.close)
			ui.Button(w("next")).Style(dialogButton(a.primary())).Disabled(func() bool {
				if upload.Get() {
					return len(files.Get()) == 0
				}
				return strings.TrimSpace(content.Get()) == ""
			}).OnClick(prepare)
		})
	})
}

func (a *App) dropArea(p *ui.Painter, b ui.Rect) {
	t := a.theme
	p.FillGradient(b, ui.LinearGradient{From: t.Well.Color, To: t.WellBottom.Color, Angle: 180}, 12)
	p.InsetShadow(b, 12, 0, 1, 2, 0, t.Shadow.Alpha(.12))
	p.StrokeDashed(b, t.Stroke.Color, 12, 1)
}

func (a *App) pasteField(panel ui.Element, content *ui.Signal[string], label, placeholder string) {
	t := a.theme
	height := ui.NewSignal(float32(200))
	area := ui.Box().Style(s.Height(height)).Draw(a.fieldSurface(12))
	area.Children(func() {
		field := ui.TextAreaBase(content).Placeholder(placeholder).Lines(8, 10)
		field.Label(label).Style(a.field(), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent), s.Radius(12), s.Padding(12, 14), s.FontSize(13), s.LineHeight(1.6), s.Focused(s.BorderColor(t.Stroke.Color)))
		field.Focus()
		var start, initial, limit float32
		ui.Box().Style(s.Position(s.Absolute), s.Right(0), s.Bottom(0), s.Width(15), s.Height(15), s.Cursor(s.CursorResizeNS)).
			Draw(func(p *ui.Painter, b ui.Rect) {
				for _, d := range []float32{5, 8} {
					p.Line(b.X+13-d, b.Y+13, b.X+13, b.Y+13-d, 1, t.Muted.Alpha(.5))
				}
			}).OnPointer(func(e ui.PointerEvent) {
			if e.Button != 0 {
				return
			}
			switch e.Kind {
			case ui.PointerPress:
				start, initial = e.Window.Y, area.Bounds().H
				limit = (a.ctx.Size().Peek().Height-48)*.9 - panel.Bounds().H + initial
			case ui.PointerMove:
				height.Set(max(200, min(limit, initial+e.Window.Y-start)))
			}
		})
	})
}
