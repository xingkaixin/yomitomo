package native

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func decodeCoverImage(raw []byte, contentType string) ui.ImageSource {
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
	if bmp, err := ui.DecodeBitmapScaled(raw, 640); err == nil {
		return bmp
	}
	img, _ := ui.DecodeImage(raw)
	return img
}

func (a *App) coverImage(src string) ui.ImageSource {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil
	}
	if strings.HasPrefix(src, "data:image/") {
		return reader.DataImage(src)
	}
	if strings.HasPrefix(src, "//") {
		src = "https:" + src
	}
	if !strings.HasPrefix(src, "http://") && !strings.HasPrefix(src, "https://") {
		return nil
	}
	a.remoteImageMu.Lock()
	if a.remoteImages == nil {
		a.remoteImages = map[string]*ui.Signal[ui.ImageSource]{}
	}
	sig, ok := a.remoteImages[src]
	if !ok {
		sig = ui.NewSignalFunc[ui.ImageSource](nil, nil)
		a.remoteImages[src] = sig
	}
	a.remoteImageMu.Unlock()
	if !ok {
		ctx := ui.Current()
		if ctx == nil {
			ctx = a.ctx
		}
		fetch := a.opts.FetchImage
		sem := a.remoteImageSem
		go func() {
			if sem != nil {
				sem <- struct{}{}
				defer func() { <-sem }()
			}
			var raw []byte
			var ct string
			if fetch != nil {
				raw, ct = fetch(context.Background(), src)
			} else {
				raw, ct = importer.FetchImageBytes(context.Background(), src, "", 4<<20, 12*time.Second)
			}
			img := decodeCoverImage(raw, ct)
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
				out, _ := a.invoke("pdf:get-thumbnail", article.ID)
				src, _ := out.(string)
				if img := reader.DataImage(src); img != nil {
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
			out, _ := a.invoke("article:get-cover", article.ID)
			src, _ = out.(string)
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
