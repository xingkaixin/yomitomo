package native

import (
	"bytes"
	"io/fs"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type onboarding struct {
	peek *ui.Animated
	*App
	reading, example, importing, confirming, playing *ui.Signal[bool]
	selected                                         *ui.Signal[string]
	notes                                            map[string]*sampleNote
	music                                            *audio.Player
	cover, rabbit                                    *ui.Bitmap
}

func (a *App) mediaImage(name string) *ui.Bitmap {
	raw, err := fs.ReadFile(a.resources.Files, a.resources.Media[name])
	if err != nil {
		return nil
	}
	img, _ := ui.DecodeBitmap(raw)
	return img
}

func (a *App) newOnboarding() *onboarding {
	o := &onboarding{App: a, reading: ui.NewSignal(false), example: ui.NewSignal(false), importing: ui.NewSignal(false),
		confirming: ui.NewSignal(false), playing: ui.NewSignal(false), selected: ui.NewSignal(""), notes: map[string]*sampleNote{},
		cover: a.mediaImage("night.webp"), rabbit: a.mediaImage("rabbit-peek.webp")}
	if font, err := fs.ReadFile(a.resources.Files, "styles/assets/fonts/Fraunces-VariableFont.ttf"); err == nil {
		_ = ui.RegisterFont(font, "")
	}
	o.peek = ui.NewAnimated(1, ui.Animation{Delay: 96 * time.Millisecond, Duration: 704 * time.Millisecond})
	ui.OnFrame(func(ui.Frame) bool { o.peek.Set(0); return false })
	ui.OnCleanup(o.stopMusic)
	return o
}

func (o *onboarding) stopMusic() {
	if o.music != nil {
		o.music.Close()
		o.music = nil
	}
}

func (o *onboarding) toggleMusic(volume float64) {
	if o.playing.Peek() {
		o.music.Pause()
		o.playing.Set(false)
		return
	}
	if o.music == nil {
		data, err := fs.ReadFile(o.resources.Files, o.resources.Media["onboarding-bgm.m4a"])
		if err != nil {
			return
		}
		player, err := audio.OpenStream(bytes.NewReader(data))
		if err != nil {
			return
		}
		o.music = player.SetLoop(true).SetVolume(volume * .72)
	}
	o.music.Play()
	o.playing.Set(true)
}

func (o *onboarding) w(key string) string { return o.t("onboarding." + key) }

func (o *onboarding) finish(command string) {
	if !o.setting("onboardingCompletedAt", store.NowISO()) {
		o.notice.Set(o.w("enterFailed"))
		return
	}
	o.stopMusic()
	o.cover, o.rabbit, o.notes = nil, nil, nil
	if command != "" {
		o.Command(command)
	}
}

func (o *onboarding) show(cfg store.ResolvedAppSettings, dark bool) {
	win := ui.Current().Size()
	t := o.theme
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.FontSize(15), s.Background(t.Desk.Color)).Draw(func(p *ui.Painter, b ui.Rect) {
		p.FillRadialGradient(b, ui.RadialGradient{Center: ui.Point{X: .27, Y: .28}, Stops: []ui.GradientStop{{Color: t.SurfaceTop.Alpha(.68)}, {Color: t.SurfaceTop.Alpha(0), At: .68}}}, 0)
		shade := t.Shadow.Alpha(.045)
		p.FillGradient(b, ui.LinearGradient{Angle: 121, Stops: []ui.GradientStop{
			{Color: shade, At: .04}, {Color: shade.Alpha(0), At: .14}, {Color: shade.Alpha(0), At: .19}, {Color: shade, At: .245},
			{Color: shade.Alpha(0), At: .31}, {Color: shade.Alpha(0), At: .56}, {Color: shade, At: .63},
			{Color: shade.Alpha(0), At: .69}, {Color: shade, At: .8},
		}}, 0)
	}).Children(func() {
		ui.Dynamic(func() {
			width, height := win.Get().Width, win.Get().Height
			small := height <= 740 || width <= 1100
			gutter, top, bottom := min(80, max(32, .045*width)), float32(40), float32(30)
			if small {
				gutter, top, bottom = .04*width, 36, 22
			}
			reading := o.reading.Get()
			ui.Column().Style(s.MinHeight(height), s.Width(s.Fill), s.NoShrink(true), s.Padding(0, gutter, bottom)).Children(func() {
				ui.Row().DragWindow().Style(s.Align(s.Center), s.PaddingTop(top), s.Gap(16)).Children(func() {
					if reading {
						o.action("back", o.w("back"), o.flat(), func() { o.reading.Set(false) })
						ui.Text("Yomitomo　/　"+o.w("sample")).Style(s.FontSize(13), s.TextColor(t.Muted.Color), s.BorderColor(t.Faint.Color), s.BorderWidth(0, 0, 0, 1), s.PaddingLeft(16))
					} else {
						ui.Text("Yomitomo").Style(s.Font("Fraunces, "+t.Serif), s.FontSize(26), s.FontWeight(s.Regular), s.LineHeight(1.2), s.LetterSpacing(-1.2))
					}
					ui.Spacer()
					o.tools(cfg, dark)
				})
				ui.Spacer()
				if reading {
					o.sample(cfg.UILanguage, width, width-2*gutter, small)
				} else {
					o.desk(cfg.UILanguage, width, height, width-2*gutter, small, dark)
				}
				ui.Spacer()
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.TextColor(t.Muted.Color), s.FontSize(13)).Children(func() {
					o.icon("local", 17)
					if reading {
						ui.Text(o.w("temporary"))
					} else {
						ui.Text(o.w("local"))
					}
					ui.Spacer()
					ui.Text(o.notice.Get).Style(s.TextColor(t.Danger.Color), s.MaxLines(2))
					if reading {
						o.action("add", o.w("import"), o.flat(), func() { o.importing.Set(true) })
						o.action("", o.w("library"), o.primary(), func() { o.finish("") })
					} else {
						ui.Button("").Label(o.w("enter")).Style(o.flat(), s.Height(40), s.PaddingX(16), s.MarginRight(-10), s.Gap(8), s.TextColor(t.Ink.Color)).OnClick(func() { o.finish("") }).Children(func() { ui.Text(o.w("enter")); o.icon("reply", 18) })
					}
				})
			})
		})
	})
	ui.Dialog(o.importing, func(panel ui.Element) {
		panel.Style(o.panel(), s.Width(424), s.Padding(22), s.Gap(16), s.Radius(16))
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			ui.Text(o.w("import")).Style(s.FontWeight(s.Semibold), s.FontSize(18))
			ui.Spacer()
			o.iconButton("close", o.t("common.cancel"), func() { o.importing.Set(false) })
		})
		ui.Column().Children(func() { o.imports(cfg.UILanguage, 54) })
	})
}

