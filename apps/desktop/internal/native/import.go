package native

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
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
	panel.Style(s.Width(560), s.Gap(12))
	w := func(key string) string { return a.t("library.import." + kind + "." + key) }
	if kind == "web" {
		w = func(key string) string { return a.t("library.import.article." + key) }
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(w("title")).Style(s.Font(t.Serif), s.FontSize(21), s.FontWeight(s.Semibold))
		ui.Spacer()
		a.iconButton("close", w("close"), a.close)
	})
	switch kind {
	case "web":
		a.webImport(w)
	case "text":
		a.textImport(w, panel)
	default:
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

func (a *App) webImport(w func(string) string) {
	ctx := ui.Current()
	input, failed := ui.NewSignal(""), ui.NewSignal("")
	busy := ui.NewSignal(false)
	var cancel context.CancelFunc
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	run := func(interactive bool) {
		if busy.Peek() {
			return
		}
		address := strings.TrimSpace(input.Peek())
		u, err := url.Parse(address)
		if err != nil || u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http" {
			failed.Set(w("invalidUrl"))
			return
		}
		busy.Set(true)
		failed.Set("")
		job, stop := context.WithCancel(context.Background())
		cancel = stop
		go func() {
			result, err := a.opts.Invoke(job, "article:import-url", map[string]any{"url": address, "requestId": store.RandomID("import"), "interactive": interactive})
			ctx.Post(func() {
				if job.Err() != nil {
					return
				}
				stop()
				busy.Set(false)
				if err != nil {
					failed.Set(w("requestFailed"))
					return
				}
				out, _ := result.(map[string]any)
				if out["status"] == "canceled" {
					return
				}
				a.close()
				a.refresh()
				if out["status"] == "duplicate" {
					a.notice.Set(w("duplicate"))
				} else {
					a.notice.Set(w("imported"))
					a.importSound(1)
				}
			})
		}()
	}
	submit := func() { run(false) }
	a.hint(w("idleHeader"))
	ui.Column().Style(s.Padding(20, 26), s.Background(a.theme.Well.Color), s.Radius(12), s.Gap(12)).Children(func() {
		ui.Text(w("urlLabel")).Style(s.FontSize(13))
		field := a.input(input, w("urlLabel"), w("placeholder"), submit)
		field.Focus()
		ui.Dynamic(func() {
			if busy.Get() {
				ui.Button(w("cancel")).Style(a.flat(), s.AlignSelf(s.Center)).OnClick(func() { cancel(); busy.Set(false) })
			} else {
				ui.Button(w("parse")).Style(a.primary(), s.Radius(20), s.AlignSelf(s.Center)).OnClick(submit)
			}
		})
	})
	a.hint(w("idleFooter"))
	ui.Show(func() bool { return failed.Get() != "" }, func() {
		ui.Text(failed.Get).Style(s.TextColor(a.theme.Danger.Color))
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Button(w("openInBrowser")).Style(a.raised()).OnClick(func() { run(true) })
			ui.Button(w("pasteText")).Style(a.flat()).OnClick(func() {
				a.files = nil
				a.textSource = strings.TrimSpace(input.Peek())
				a.dialog.Set("import-text")
			})
		})
	})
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
	ui.Show(func() bool { return failed.Get() != "" }, func() { ui.Text(failed.Get).Style(s.TextColor(t.Danger.Color)) })
	ui.Dynamic(func() {
		if rows := drafts.Get(); len(rows) > 0 {
			a.hint(w("confirmHint"))
			ui.ScrollView().Style(s.MaxHeight(400), s.Gap(12)).Children(func() {
				for _, row := range rows {
					if row.item.FileName != "" {
						a.hint(row.item.FileName)
					}
					ui.Text(w("titleLabel"))
					a.input(row.title, w("titleLabel"), w("titlePlaceholder"), commit)
					ui.Text(w("authorLabel"))
					a.input(row.by, w("authorLabel"), w("authorPlaceholder"), commit)
				}
			})
			ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Button(w("back")).Style(a.flat()).OnClick(func() { drafts.Set(nil) })
				ui.Button(w("import")).Style(a.primary()).Disabled(func() bool {
					for _, row := range rows {
						if strings.TrimSpace(row.title.Get()) == "" {
							return true
						}
					}
					return false
				}).OnClick(commit)
			})
			return
		}
		a.hint(w("hint"))
		a.hint(a.t("library.import.localOnlyNotice"))
		ui.Row().Style(s.Width(240), s.Padding(3), s.Radius(10), s.Background(t.Well.Color)).Children(func() {
			for _, key := range []string{"modePaste", "modeUpload"} {
				ui.Button(w(key)).Style(a.tab(func() bool { return upload.Get() == (key == "modeUpload") }), s.Grow(1), s.Basis(0)).OnClick(func() { upload.Set(key == "modeUpload") })
			}
		})
		ui.Dynamic(func() {
			if upload.Get() {
				ui.Button("").Label(w("dropTitle")).Style(a.raised(), s.Height(224), s.Background(t.Field.Color)).OnClick(func() {
					if picked := a.chooseFiles("text"); len(picked) > 0 {
						files.Set(picked)
					}
				}).Children(func() {
					ui.Column().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						a.icon("upload", 32)
						ui.Text(func() string {
							if n := len(files.Get()); n > 0 {
								return a.t("library.import.text.filesSelected", "count", n)
							}
							return w("dropTitle")
						})
						a.hint(w("dropHint"))
					})
				})
				return
			}
			if a.textSource != "" {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.FontSize(12), s.TextColor(t.Muted.Color)).Children(func() {
					a.icon("web", 15)
					ui.Text(w("sourceUrlLabel"))
					ui.Text(a.textSource).Tooltip(a.textSource).Style(s.Grow(1), s.MaxLines(1))
				})
			}
			field := ui.TextAreaBase(content).Placeholder(w("pastePlaceholder")).Lines(8, 10)
			field.Label(w("pasteLabel")).Style(a.field(), s.Height(200), s.LineHeight(1.55))
			field.Focus()
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Checkbox(md, w("asMarkdown")).Style(s.TextColor(t.Muted.Color))
			})
		})
		a.submitRow(w("next"), func() bool {
			if upload.Get() {
				return len(files.Get()) == 0
			}
			return strings.TrimSpace(content.Get()) == ""
		}, prepare)
	})
}
