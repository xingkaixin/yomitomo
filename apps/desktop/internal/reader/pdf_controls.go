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
	next := min(2, max(.5, float32(math.Round(float64(scale)*100)/100)))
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
	p.iconButton(icons.Back, w.T("readerControls.previousPage")).Disabled(func() bool { return p.current.Get() == 0 }).OnClick(func() { p.jump(p.current.Peek() - 1) })
	ui.Text(func() string { return fmt.Sprintf("%d / %d", p.current.Get()+1, count) }).Style(s.MinWidth(38), s.TextColor(t.Muted.Color), s.FontSize(12), s.TextAlign(s.Center))
	seek := ui.NewSignal(ui.Untrack(p.progress))
	ui.Slider(seek, 0, 1).Label(w.T("readerControls.jumpPdfPage")).Style(s.Width(94)).Disabled(count == 1).Draw(p.seekBar(seek))
	ui.Watch(p.progress, func(f, _ float64) { seek.Set(f) })
	ui.Watch(seek.Get, func(f, _ float64) {
		page := int(math.Round(f * float64(count-1)))
		if p.current.Peek() != page {
			p.jump(page)
		}
	})
	p.iconButton(icons.Back, w.T("readerControls.nextPage")).Style(s.Rotate(180)).Disabled(func() bool { return p.current.Get() == count-1 }).OnClick(func() { p.jump(p.current.Peek() + 1) })
}

func (p *pdfView) zoomControls() {
	w, t := p.words, p.theme
	open := ui.NewSignal(false)
	name := w.T("readerControls.pdfZoom")
	b := p.iconButton(p.resources.Symbols["zoom"], name).OnClick(func() { open.Set(!open.Peek()) })
	ui.Popover(b, open, func(panel ui.Element) {
		panel.Style(p.panelStyle(), s.Radius(8), s.Align(s.Stretch), s.Background(t.Paper.Color), s.Padding(8), s.Gap(7))
		zoom := ui.NewSignal(float64(p.layout.Peek().scale))
		ui.Watch(func() float32 { return p.layout.Get().scale }, func(f, _ float32) { zoom.Set(float64(f)) })
		ui.Watch(zoom.Get, func(f, _ float64) {
			if float32(f) != p.layout.Peek().scale {
				p.setZoom(float32(f))
			}
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Button("−").Style(p.buttonStyle()).OnClick(func() { p.stepZoom(-.05) })
			ui.StepSlider(zoom, .5, 2, .05).Label(name).Style(s.Width(72))
			ui.Button("+").Style(p.buttonStyle()).OnClick(func() { p.stepZoom(.05) })
			ui.Text(func() string { return fmt.Sprintf("%d%%", int(math.Round(zoom.Get()*100))) }).Style(s.MinWidth(34), s.FontSize(12))
		})
		ui.Row().Style(s.Gap(5), s.PaddingTop(7), s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Edge.Color)).Children(func() {
			for _, mode := range []string{"pdfFitWidth", "pdfFitPage", "pdfActualSize"} {
				ui.Button(w.T("readerControls."+mode)).Style(p.buttonStyle(), s.Width(61), s.Height(42), s.Radius(6), s.Padding(5), s.FontSize(11), s.TextAlign(s.Center), s.BorderWidth(1), s.BorderColor(t.Edge.Color)).OnClick(func() {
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
				})
			}
		})
	}, ui.Placement{Align: s.Center, Offset: 10})
}

func (p *pdfView) eyeControls() {
	t := p.theme
	ui.Row().Style(s.Gap(6)).Children(func() {
		for i, key := range []string{"pdfEyeCareOriginal", "pdfEyeCareDark"} {
			dark := i == 1
			ui.Button(p.words.T("readerControls."+key)).Style(p.buttonStyle(), s.Grow(1), s.FontSize(12), s.Radius(7), s.Background(func() s.Color {
				if p.eye.Get() == dark {
					return t.Ink.Alpha(.1)
				}
				return s.Transparent
			})).OnClick(func() { p.eye.Set(dark) })
		}
	})
}
