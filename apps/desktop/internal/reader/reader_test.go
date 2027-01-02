package reader

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/assistant"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/pdfium"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func openReader(t *testing.T, opts Options) (*View, *ui.Tester) {
	t.Helper()
	if opts.SaveProgress == nil {
		opts.SaveProgress = func(map[string]any) error { return nil }
	}
	r := &Resources{Papers: []paperColor{{}}, LineHeight: 1.74}
	r.Labels = map[string]labels{"en": {Previous: "Previous highlight", Next: "Next highlight"}}
	r.Defaults.FontSize, r.Defaults.ContentWidth = 20, 760
	v, err := New(r, opts)
	if err != nil {
		t.Fatal(err)
	}
	window := ui.NewTester(v.Show, 1180, 820)
	t.Cleanup(window.Close)
	window.Advance(100 * time.Millisecond)
	return v, window
}

func caret(v *View, paragraph, index int) ui.Point {
	p := v.paper
	bounds := p.elements[paragraph].Bounds()
	line := p.layout(&p.doc.paragraphs[paragraph], bounds.W)
	x, y, h := line.Caret(index)
	return ui.Point{X: bounds.X + x, Y: bounds.Y + y + h/2}
}

func TestReviewOnlyChangesAcceptedPassages(t *testing.T) {
	draft := "🌂 天气  很冷。\n\n雾还在。"
	changes, problem := draftChanges(draft, []reviewItem{
		{"kind": "insert", "insertAfterText": "天气很冷", "content": "车已停。"},
		{"kind": "delete", "targetText": "雾还在。"},
		{"kind": "replace", "targetText": "天气很冷", "replacementText": "天气转凉"},
	}, -1)
	if problem != "" || len(changes) != 3 {
		t.Fatalf("unable to review unambiguous text: %s", problem)
	}
	changes[0].decision, changes[1].decision, changes[2].decision = "accepted", "accepted", "ignored"
	preview := draftPreview{draft: draft, changes: changes}
	if got := preview.result(); got != "🌂 天气转凉。\n车已停。\n\n雾还在。" {
		t.Fatalf("unexpected draft %q", got)
	}
	if _, problem := draftChanges("雾还在。雾还在。", []reviewItem{{"kind": "delete", "targetText": "雾还在。"}}, -1); problem == "" {
		t.Fatal("a repeated quote must not pick a deletion target for the reader")
	}
}

func TestMarkdownKeepsNestedAndDetachedReplies(t *testing.T) {
	comments := []store.CommentRecord{
		{ID: "root", Content: "This is the river."},
		{ID: "elsewhere", Content: "Another thought."},
		{ID: "reply", ReplyTo: "root", Content: "Which bank?"},
		{ID: "nested", ReplyTo: "reply", Content: "  右岸 🦉  "},
		{ID: "detached", ReplyTo: "old", Content: "Still here."},
	}
	annotation := store.AnnotationRecord{Comments: comments}
	v := View{opts: Options{Article: &store.ArticleRecord{Title: "River"}}, marks: ui.NewSignalFunc([]mark{{record: annotation}}, nil)}
	export := v.markdown()
	for _, i := range []int{0, 2, 3, 1, 4} {
		_, rest, found := strings.Cut(export, comments[i].Content)
		if !found {
			t.Fatalf("missing or misplaced reply %q in export %q", comments[i].Content, v.markdown())
		}
		export = rest
	}
}

