package reader

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (v *View) openReference(href string) {
	if !strings.HasPrefix(href, "#") {
		v.followLink(href)
		return
	}
	w := &v.windows
	w.reader.Post(func() {
		if w.locked.Peek() {
			return
		}
		if id, ok := strings.CutPrefix(href, "#discussion:"); ok {
			if v.findMark(id).record.ID != "" {
				v.openDiscussion(id)
			}
			return
		}
		ref, ok := strings.CutPrefix(href, "#passage:")
		if !ok {
			return
		}
		first, last, _ := strings.Cut(ref, "-")
		start, err := strconv.Atoi(first)
		end, errEnd := strconv.Atoi(last)
		if err != nil || errEnd != nil || start < 0 || end <= start {
			return
		}
		w.main.Focus()
		v.revealPassage(start, end)
	})
}

func (v *View) revealPassage(start, end int) {
	var a Anchor
	var ok bool
	switch {
	case v.doc.pdf != nil:
		p := v.doc.pdf
		pages := p.searchText.Peek()
		if pages == nil {
			p.pendingPassage = func() { v.revealPassage(start, end) }
			p.indexText()
			return
		}
		for page, offset := range p.bodyStarts {
			if start >= offset+len(pages[page]) {
				continue
			}
			a, ok = p.anchor(page, max(0, start-offset), min(len(pages[page]), end-offset))
			if !ok {
				return
			}
			p.current.Set(page)
			r := p.layout.Peek().pages[page]
			p.scroll.ScrollTo(p.scroll.X(), max(0, r.Y+float32(a.Rects[0].Y)*r.H-p.viewport.Bounds().H*.25))
			break
		}
	default:
		a, ok = v.doc.anchor(start, end)
		if !ok {
			return
		}
		if v.book != nil {
			v.reveal(a)
		} else {
			v.scrollToQuote(a, 82)
		}
	}
	if ok {
		v.flash.Set(&passageFlash{a, v.windows.reader.Now()})
	}
}

func (v *View) revealQuote(a Anchor) {
	if a.onTranslation() && v.doc.article != nil {
		for _, b := range v.doc.article.translations {
			if b.ID == a.SegmentID {
				a.translationAt = b.End - 1
				v.scrollToQuote(a, 48)
				return
			}
		}
		return
	}
	if !v.doc.validAnchor(a) {
		return
	}
	if v.doc.article != nil {
		v.scrollToQuote(a, 48)
		return
	}
	v.reveal(a)
}

func (v *View) scrollToQuote(a Anchor, inset float32) {
	first, _ := v.paper.bounds(a)
	if first.Empty() {
		return
	}
	v.scroll.ScrollTo(0, max(0, v.scroll.Y()+first.Y-v.viewport.Bounds().Y-inset), ui.Smooth)
}

type passageFlash struct {
	anchor Anchor
	start  time.Time
}

// Match the reader's 18% fade-in, 65% hold and 1.6 s total duration.
var passageEase = ui.CubicBezier(.22, 1, .36, 1)

func (f *passageFlash) opacity(p *ui.Painter) float32 {
	progress := float32(p.Now().Sub(f.start)) / float32(1600*time.Millisecond)
	if progress >= 1 {
		return 0
	}
	p.RepaintNext()
	switch {
	case p.ReduceMotion():
		return .72
	case progress < .18:
		return passageEase(max(0, progress) / .18)
	case progress > .65:
		return 1 - passageEase((progress-.65)/.35)
	default:
		return 1
	}
}
