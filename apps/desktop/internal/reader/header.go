package reader

import (
	"encoding/json"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var pdfAuthorSeparator = regexp.MustCompile(`(?i);|；|\band\b|&`)
var pdfAuthorWord = regexp.MustCompile(`[^\s'-]+`)

func (w Words) PDFAuthors(byline string, maxAuthors, maxLength int) string {
	var names []string
	cjk := func(r rune) bool { return r >= 0x3400 && r <= 0x9fff }
	for _, part := range pdfAuthorSeparator.Split(strings.TrimPrefix(byline, "www."), -1) {
		name := strings.Join(strings.Fields(part), " ")
		if name == "" {
			continue
		}
		if strings.IndexFunc(name, cjk) < 0 {
			name = pdfAuthorWord.ReplaceAllStringFunc(name, func(word string) string {
				if strings.ToUpper(word) != word {
					return word
				}
				_, size := utf8.DecodeRuneInString(word)
				return word[:size] + strings.ToLower(word[size:])
			})
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return ""
	}
	sep, extra := "; ", "et al."
	if strings.IndexFunc(names[0], cjk) >= 0 {
		sep, extra = "、", w.T("common.cjkEtAl")
	}
	for n := min(len(names), max(1, maxAuthors)); ; n-- {
		title := strings.Join(names[:n], sep)
		if n < len(names) {
			title += " " + extra
		}
		if n == 1 || utf8.RuneCountInString(title) <= maxLength {
			return title
		}
	}
}

func HeaderInsets() (left, right float32) {
	switch runtime.GOOS {
	case "darwin":
		return 78, 22
	case "windows":
		return 18, 158
	default:
		return 18, 22
	}
}

func (v *View) backButton(height, left float32) {
	ui.Button("").Label(v.words.T("readerUi.backToLibrary")).Style(v.buttonStyle(), s.Position(s.Absolute), s.Left(left), s.Top((height-40)/2), s.Height(40),
		s.Radius(6), s.Padding(0, 8), s.Gap(6), s.FontSize(14), s.FontWeight(s.Medium), s.LineHeight(1.5)).OnClick(v.opts.Back).Children(func() {
		ui.Icon(v.resources.Icons.Back.SVG).Style(s.Width(18), s.Height(18))
		ui.Text(v.labels.Library)
	})
}

func (v *View) headerByline() string {
	a := v.opts.Article
	if a.Pdf != nil {
		var meta struct{ Author string }
		_ = json.Unmarshal(a.Pdf.Metadata, &meta)
		return v.words.PDFAuthors(meta.Author, 4, 72)
	}
	if a.Byline == "" && a.Ebook != nil {
		var meta struct{ FileName string }
		_ = json.Unmarshal(a.Ebook.Metadata, &meta)
		return meta.FileName
	}
	return a.Byline
}

func (v *View) header(progress func() float64) {
	size, t := ui.Current().Size(), v.theme
	a := v.opts.Article
	title, byline := a.DisplayTitle(), v.headerByline()
	left, right := HeaderInsets()
	height := float32(66)
	if v.doc.book != nil {
		height = 82
	} else if byline != "" {
		height = 2*12 + 22 + 5 + layoutUnit(12*1.4)
	}
	align := s.Center
	if v.doc.book != nil || v.doc.pdf == nil && a.LeadImageURL != "" {
		align = s.Start
	}
	frame := height
	if v.doc.pdf != nil {
		// The PDF grid keeps its first row at 66 even with two lines of text.
		frame = 66
	}
	ui.Row().DragWindow().Style(s.Height(frame), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Padding(height-frame, right, 0, left)).Children(func() {
		v.backButton(height, left)
		v.headerActions(height, right)
		// The toolbar has three columns in a 1:3:1 ratio and two 18px gaps.
		ui.Row().Style(s.Align(s.Center), s.Gap(12), s.MaxWidth(func() float32 { return (size.Get().Width - left - right - 36) * .6 })).Children(func() {
			if v.doc.book != nil {
				v.headerCover(title)
			}
			ui.Column().Style(s.MinWidth(0), s.Gap(5), s.Align(align)).Children(func() {
				ui.Text(title).Focusable().Style(s.Font(t.Serif), s.TextColor(t.Foreground.Color), s.FontWeight(s.Semibold), s.FontSize(16), s.Height(22), s.LineHeight(22.0/16), s.MaxLines(1)).TooltipTruncated()
				if byline != "" {
					ui.Text(byline).Focusable().Style(s.FontSize(12), s.LineHeight(1.4), s.TextColor(t.MutedForeground.Color), s.MaxLines(1)).TooltipTruncated()
				}
			})
		})
		ui.ProgressBar(progress).Label(v.words.T("readerUi.readingProgress")).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(2), s.Radius(0), s.Background(t.Faint.Color), s.TextColor(t.Link.Color))
	})
}

func (v *View) headerCover(title string) {
	a := v.opts.Article
	ui.Box().AccessHidden(true).Style(s.Width(58), s.Height(58), s.NoShrink(true), s.Padding(6, 0, 0, 10), s.Align(s.Start)).Children(func() {
		width, height := float32(40*.8167), float32(40)
		cover := DataImage(a.LeadImageURL)
		if cover != nil {
			w, h := ui.ImageSize(cover)
			// The 58px slot includes a 10px inset. Landscape art must leave the title clear.
			scale := min(48/w, 40/h)
			width, height = w*scale, h*scale
		}
		bg, fg := v.resources.BookColors(a.ID, a.CanonicalURL, title, a.ContentHash)
		ui.Box().Style(s.Width(width), s.Height(height), s.MarginTop((40-height)/2), s.Radius(6, 4, 4, 6), s.Overflow(s.Clip), s.Background(bg), s.TextColor(fg), s.TextAlign(s.Center),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 4, Color: v.theme.Shadow.Alpha(.16)})).Children(func() {
			if cover != nil {
				Image(cover).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			} else {
				ui.Text(title).Style(s.Margin(width*.08, width*.07, 0, width*.14), s.FontSize(6), s.LineHeight(1.2), s.FontWeight(s.Bold), s.MaxLines(4))
				if a.Byline != "" {
					ui.Text(a.Byline).Style(s.Position(s.Absolute), s.Left(width*.14), s.Right(width*.07), s.Bottom(2.8), s.FontSize(4), s.LineHeight(1.25), s.TextColor(fg.Alpha(.68)), s.MaxLines(2))
				}
			}
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(2), s.Width(2), s.Background(v.theme.Shadow.Alpha(.14)))
		})
	})
}
