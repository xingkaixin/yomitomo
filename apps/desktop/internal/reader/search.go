package reader

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const searchLimit = 500

type searchIndex struct {
	text   []uint16
	shifts []indexShift
}

type indexShift struct {
	at, delta int
}

func searchSpace(r rune) bool {
	return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r)
}

// Mirror core's per-UTF-16-unit lowercase, including the two units produced
// by İ. Search offsets still have to address the original, unmodified text.
func foldSearch(text []uint16) *searchIndex {
	f := &searchIndex{text: make([]uint16, 0, len(text))}
	for i := 0; i < len(text); {
		start, at := i, len(f.text)
		r := rune(text[i])
		i++
		switch {
		case searchSpace(r):
			for i < len(text) && searchSpace(rune(text[i])) {
				i++
			}
			f.text = append(f.text, ' ')
		case r == 'İ':
			f.text = append(f.text, 'i', '\u0307')
		default:
			f.text = append(f.text, uint16(unicode.ToLower(r)))
		}
		if i-start != len(f.text)-at {
			f.shifts = append(f.shifts, indexShift{at + 1, i - len(f.text)})
		}
	}
	return f
}

func (f *searchIndex) original(i int) int {
	n := sort.Search(len(f.shifts), func(n int) bool { return f.shifts[n].at > i })
	if n > 0 {
		return i + f.shifts[n-1].delta
	}
	return i
}

func (d *Document) find(query string) []Anchor {
	if d.pdf != nil && d.pdf.searchText.Get() == nil {
		return nil
	}
	query = strings.TrimFunc(query, searchSpace)
	if query == "" || len(d.source) == 0 {
		return nil
	}
	if d.search == nil {
		d.search = foldSearch(d.source)
	}
	f := d.search
	needle := foldSearch(utf16.Encode([]rune(query))).text
	var matches []Anchor
	// One extra match distinguishes exactly 500 from a truncated result.
	for from := 0; len(matches) <= searchLimit; {
		at := indexUnits(f.text, needle, from)
		if at < 0 {
			break
		}
		from = at + len(needle)
		matches = append(matches, Anchor{Start: f.original(at), End: f.original(from-1) + 1})
	}
	return matches
}

type readerSearch struct {
	*View
	open      *ui.Signal[bool]
	query     *ui.Signal[string]
	current   *ui.Signal[int]
	field     *ui.TextInputElement
	results   *ui.Memo[[]Anchor]
	preparing *ui.Memo[bool]
	active    *ui.Memo[Anchor]
}