func TestThoughtAfterReverseSelectionAndRetry(t *testing.T) {
	ctx := t.Context()
	st, err := store.Open(ctx, ":memory:", t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	article := importer.BuildTextArticle("Test", "", "plain", "📚 Foo A  & B\nNew\n\nA & B ends.\n\nA & B", nil)
	if _, err := st.UpsertArticle(ctx, article); err != nil {
		t.Fatal(err)
	}
	settings, err := st.ReadSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	user, err := st.ReadUser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	unavailable := true
	v, window := openReader(t, Options{Article: &article, User: user, Settings: settings, SaveAnnotation: func(rec store.AnnotationRecord) error {
		if unavailable {
			return errors.New("disk full")
		}
		_, err := st.SaveAnnotation(ctx, article.ID, rec)
		return err
	}})
	window.Resize(1000, 700)
	window.Frame()
	window.Drag(caret(v, 2, 5), caret(v, 1, 5))
	window.Frame()
	// Move the end handle past the start, across the second occurrence.
	window.Drag(caret(v, 2, 5), caret(v, 0, 6))
	window.Key(ui.Cmd, ui.KeyC)
	if got := window.Clipboard(); got != "A  & BNewA & B" {
		t.Fatalf("copied the wrong occurrence after adjusting selection: %q", got)
	}
	window.Key(0, ui.KeyA)
	window.Type("  ")
	window.Compose("xiang", 5)
	window.Key(0, ui.KeyEnter)
	window.Type("想法 📚  ")
	window.Key(0, ui.KeyEnter)
	unavailable = false
	window.Key(0, ui.KeyEnter)
	reopened, err := st.GetArticle(ctx, article.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.Annotations) != 1 {
		t.Fatalf("expected one saved annotation after retry, got %d", len(reopened.Annotations))
	}
	rec := reopened.Annotations[0]
	if len(rec.Comments) != 1 || rec.Comments[0].Content != "  想法 📚  " {
		t.Fatalf("draft changed: %+v", rec.Comments)
	}
	// createTextAnchor on the Electron reader's textContent, including
	// the surrogate pair, collapsed spaces and the second occurrence.
	want := Anchor{Start: 7, End: 21, Exact: "A  & BNewA & B", Prefix: "📚 Foo ", Suffix: " ends.A & B", QuoteHash: "1i4asux"}
	var got Anchor
	if err := json.Unmarshal(rec.Anchor, &got); err != nil || got != want {
		t.Fatalf("expected %+v, got %s", want, rec.Anchor)
	}
}

func TestWebQuoteKeepsTheSecondOccurrenceAndUnrenderedSpaces(t *testing.T) {
	article := store.ArticleRecord{SourceType: "web", ContentHTML: "<p>📚 A  &amp; B</p>\n<p><strong>A</strong>  &amp; <i>B</i> again</p>"}
	var saved store.AnnotationRecord
	v, w := openReader(t, Options{Article: &article, Settings: store.DefaultSettings(), SaveAnnotation: func(rec store.AnnotationRecord) error {
		saved = rec
		return nil
	}})
	w.Drag(caret(v, 1, 0), caret(v, 1, 5))
	w.Key(0, ui.KeyA)
	w.Type("This time")
	w.Key(0, ui.KeyEnter)
	var a Anchor
	if err := json.Unmarshal(saved.Anchor, &a); err != nil || a.Start != 10 || a.End != 16 || a.Prefix != "📚 A  & B\n" || a.Exact != "A  & B" || a.Suffix != " again" {
		t.Fatalf("saved the wrong quote in a formatted paragraph: %s", saved.Anchor)
	}
}

func TestWebTableHandleStopsInTheChosenCell(t *testing.T) {
	article := store.ArticleRecord{SourceType: "web", ContentHTML: "<table><tr><td>River</td><td>13:05</td><td></td></tr>\n<tr><td>Hill</td><td>14:12</td><td>Platform</td></tr></table>"}
	v, w := openReader(t, Options{Article: &article, Settings: store.DefaultSettings()})
	w.Drag(caret(v, 0, 0), caret(v, 5, 5))
	w.Frame()
	w.Drag(caret(v, 5, 5), caret(v, 4, 3))
	w.Key(ui.Cmd, ui.KeyC)
	if got := w.Clipboard(); got != "River13:05\nHill14:" {
		t.Fatalf("copied the wrong table cells after moving the end handle: %q", got)
	}
}

func TestSelectionAcrossMergedCellsPreservesReadingOrder(t *testing.T) {
	article := store.ArticleRecord{SourceType: "web", ContentHTML: "<table><tr><th rowspan='2'>Harbour</th><th colspan='2'>Departure</th></tr>\n<tr><td>Early</td><td>Late</td></tr><tr><td>Quay</td><td>13:20</td><td>18:30</td></tr></table>"}
	v, w := openReader(t, Options{Article: &article, Settings: store.DefaultSettings()})
	w.Drag(caret(v, 0, 0), caret(v, 6, 3))
	w.Frame()
	w.Drag(caret(v, 6, 3), caret(v, 3, 3))
	w.Key(ui.Cmd, ui.KeyC)
	if got := w.Clipboard(); got != "HarbourDeparture\nEarlyLat" {
		t.Fatalf("copied %q instead of the selected part of the schedule", got)
	}
}

func TestIncompatibleReaderFallsBack(t *testing.T) {
	a := importer.BuildTextArticle("Test", "", "plain", "Text", nil)
	a.Annotations = []store.AnnotationRecord{{Anchor: json.RawMessage(`{"start":0,"end":4,"exact":"Lost"}`)}}
	mathArticle := store.ArticleRecord{Title: "Formula", SourceType: "web", ContentHTML: "<p>A <math><msqrt><mi>x</mi></msqrt></math> term</p>"}
	nestedTable := store.ArticleRecord{Title: "Nested", SourceType: "web", ContentHTML: "<table><tr><td><table><tr><td>Inner</td></tr></table></td></tr></table>"}
	for _, article := range []*store.ArticleRecord{&a, &mathArticle, &nestedTable} {
		if _, err := New(&Resources{}, Options{Article: article}); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("would open %q without its original formatting or highlights", article.Title)
		}
	}
}

