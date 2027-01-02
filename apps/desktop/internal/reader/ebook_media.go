package reader

import (
	"archive/zip"
	"context"
	"image"
	"io"
	"net/url"
	"path"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"golang.org/x/net/html"
)

type picture struct {
	importer.EpubImage
	media  *bookMedia
	file   *zip.File
	vector *ui.SVG
	w, h   float32
}

type bookMedia struct {
	weights  []float64
	pictures map[int][]*picture
	bitmaps  *lruCache[string, *ui.Bitmap]
}

func archivePath(raw string) string {
	href, _, _ := strings.Cut(raw, "#")
	href, _ = url.PathUnescape(href)
	return path.Clean(href)
}

// Foliate weights sections by uncompressed bytes. Imported Kindle chapters
// have no ZIP entry, so their text lengths provide the relative weights.
func (v *View) openMedia() *bookMedia {
	book := v.doc.book
	media := &bookMedia{
		weights:  make([]float64, len(book.Chapters)+1),
		pictures: map[int][]*picture{},
		bitmaps:  newLRU[string, *ui.Bitmap](24, 64<<20),
	}
	files := map[string]*zip.File{}
	if f, err := zip.OpenReader(v.sourcePath); err == nil {
		ui.OnCleanup(func() { _ = f.Close() })
		for _, item := range f.File {
			files[item.Name] = item
		}
	}
	chapterFile := func(href string) *zip.File {
		name := archivePath(href)
		if file := files[name]; file != nil {
			return file
		}
		for entry, file := range files {
			if strings.HasSuffix(entry, "/"+name) {
				return file
			}
		}
		return nil
	}
	start := 0
	for i, ch := range book.Chapters {
		weight := ch.TextLength
		if file := chapterFile(ch.Href); file != nil {
			weight = int(file.UncompressedSize64)
			if len(ch.Images) > 0 {
				media.illustrations(file, files, ch, book.Paragraphs[start:start+len(ch.ParagraphIDs)])
			}
		}
		start += len(ch.ParagraphIDs)
		media.weights[i+1] = media.weights[i] + float64(max(1, weight))
	}
	for i := range media.weights {
		media.weights[i] /= media.weights[len(media.weights)-1]
	}
	return media
}

// Import strips image URLs. Read only entries in the book's own archive.
func (m *bookMedia) illustrations(file *zip.File, files map[string]*zip.File, ch importer.EpubChapterIndex, paragraphs []importer.EpubParaIndex) {
	r, err := file.Open()
	if err != nil {
		return
	}
	defer r.Close()
	tokens := html.NewTokenizer(io.LimitReader(r, 2_000_000))
	index := 0
	for index < len(ch.Images) {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			return
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag := tokens.Token()
		if tag.Data != "img" && tag.Data != "image" {
			continue
		}
		ref := ch.Images[index]
		index++
		var entry *zip.File
		for _, attr := range tag.Attr {
			if attr.Key == "src" || attr.Key == "href" || attr.Key == "xlink:href" {
				entry = files[path.Join(path.Dir(file.Name), archivePath(attr.Val))]
				break
			}
		}
		if entry == nil {
			continue
		}
		img := &picture{EpubImage: ref, media: m, file: entry}
		if !img.measure() {
			continue
		}
		at := ch.TextEnd + 1
		if ref.Before < len(paragraphs) {
			at = paragraphs[ref.Before].TextStart - 1
		}
		m.pictures[at] = append(m.pictures[at], img)
	}
}

func (img *picture) measure() bool {
	input, err := img.file.Open()
	if err != nil {
		return false
	}
	defer input.Close()
	if strings.EqualFold(path.Ext(img.file.Name), ".svg") {
		data, err := io.ReadAll(io.LimitReader(input, 16<<20))
		if err != nil {
			return false
		}
		img.vector, err = ui.ParseSVG(data)
		if err != nil {
			return false
		}
		img.w, img.h = img.vector.Size()
	} else {
		info, _, err := image.DecodeConfig(input)
		if err != nil {
			return false
		}
		img.w, img.h = float32(info.Width), float32(info.Height)
	}
	return img.w > 0 && img.h > 0
}

func (img *picture) element(b *blockStyle) ui.Element {
	style := s.Of(s.Width(b.height*img.w/img.h), s.Height(b.height), s.AlignSelf(s.Start), s.MarginTop(b.margin), s.MarginX(b.indent), s.NoShrink(true))
	if img.vector != nil {
		return ui.Image(img.vector).Fit(ui.Contain).Label(img.Alt).Style(style)
	}
	if img.media != nil && img.media.bitmaps != nil {
		if bmp, ok := img.media.bitmaps.get(img.file.Name); ok {
			return ui.Image(bmp).Fit(ui.Contain).Label(img.Alt).Style(style)
		}
	}
	if r, err := img.file.Open(); err == nil {
		defer r.Close()
		if data, err := io.ReadAll(io.LimitReader(r, 16<<20)); err == nil {
			if bmp, err := ui.DecodeBitmapScaled(data, 2400); err == nil {
				if img.media != nil && img.media.bitmaps != nil {
					w, h := bmp.Size()
					img.media.bitmaps.put(img.file.Name, bmp, max(int64(4096), int64(w)*int64(h)*4))
				}
				return ui.Image(bmp).Fit(ui.Contain).Label(img.Alt).Style(style)
			}
		}
	}
	return ui.Text(img.Alt).Style(style)
}

func (v *View) followLink(href string) {
	link, err := url.Parse(href)
	if err != nil {
		return
	}
	if v.doc.article != nil {
		link = v.articleLink(link, strings.HasPrefix(href, "#"))
		if link == nil {
			return
		}
		href = link.String()
	}
	if link.Scheme == "http" || link.Scheme == "https" {
		if _, err := v.opts.Invoke(context.Background(), "url:open", href); err != nil {
			v.message.Set(v.words.T("common.originalLinkUnavailable"))
		}
		return
	}
	if v.book == nil || link.Scheme != "" || link.Host != "" {
		return
	}
	book := v.doc.book
	current := archivePath(book.Chapters[v.book.chapter.Peek()].Href)
	target := current
	if link.Path != "" {
		target = path.Join(path.Dir(current), link.Path)
	}
	for i, ch := range book.Chapters {
		if archivePath(ch.Href) == target {
			offset := min(ch.TextEnd-1, ch.TextStart+ch.Targets[link.Fragment])
			v.book.jumpToChapterOffset(i, offset)
			v.dismiss()
			return
		}
	}
}