func (v *View) newSearch() *readerSearch {
	ctx := ui.Current()
	q := &readerSearch{View: v, open: ui.NewSignal(false), query: ui.NewSignal(""), current: ui.NewSignal(0)}
	matched := ui.NewSignal("")
	var cancel func()
	ui.Watch(q.query.Get, func(next, _ string) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		apply := func() {
			if matched.Peek() != next {
				q.current.Set(0)
				matched.Set(next)
			}
		}
		if strings.TrimFunc(next, searchSpace) == "" {
			apply()
		} else {
			cancel = ctx.After(220*time.Millisecond, apply)
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	q.preparing = ui.NewMemo(func() bool {
		if !q.open.Get() || strings.TrimFunc(q.query.Get(), searchSpace) == "" {
			return false
		}
		p := v.doc.pdf
		return matched.Get() != q.query.Get() || p != nil && p.searchText.Get() == nil
	})
	q.results = ui.NewMemoFunc(func() []Anchor {
		if !q.open.Get() || q.preparing.Get() {
			return nil
		}
		return v.doc.find(matched.Get())
	}, nil)
	q.active = ui.NewMemo(func() Anchor {
		results, i := q.results.Get(), q.current.Get()
		if i >= len(results) {
			return Anchor{}
		}
		a := results[i]
		if p := v.doc.pdf; p != nil {
			pages := p.searchText.Get()
			page := sort.Search(len(pages), func(i int) bool { return pages[i].start > a.Start }) - 1
			if page < 0 || a.End > pages[page].end {
				return Anchor{}
			}
			a.PDFAnchor = &PDFAnchor{PageIndex: page}
			a.Start -= pages[page].start
			a.End -= pages[page].start
		}
		return a
	})
	return q
}

func (q *readerSearch) show() {
	if q.open.Peek() {
		q.field.Focus()
		q.field.SetTextSelection(0, len([]rune(q.query.Peek())))
		return
	}
	q.dismiss()
	q.open.Set(true)
}

func (q *readerSearch) countLabel() string {
	if strings.TrimFunc(q.query.Get(), searchSpace) == "" {
		return ""
	}
	if q.preparing.Get() {
		return q.words.T("readerUi.searchPreparing")
	}
	n := len(q.results.Get())
	if n > searchLimit {
		return fmt.Sprintf("%d/%d+", q.current.Get()+1, searchLimit)
	}
	return fmt.Sprintf("%d/%d", min(q.current.Get()+1, n), n)
}

func (q *readerSearch) toolbar() {
	t, l, icons := q.theme, q.labels, q.resources.Icons
	closeSearch := func() { q.open.Set(false); q.dismiss() }
	step := func(delta int) {
		if n := min(len(q.results.Peek()), searchLimit); n > 0 {
			q.current.Set((q.current.Peek() + delta + n) % n)
		}
	}
	ui.Row().Label(q.words.T("readerUi.searchToolbar")).Style(s.MarginLeft(2), s.Width(280), s.Height(30), s.Align(s.Center), s.Gap(7), s.TextColor(t.Muted.Color)).Children(func() {
		ui.Icon(icons.Search.SVG).Style(s.Width(16), s.Height(16))
		field := ui.TextInputBase(q.query).Placeholder(q.words.T("readerUi.searchBodyPlaceholder"))
		q.field = field
		field.Label(l.Search).Style(s.Width(257), s.Height(30), s.PaddingRight(26), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(t.Ink.Color), s.CaretColor(t.Ink.Color))
		field.OnTextKey(func(k ui.TextKey) bool {
			if field.Composing() {
				return false
			}
			switch k.Key {
			case ui.KeyEscape:
				closeSearch()
			case ui.KeyEnter:
				if k.Mods&ui.Shift != 0 {
					step(-1)
				} else {
					step(1)
				}
			default:
				return false
			}
			return true
		})
		ui.Show(func() bool { return q.query.Get() != "" }, func() {
			q.tool(icons.Close, 13, q.words.T("readerUi.clearSearch")).KeepFocus().Style(s.Position(s.Absolute), s.Top(3), s.Right(0), s.Width(24), s.Height(24), s.Radius(6)).OnClick(func() {
				q.sound("search.clear_dissolve")
				q.query.Set("")
				field.Focus()
			})
		})
		q.show()
	})
	ui.Text(q.countLabel).Style(s.MinWidth(46.195), s.TextAlign(s.Center), s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(t.Muted.Color))
	disabled := func() bool { return len(q.results.Get()) == 0 }
	q.tool(icons.Previous, 17, l.PreviousMatch).KeepFocus().Disabled(disabled).OnClick(func() { step(-1) })
	q.tool(icons.Next, 17, l.NextMatch).KeepFocus().Disabled(disabled).OnClick(func() { step(1) })
	q.tool(icons.Close, 17, l.CloseSearch).OnClick(closeSearch)
}

func (q *readerSearch) track() {
	if q.doc.book != nil {
		return
	}
	t := q.theme
	ui.Dynamic(func() {
		matches := q.results.Get()
		if len(matches) == 0 {
			return
		}
		top := func(a Anchor) float32 {
			return min(97, max(3, float32(math.Round(10000*float64(a.Start)/float64(len(q.doc.source)))/100)))
		}
		hovered := ui.NewSignal(-1)
		ui.Box().AccessHidden(true).OnHover(func(on bool) {
			if !on {
				hovered.Set(-1)
			}
		}).Style(s.Position(s.Absolute), s.Top(114), s.Right(2), s.Bottom(42), s.Width(22)).Children(func() {
			for i, m := range matches[:min(len(matches), searchLimit)] {
				ui.ButtonBase().KeepFocus().TabStop(false).Checked(func() bool { return q.current.Get() == i }).
					Style(s.Position(s.Absolute), s.Right(4), s.Top(s.Percent(top(m))), s.TranslatePercent(0, -50), s.Width(8), s.Height(4), s.Radius(2), s.Cursor(s.CursorPointer), s.Background(t.AccentStrong.Alpha(.32)),
						s.Checked(s.Width(11), s.Background(t.AccentStrong.Color)), s.Hover(s.Width(14), s.Background(t.AccentStrong.Color))).
					OnHover(func(on bool) {
						if on {
							hovered.Set(i)
						}
					}).OnClick(func() { q.current.Set(i) })
			}
			ui.Dynamic(func() {
				i := hovered.Get()
				if i < 0 {
					return
				}
				a := matches[i]
				lo, hi := max(0, a.Start-32), min(len(q.doc.source), a.End+32)
				before, after := q.doc.slice(lo, a.Start), q.doc.slice(a.End, hi)
				if lo > 0 {
					before = "..." + before
				}
				if hi < len(q.doc.source) {
					after += "..."
				}
				ui.Box().IgnoreInput(true).Style(q.panelStyle(), s.Position(s.Absolute), s.Right(26), s.Top(s.Percent(min(84, max(16, top(a))))), s.TranslatePercent(0, -50), s.Width(260), s.Padding(9, 11), s.Radius(10), s.Align(s.Stretch)).Children(func() {
					ui.RichText(func() {
						ui.Text(searchPreview(before))
						ui.Text(searchPreview(q.doc.slice(a.Start, a.End))).Style(s.FontWeight(s.Semibold), s.Background(t.Selected.Color))
						ui.Text(searchPreview(after))
					}).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(t.Foreground.Color))
				})
			})
		})
	})
}

func searchPreview(s string) string {
	space := false
	return strings.Map(func(r rune) rune {
		if !searchSpace(r) {
			space = false
			return r
		}
		if space {
			return -1
		}
		space = true
		return ' '
	}, s)
}