func TestWebArticleHandlesRemoteImagesCommonTagsAndTableBlocks(t *testing.T) {
	article := store.ArticleRecord{
		Title:        "Rich Web Post",
		URL:          "https://example.com/posts/rich",
		CanonicalURL: "https://example.com/posts/rich",
		SourceType:   "web",
		ContentHTML: `<article>
<p>Before <ruby>漢字<rt>かんじ</rt></ruby> and <u>underlined</u>.</p>
<picture><source srcset="/hero.webp"><img src="/hero.svg" alt="Hero diagram" width="120" height="60"></picture>
<img src="https://cdn.example.com/missing.png" alt="Offline caption">
<svg viewBox="0 0 24 12" width="24" height="12" aria-label="Inline vector"><rect width="24" height="12" fill="#222"/></svg>
<details><summary>More details</summary><p>Hidden note.</p></details>
<blockquote><table><caption>Schedule</caption><colgroup><col></colgroup><tr><th>Route</th><th>Notes</th></tr><tr><td><p>North</p><ul><li>Express</li></ul></td><td><img src="/badge.png" alt="">On time</td></tr></table></blockquote>
<p>After everything.</p>
</article>`,
	}
	const svgPayload = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 60" width="120" height="60"><rect width="120" height="60" fill="#336699"/></svg>`
	var mu sync.Mutex
	fetched := map[string]int{}
	v, w := openReader(t, Options{
		Article:  &article,
		Settings: store.DefaultSettings(),
		FetchImage: func(_ context.Context, rawURL, referer string) ([]byte, string) {
			if referer != "https://example.com/posts/rich" {
				t.Errorf("unexpected referer %q", referer)
			}
			mu.Lock()
			fetched[rawURL]++
			mu.Unlock()
			if rawURL == "https://example.com/hero.svg" {
				return []byte(svgPayload), "image/svg+xml"
			}
			return nil, ""
		},
	})
	// Wait for background image fetches to settle into the view.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		w.Frame()
		st1 := v.remoteImages["https://example.com/hero.svg"]
		st2 := v.remoteImages["https://cdn.example.com/missing.png"]
		if st1 != nil && st1.Peek().done && st2 != nil && st2.Peek().done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.Frame()
	if st := v.remoteImages["https://example.com/hero.svg"]; st == nil || st.Peek().img == nil {
		t.Fatalf("expected remote hero SVG to decode and load, got %+v", st)
	}
	if st := v.remoteImages["https://cdn.example.com/missing.png"]; st == nil || !st.Peek().done || st.Peek().img != nil {
		t.Fatalf("expected missing remote image to settle as failed, got %+v", st)
	}
	mu.Lock()
	heroFetches := fetched["https://example.com/hero.svg"]
	mu.Unlock()
	if heroFetches != 1 {
		t.Fatalf("expected remote image to be fetched once, got %d", heroFetches)
	}
	// Verify selecting and copying text after remote/failed images and inline SVG keeps exact text.
	matches := v.doc.find("After everything.")
	if len(matches) != 1 || v.doc.slice(matches[0].Start, matches[0].End) != "After everything." {
		t.Fatalf("expected exact trailing text match, got %+v", matches)
	}
	lastIdx := len(v.paper.doc.paragraphs) - 1
	w.Drag(caret(v, lastIdx, 0), caret(v, lastIdx, len("After everything.")))
	w.Key(ui.Cmd, ui.KeyC)
	if got := w.Clipboard(); got != "After everything." {
		t.Fatalf("copied %q after remote images and table blocks", got)
	}
}

func TestReadingProgressOnCloseAndReopen(t *testing.T) {
	article := importer.BuildTextArticle("Short", "", "plain", "Fits on one screen.", nil)
	opts := Options{Article: &article, SaveProgress: func(progress map[string]any) error {
		article.ReadingProgress, _ = json.Marshal(progress)
		return nil
	}}
	_, short := openReader(t, opts)
	short.Close()
	var saved struct{ Progress float64 }
	if err := json.Unmarshal(article.ReadingProgress, &saved); err != nil || saved.Progress != 1 {
		t.Fatalf("one-screen article was not marked as read: %s", article.ReadingProgress)
	}
	article = importer.BuildTextArticle("Long", "", "plain", strings.Repeat("Another paragraph.\n\n", 60), nil)
	view, window := openReader(t, opts)
	window.Key(0, ui.KeyPageDown)
	position := view.scroll.Y()
	window.Close()
	reopened, _ := openReader(t, opts)
	if position == 0 || math.Abs(float64(reopened.scroll.Y()-position)) > .5 {
		t.Fatalf("last reading position changed from %g to %g", position, reopened.scroll.Y())
	}
	article = importer.BuildTextArticle("Wrapped", "", "markdown", strings.Repeat("A **long** passage "+strings.Repeat("by the water ", 20)+"\n\n", 16), nil)
	article.ReadingProgress = json.RawMessage(`{"kind":"scroll","progress":1}`)
	end, _ := openReader(t, opts)
	if end.scroll.MaxY() <= 0 || end.progress() < .999 {
		t.Fatalf("reopening a finished article moved back to %.1f%%", 100*end.progress())
	}
}

