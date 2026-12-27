package native

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (a *App) volumeControl(cfg store.ResolvedAppSettings, label string) {
	const width, knob = 236, 32
	const travel = width - knob - 8
	t, enabled := a.theme, cfg.SoundEffectsEnabled
	saved := math.Round(cfg.SoundEffectsVolume * 100)
	value := ui.NewSignal(saved)
	shown := ui.NewAnimated(float32(saved), ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut})
	center := func() float32 { return 20 + shown.Get()*travel/100 }
	display := func() string { return a.t("settings.general.soundVolumeValue", "value", int(value.Get())) }
	dragging, over, keyboard := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	active := func() bool { return enabled && (dragging.Get() || over.Get() || keyboard.Get()) }
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true), s.Font("JetBrains Mono"), s.FontSize(12), s.FontWeight(s.Medium)).Children(func() {
		bar := ui.Box().Focusable().Role(ui.RoleSlider).Label(label).Range(0, 100, value).Step(5).Disabled(!enabled).
			Style(s.Width(width), s.Height(40), s.Radius(20), s.Cursor(s.CursorPointer), s.Disabled(s.Opacity(.48)), s.Focused(s.Shadow(s.BoxShadow{Spread: 1, Color: t.Muted.Alpha(.4)})))
		bar.Draw(func(p *ui.Painter, b ui.Rect) {
			x := center()
			p.FillGradient(b, ui.LinearGradient{From: t.Well.Color, To: t.WellBottom.Color, Angle: 180}, 20)
			p.Border(b, t.Faint.Color, 1, 20)
			p.Clip(ui.Rect{X: b.X, Y: b.Y, W: x, H: b.H}, 0, func() { p.Fill(b, t.Foreground.Alpha(.06), 20) })
			for i := 0; i <= 20; i++ {
				pos := 14 + 10.4*float32(i)
				if pos > x-19.5 && pos < x+19.5 {
					continue
				}
				h, w, ink := float32(2.5), float32(2), t.Foreground.Alpha(.2)
				if enabled && pos < x {
					taper := min(1, .4+(x-16-pos)/10.4*.28)
					h = max(4, (7+shown.Get()*.05)*(.78+.22*float32(math.Sin(float64(i)*.85+.6)))*taper)
					w, ink = 2.5, t.Foreground.Color
				}
				p.Fill(ui.Rect{X: b.X + pos - w/2, Y: b.Y + 20 - h/2, W: w, H: h}, ink, w/2)
			}
		})
		ui.Effect(func() { shown.Get(); bar.Repaint() })
		bar.Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(4), s.Left(func() float32 { return center() - 16 }), s.Width(knob), s.Height(knob), s.Radius(11), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Hex("#faf7f2")),
				s.Shadow(s.BoxShadow{Y: 5, Blur: 12, Color: t.Shadow.Alpha(.24)}, s.BoxShadow{Y: 1.5, Blur: 3, Color: t.Shadow.Alpha(.24)})).Draw(func(p *ui.Painter, b ui.Rect) {
				p.FillConicGradient(b, ui.ConicGradient{Stops: volumeRim, Angle: shown.Get() * 3.6}, 11)
				p.FillGradient(ui.Rect{X: b.X + 2.5, Y: b.Y + 2.5, W: 27, H: 27}, ui.LinearGradient{From: s.Hex("#47423b"), To: s.Hex("#1f1d19"), Angle: 180}, 8.5)
			}).Children(func() {
				ui.Dynamic(func() {
					if !enabled || value.Get() == 0 {
						a.icon("mute", 15)
					} else {
						a.icon("volume", 15)
					}
				})
			})
			ui.Show(active, func() {
				ui.Box().AccessHidden(true).IgnoreInput(true).Style(s.Position(s.Absolute), s.Bottom(50), s.Left(center), s.TranslatePercent(-50, 0), s.MinWidth(48), s.Height(28), s.PaddingX(8), s.Justify(s.Center), s.Align(s.Center), s.Radius(8), s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color)).Children(func() { ui.Text(display) })
			})
		})
		ui.Text(display).Style(s.MinWidth(36), s.LineHeight(1), s.TextAlign(s.End), s.TextColor(func() s.Color {
			if active() {
				return t.Foreground.Color
			}
			if !enabled {
				return t.MutedForeground.Alpha(.45)
			}
			return t.MutedForeground.Color
		}))
		if !enabled {
			return
		}
		var lastTick time.Time
		update := func(v float64) {
			next := max(0, min(100, math.Round(v)))
			if next == value.Peek() {
				return
			}
			value.Set(next)
			shown.Set(float32(next))
			if time.Since(lastTick) >= 30*time.Millisecond {
				cfg.SoundEffectsVolume = next / 100
				a.resources.PlaySound("ui.slider_tick", cfg)
				lastTick = time.Now()
			}
		}
		commit := func() {
			v := value.Peek()
			if v == saved {
				return
			}
			if _, err := a.invoke("settings:save", map[string]float64{"soundEffectsVolume": v / 100}); err != nil {
				value.Set(saved)
				shown.Set(float32(saved))
				a.notify(noticeError, a.t("common.saveFailed"))
				return
			}
			saved = v
			a.data.Peek().Settings.SoundEffectsVolume = v / 100
			a.sound("settings.sound_preview")
		}
		var offset float32
		bar.OnHover(func(on bool) {
			if !on {
				over.Set(false)
			}
		}).OnPointerMove(func(x, y float32) { over.Set(x >= center()-16 && x <= center()+16 && y >= 4 && y <= 36) })
		bar.OnPointer(func(e ui.PointerEvent) {
			if e.Button != 0 {
				return
			}
			if e.Kind == ui.PointerPress {
				bar.Focus()
				offset = e.X - center()
				if offset < -16 || offset > 16 {
					offset = 0
				}
				dragging.Set(true)
			}
			if !dragging.Peek() {
				return
			}
			if e.Kind != ui.PointerCancel {
				update(float64(e.X-20-offset) * 100 / travel)
			}
			if e.Kind == ui.PointerRelease || e.Kind == ui.PointerCancel {
				dragging.Set(false)
				commit()
			}
		})
		var hide func()
		var held ui.Key
		ui.OnCleanup(func() {
			if hide != nil {
				hide()
			}
		})
		bar.OnKey(func(k ui.KeyEvent) bool {
			step := float64(5)
			if k.Mods&ui.Shift != 0 {
				step = 1
			}
			v := value.Peek()
			switch k.Key {
			case ui.KeyLeft, ui.KeyDown:
				v -= step
			case ui.KeyRight, ui.KeyUp:
				v += step
			case ui.KeyPageDown:
				v -= 20
			case ui.KeyPageUp:
				v += 20
			case ui.KeyHome:
				v = 0
			case ui.KeyEnd:
				v = 100
			default:
				return false
			}
			update(v)
			// MyGo maps accessibility increments to a key event without a key-up.
			if a.ctx.KeyDown(k.Key) {
				held = k.Key
			} else {
				commit()
			}
			keyboard.Set(true)
			if hide != nil {
				hide()
			}
			hide = a.ctx.After(650*time.Millisecond, func() { keyboard.Set(false) })
			return true
		}).OnKeyUp(func(k ui.KeyEvent) bool {
			if held != k.Key || held == ui.KeyUnknown {
				return false
			}
			held = ui.KeyUnknown
			commit()
			return true
		}).OnFocusLeave(func() { held = ui.KeyUnknown; keyboard.Set(false); commit() })
	})
}

var volumeRim = []ui.GradientStop{
	{Color: s.Hex("#f6f1e8")}, {At: .12, Color: s.Hex("#c9b8a1")}, {At: .24, Color: s.Hex("#2a2621")}, {At: .34, Color: s.Hex("#d9785f")}, {At: .44, Color: s.Hex("#f4ede2")},
	{At: .56, Color: s.Hex("#464038")}, {At: .68, Color: s.Hex("#e3cba8")}, {At: .76, Color: s.Hex("#ffffff")}, {At: .88, Color: s.Hex("#2d2924")}, {At: 1, Color: s.Hex("#f6f1e8")},
}
