package native

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type sampleNote struct {
	draft, saved *ui.Signal[string]
	editing      *ui.Signal[bool]
}

func (o *onboarding) mark(id string) {
	if o.notes[id] == nil {
		o.notes[id] = &sampleNote{draft: ui.NewSignal(""), saved: ui.NewSignal(""), editing: ui.NewSignal(true)}
	}
	o.selected.Set(id)
	o.example.Set(false)
}

func (o *onboarding) remove() {
	delete(o.notes, o.selected.Peek())
	o.selected.Set("")
	o.confirming.Set(false)
}

func (o *onboarding) sheet() s.Attr {
	t := o.theme
	return s.Of(s.Background(t.Paper.Color), s.TextColor(t.Ink.Color), s.BorderWidth(1), s.BorderColor(t.Ink.Alpha(.07)),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: t.Shadow.Alpha(.06)}, s.BoxShadow{Y: 10, Blur: 28, Spread: -10, Color: t.Shadow.Alpha(.18)}, s.BoxShadow{Y: 28, Blur: 56, Spread: -28, Color: t.Shadow.Alpha(.2)}))
}

func (o *onboarding) sample(lang string, width, space float32, small bool) {
	t := o.theme
	inner := min(space, 1056)
	left, right, margin := float32(.62), float32(.33), float32(22)
	px, pt, pb := min(68, max(42, width*.048)), min(62, max(42, width*.044)), float32(34)
	before, after, folio := float32(12), float32(28), float32(28)
	title, size, leading := min(36, max(29, width*.0275)), min(21, max(18, width*.016)), float32(2.05)
	if small {
		left, right, margin = .61, .35, 14
		px, pt, pb, before, after, folio = 44, 36, 26, 10, 22, 20
		size = 18
	}
	if lang != "zh-CN" {
		size, leading = 17, 1.65
		if small {
			size, leading = 16, 1.5
		}
	}
	titleSpacing, spacing := title*.04, float32(0)
	if lang == "en" {
		title, titleSpacing = 26, 0
	}
	if lang == "zh-CN" {
		spacing = .015 * size
	}
	ui.Row().Style(s.Width(inner), s.MarginY(margin), s.AlignSelf(s.Center), s.NoShrink(true), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Column().Style(o.sheet(), s.Width(inner*left), s.Padding(pt, px, pb), s.Font(t.Serif), s.Radius(4, 9, 9, 4),
			s.Enter(s.Opacity(.3), s.Perspective(1400), s.RotateY(-13)), ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: 380 * time.Millisecond}})).Children(func() {
			ui.Text(o.w("book")).Style(s.FontSize(title), s.MinHeight(title*1.35), s.LineHeight(1.35), s.LetterSpacing(titleSpacing), s.FontWeight(s.Regular))
			ui.Text(o.w("author")).Style(s.FontSize(15), s.LineHeight(1.4), s.MarginTop(before), s.MarginBottom(after), s.TextColor(t.Muted.Color))
			ui.Column().Style(s.Gap(12)).Children(func() {
				ui.Dynamic(func() {
					active := o.selected.Get()
					for _, group := range [][]string{{"moon", "friend"}, {"awake", "walk"}, {"water"}, {"night", "trees", "leisure"}} {
						ui.RichText(func() {
							for i, id := range group {
								if i > 0 && lang == "en" {
									ui.Text(" ")
								}
								el := ui.Text(o.w("passages."+id+".text")).OnClick(func() { o.mark(id) }).Style(
									s.TextColor(t.Ink.Color), s.Cursor(s.CursorPointer), s.Radius(3), s.PaddingY(2),
									s.Underline(o.notes[id] != nil), s.DecorationColor(t.Link.Color), s.DecorationThickness(2), s.UnderlineOffset(4),
									s.Hover(s.Background(t.Accent.Color)), s.Focused(s.Background(t.Accent.Color)))
								if active == id {
									el.Style(s.Background(t.Accent.Color))
								}
							}
						}).Style(s.Width(s.Fill), s.Font(t.Serif), s.FontSize(size), s.LineHeight(leading), s.LetterSpacing(spacing))
					}
				})
			})
			ui.Text("1").Style(s.AlignSelf(s.Center), s.MarginTop(folio), s.Font("Fraunces, "+t.Serif), s.FontSize(14), s.LineHeight(20.0/14), s.TextColor(t.Muted.Color))
		})
		ui.Column().Style(s.Width(inner * right)).Children(func() {
			ui.Dynamic(func() {
				id := o.selected.Get()
				if id != "" {
					o.sampleEditor(lang, id, small)
					return
				}
				ui.Column().Style(s.PaddingX(14), s.Align(s.Start)).Children(func() {
					if o.rabbit != nil {
						ui.Image(o.rabbit).Fit(ui.Contain).Style(s.Width(88), s.Height(61.2), s.BorderWidth(0, 0, 2, 0), s.BorderColor(t.Link.Color), s.MarginBottom(22))
					}
					ui.Text(o.w("mark")).Style(s.Font(t.Serif), s.FontSize(24), s.Height(24*1.35), s.FontWeight(s.Regular), s.LineHeight(1.35))
					ui.Text(o.w("hint")).Style(s.FontSize(14), s.LineHeight(1.75), s.TextColor(t.Muted.Color), s.MarginTop(10), s.MarginBottom(22))
					o.action("edit", o.w("try"), o.raised(), func() { o.mark("awake") })
				})
			})
		})
	})
	ui.Dialog(o.confirming, func(panel ui.Element) {
		panel.Style(o.panel(), s.Width(410), s.Padding(20), s.Gap(14))
		ui.Text(o.t("readerUi.deleteAnnotationConfirmTitle")).Style(s.FontSize(17), s.FontWeight(s.Semibold))
		o.hint(o.w("removeNote"))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(o.t("common.cancel")).Style(o.flat()).OnClick(func() { o.confirming.Set(false) })
			ui.Button(o.w("remove")).Style(o.primary()).OnClick(o.remove)
		})
	})
}

