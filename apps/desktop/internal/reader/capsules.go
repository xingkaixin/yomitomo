package reader

import (
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type dockCorner struct{ right, top bool }

func (v *View) capsules() {
	docked, w, t := v.windows.docked, v.words, v.theme
	corner := ui.NewSignal(dockCorner{})
	expanded := ui.NewSignal(false)
	window, viewport := ui.Current().Size(), v.viewport.Size()
	ui.Show(func() bool { return len(docked.Get()) > 0 }, func() {
		group := ui.Column().Label(w.T("discussion.capsules.minimized"))
		size := group.Size()
		drag := ui.NewSignal[*ui.Point](nil)
		top := func() float32 { return window.Get().Height - viewport.Get().Height + 18 }
		bottom := func() float32 { return window.Get().Height - size.Get().Height - 18 }
		right := func() float32 { return window.Get().Width - size.Get().Width - 18 }
		left := func() float32 {
			if p := drag.Get(); p != nil {
				return p.X
			}
			if corner.Get().right {
				return right()
			}
			return 18
		}
		y := func() float32 {
			if p := drag.Get(); p != nil {
				return p.Y
			}
			if corner.Get().top {
				return top()
			}
			return bottom()
		}
		dock := func(c dockCorner) {
			corner.Set(c)
			drag.Set(nil)
			v.sound("discussion.capsule_dock")
		}
		var start, offset ui.Point
		var moved, canceled bool
		click := func(fn func()) func() {
			return func() {
				if !moved {
					fn()
				}
				moved = false
			}
		}
		pointer := func(e ui.PointerEvent) {
			if e.Button != 0 {
				return
			}
			switch e.Kind {
			case ui.PointerPress:
				start = e.Window
				offset = ui.Point{X: start.X - left(), Y: start.Y - y()}
				moved, canceled = false, false
			case ui.PointerMove:
				if canceled || (!moved && math.Hypot(float64(e.Window.X-start.X), float64(e.Window.Y-start.Y)) < 5) {
					return
				}
				moved = true
				drag.Set(&ui.Point{X: max(18, min(e.Window.X-offset.X, right())), Y: max(top(), min(e.Window.Y-offset.Y, bottom()))})
			case ui.PointerRelease:
				if moved {
					ui.Current().Post(func() { moved = false })
				}
				if p := drag.Peek(); p != nil {
					dock(dockCorner{right: p.X > (18+right())/2, top: p.Y < (top()+bottom())/2})
				}
			case ui.PointerCancel:
				moved = false
				drag.Set(nil)
			}
		}
		key := func(k ui.KeyEvent) bool {
			c := corner.Peek()
			switch k.Key {
			case ui.KeyLeft, ui.KeyRight:
				c.right = k.Key == ui.KeyRight
			case ui.KeyUp, ui.KeyDown:
				c.top = k.Key == ui.KeyUp
			case ui.KeyEscape:
				if drag.Peek() == nil {
					return false
				}
				canceled = true
				drag.Set(nil)
				return true
			default:
				return false
			}
			dock(c)
			return true
		}
		group.Style(s.Position(s.Absolute), s.Left(left), s.Top(y), s.Align(s.Start), s.Gap(8), s.MaxHeight(func() float32 { return viewport.Get().Height - 36 })).OnKey(key).Children(func() {
			ui.Dynamic(func() {
				ids := docked.Get()
				many := len(ids) >= 5
				collapsed := many && !expanded.Get()
				header := ui.Row().Focusable().Label(w.T("discussion.capsules.move")).Tooltip(w.T("discussion.capsules.move")).OnPointer(pointer)
				if collapsed {
					header.OnClick(click(func() { expanded.Set(true) }))
				}
				header.Style(v.panelStyle(), s.Cursor(s.CursorGrab), s.Height(32), s.Padding(0, 10), s.Radius(10), s.Gap(8), s.FontSize(13), s.FontWeight(s.Semibold)).Children(func() {
					ui.Text(w.T("discussion.capsules.collapsed"))
					ui.Text(strconv.Itoa(len(ids))).Style(s.TextColor(t.Link.Color))
					ui.Icon(v.resources.Symbols["more"].SVG).Style(s.Width(16), s.Height(16))
					if many && !collapsed {
						v.iconButton(v.resources.Symbols["minimize"], w.T("discussion.capsules.collapse")).OnClick(func() { expanded.Set(false) })
					}
				})
				if collapsed {
					return
				}
				ui.ScrollView().Style(s.Width(250), s.Height(func() float32 { return min(float32(58+52*(len(ids)-1)), viewport.Get().Height-76) }), s.Align(s.Start)).Children(func() {
					for i, id := range ids {
						rec := v.findMark(id)
						quote := strings.TrimSpace(rec.anchor.Exact)
						if quote == "" {
							quote = w.T("discussion.fallbackQuote")
						}
						ideas := 0
						for _, c := range rec.record.Comments {
							if c.ReplyTo == "" {
								ideas++
							}
						}
						ui.Button("").Label(w.T("discussion.capsules.open", "quote", quote)).OnPointer(pointer).OnClick(click(func() {
							v.openDiscussion(id)
						})).Style(v.buttonStyle(), v.panelStyle(), s.Width(232), s.Height(58), s.NoShrink(true), s.MarginLeft(float32(min(2, i)*9)), s.MarginBottom(-6), s.Align(s.Start), s.Padding(8, 12), s.Radius(9, 4, 4, 9), s.Cursor(s.CursorGrab)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								ui.Text(quote).Style(s.MaxLines(1), s.FontWeight(s.Medium), s.FontSize(13))
								ui.Text(w.T("discussion.capsules.summary", "ideas", ideas, "replies", len(rec.record.Comments)-ideas)).Style(s.FontSize(12), s.TextColor(t.Muted.Color))
							})
						})
					}
				})
			})
		})
	})
}
