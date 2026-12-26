package reader

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (p *pdfView) stepZoom(delta float32) {
	p.setZoom(p.layout.Peek().scale + delta)
}

func (p *pdfView) setZoom(scale float32) {
	previous := p.layout.Peek()
	next := min(2, max(.5, float32(math.Round(float64(scale*100))/100)))
	viewport := p.viewport.Bounds()
	page := p.current.Peek()
	r := previous.pages[page]
	x, y := (p.scroll.X()+viewport.W/2-r.X)/r.W, (p.scroll.Y()+viewport.H/2-r.Y)/r.H
	p.dismiss()
	p.zoom.Set(next)
	ui.OnFrame(func(ui.Frame) bool {
		target := p.layout.Peek().pages[page]
		top := target.Y + target.H*y - viewport.H/2
		if target.H <= viewport.H {
			top = target.Y
		}
		p.scroll.ScrollTo(max(0, target.X+target.W*x-viewport.W/2), max(0, top))
		return false
	})
}

func (p *pdfView) pageControls() {
	icons, w, t := p.resources.Icons, p.words, p.theme
	count := len(p.file.Pages)
	p.tool(icons.Back, 16, w.T("readerControls.previousPage")).Disabled(func() bool { return p.current.Get() == 0 }).OnClick(func() { p.jump(p.current.Peek()-1, pdfTurn) })
	ui.Text(func() string { return fmt.Sprintf("%d / %d", p.current.Get()+1, count) }).Style(s.MinWidth(58), s.TextColor(t.Muted.Color), s.FontSize(11), s.FontWeight(s.Medium), s.TextAlign(s.Center))
	seek := ui.NewSignal(float64(p.current.Peek() + 1))
	p.pageSlider(w.T("readerControls.jumpPdfPage"), seek, 1, float64(count), 1).Style(s.Width(92)).Disabled(count == 1)
	ui.Watch(p.current.Get, func(page, _ int) { seek.Set(float64(page + 1)) })
	ui.Watch(seek.Get, func(f, _ float64) {
		page := int(f) - 1
		if p.current.Peek() != page {
			p.jump(page)
		}
	})
	p.tool(icons.Back, 16, w.T("readerControls.nextPage")).Style(s.Rotate(180)).Disabled(func() bool { return p.current.Get() == count-1 }).OnClick(func() { p.jump(p.current.Peek()+1, pdfTurn) })
}

func (p *pdfView) zoomControls() {
	w, t := p.words, p.theme
	open := ui.NewSignal(false)
	name := w.T("readerControls.pdfZoom")
	b := p.popoverButton(p.resources.Symbols["zoom"], 16, name, open)
	ui.Popover(b, open, func(panel ui.Element) {
		panel.Style(p.toolbarPanel(), s.Width(190), s.Align(s.Stretch), s.Padding(9), s.Gap(10))
		percent := func() float64 { return math.Round(float64(p.layout.Get().scale * 100)) }
		zoom := ui.NewSignal(ui.Untrack(percent))
		ui.Watch(percent, func(f, _ float64) { zoom.Set(f) })
		ui.Watch(zoom.Get, func(f, _ float64) {
			if f != percent() {
				p.setZoom(float32(f) / 100)
			}
		})
		p.sliderRow(name, zoom, 50, 200, 5, func() string { return fmt.Sprintf("%.0f%%", zoom.Get()) })
		ui.Row().Style(s.Gap(6), s.Align(s.Stretch), s.PaddingTop(10), s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Faint.Color)).Children(func() {
			for _, mode := range []string{"pdfFitWidth", "pdfFitPage", "pdfActualSize"} {
				label := w.T("readerControls." + mode)
				ui.ButtonBase().Label(label).Style(p.buttonStyle(), s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(28), s.Radius(7), s.Padding(3), s.Background(t.Panel.Alpha(.75)), s.FontSize(12), s.LineHeight(1.5), s.FontWeight(s.Medium), s.TextAlign(s.Center), s.BorderWidth(1), s.BorderColor(t.Stroke.Color), s.TextColor(t.Foreground.Color)).OnClick(func() {
					viewport := p.viewport.Bounds()
					size := p.file.Pages[p.current.Peek()]
					scale := (viewport.W - 48) / size.Width
					switch mode {
					case "pdfFitPage":
						scale = min(scale, (viewport.H-32)/size.Height)
					case "pdfActualSize":
						scale = 1
					}
					p.setZoom(scale)
				}).Children(func() { ui.Text(label).Style(s.Width(s.Fill), s.TextAlign(s.Center)) })
			}
		})
	}, ui.Placement{Align: s.Center, Offset: 8})
}

func (p *pdfView) eyeControls() {
	t := p.theme
	labels := []string{p.words.T("readerControls.pdfEyeCareOriginal"), p.words.T("readerControls.pdfEyeCareDark")}
	font := s.Of(s.Font(t.UI), s.FontSize(12), s.FontWeight(s.Medium))
	width := max(ui.ShapeText(labels[0], font, 0).Width, ui.ShapeText(labels[1], font, 0).Width) + 18
	ui.Row().Role(ui.RoleRadioGroup).Label(p.words.T("readerControls.pdfEyeCare")).Style(s.Gap(6)).Children(func() {
		for i, label := range labels {
			dark := i == 1
			ui.Button(label).Role(ui.RoleRadio).Checked(func() bool { return p.eye.Get() == dark }).
				Style(p.buttonStyle(), font, s.Grow(1), s.Basis(0), s.MinWidth(width), s.Height(28), s.Padding(0, 8), s.Radius(7),
					s.BorderWidth(1), s.BorderColor(t.Stroke.Color), s.TextColor(t.Foreground.Color), s.Background(t.Panel.Alpha(.75)),
					s.Checked(s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color))).OnClick(func() { p.eye.Set(dark) })
		}
	})
}