func (o *onboarding) action(symbol, label string, style s.Attr, click func()) ui.Element {
	return ui.Button("").Label(label).Style(style, s.Height(40), s.PaddingX(16), s.Gap(8), s.Radius(10)).OnClick(click).Children(func() {
		if symbol != "" {
			o.icon(symbol, 18)
		}
		ui.Text(label)
	})
}

func (o *onboarding) tools(cfg store.ResolvedAppSettings, dark bool) {
	t := o.theme
	btn := s.Of(o.flat(), s.Width(36), s.Height(36), s.Padding(0))
	ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
		if cfg.SoundEffectsEnabled && cfg.SoundEffectsVolume > 0 {
			ui.Dynamic(func() {
				icon, label := "mute", o.w("unmuteMusic")
				if o.playing.Get() {
					icon, label = "volume", o.w("muteMusic")
				}
				o.iconButton(icon, label, func() { o.toggleMusic(cfg.SoundEffectsVolume) }).Style(btn)
			})
		}
		next := "dark"
		if dark {
			next = "light"
		}
		o.iconButton(next, o.w(next), func() { o.setting("themeId", next) }).Style(btn)
		ui.Box().Style(s.Width(1), s.Height(15), s.Background(t.Edge.Color), s.MarginX(5))
		lang := cfg.UILanguage
		names := map[string]string{"en": "English", "zh-CN": "简体中文", "ja": "日本語"}
		open := ui.NewSignal(false)
		b := ui.Button("").Label(o.t("settings.general.languageTitle")).Style(o.flat(), s.Height(36), s.Gap(9), s.PaddingX(10)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			o.icon("web", 18)
			ui.Text(names[lang])
			o.icon("down", 16)
		})
		ui.Popover(b, open, func(panel ui.Element) {
			panel.Style(o.panel(), s.MinWidth(128))
			for _, id := range []string{"zh-CN", "en", "ja"} {
				o.menuItem("", names[id], func() {
					open.Set(false)
					if id != lang && !o.setting("uiLanguage", id) {
						o.notice.Set(o.w("languageFailed"))
					}
				}).Style(o.tab(func() bool { return lang == id }), s.Justify(s.Start))
			}
		}, ui.Placement{Align: s.End})
	})
}