func TestBodySearchKeepsOriginalQuoteAcrossCollapsedSpacesAndCaseChanges(t *testing.T) {
	article := importer.BuildTextArticle("Search", "", "plain", "🌱 İSTANBUL   Στο λιμάνι.\n\nİstanbul waits.", nil)
	doc, err := parseDocument(&article)
	if err != nil {
		t.Fatal(err)
	}
	matches := doc.find("i\u0307stanbul σΤΟ")
	if len(matches) != 1 || doc.slice(matches[0].Start, matches[0].End) != "İSTANBUL   Στο" {
		t.Fatalf("search highlighted the wrong text: %+v", matches)
	}
}

func TestNavigateToTheOnlyHighlightFromEitherEnd(t *testing.T) {
	padding := strings.Repeat("Another paragraph.\n\n", 30)
	article := importer.BuildTextArticle("Long", "", "plain", padding+"The bridge.\n\n"+padding, nil)
	doc, err := parseDocument(&article)
	if err != nil {
		t.Fatal(err)
	}
	match := doc.find("The bridge")[0]
	anchor, _ := doc.anchor(match.Start, match.End)
	raw, _ := json.Marshal(anchor)
	article.Annotations = []store.AnnotationRecord{{ID: "bridge", Anchor: raw}}
	for _, end := range []struct{ position, direction string }{
		{`{"kind":"scroll","progress":0}`, "Next highlight"},
		{`{"kind":"scroll","progress":1}`, "Previous highlight"},
	} {
		article.ReadingProgress = json.RawMessage(end.position)
		v, w := openReader(t, Options{Article: &article})
		if err := w.Click(end.direction); err != nil {
			t.Fatal(err)
		}
		w.Advance(time.Second)
		first, _ := v.paper.bounds(anchor)
		if first.Intersect(v.viewport.Bounds()).Empty() {
			t.Fatalf("%s left the only highlight off screen", end.direction)
		}
	}
}

func TestSearchAndCopyAcrossSoftWraps(t *testing.T) {
	text := strings.Repeat("桥边的花开了。The old bridge was quiet.  ", 6) + "📚"
	a := importer.BuildTextArticle("Book", "", "plain", text, nil)
	v, window := openReader(t, Options{Article: &a, Settings: store.DefaultSettings(),
		Preferences: Preferences{FontSize: 28, ContentWidth: 600}})
	window.Key(ui.Cmd, ui.KeyF)
	window.Type(text)
	window.Advance(time.Second)
	if !slices.Contains(window.Texts(), "1/1") {
		t.Fatal("a phrase spanning multiple lines could not be found")
	}
	window.Key(0, ui.KeyEscape)
	window.ClickAt(caret(v, 0, 1))
	window.Key(ui.Cmd, ui.KeyA)
	window.Key(ui.Cmd, ui.KeyC)
	if got := window.Clipboard(); got != text {
		t.Fatalf("reflow changed the copied text: %q", got)
	}
}

func TestEbookKeepsTheSecondOccurrenceAfterReflowAndReopen(t *testing.T) {
	chapters, _ := json.Marshal([]importer.EbookChapter{
		{ID: "ch1", Title: "One", HTML: "<p>📚 A<em>B</em></p><p>Again.</p>"},
		{ID: "ch2", Title: "Two", HTML: "<p>雨停了。</p><p>Again.</p>"},
	})
	article := store.ArticleRecord{SourceType: "ebook", Ebook: &store.EbookFull{Chapters: chapters}}
	opts := Options{Article: &article, Settings: store.DefaultSettings(), SaveAnnotation: func(record store.AnnotationRecord) error {
		article.Annotations = append(article.Annotations, record)
		return nil
	}, SaveProgress: func(progress map[string]any) error {
		article.ReadingProgress, _ = json.Marshal(progress)
		return nil
	}}
	v, window := openReader(t, opts)
	window.Key(0, ui.KeyRight)
	window.Resize(995, 680)
	window.Frame()
	window.Drag(caret(v, 1, 0), caret(v, 1, 6))
	window.Key(0, ui.KeyA)
	window.Type("After the rain")
	window.Key(0, ui.KeyEnter)
	window.Close()
	if len(article.Annotations) != 1 {
		t.Fatalf("lost the note after changing chapter: %+v", article.Annotations)
	}
	var a Anchor
	if err := json.Unmarshal(article.Annotations[0].Anchor, &a); err != nil {
		t.Fatal(err)
	}
	if a.BookAnchor == nil || a.ChapterID != "ch2" || a.ParagraphID != "ch2-paragraph-2" || a.Start != 21 || a.End != 27 || a.TextStartInParagraph != 0 || a.TextEndInParagraph != 6 || a.Exact != "Again." {
		t.Fatalf("selected a different occurrence: %s", article.Annotations[0].Anchor)
	}
	_, reopened := openReader(t, opts)
	if _, ok := reopened.Find("After the rain"); !ok {
		t.Fatalf("did not restore page with saved note: %s", article.ReadingProgress)
	}
}

