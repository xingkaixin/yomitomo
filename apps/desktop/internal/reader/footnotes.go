package reader

import (
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type footnote struct {
	rect    ui.Rect
	entries []footnoteEntry
}

type footnoteEntry struct {
	id        string
	label     *ui.TextLayout
	rect      ui.Rect
	published bool
}

func (v *View) visibleYRange(margin float32) (float32, float32) {
	if !v.viewport.Valid() {
		return float32(math.Inf(-1)), float32(math.Inf(1))
	}
	vp := v.viewport.Bounds()
	if vp.Empty() {
		return float32(math.Inf(-1)), float32(math.Inf(1))
	}
	return vp.Y - margin, vp.Y + vp.H + margin
}

// Painting and hit testing must share the same positions when several
// highlights have a common endpoint.
func (v *View) eachMarkInRange(minY, maxY float32, line func(mark, ui.Rect), badge func(footnote)) {
	type endpoint struct {
		segment   string
		page, end int
	}
	type group struct {
		last    ui.Rect
		indexes []int
	}
	marks := v.marks.Peek()
	positions := map[endpoint]int{}
	var groups []group
	for i, m := range marks {
		var last ui.Rect
		endVisible := v.paper.boxesInRange(m.anchor, minY, maxY, func(b ui.Rect) { last = b; line(m, b) })
		if !endVisible || last.Empty() {
			continue
		}
		key := endpoint{segment: m.anchor.SegmentID, end: m.anchor.End}
		if m.anchor.PDFAnchor != nil {
			key.page = m.anchor.PageIndex
		}
		n, found := positions[key]
		if !found {
			n = len(groups)
			positions[key] = n
			groups = append(groups, group{last: last})
		}
		groups[n].indexes = append(groups[n].indexes, i)
	}
	badgeStyle := s.Of(s.Font(v.theme.UI), s.FontSize(11), s.FontWeight(s.Semibold))
	for _, g := range groups {
		b := footnote{rect: ui.Rect{X: g.last.X + g.last.W + 2, Y: g.last.Y - 8, H: 16}}
		for i, index := range g.indexes {
			rec := marks[index].record
			text := strconv.Itoa(index + 1)
			overflow := i == 2 && len(g.indexes) > 3
			if overflow {
				text = "+" + strconv.Itoa(len(g.indexes)-2)
			}
			label := v.paper.ctx.ShapeText(text, badgeStyle, 0)
			r := ui.Rect{X: b.rect.X + b.rect.W, Y: b.rect.Y, W: max(16, label.Width+8), H: 16}
			b.entries = append(b.entries, footnoteEntry{rec.ID, label, r, rec.Distillation != nil && rec.Distillation.Status == "published"})
			b.rect.W += r.W
			if overflow {
				break
			}
		}
		badge(b)
	}
}

func (v *View) selectMark(id string) {
	v.active.Set(id)
	if pdf := v.doc.pdf; id != "" && pdf != nil && pdf.layout.Peek().railWidth == 0 {
		v.openDiscussion(id)
	}
}

func (v *View) hitMark(point ui.Point) bool {
	var hits []string
	var number string
	v.eachMarkInRange(point.Y-48, point.Y+48, func(m mark, b ui.Rect) {
		if b.Contains(point) && (len(hits) == 0 || hits[len(hits)-1] != m.record.ID) {
			hits = append(hits, m.record.ID)
		}
	}, func(b footnote) {
		for _, n := range b.entries {
			if n.rect.Contains(point) {
				number = n.id
			}
		}
	})
	switch {
	case number != "":
		v.selectMark(number)
	case len(hits) > 1:
		v.showChoices(point, hits)
	case len(hits) == 1:
		v.selectMark(hits[0])
	default:
		v.active.Set("")
		return false
	}
	return true
}

func (v *View) highlightChoices() {
	w, t := v.words, v.theme
	at := ui.NewSignal(ui.Point{})
	open := ui.NewSignal(false)
	var ids []string
	v.showChoices = func(point ui.Point, hits []string) { ids = hits; at.Set(point); open.Set(true) }
	anchor := ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(func() float32 { return at.Get().X + 8 }), s.Top(func() float32 { return at.Get().Y }), s.Width(1), s.Height(1))
	ui.Watch(v.scroll.Y, func(_, _ float32) { open.Set(false) })
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Label(w.T("readerUi.highlightChoice")).Style(v.panelStyle(), s.Background(t.Paper.Color), s.Align(s.Stretch), s.Width(240), s.Padding(10), s.Gap(6), s.Radius(16), s.Font(t.UI))
		ui.Row().Style(s.Align(s.Center), s.Padding(0, 2, 4)).Children(func() {
			ui.Text(w.T("readerUi.highlightChoice")).Style(s.FontWeight(s.Semibold), s.FontSize(13))
			ui.Spacer()
			v.iconButton(v.resources.Icons.Close, w.T("readerUi.closeHighlightChoice")).Style(s.Width(26), s.Height(26)).OnClick(func() { open.Set(false) })
		})
		for _, id := range ids {
			rec := ui.Untrack(func() mark { return v.findMark(id) }).record
			c := store.CommentRecord{Author: rec.Author}
			name, username := v.nickname(c), rec.Author.Username
			if rec.Author.Kind == "user" && (rec.Author.UserID == "" || rec.Author.UserID == v.opts.User.ID) {
				username = v.opts.User.Username
			}
			ui.Button("").Label(name).Style(v.buttonStyle(), s.Padding(7), s.Gap(7), s.Radius(10), s.Justify(s.Start), s.TextColor(t.Ink.Color)).OnClick(func() { open.Set(false); v.selectMark(id) }).Children(func() {
				v.avatar(c, 28, true)
				ui.Column().Style(s.Align(s.Start)).Children(func() {
					ui.Text(name).Style(s.FontWeight(s.Semibold), s.FontSize(13), s.MaxLines(1))
					if username != "" {
						ui.Text("@"+username).Style(s.TextColor(t.Muted.Color), s.FontSize(11), s.MaxLines(1))
					}
				})
			})
		}
	}, ui.Placement{Offset: 8})
}
