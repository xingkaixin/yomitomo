package reader

import (
	"context"
	"encoding/json"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (v *View) missingSource() {
	ctx, t, w := ui.Current(), v.theme, v.words
	prefix := "ebookReader."
	if v.doc.pdf != nil {
		prefix = "pdfReader."
	}
	ready, busy := ui.NewSignal(false), ui.NewSignal(false)
	id := v.opts.Article.ID
	relink := func() {
		busy.Set(true)
		go func() {
			out, err := v.opts.Invoke(context.Background(), "article:relink-source-file", id)
			result, _ := out.(map[string]any)
			var path string
			if err == nil && result["canceled"] == false {
				path, err = v.opts.ResolveSource(id)
			}
			ctx.Post(func() {
				busy.Set(false)
				switch {
				case err != nil:
					v.message.Set(w.T(prefix + "relinkFailed"))
				case path != "":
					v.sourcePath = path
					v.message.Set(w.T(prefix + "relinkSuccess"))
					ready.Set(true)
				}
			})
		}()
	}
	back := w.T("common.backToLibrary")
	button := s.Of(v.buttonStyle(), s.Height(40), s.Radius(20), s.FontSize(14), s.PaddingX(12), s.BorderWidth(1), s.BorderColor(t.Faint.Color), s.Shadow(s.BoxShadow{Y: 2, Blur: 4, Color: t.Shadow.Alpha(.12)}))
	choose := func() {
		ui.Button(w.T(prefix+"relinkSource")).Style(button, s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color), s.Hover(s.Background(t.Contrast.Alpha(.9)), s.TextColor(t.OnContrast.Color))).Disabled(busy).OnClick(relink)
	}
	ui.Dynamic(func() {
		if ready.Get() {
			v.openSource()
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center), s.Font(t.UI), s.FontSize(14), s.TextColor(t.Ink.Color), s.Background(t.Desk.Color)).Children(func() {
			v.notifications()
			if v.doc.pdf != nil {
				ui.Column().Style(v.panelStyle(), s.AlignSelf(s.Center), s.Padding(14, 18), s.Gap(12), s.Radius(12)).Children(func() {
					ui.Text(w.T(prefix+"sourceMissing")).Style(s.FontSize(13.44), s.TextColor(t.Danger.Color), s.LineHeight(1.5))
					ui.Row().Style(s.Gap(8)).Children(func() {
						choose()
						ui.Button(back).Style(button, s.Background(t.Panel.Color), s.TextColor(t.Ink.Color)).Disabled(busy).OnClick(v.opts.Back)
					})
				})
				return
			}
			var saved bookPosition
			_ = json.Unmarshal(v.opts.Article.ReadingProgress, &saved)
			v.header(82, back, func() float64 { return min(1, max(0, saved.BookProgress)) })
			ui.Column().Style(s.Grow(1), s.Margin(42, 0, 84), s.MarginX(func() float32 { return ctx.Size().Get().Width * .04 }), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Width(float32(v.width.Peek())), s.MaxWidth(s.Percent(100)), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.BorderWidth(1), s.BorderColor(t.Ink.Alpha(.07)), s.Background(v.paperTone.Peek().Value.Color), s.Radius(6), s.Font(t.Serif), s.FontSize(13)).Children(func() {
					ui.Text(w.T(prefix+"sourceMissing")).Style(s.TextColor(t.Muted.Color), s.LineHeight(1.74))
					choose()
				})
			})
		})
	})
}