func (o *onboarding) sampleEditor(lang, id string, small bool) {
	t, n := o.theme, o.notes[id]
	pad, gap, quote, leading, font, line := float32(20), float32(14), float32(17), float32(1.65), float32(15), float32(1.75)
	if small {
		pad, gap, quote, leading, font, line = 16, 12, 15, 1.5, 14, 1.6
	}
	ghost := s.Of(o.flat(), s.Height(34), s.MarginRight(-8), s.PaddingX(8), s.FontSize(13))
	avatar := o.resources.MediaImage(lang + "/reading-partner.webp")
	photo := func() {
		if avatar != nil {
			ui.Image(avatar).Fit(ui.Cover).Style(s.Width(26), s.Height(26), s.Radius(13))
		}
	}
	ui.Column().Style(o.sheet(), s.Padding(pad), s.Radius(14)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7), s.TextColor(t.Link.Color), s.FontSize(14)).Children(func() {
			o.icon("tick", 17)
			ui.Text(o.w("marked"))
			ui.Spacer()
			ui.Button(o.w("remove")).Style(ghost).OnClick(func() {
				if n.saved.Peek() != "" || n.draft.Peek() != "" {
					o.confirming.Set(true)
				} else {
					o.remove()
				}
			})
		})
		ui.Text(o.w("passages."+id+".text")).Style(s.Font(t.Serif), s.FontSize(quote), s.LineHeight(leading), s.PaddingLeft(12), s.BorderWidth(0, 0, 0, 3), s.BorderColor(t.Link.Color), s.MarginY(gap))
		ui.Dynamic(func() {
			if !n.editing.Get() {
				ui.ScrollView().Style(s.MaxHeight(108)).Children(func() {
					ui.Text(n.saved.Get).Selectable().Style(s.LineHeight(1.5))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(o.w("saved")).Style(s.FontSize(13), s.TextColor(t.Muted.Color))
					ui.Spacer()
					ui.Button(o.w("edit")).Style(ghost).OnClick(func() { n.draft.Set(n.saved.Peek()); n.editing.Set(true) })
				})
				return
			}
			field := ui.TextAreaBase(n.draft).Placeholder(o.w("write")).Lines(2, 2)
			field.Label(o.w("write")).Style(o.field(), s.LineHeight(1.6), s.Height(62.8))
			ui.Row().Style(s.MarginTop(12), s.Gap(8), s.Align(s.Center), s.Justify(s.End)).Children(func() {
				if n.saved.Peek() != "" {
					ui.Button(o.t("common.cancel")).Style(ghost, s.MarginRight(0)).OnClick(func() { n.draft.Set(""); n.editing.Set(false) })
				}
				ui.Button(o.w("save")).Style(o.primary(), s.Height(34), s.FontSize(13), s.PaddingX(14)).Disabled(func() bool { return strings.TrimSpace(n.draft.Get()) == "" }).OnClick(func() {
					n.saved.Set(n.draft.Peek())
					n.draft.Set("")
					n.editing.Set(false)
				})
			})
		})
		ui.Column().Style(s.MarginTop(16), s.PaddingTop(16), s.BorderColor(t.Faint.Color), s.BorderWidth(1, 0, 0, 0), s.FontSize(font), s.LineHeight(line)).Children(func() {
			ui.Dynamic(func() {
				if !o.example.Get() {
					ui.Button("").Label(o.w("show")).Style(o.raised(), s.Height(40), s.Width(s.Fill)).OnClick(func() { o.example.Set(true) }).Children(func() {
						photo()
						ui.Text(o.w("show"))
						o.icon("reply", 16)
					})
					return
				}
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.FontSize(14)).Children(func() {
					photo()
					for _, p := range o.resources.Personas[lang] {
						if p.ID == "reading-partner" {
							ui.Text(p.Name)
							break
						}
					}
					ui.Text(o.w("example")).Style(s.FontSize(12), s.TextColor(t.Link.Color))
					ui.Spacer()
					ui.Button(o.w("hide")).Style(ghost).OnClick(func() { o.example.Set(false) })
				})
				ui.Text(o.w("passages."+id+".question")).Style(s.FontWeight(500), s.MarginTop(12), s.MarginBottom(8))
				ui.Text(o.w("passages." + id + ".answer"))
			})
		})
	})
	ui.Show(o.example.Get, func() {
		ui.Text(o.w("aiNote")).Style(s.MarginTop(16), s.MarginX(6), s.FontSize(13), s.LineHeight(1.75), s.TextColor(t.Muted.Color))
	})
}
