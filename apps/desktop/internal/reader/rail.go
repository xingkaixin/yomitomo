package reader

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Match the reader-ui rail spacing and the visible part of a folded card.
const (
	railGap      float32 = 18
	stackStep    float32 = 15
	railOverscan float32 = 96
)

type railNote struct {
	index               int
	box                 ui.Rect
	top, bottom, height float32
	left                bool
	note                noteSummary
}

type railGroup struct {
	front    railNote
	left     bool
	bottom   float32
	notes    []railNote
	measured *ui.Signal[float32]
}

func (g railGroup) rise() float32 { return float32(min(4, len(g.notes)-1)) * stackStep }
func (g railGroup) height() float32 {
	if g.measured != nil && g.measured.Get() > 0 {
		return g.rise() + g.measured.Get()
	}
	return g.rise() + g.front.height
}

func (g railGroup) frontFor(marks []mark, active string) railNote {
	if active != "" && len(g.notes) > 1 {
		for _, n := range g.notes {
			if marks[n.index].record.ID == active {
				return n
			}
		}
	}
	return g.front
}

func (v *View) articleRailOffset() float32 {
	return paperPadding(v.paper.ctx.Size().Get().Width) - 6 - v.paper.scope.Bounds().Y
}

func (v *View) rail(left func() float32) {
	limit := float32(360)
	if v.doc.pdf != nil {
		limit = 420
	}
	right := ui.Column().Style(s.Grow(1), s.MaxWidth(limit), s.MinWidth(220), s.AlignSelf(s.Stretch))
	size := right.Size()
	window := ui.Current().Size()
	dual := func() bool { return left != nil && left() > 0 }
	positions := ui.NewMemoFunc(func() []railNote {
		marks := v.marks.Get()
		if len(marks) == 0 || v.paper.scope.Size().Get().Width == 0 || size.Get().Width == 0 {
			return nil
		}
		if p := v.doc.pdf; p != nil {
			return v.pdfNotePositions(marks, p.layout.Get().pages, size.Get().Width)
		}
		offset := v.articleRailOffset()
		if v.book != nil {
			offset = 44 - 6 - v.paper.scope.Bounds().Y
		}
		return v.notePositions(marks, size.Get().Width, offset, dual(), window.Get().Width/2)
	}, nil)
	ui.Watch(func() markCursor { return v.nearestMark(positions.Get()) }, func(cursor, _ markCursor) {
		v.markCursor.Set(cursor)
	})
	groups := ui.NewMemoFunc(func() []railGroup {
		return v.groupNotes(positions.Get(), dual())
	}, nil)
	render := func(isLeft bool) {
		ui.Dynamic(func() {
			notes := groups.Get()
			if len(notes) == 0 {
				if !isLeft && len(v.marks.Get()) == 0 {
					v.emptyNotes()
				}
				return
			}
			var side []railGroup
			for _, group := range notes {
				if group.left == isLeft {
					group.measured = ui.NewSignal(float32(0))
					side = append(side, group)
				}
			}
			if len(side) == 0 {
				return
			}
			marks := v.marks.Get()
			pdfMode := v.doc.pdf != nil
			tops := ui.NewMemoFunc(func() []float32 {
				active := v.active.Get()
				var top, height float32
				switch {
				case pdfMode:
					top = v.scroll.Y()
					height = window.Get().Height - 138
				case v.book != nil:
					height = window.Get().Height - 124
				default:
					top = max(0, v.scroll.Y()-70)
					height = v.viewport.Size().Get().Height
				}
				ys := railPositions(side, marks, active, top, height, pdfMode)
				if pdfMode {
					for i := range ys {
						ys[i] -= top
					}
				}
				return ys
			}, slices.Equal[[]float32])
			cardWidth := size.Get().Width
			if pdfMode {
				visible := ui.NewMemoFunc(func() []int {
					top := v.scroll.Y()
					height := window.Get().Height - 138
					var indices []int
					for i, g := range side {
						if height > 0 && (g.notes[0].top-g.rise() > top+height+railOverscan || g.bottom < top-railOverscan) {
							continue
						}
						indices = append(indices, i)
					}
					return indices
				}, slices.Equal[[]int])
				ui.For(visible, func(i int) int { return i }, func(i int) {
					cardTop := ui.NewMemo(func() float32 { return tops.Get()[i] })
					v.railCard(side[i], marks, cardWidth, cardTop.Get)
				})
				return
			}
			for i, group := range side {
				idx := i
				cardTop := ui.NewMemo(func() float32 { return tops.Get()[idx] })
				v.railCard(group, marks, cardWidth, cardTop.Get)
			}
		})
	}
	right.Children(func() { render(false) })
	ui.Show(dual, func() {
		ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(func() float32 { return left() - 380 }), s.Width(360)).Children(func() { render(true) })
	})
}

