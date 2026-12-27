package native

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type noticeTone string

const (
	noticeError   noticeTone = "error"
	noticeInfo    noticeTone = "info"
	noticeSuccess noticeTone = "success"
	noticeWarning noticeTone = "warning"
)

type notice struct {
	tone          noticeTone
	title, detail string
	done          *ui.Signal[int]
	total         int
}

func (a *App) notify(tone noticeTone, title string, detail ...string) {
	n := &notice{tone: tone, title: title, detail: strings.Join(detail, " · ")}
	a.notice.Set(n)
	if !a.locked.Peek() {
		a.ctx.Announce(n.label())
		if tone != noticeInfo {
			a.sound("island." + string(tone))
		}
	}
}

func (n *notice) label() string {
	if n.detail == "" {
		return n.title
	}
	return n.title + "\n" + n.detail
}

func (n *notice) progress() float32 {
	completed := n.done.Get()
	if completed == 0 {
		return .05
	}
	return min(.98, float32(completed)/float32(n.total))
}

func (a *App) notices() {
	var hadResult bool
	ui.DynamicOn(func() *notice {
		if result := a.notice.Get(); result != nil {
			return result
		}
		return a.dropping.Get()
	}, func(n *notice) {
		if n != nil {
			a.showNotice(n, hadResult && n.done != nil)
		}
		hadResult = n != nil && n.done == nil
	})
}

func (a *App) showNotice(n *notice, resume bool) {
	t := a.theme
	icon, color, hold := "about", t.MutedForeground.Color, 2600*time.Millisecond
	switch n.tone {
	case noticeError:
		icon, color, hold = "noticeError", t.Error.Color, 6*time.Second
	case noticeWarning:
		icon, color, hold = "noticeWarning", t.Warning.Color, 4*time.Second
	case noticeSuccess:
		icon, color = "noticeSuccess", t.Success.Color
	}
	if n.done != nil {
		hold = 2200 * time.Millisecond
	}
	type phase struct{ compact, hover bool }
	state := ui.NewSignal(phase{compact: resume})
	toggle := func() {
		next := state.Peek()
		next.compact = !next.compact
		state.Set(next)
	}
	ui.Watch(state.Get, func(next, prev phase) {
		if next.hover || next.compact && n.done != nil {
			return
		}
		delay := hold
		if next.compact {
			delay = 4 * time.Second
		}
		if prev.hover {
			delay = 1600 * time.Millisecond
		}
		ui.OnCleanup(a.ctx.After(delay, func() {
			if next.compact {
				a.notice.Set(nil)
			} else {
				toggle()
			}
		}))
	})

	top := float32(16)
	if runtime.GOOS == "windows" {
		top = 44
	}
	compact := func() bool { return state.Get().compact }
	ui.ButtonBase().Label(func() string {
		if compact() {
			return n.title
		}
		return n.label()
	}).
		OnClick(toggle).OnHover(func(hover bool) { state.Set(phase{state.Peek().compact, hover}) }).
		Style(s.Position(s.Absolute), s.Top(top), s.Left(s.Percent(50)), s.TranslatePercent(-50, 0), s.Padding(0), s.Gap(0),
			s.Radius(24), s.Cursor(s.CursorPointer), s.TextColor(t.Foreground.Color), s.FocusVisible(s.Background(t.Link.Color)),
			s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: t.Shadow.Alpha(.12)}, s.BoxShadow{Y: 24, Blur: 48, Spread: -12, Color: t.Shadow.Alpha(.2)})).
		Children(func() {
			ui.DynamicOn(compact, func(small bool) {
				size, radius := float32(22), float32(24)
				body := ui.Row().Style(s.Align(s.Center), s.BorderWidth(1), s.BorderColor(t.Stroke.Color))
				if small {
					size, radius = 16, 17
					body.Style(s.MaxWidth(280), s.Height(34), s.Gap(8), s.Padding(0, 13, 0, 9))
				} else {
					body.Style(s.Width(380), s.Gap(12), s.Padding(12, 13))
				}
				body.Style(s.Radius(radius), s.Background(t.Raised.Top.Color)).Draw(func(p *ui.Painter, r ui.Rect) {
					p.FillGradient(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, ui.LinearGradient{From: t.Raised.Top.Color, To: t.Raised.Bottom.Color, Angle: 180}, radius-1)
				}).Children(func() {
					if n.done != nil {
						ui.Box().Style(s.Width(size), s.Height(size), s.Rotate(-90), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
							ring := new(ui.Path).Circle(r.X+r.W/2, r.Y+r.H/2, (size-3)/2)
							p.StrokePath(ring, 2.2, t.Ink.Alpha(.16))
							p.StrokePath(ring.Trim(0, n.progress()), 2.2, t.Foreground.Color)
						})
					} else {
						ui.Icon(a.resources.Symbols[icon].SVG).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.TextColor(color))
					}
					if small {
						ui.Text(n.title).Style(s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Medium), s.MaxLines(1))
						if n.done != nil {
							ui.Text(func() string {
								if n.done.Get() == 0 {
									return ""
								}
								return fmt.Sprintf("%d/%d", n.done.Get(), n.total)
							}).Style(s.NoShrink(true), s.FontSize(12), s.TextColor(t.MutedForeground.Color))
						}
						return
					}
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(n.title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.FixedLineHeight(18.9))
						if n.detail != "" {
							ui.Text(n.detail).Tooltip(n.detail).Style(s.FontSize(12), s.TextColor(t.MutedForeground.Color), s.FixedLineHeight(17.4), s.MaxLines(2))
						}
						if n.done != nil {
							ui.ProgressBar(func() float64 { return float64(n.progress()) }).Style(s.Height(3), s.MarginTop(6), s.Radius(2), s.Background(t.Ink.Alpha(.08)), s.TextColor(t.Foreground.Color))
						}
					})
				})
			})
		})
}
