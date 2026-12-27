package native

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func gradient(top, bottom s.Color, radius float32) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, b ui.Rect) {
		p.FillGradient(b, ui.LinearGradient{From: top, To: bottom, Angle: 180}, radius)
	}
}

func (a *App) fieldSurface(radius float32) func(*ui.Painter, ui.Rect) {
	t := a.theme
	return func(p *ui.Painter, b ui.Rect) {
		inner := ui.Rect{X: b.X + 1, Y: b.Y + 1, W: b.W - 2, H: b.H - 2}
		p.FillGradient(inner, ui.LinearGradient{From: t.Field.Color, To: t.FieldBottom.Color, Angle: 180}, radius-1)
		p.InsetShadow(inner, radius-1, 0, 1, 2, 0, t.Shadow.Alpha(.08))
	}
}

func (a *App) flat() s.Attr {
	t := a.theme
	return s.Of(s.Padding(6, 10), s.Height(32), s.Font(t.UI), s.FontSize(14), s.FontWeight(s.Regular), s.BorderWidth(0), s.Radius(8), s.Background(s.Transparent), s.TextColor(t.Muted.Color), s.Hover(s.Background(t.Ink.Alpha(.05)), s.TextColor(t.Ink.Color)), s.Pressed(s.Background(t.Ink.Alpha(.1))))
}
func (a *App) tab(on func() bool) s.Attr {
	t := a.theme
	return s.Of(a.flat(), s.Background(func() s.Color {
		if on() {
			return t.Panel.Color
		}
		return s.Transparent
	}), s.BorderWidth(1), s.BorderColor(func() s.Color {
		if on() {
			return t.Stroke.Color
		}
		return s.Transparent
	}), s.TextColor(func() s.Color {
		if on() {
			return t.Ink.Color
		}
		return t.Muted.Color
	}))
}
func (a *App) raised() s.Attr {
	t := a.theme
	return s.Of(a.flat(), s.Height(38), s.Padding(0, 12), s.Gap(7), s.Radius(10), s.Background(t.Panel.Color), s.BorderColor(t.Stroke.Color), s.BorderWidth(1), s.TextColor(t.Ink.Color), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: t.Shadow.Alpha(.08)}), s.Hover(s.Background(t.Field.Color)))
}
func (a *App) primary() s.Attr {
	t := a.theme
	return s.Of(a.raised(), s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color), s.Hover(s.Background(t.Contrast.Alpha(.9)), s.TextColor(t.OnContrast.Color)), s.Pressed(s.Background(t.Contrast.Alpha(.8))))
}

func dialogButton(style s.Attr) s.Attr {
	return s.Of(style, s.Height(40), s.Radius(20), s.PaddingX(16), s.Gap(8), s.FontWeight(s.Medium), s.Disabled(s.Opacity(.55)))
}
func (a *App) field() s.Attr {
	t := a.theme
	return s.Of(s.Padding(9, 12), s.Radius(9), s.Font(t.UI), s.FontSize(14), s.BorderWidth(1), s.BorderColor(t.Stroke.Color), s.Background(t.Field.Color), s.TextColor(t.Ink.Color), s.CaretColor(t.Ink.Color), s.SelectionColor(t.Selection.Color), s.Focused(s.BorderColor(t.Muted.Color)))
}
func (a *App) panel() s.Attr {
	t := a.theme
	return s.Of(s.Font(t.UI), s.FontSize(14), s.Background(t.Panel.Color), s.TextColor(t.Ink.Color), s.Padding(6), s.Radius(12), s.BorderWidth(1), s.BorderColor(t.Faint.Color), s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Shadow.Alpha(.08)}, s.BoxShadow{Y: 12, Blur: 28, Spread: -6, Color: t.Shadow.Alpha(.16)}))
}
func (a *App) keycap(key string) {
	t := a.theme
	ui.Text(key).Style(s.FontSize(11), s.Height(23), s.TextColor(t.Muted.Color), s.BorderWidth(1), s.BorderColor(t.Faint.Color), s.Background(t.Desk.Color), s.Padding(3, 6), s.Radius(4))
}
func (a *App) icon(name string, size float32) {
	r := a.resources
	img := r.Symbols[name].SVG
	switch name {
	case "search":
		img = r.Icons.Search.SVG
	case "close":
		img = r.Icons.Close.SVG
	case "back":
		img = r.Icons.Back.SVG
	case "down":
		img = r.Icons.Next.SVG
	case "copy":
		img = r.Icons.Copy.SVG
	case "highlight":
		img = r.Icons.Highlight.SVG
	}
	ui.Icon(img).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}
func (a *App) iconButton(icon, label string, do func()) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).Style(a.flat(), s.Width(32), s.Padding(0)).OnClick(do).Children(func() { a.icon(icon, 17) })
}

func (a *App) menuItem(icon, label string, do func()) ui.Element {
	return ui.Button("").Label(label).Style(a.flat(), s.Justify(s.Start), s.Gap(8), s.TextColor(a.theme.Ink.Color)).OnClick(do).Children(func() {
		if icon != "" {
			a.icon(icon, 16)
		}
		ui.Text(label).Style(s.MaxLines(1))
	})
}

func (a *App) dropdown(label string, title func() string, width float32, build func(func())) ui.Element {
	open := ui.NewSignal(false)
	button := ui.Button("").Label(label).Style(a.raised(), s.Width(width), s.PaddingX(9), s.Gap(3), s.FontSize(13), s.Justify(s.SpaceBetween)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Text(title).Style(s.MaxLines(1), s.MinWidth(0))
		a.icon("down", 15)
	})
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Style(a.panel(), s.MinWidth(width))
		build(func() { open.Set(false) })
	}, ui.Placement{Align: s.End})
	return button
}

func (a *App) choice(label string, width float32, items []string, current func() string, name func(string) string, selectItem func(string)) ui.Element {
	return a.dropdown(label, func() string { return name(current()) }, width, func(close func()) {
		for _, value := range items {
			ui.Button("").Label(name(value)).Style(a.tab(func() bool { return current() == value }), s.Justify(s.SpaceBetween), s.Gap(14)).OnClick(func() { close(); selectItem(value) }).Children(func() {
				ui.Text(name(value)).Style(s.MaxLines(1))
				ui.Show(func() bool { return current() == value }, func() { a.icon("tick", 14) })
			})
		}
	})
}

func (a *App) input(value *ui.Signal[string], label, placeholder string, submit func()) *ui.TextInputElement {
	field := ui.TextInputBase(value).Placeholder(placeholder)
	field.Label(label).Style(a.field(), s.Height(38))
	if submit != nil {
		field.OnSubmit(submit)
	}
	return field
}

func (a *App) title(title string) {
	ui.Text(title).Style(s.Font(a.theme.Serif), s.FontSize(25), s.FontWeight(s.Bold), s.LineHeight(1.25))
}

func (a *App) hint(text string) {
	ui.Text(text).Style(s.TextColor(a.theme.Muted.Color), s.FontSize(13), s.LineHeight(1.55))
}

func (a *App) close() { a.dialog.Set("") }
func (a *App) submitRow(label string, disabled func() bool, submit func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Justify(s.End), s.MarginTop(8)).Children(func() {
		ui.Button(a.t("common.cancel")).Style(a.flat()).OnClick(a.close)
		b := ui.Button(label).Style(a.primary()).OnClick(submit)
		if disabled != nil {
			b.Disabled(disabled)
		}
	})
}