// A single highlight can bridge two earlier groups. Compare rendered bounds
// because translations reuse offsets within each segment.
func overlappingNotes(items []railNote) []railGroup {
	parents := make([]int, len(items))
	root := func(i int) int {
		for parents[i] != i {
			parents[i] = parents[parents[i]]
			i = parents[i]
		}
		return i
	}
	var active []int
	for i, item := range items {
		parents[i] = i
		keep := active[:0]
		for _, j := range active {
			b := items[j].box
			if b.Y+b.H <= item.box.Y {
				continue
			}
			keep = append(keep, j)
			if !b.Intersect(item.box).Empty() {
				a, b := root(i), root(j)
				parents[max(a, b)] = min(a, b)
			}
		}
		active = append(keep, i)
	}
	var groups []railGroup
	index := make([]int, len(items))
	for i, item := range items {
		r := root(i)
		if r == i {
			index[i] = len(groups)
			groups = append(groups, railGroup{front: item})
		}
		g := &groups[index[r]]
		g.notes = append(g.notes, item)
		g.bottom = max(g.bottom, item.bottom)
	}
	return groups
}

func (v *View) pdfNotePositions(marks []mark, pages []ui.Rect, width float32) []railNote {
	p := v.doc.pdf
	var items []railNote
	for i, m := range marks {
		var first, bottom, x1, x2 float32
		count := 0
		p.docBoxes(m.anchor, pages, func(b ui.Rect) {
			if count == 0 {
				first, x1 = b.Y, b.X
			}
			x1, x2 = min(x1, b.X), max(x2, b.X+b.W)
			bottom = max(bottom, b.Y+b.H)
			count++
		})
		if count == 0 {
			continue
		}
		note := summarizeNote(m)
		height := float32(56.5) + v.paper.ctx.ShapeText(note.body, note.textStyle(v.theme), width-30).Height
		if !note.published {
			height += 40
		}
		const offset = -6
		items = append(items, railNote{
			index:  i,
			box:    ui.Rect{X: x1, Y: first + offset, W: x2 - x1, H: bottom - first},
			top:    max(0, first+offset),
			bottom: bottom + offset,
			height: height,
			note:   note,
		})
	}
	slices.SortStableFunc(items, func(a, b railNote) int { return cmp.Compare(a.top, b.top) })
	return items
}

func (v *View) notePositions(marks []mark, width, offset float32, dual bool, center float32) []railNote {
	var items []railNote
	for i, m := range marks {
		var first, bottom, x1, x2, sum, count float32
		v.paper.boxes(m.anchor, func(b ui.Rect) {
			if count == 0 {
				first, x1 = b.Y, b.X
			}
			x1, x2 = min(x1, b.X), max(x2, b.X+b.W)
			bottom = max(bottom, b.Y+b.H)
			sum += b.X + b.W/2
			count++
		})
		if count == 0 {
			if !m.anchor.onTranslation() {
				continue
			}
			first = v.articleTop(m.anchor.position())
			bottom = first
		}
		note := summarizeNote(m)
		// Padding, header and its gap account for 56.5 px. Only discussion cards have a footer.
		height := float32(56.5) + v.paper.ctx.ShapeText(note.body, note.textStyle(v.theme), width-30).Height
		if !note.published {
			height += 40
		}
		items = append(items, railNote{index: i, box: ui.Rect{X: x1, Y: first + offset, W: x2 - x1, H: bottom - first}, top: max(0, first+offset), bottom: bottom + offset, height: height, note: note, left: dual && count > 0 && sum/count < center})
	}
	slices.SortStableFunc(items, func(a, b railNote) int { return cmp.Compare(a.top, b.top) })
	return items
}