func (o *onboarding) imports(language string, height float32) {
	t := o.theme
	for _, kind := range []string{"ebook", "pdf", "web"} {
		label := o.t("library.empty.entry." + kind + "Title")
		ui.Button("").Label(label).Style(o.flat(), s.Height(height), s.PaddingX(12), s.Width(s.Fill), s.Gap(14), s.FontSize(15), s.Justify(s.Start), s.TextColor(t.Ink.Color), s.Hover(s.Background(t.Panel.Color))).OnClick(func() { o.finish("import-" + kind) }).Children(func() {
			symbol := kind
			if kind == "web" {
				symbol = "link"
			}
			o.icon(symbol, 20)
			ui.Text(label)
			ui.Spacer()
			if kind == "ebook" && language != "ja" {
				ui.Text("EPUB / AZW3 / MOBI").Style(s.FontSize(12), s.TextColor(t.Muted.Color))
			}
			o.icon("reply", 16)
		})
	}
}

func (o *onboarding) desk(language string, width, height, space float32, small, dark bool) {
	t := o.theme
	left, right, pad := float32(.48), float32(.41), float32(16)
	top, bottom, h := float32(52), float32(36), float32(54)
	large := min(46, max(36, width*.0345))
	tracking := large * .02
	if language != "zh-CN" {
		large = min(41, max(32, width*.031))
		tracking = -.02 * large
	}
	size := min(width*.286, height*.425, 352)
	sub, gap, after, divider := float32(16), float32(14), float32(30), float32(29)
	if small {
		left, right, pad, top, bottom, h = .44, .44, .03*width, 38, 18, 50
		sub, gap, after, divider = 15, 12, 23, 22
		size = min(width*.286, height*.43, 352)
	}
	inner := min(1000, space) - 2*pad
	ui.Row().Style(s.Width(inner), s.MarginTop(top), s.MarginBottom(bottom), s.AlignSelf(s.Center), s.Align(s.Center), s.Justify(s.SpaceBetween), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Width(inner*left), s.PaddingTop(40), s.Align(s.Center)).Children(func() { o.bookCover(size, dark) })
		ui.Column().Style(s.Width(inner * right)).Children(func() {
			heading := s.Of(s.Font(t.Serif), s.FontSize(large), s.FontWeight(s.Regular), s.LetterSpacing(tracking), s.LineHeight(1.35), s.Balance(true))
			lines := ui.Current().ShapeText(o.w("title"), heading, inner*right).Lines
			ui.Text(o.w("title")).Style(heading, s.Height(large*1.35*float32(len(lines))))
			ui.Text(o.w("description")).Style(s.FontSize(sub), s.LineHeight(1.8), s.TextColor(t.Muted.Color), s.MarginTop(gap), s.MarginBottom(after))
			o.action("reading", o.w("open"), o.primary(), func() { o.reading.Set(true) }).Style(s.Width(s.Fill), s.Height(52), s.FontSize(16), s.Gap(12))
			ui.Row().Style(s.Gap(14), s.MarginTop(divider), s.MarginBottom(11), s.Height(19.5), s.Align(s.Center), s.TextColor(t.Muted.Color), s.FontSize(13)).Children(func() {
				line := func() { ui.Box().Style(s.Grow(1), s.Height(1), s.Background(t.Faint.Color)) }
				line()
				ui.Text(o.w("orImport"))
				line()
			})
			o.imports(language, h)
		})
	})
}