func TestEbookFootnoteReturnsToItsInlineReference(t *testing.T) {
	chapters, _ := json.Marshal([]importer.EbookChapter{{ID: "one", Href: "one.xhtml",
		HTML: "<p>Water<sup><a href='#end' id='ref'>[1]</a></sup> " + strings.Repeat("The tide came in. ", 180) + "</p><p id='end'><a href='#ref'>Return</a></p>",
	}})
	v, w := openReader(t, Options{
		Article:  &store.ArticleRecord{SourceType: "ebook", Ebook: &store.EbookFull{Chapters: chapters}},
		Settings: store.DefaultSettings(),
	})
	w.ClickAt(caret(v, 0, 6))
	w.Frame()
	back, ok := w.Find("Return")
	if !ok {
		t.Fatal("footnote did not open")
	}
	w.ClickAt(ui.Point{X: back.X + 6, Y: back.Y + back.H/2})
	w.Frame()
	if !slices.ContainsFunc(w.Texts(), func(text string) bool { return strings.HasPrefix(text, "Water[1]") }) {
		t.Fatal("footnote returned to the wrong page")
	}
}

func TestEbookSelectionAcrossColumnsFollowsReadingOrder(t *testing.T) {
	chapters, _ := json.Marshal([]importer.EbookChapter{{
		ID: "one", HTML: strings.Repeat("<p>Before</p>", 10) + "<p>River</p><p>Lake</p>",
	}})
	var saved store.AnnotationRecord
	v, window := openReader(t, Options{
		Article:        &store.ArticleRecord{SourceType: "ebook", Ebook: &store.EbookFull{Chapters: chapters}},
		Settings:       store.DefaultSettings(),
		SaveAnnotation: func(record store.AnnotationRecord) error { saved = record; return nil },
	})
	window.Resize(1920, 820)
	window.Frame()
	left, ok := window.Find("River")
	right, found := window.Find("Lake")
	if !ok || !found || left.X >= right.X {
		t.Fatal("the next column was not visible beside the first")
	}
	window.Drag(caret(v, 11, 4), caret(v, 10, 0))
	window.Key(0, ui.KeyA)
	window.Type("Across two columns")
	window.Key(0, ui.KeyEnter)
	var quote Anchor
	if json.Unmarshal(saved.Anchor, &quote) != nil || quote.Exact != "River\n\nLake" {
		t.Fatalf("selected the wrong passage across the gutter: %s", saved.Anchor)
	}
}