func (v *View) groupNotes(items []railNote, dual bool) []railGroup {
	var groups []railGroup
	var ends [2]float32
	for _, group := range overlappingNotes(items) {
		left := 0
		for _, n := range group.notes {
			if n.left {
				left++
			}
		}
		top := group.notes[0].top
		if dual {
			preferLeft := left*2 > len(group.notes) || left*2 == len(group.notes) && group.notes[0].left
			pressure := func(left bool, bottom float32) float32 {
				cost := max(0, bottom-top)
				if left != preferLeft {
					cost += 56
				}
				return cost
			}
			group.left = pressure(true, ends[0]) <= pressure(false, ends[1])
			side := 1
			if group.left {
				side = 0
			}
			ends[side] = max(ends[side], top) + group.height() + railGap
		}
		if len(groups) > 0 {
			last := &groups[len(groups)-1]
			if last.left == group.left && top < last.notes[0].top+last.height()+railGap {
				last.notes = append(last.notes, group.notes...)
				last.bottom = max(last.bottom, group.bottom)
				continue
			}
		}
		groups = append(groups, group)
	}
	return groups
}

func railPositions(groups []railGroup, marks []mark, active string, top, height float32, clampToViewport bool) []float32 {
	y := make([]float32, len(groups))
	first, last, selected := len(groups), -1, -1
	for i, g := range groups {
		y[i] = g.notes[0].top - g.rise()
		if height <= 0 || y[i] > top+height+railOverscan || g.bottom < top-railOverscan {
			continue
		}
		first, last = min(first, i), i
		front := g.frontFor(marks, active)
		if marks[front.index].record.ID == active {
			selected = i
		}
	}
	if last >= 0 {
		gap := railGap
		var sum float32
		for _, g := range groups[first : last+1] {
			sum += g.height()
		}
		gap = max(8, min(gap, (height-sum)/float32(last-first+1)))
		anchor := last
		if selected >= 0 {
			anchor = selected
			g := groups[anchor]
			front := g.frontFor(marks, active)
			if front.top >= y[anchor]+g.height() {
				y[anchor] = front.top - g.rise()
			}
		}
		y[anchor] = max(top, min(y[anchor], top+height-gap-groups[anchor].height()))
		bound, next := top, first+1
		if selected >= 0 {
			if !clampToViewport {
				bound = 0
			}
			next = selected + 1
		}
		for i := anchor - 1; i >= first; i-- {
			y[i] = max(bound, min(y[i], y[i+1]-groups[i].height()-gap))
		}
		for i := next; i <= last; i++ {
			y[i] = max(y[i], y[i-1]+groups[i-1].height()+gap)
		}
	}
	for i, g := range groups {
		y[i] += g.rise()
	}
	return y
}

func (v *View) railCard(group railGroup, marks []mark, width float32, top func() float32) {
	if len(group.notes) == 1 {
		v.railCardFace(group, 0, marks, width, top)
		return
	}
	// Only rebuild this single stack when selection moves to a different note inside it.
	frontIndex := ui.NewMemo(func() int {
		active := v.active.Get()
		for i, n := range group.notes {
			if marks[n.index].record.ID == active {
				return i
			}
		}
		return 0
	})
	ui.Dynamic(func() {
		v.railCardFace(group, frontIndex.Get(), marks, width, top)
	})
}