func (o *onboarding) bookCover(w float32, dark bool) {
	h := w / .733
	ink := s.Hex("#fff1cb")
	button := ui.Button("").Label(o.w("open")).OnClick(func() { o.reading.Set(true) }).Style(
		s.Width(w), s.Height(h), s.Padding(0), s.BorderWidth(0), s.Radius(w*.03, w*.015, w*.015, w*.03),
		s.Background(s.Hex("#751d0e")), s.Perspective(1600), s.Rotate(-7), s.RotateY(7),
		s.Shadow(s.BoxShadow{X: -2, Y: 4, Blur: 4, Color: s.Hex("#2d0e0130")}, s.BoxShadow{Y: 14, Blur: 10, Spread: -6, Color: s.Hex("#2d0e0161")}, s.BoxShadow{X: 2, Y: 27, Blur: 34, Spread: -9, Color: s.Hex("#36140057")}, s.BoxShadow{X: 9, Y: 48, Blur: 72, Spread: -17, Color: s.Hex("#3d240933")}),
		s.Hover(s.Y(-5), s.Rotate(-4), s.RotateY(4)), s.Pressed(s.Rotate(-5), s.Scale(.99)),
		ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 550 * time.Millisecond}}))
	button.Children(func() {
		if o.rabbit != nil {
			ui.Image(o.rabbit).Fit(ui.Contain).Style(s.Position(s.Absolute), s.Right(.04*w), s.Bottom(h*1.03), s.Width(w*.36), s.Height(w*.36*646/960), s.Y(func() float32 { return w * .36 * 646 / 960 * .94 * o.peek.Get() }))
		}
		ui.Box().Style(s.Position(s.Absolute), s.Left(w*.74), s.Top(h*.99), s.Width(w*.074), s.Height(h*.1), s.Skew(-6, 0)).Draw(func(p *ui.Painter, r ui.Rect) {
			var ribbon ui.Path
			ribbon.MoveTo(r.X, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X+r.W/2, r.Y+r.H*.82).LineTo(r.X, r.Y+r.H).Close()
			p.FillPathGradient(&ribbon, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: s.Hex("#762115")}, {At: .5, Color: s.Hex("#c43320")}, {At: 1, Color: s.Hex("#8d2317")}}})
		})
		ui.Box().Style(s.Position(s.Absolute), s.Left(w*.02), s.Right(w*.006), s.Top(0), s.Bottom(h*.007), s.Background(s.Hex("#ead5ac")), s.Radius(w*.014)).Draw(func(p *ui.Painter, r ui.Rect) {
			for y := r.Y + r.H - 1; y > r.Y+r.H-h*.035; y -= 3 {
				p.Line(r.X+4, y, r.X+r.W-2, y, 1, s.Hex("#b9a084"))
			}
		})
		ui.Box().Style(s.Position(s.Absolute), s.Left(-.006*w), s.Top(-.03*h), s.Width(w*1.006), s.Height(h), s.Radius(.026*w, .012*w, .01*w, .02*w),
			s.Background(s.Hex("#c82814")), s.Overflow(s.Clip), s.TextColor(ink), s.Shadow(s.BoxShadow{Y: 2, Blur: 3, Color: s.Hex("#40100175")})).Children(func() {
			if o.cover != nil {
				ui.Image(o.cover).Fit(ui.Cover).Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill))
			}
			vertical := func(text string, x, y, size, tracking float32) {
				ui.Column().Style(s.Position(s.Absolute), s.Left(w*x), s.Top(h*y), s.Font(o.theme.Serif), s.FontWeight(s.Regular), s.FontSize(w*size), s.LineHeight(1), s.Gap(tracking*size*w)).Children(func() {
					for _, ch := range text {
						ui.Text(string(ch)).Style(s.Height(size*w), s.NoShrink(true), s.Y(-.2*size*w))
					}
				})
			}
			vertical("记承天寺夜游", .21, .108, .112, .17)
			vertical("苏轼", .13, .115, .0415, .28)
			ui.Text("Yomitomo").Style(s.Position(s.Absolute), s.Left(w*.14), s.Bottom(h*.065), s.Font("Fraunces, "+o.theme.Serif), s.FontSize(w*.045), s.FontWeight(s.Regular), s.LetterSpacing(-.04*w*.045))
		}).DrawOver(func(p *ui.Painter, b ui.Rect) {
			p.FillGradient(b, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: s.Hex("#32040085")}, {At: .01, Color: s.Hex("#ffffff22")}, {At: .02, Color: s.Hex("#ffffff11")}, {At: .055, Color: s.Hex("#39050033")}, {At: .064, Color: s.Hex("#3d03006e")}, {At: .071, Color: s.Hex("#ffffff22")}, {At: .085, Color: s.Transparent}, {At: .99, Color: s.Transparent}, {At: 1, Color: s.Hex("#17050029")},
			}}, 3)
			if dark {
				p.Fill(b, s.Hex("#0000002b"), 4)
			}
		})
	})
}