func TestPDFKeepsSelectedPageAndJoinedWordsAcrossFontChanges(t *testing.T) {
	wasm, err := os.ReadFile("../../node_modules/@embedpdf/pdfium/dist/pdfium.wasm")
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("install the desktop dependencies for PDFium")
	}
	if err != nil {
		t.Fatal(err)
	}
	const path = "../testdata/river.pdf"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	file, err := pdfium.Open(t.Context(), wasm, raw)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var saved store.AnnotationRecord
	v, err := New(&Resources{Papers: []paperColor{{}}}, Options{
		Article: &store.ArticleRecord{SourceType: "pdf"}, Settings: store.DefaultSettings(),
		SaveProgress:   func(map[string]any) error { return nil },
		SaveAnnotation: func(rec store.AnnotationRecord) error { saved = rec; return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	v.doc.pdf.View, v.doc.pdf.file = v, file
	w := ui.NewTester(v.showReader, 1180, 820)
	defer w.Close()
	w.Advance(100 * time.Millisecond)
	w.Key(0, ui.KeyPageDown)
	w.Advance(time.Second)
	// Both pages say "river road"; only "road" is bold.
	w.Drag(ui.Point{X: 112, Y: 390}, ui.Point{X: 204, Y: 390})
	w.Key(0, ui.KeyA)
	w.Type("Second page")
	w.Key(0, ui.KeyEnter)
	var quote Anchor
	if err := json.Unmarshal(saved.Anchor, &quote); err != nil {
		t.Fatalf("note was not saved: %v", err)
	}
	if quote.PDFAnchor == nil || quote.PageIndex != 1 || quote.Exact != "river road" || quote.Start != 0 || quote.End != 10 || len(quote.Rects) != 1 || len(saved.Comments) != 1 || saved.Comments[0].Content != "Second page" {
		t.Fatalf("saved the wrong quote or split the line: %s", saved.Anchor)
	}
}

func TestImageCachesReuseBitmapsAndEnforceBounds(t *testing.T) {
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	rawPNG := pngBuf.Bytes()

	r := &Resources{
		Files: fstest.MapFS{"media/avatar.png": &fstest.MapFile{Data: rawPNG}},
		Media: map[string]string{"avatar": "media/avatar.png"},
	}
	first := r.MediaImage("avatar")
	second := r.MediaImage("avatar")
	if first == nil || first != second {
		t.Fatalf("expected MediaImage to return cached bitmap pointer, got %p vs %p", first, second)
	}

	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(rawPNG)
	d1 := DataImage(dataURI)
	d2 := DataImage(dataURI)
	if d1 == nil || d1 != d2 {
		t.Fatalf("expected DataImage to return cached image, got %v vs %v", d1, d2)
	}
	s1 := DataImageScaled(dataURI, 8)
	s2 := DataImageScaled(dataURI, 8)
	if s1 == nil || s1 != s2 {
		t.Fatalf("expected DataImageScaled to return cached bitmap, got %v vs %v", s1, s2)
	}
	if bmp, ok := s1.(*ui.Bitmap); !ok {
		t.Fatalf("expected *ui.Bitmap from DataImageScaled, got %T", s1)
	} else if w, h := bmp.Size(); w != 8 || h != 8 {
		t.Fatalf("expected scaled bitmap 8x8, got %dx%d", w, h)
	}

	cache := newLRU[string, int](2, 0)
	cache.put("a", 1, 10)
	cache.put("b", 2, 10)
	if _, ok := cache.get("a"); !ok {
		t.Fatal("expected a in cache")
	}
	cache.put("c", 3, 10)
	if _, ok := cache.get("b"); ok {
		t.Fatal("expected least-recently-used key b to be evicted")
	}
	if _, ok := cache.get("a"); !ok {
		t.Fatal("expected recently-used key a to remain")
	}
}

func TestPDFTintMatchesReferenceFilter(t *testing.T) {
	refEye := func(r, g, b byte) (byte, byte, byte) {
		fr, fg, fb := 224.4-.76*float64(r), 224.4-.76*float64(g), 224.4-.76*float64(b)
		middle := 2 * (.213*fr + .715*fg + .072*fb)
		filt := func(x float64) byte { return byte(min(255, max(0, math.Round(.874*(middle-x)+10.2)))) }
		return filt(fr), filt(fg), filt(fb)
	}
	var samples []byte
	for r := 0; r <= 255; r += 17 {
		for g := 0; g <= 255; g += 17 {
			for b := 0; b <= 255; b += 17 {
				samples = append(samples, byte(r), byte(g), byte(b), 255)
			}
		}
	}
	sepia := slices.Clone(samples)
	paper := s.Hex("#f5ecd9")
	pdfBitmap{paper: paper, eye: false}.tint(sepia)
	for i := 0; i+3 < len(samples); i += 4 {
		wantR := uint8((uint32(samples[i])*uint32(paper.R) + 127) / 255)
		wantG := uint8((uint32(samples[i+1])*uint32(paper.G) + 127) / 255)
		wantB := uint8((uint32(samples[i+2])*uint32(paper.B) + 127) / 255)
		if sepia[i] != wantR || sepia[i+1] != wantG || sepia[i+2] != wantB || sepia[i+3] != 255 {
			t.Fatalf("sepia mismatch at %d: got (%d,%d,%d,%d) want (%d,%d,%d,255)", i, sepia[i], sepia[i+1], sepia[i+2], sepia[i+3], wantR, wantG, wantB)
		}
	}
	eye := slices.Clone(samples)
	pdfBitmap{paper: paper, eye: true}.tint(eye)
	for i := 0; i+3 < len(samples); i += 4 {
		wr, wg, wb := refEye(samples[i], samples[i+1], samples[i+2])
		diff := func(a, b byte) int {
			d := int(a) - int(b)
			if d < 0 {
				return -d
			}
			return d
		}
		if diff(eye[i], wr) > 1 || diff(eye[i+1], wg) > 1 || diff(eye[i+2], wb) > 1 || eye[i+3] != 255 {
			t.Fatalf("eye-care mismatch for (%d,%d,%d): got (%d,%d,%d) want (%d,%d,%d)",
				samples[i], samples[i+1], samples[i+2], eye[i], eye[i+1], eye[i+2], wr, wg, wb)
		}
	}
}

func TestViewportCullingPreservesVisibleHighlightsAndBadges(t *testing.T) {
	var sb strings.Builder
	for i := range 80 {
		fmt.Fprintf(&sb, "<p>Paragraph %d carries a steady passage across the page so scrolling separates top and bottom sections.</p>\n", i)
	}
	article := store.ArticleRecord{ID: "cull-1", SourceType: "web", ContentHTML: sb.String()}
	doc, err := parseDocument(&article)
	if err != nil {
		t.Fatal(err)
	}
	topAnchor, _ := doc.anchor(doc.paragraphs[0].offsets[0], doc.paragraphs[0].offsets[18])
	spanAnchor, _ := doc.anchor(doc.paragraphs[1].offsets[0], doc.paragraphs[45].offsets[18])
	bottomAnchor, _ := doc.anchor(doc.paragraphs[70].offsets[0], doc.paragraphs[70].offsets[18])
	for _, entry := range []struct {
		id string
		a  Anchor
	}{
		{"top", topAnchor},
		{"span", spanAnchor},
		{"bottom", bottomAnchor},
	} {
		raw, _ := json.Marshal(entry.a)
		article.Annotations = append(article.Annotations, store.AnnotationRecord{ID: entry.id, Anchor: raw})
	}
	v, w := openReader(t, Options{Article: &article, Settings: store.DefaultSettings()})
	w.Frame()

	collect := func() (map[string]int, map[string]bool) {
		lines := map[string]int{}
		badges := map[string]bool{}
		minY, maxY := v.visibleYRange(120)
		v.eachMarkInRange(minY, maxY, func(m mark, _ ui.Rect) {
			lines[m.record.ID]++
		}, func(b footnote) {
			for _, e := range b.entries {
				badges[e.id] = true
			}
		})
		return lines, badges
	}

	lines, badges := collect()
	if lines["top"] == 0 || !badges["top"] {
		t.Fatalf("expected top mark line and badge visible, got lines=%v badges=%v", lines, badges)
	}
	if lines["span"] == 0 {
		t.Fatalf("expected visible portion of multi-paragraph span to draw underlines")
	}
	if badges["span"] {
		t.Fatalf("footnote badge for multi-paragraph highlight must not be misplaced onto an intermediate paragraph")
	}
	if lines["bottom"] != 0 || badges["bottom"] {
		t.Fatalf("expected offscreen bottom mark to be culled, got lines=%v badges=%v", lines, badges)
	}

	v.scrollToQuote(bottomAnchor, 120)
	w.Advance(time.Second)
	lines, badges = collect()
	if lines["bottom"] == 0 || !badges["bottom"] {
		t.Fatalf("expected bottom mark visible after scrolling, got lines=%v badges=%v", lines, badges)
	}
	if lines["top"] != 0 || badges["top"] {
		t.Fatalf("expected offscreen top mark culled after scrolling, got lines=%v badges=%v", lines, badges)
	}
}

func TestLazyEbookPaginationNavigatesChaptersAndRestoresProgress(t *testing.T) {
	chapters := make([]importer.EbookChapter, 6)
	for i := range chapters {
		chapters[i] = importer.EbookChapter{
			ID:    fmt.Sprintf("ch-%d", i),
			Title: fmt.Sprintf("Chapter %d", i+1),
			Href:  fmt.Sprintf("ch%d.xhtml", i),
			HTML:  fmt.Sprintf("<p>MarkerChapter%d start.</p>%s<p>MarkerChapter%d end.</p>", i, strings.Repeat("<p>Filler line for pagination across chapters.</p>", 4), i),
		}
	}
	rawCh, _ := json.Marshal(chapters)
	article := store.ArticleRecord{
		ID:         "lazy-epub",
		SourceType: "ebook",
		Ebook:      &store.EbookFull{Chapters: rawCh, Metadata: json.RawMessage(`{"format":"epub"}`)},
	}
	opts := Options{
		Article:  &article,
		Settings: store.DefaultSettings(),
		SaveProgress: func(progress map[string]any) error {
			article.ReadingProgress, _ = json.Marshal(progress)
			return nil
		},
	}
	v, w := openReader(t, opts)
	if got := v.book.cache.len(); got != 1 {
		t.Fatalf("expected only 1 chapter paginated on open, got %d", got)
	}
	if v.book.chapter.Peek() != 0 {
		t.Fatalf("expected initial chapter 0, got %d", v.book.chapter.Peek())
	}
	w.Key(0, ui.KeyEnd)
	w.Frame()
	if v.book.chapter.Peek() != 5 {
		t.Fatalf("expected KeyEnd to jump to final chapter 5, got %d", v.book.chapter.Peek())
	}
	if _, ok := w.Find("MarkerChapter5 end."); !ok {
		t.Fatalf("final chapter text not visible after KeyEnd")
	}
	w.Key(0, ui.KeyLeft)
	w.Frame()
	if v.book.chapter.Peek() != 4 {
		t.Fatalf("expected stepping backward from start of chapter 5 to land in chapter 4, got %d", v.book.chapter.Peek())
	}
	w.Key(0, ui.KeyHome)
	w.Frame()
	if v.book.chapter.Peek() != 0 {
		t.Fatalf("expected KeyHome to return to chapter 0, got %d", v.book.chapter.Peek())
	}

	// Jump by offset into chapter 3 and verify reopening restores chapter 3.
	ch3Start := v.doc.book.Chapters[3].TextStart
	v.book.jumpToOffset(ch3Start)
	w.Frame()
	if v.book.chapter.Peek() != 3 {
		t.Fatalf("expected jumpToOffset to land on chapter 3, got %d", v.book.chapter.Peek())
	}
	w.Close()

	reopened, rw := openReader(t, opts)
	if reopened.book.chapter.Peek() != 3 {
		t.Fatalf("expected reopen to restore chapter 3, got %d (progress=%s)", reopened.book.chapter.Peek(), article.ReadingProgress)
	}
	if reopened.book.cache.len() != 1 {
		t.Fatalf("expected reopen to lazily paginate only restored chapter, got %d", reopened.book.cache.len())
	}
	_ = rw
}

func TestSyncArticleTextPreservesWhitespaceHeadingsAndCancelsOnClose(t *testing.T) {
	article := store.ArticleRecord{
		ID:         "ws-headings",
		SourceType: "web",
		ContentHTML: "<h1>Part   One\n  Title</h1><p>Opening paragraph.</p>" +
			"<h2>Sub   Section\t\nAlpha</h2><p>Alpha body.</p>" +
			"<h2>Sub   Section   Beta</h2><p>Beta body.</p>",
	}
	doc, err := parseDocument(&article)
	if err != nil {
		t.Fatal(err)
	}
	snap := buildArticleTextSnapshot(doc)
	if len(snap.Sections) != 3 {
		t.Fatalf("expected all 3 whitespace headings preserved, got %d: %+v", len(snap.Sections), snap.Sections)
	}
	if snap.Sections[0].Title != "Part One Title" || snap.Sections[0].Start != 0 || snap.Sections[0].End != len(doc.source) {
		t.Fatalf("unexpected h1 section: %+v", snap.Sections[0])
	}
	if snap.Sections[1].Title != "Sub Section Alpha" || snap.Sections[1].End != snap.Sections[2].Start {
		t.Fatalf("expected h2 Alpha to end where h2 Beta starts: %+v vs %+v", snap.Sections[1], snap.Sections[2])
	}
	if got := doc.slice(snap.Sections[2].Start, snap.Sections[2].End); !strings.HasPrefix(got, "Sub   Section   Beta") {
		t.Fatalf("unexpected h2 Beta slice: %q", got)
	}
	mixed := []uint16{'A', 0x4e2d, 0xd83d, 0xdcda, 0xd83d, 'B', 0xdcda, 0xd83d}
	if got, want := utf16ToString(mixed), string(utf16.Decode(mixed)); got != want {
		t.Fatalf("utf16ToString mismatch: got %q want %q", got, want)
	}

	// Verify async non-blocking delivery and context cancellation.
	delivered := make(chan assistant.ArticleTextSnapshot, 1)
	v, err := New(&Resources{Papers: []paperColor{{}}, LineHeight: 1.74, Defaults: Preferences{FontSize: 20, ContentWidth: 760}}, Options{
		Article: &article,
		Invoke: func(_ context.Context, channel string, args ...any) (any, error) {
			if channel == "assistant:save-article-text" && len(args) == 1 {
				if m, ok := args[0].(map[string]any); ok {
					if s, ok := m["snapshot"].(assistant.ArticleTextSnapshot); ok {
						delivered <- s
					}
				}
			}
			return nil, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	v.syncArticleText()
	select {
	case got := <-delivered:
		if len(got.Sections) != 3 {
			t.Fatalf("async snapshot lost sections: %+v", got.Sections)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for async syncArticleText delivery")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := make(chan struct{}, 1)
	v.remoteCtx = ctx
	v.opts.Invoke = func(context.Context, string, ...any) (any, error) {
		called <- struct{}{}
		return nil, nil
	}
	v.syncArticleText()
	select {
	case <-called:
		t.Fatal("expected cancelled reader context to skip assistant:save-article-text")
	case <-time.After(50 * time.Millisecond):
	}
}
