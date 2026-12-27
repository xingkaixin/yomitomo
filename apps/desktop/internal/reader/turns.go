package reader

import (
	"math"
	"regexp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type conversationTurn struct {
	row                     ui.Element
	question, answer, badge string
}

type turns []conversationTurn

func (list *turns) add(row ui.Element, user bool, text, badge string) {
	if user {
		*list = append(*list, conversationTurn{row: row, question: text})
	} else if n := len(*list); n > 0 {
		last := &(*list)[n-1]
		if last.answer == "" && last.badge == "" {
			last.answer, last.badge = text, badge
		}
	}
}

func (v *View) messageList(style s.Attr, render func(*turns)) *ui.ScrollState {
	scroll := ui.NewScrollState()
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Dynamic(func() {
			var list turns
			area := ui.ScrollView().TrackScroll(scroll).Style(s.Grow(1), s.MinHeight(0), style)
			area.Children(func() { render(&list) })
			if len(list) >= 3 {
				ui.Show(func() bool { return scroll.MaxY() > 48 }, func() { v.turnRail(area, scroll, list) })
			}
		})
	})
	return scroll
}

func scrollConversation(scroll *ui.ScrollState, target float32) {
	if ui.Current().Preferences().ReduceMotion {
		scroll.ScrollTo(0, target)
	} else {
		scroll.ScrollTo(0, target, ui.Smooth)
	}
}

func (v *View) turnRail(area ui.Element, scroll *ui.ScrollState, list turns) {
	ctx, t := ui.Current(), v.theme
	recent := ui.NewSignal(false)
	ui.Watch(scroll.Y, func(y, previous float32) {
		if y == previous {
			return
		}
		recent.Set(true)
		ui.OnCleanup(ctx.After(900*time.Millisecond, func() { recent.Set(false) }))
	})
	pointer := ui.NewSignal(float32(-1))
	hovered := ui.NewSignal(-1)
	rail := ui.Column().AccessHidden(true).Style(s.Position(s.Absolute), s.Top(10), s.Right(2), s.Bottom(10), s.Width(26),
		s.PaddingRight(12), s.Align(s.End), s.Justify(s.SpaceEvenly))
	rail.OnPointerMove(func(_, y float32) { pointer.Set(y) }).OnHover(func(over bool) {
		if !over {
			pointer.Set(-1)
			hovered.Set(-1)
		}
	}).OnScroll(func(e ui.ScrollEvent) bool { scroll.ScrollTo(0, scroll.Y()+e.DY); return true })
	offset := func(i int) float32 { return list[i].row.LayoutBounds().Y - area.LayoutBounds().Y }
	active := ui.NewMemo(func() int {
		// LayoutBounds includes scrolling but is not a reactive read.
		scroll.Y()
		i := 0
		for i+1 < len(list) && offset(i+1) <= 48 {
			i++
		}
		return i
	})
	rail.Children(func() {
		for i := range list {
			tick := ui.ButtonBase().KeepFocus().TabStop(false)
			tick.Style(v.buttonStyle(), s.Padding(0), s.Height(3), s.Radius(2), s.Cursor(s.CursorPointer),
				s.Background(t.MutedForeground.Color), s.Checked(s.Background(t.Foreground.Color)),
				s.Opacity(func() float32 {
					if pointer.Get() < 0 && !recent.Get() {
						return 0
					}
					if active.Get() == i {
						return .88
					}
					return .42
				}), s.Hover(s.Opacity(1), s.Background(t.Link.Color)),
				s.Width(func() float32 {
					w := float32(8)
					if active.Get() == i {
						w = 12
					}
					if y := pointer.Get(); y >= 0 && !ctx.Preferences().ReduceMotion {
						distance := math.Abs(float64(y + rail.LayoutBounds().Y - tick.LayoutBounds().Y - 1.5))
						w += float32(math.Round(max(0, 1-distance/58) * 10))
					}
					return w
				})).Checked(func() bool { return active.Get() == i }).OnHover(func(on bool) {
				if on {
					hovered.Set(i)
				}
			}).OnClick(func() {
				scrollConversation(scroll, max(0, scroll.Y()+offset(i)-10))
			})
		}
		ui.Dynamic(func() {
			if i := hovered.Get(); i >= 0 {
				top := 100 * float32(i+1) / float32(len(list)+1)
				v.turnPreview(list[i], min(82, max(18, top)))
			}
		})
	})
}

var fencedReply = regexp.MustCompile("(?s)```.*?```")

func (v *View) turnPreview(turn conversationTurn, top float32) {
	t := v.theme
	snippet := func(text string, n int) string {
		r := []rune(strings.Join(strings.Fields(text), " "))
		return string(r[:min(len(r), n)])
	}
	if turn.badge == "" && strings.Contains(turn.answer, "```") {
		turn.badge = "</>"
		turn.answer = fencedReply.ReplaceAllString(turn.answer, " ")
	}
	ui.Column().IgnoreInput(true).Style(v.panelStyle(), s.Position(s.Absolute), s.Right(32), s.Top(s.Percent(top)), s.TranslatePercent(0, -50),
		s.Width(260), s.Padding(9, 11), s.Radius(10), s.Align(s.Stretch), s.Gap(3), s.Font(t.UI), s.FontSize(12), s.LineHeight(1.5), s.TextColor(t.Foreground.Color)).Children(func() {
		if turn.badge != "" {
			ui.Text(turn.badge).Style(s.AlignSelf(s.Start), s.FontSize(11), s.FontWeight(s.Semibold), s.Padding(1, 6), s.Background(t.Selected.Color), s.Radius(10))
		}
		ui.Text(snippet(turn.question, 100)).Style(s.FontWeight(s.Semibold), s.MaxLines(2))
		if answer := snippet(turn.answer, 90); answer != "" {
			ui.Text(answer).Style(s.TextColor(t.MutedForeground.Color), s.MaxLines(2))
		}
	})
}