func (v *View) railCardFace(group railGroup, frontAt int, marks []mark, width float32, top func() float32) {
	t := v.theme
	front := group.notes[frontAt]
	m := marks[front.index]
	recID := m.record.ID
	isActive := ui.NewMemo(func() bool { return v.active.Get() == recID })
	fill, baseStroke := t.Card, t.Stroke.Color
	if front.note.published {
		fill, baseStroke = t.Distill, t.Distill.Edge.Color
	}
	baseShadows := v.floatShadows()
	activeShadows := append(slices.Clone(baseShadows), s.BoxShadow{Spread: 3, Color: t.Selected.Color})
	stack := len(group.notes) > 1
	tab := func(item railNote, depth int) {
		ink, bg := t.Link.Color, t.Card.Top.Color
		x := float32(0)
		if depth > 0 {
			ink = t.Muted.Color
			space := width - 138 - 2*20
			x = float32(depth) * min(66, space/4)
			if group.left {
				x = space - x
			}
		}
		if item.note.published {
			ink, bg = t.OnContrast.Color, t.Link.Color
		}
		ui.Button(strconv.Itoa(item.index+1)).Style(v.buttonStyle(), s.Position(s.Absolute), s.Top(-21), s.Left(14+x), s.FontSize(13), s.FontWeight(s.Semibold), s.Font(t.Serif), s.MinWidth(32), s.Height(22), s.Padding(0, 8), s.Radius(7, 7, 0, 0), s.TextColor(ink), s.Background(bg), s.BorderColor(t.Edge.Color), s.BorderWidth(1, 1, 0, 1)).OnClick(func() { v.active.Set(marks[item.index].record.ID) })
	}
	if stack {
		for i := min(4, len(group.notes)-1); i >= 0; i-- {
			if i == frontAt {
				continue
			}
			depth := i
			if i < frontAt {
				depth++
			}
			if depth > 4 {
				continue
			}
			// The outer corner stays fixed while the inner corner rises by one step per card.
			angle := float32(math.Asin(float64(float32(depth)*stackStep/width)) * 180 / math.Pi)
			origin := float32(1)
			if group.left {
				origin, angle = 0, -angle
			}
			item := group.notes[i]
			bg := t.Card.Top.Color
			if item.note.published {
				bg = t.Distill.Top.Color
			}
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(top), s.Height(group.rise()+20), s.Origin(origin, 0), s.Rotate(angle), s.Radius(12, 12, 0, 0), s.Background(bg), s.BorderWidth(1, 1, 0, 1), s.BorderColor(t.Edge.Color)).Children(func() { tab(item, depth) })
		}
	}
	card := ui.Column().Style(
		s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(0), s.Padding(14, 14, 12, 14), s.Radius(12), s.BorderWidth(1),
		s.BorderColor(func() s.Color {
			if isActive.Get() {
				return t.SelectedBorder.Color
			}
			return baseStroke
		}),
		s.Shadow(func() []s.BoxShadow {
			if isActive.Get() {
				return activeShadows
			}
			return baseShadows
		}),
	).Draw(insetGradient(fill.Top, fill.Bottom, 12))
	hiddenTranslation := ui.NewMemo(func() bool { return m.anchor.onTranslation() && v.translated.Get() == nil })
	ui.Watch(func() float32 { return card.Size().Get().Height }, func(height, _ float32) { group.measured.Set(height) })
	card.Children(func() {
		if stack {
			tab(front, 0)
		}
		body := ui.Column().Style(s.Gap(8))
		hover := ui.NewSignal(false)
		card.OnHover(func(on bool) { hover.Set(on) })
		if stack {
			card.Style(s.Opacity(func() float32 {
				if hiddenTranslation.Get() {
					return .5
				}
				return 1
			}))
			body.Style(s.Opacity(func() float32 {
				if hiddenTranslation.Get() || isActive.Get() || front.note.published || card.FocusWithin() || hover.Get() {
					return 1
				}
				return .6
			}))
			if !ui.Current().Preferences().ReduceMotion {
				body.Style(ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.CubicBezier(.25, .1, .25, 1)}}))
			}
		} else {
			card.Style(s.Opacity(func() float32 {
				if hiddenTranslation.Get() {
					return .5
				}
				if isActive.Get() || front.note.published || card.FocusWithin() || hover.Get() {
					return 1
				}
				return .6
			}))
			if !ui.Current().Preferences().ReduceMotion {
				card.Style(ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.CubicBezier(.25, .1, .25, 1)}}))
			}
		}
		body.Children(func() { v.card(m, front.index, stack, front.note) })
	})
}
