package native

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type weReadChapter struct {
	uid, level, count int
	title             string
	orphan            bool
	notes             []*weReadNote
}

type weReadNote struct {
	position, quote string
	created         int64
	thoughts        []store.WeReadThoughtRecord
}

type weReadNotes struct {
	chapters []*weReadChapter
	first    *weReadChapter
	focus    *weReadNote
	userVID  *int64
}

func groupWeReadNotes(d *store.WeReadBookDetail, kind, item string, w reader.Words) weReadNotes {
	var result weReadNotes
	chapters := map[int]*weReadChapter{}
	for _, c := range d.Chapters {
		ch := &weReadChapter{uid: c.ChapterUID, title: c.Title, level: c.Level}
		chapters[ch.uid] = ch
		result.chapters = append(result.chapters, ch)
	}
	const other = math.MaxInt
	var extra []*weReadChapter
	type location struct {
		uid      int
		position string
	}
	byRange := map[location]*weReadNote{}
	// The chapter badge counts source records. A quote and all thoughts on
	// the same range share one row, including when two chapters repeat it.
	add := func(uid int, position, quote string, created int64, selected bool) *weReadNote {
		ch := chapters[uid]
		if ch == nil {
			ch = &weReadChapter{uid: uid, level: 1, orphan: uid != other, title: w.T("wereadBook.chapterFallback", "chapterUid", uid)}
			if uid == other {
				ch.title = w.T("markdownExport.otherNotes")
			}
			chapters[uid] = ch
			extra = append(extra, ch)
		}
		ch.count++
		key := location{uid, position}
		n := byRange[key]
		if n == nil {
			n = &weReadNote{position: position, quote: quote, created: created}
			ch.notes = append(ch.notes, n)
			if position != "" && uid != other {
				byRange[key] = n
			}
		}
		n.created = min(n.created, created)
		if selected {
			result.first = ch
			result.focus = n
		}
		return n
	}
	for _, h := range d.Highlights {
		add(h.ChapterUID, h.Range, h.MarkText, h.CreateTime, kind == "highlight" && h.BookmarkID == item)
	}
	for _, thought := range d.Thoughts {
		if result.userVID == nil {
			result.userVID = thought.UserVID
		}
		uid := other
		if thought.ChapterUID != nil {
			uid = *thought.ChapterUID
		}
		n := add(uid, thought.Range, thought.Abstract, thought.CreateTime, kind == "thought" && thought.ReviewID == item)
		if n.quote == "" && len(n.thoughts) == 0 {
			n.quote = thought.Abstract
		}
		n.thoughts = append(n.thoughts, thought)
	}
	slices.SortStableFunc(extra, func(i, j *weReadChapter) int { return cmp.Compare(i.uid, j.uid) })
	result.chapters = append(result.chapters, extra...)
	for _, ch := range result.chapters {
		if result.first == nil && ch.count > 0 {
			result.first = ch
		}
		slices.SortStableFunc(ch.notes, func(a, b *weReadNote) int {
			if c := cmp.Compare(a.start(), b.start()); c != 0 {
				return c
			}
			return cmp.Compare(a.created, b.created)
		})
	}
	if result.first == nil && len(result.chapters) > 0 {
		result.first = result.chapters[0]
	}
	return result
}

func (n *weReadNote) start() int {
	left, _, _ := strings.Cut(n.position, "-")
	v, err := strconv.Atoi(left)
	if err != nil {
		return math.MaxInt
	}
	return v
}

func (n *weReadNote) date(locale string) string {
	d := time.Unix(n.created, 0)
	if n.created > 10_000_000_000 {
		d = time.UnixMilli(n.created)
	}
	if d.Year() == time.Now().Year() {
		return d.Format("1/2")
	}
	if locale == "en" {
		return d.Format("1/2/2006")
	}
	return d.Format("2006/1/2")
}

func (notes weReadNotes) markdown(book store.WeReadBookRecord, w reader.Words) string {
	sections := []string{"# " + cmp.Or(strings.TrimSpace(book.Title), w.T("discussion.untitledArticle"))}
	if author := strings.TrimSpace(book.Author); author != "" {
		sections = append(sections, fmt.Sprintf("- %s: %s", w.T("markdownExport.author"), author))
	}
	for _, ch := range notes.chapters {
		var blocks []string
		var chapterName string
		for _, n := range ch.notes {
			if strings.TrimSpace(n.quote) != "" {
				blocks = append(blocks, reader.MarkdownQuote(n.quote))
			}
			var list []string
			for _, thought := range n.thoughts {
				if ch.orphan && chapterName == "" {
					chapterName = strings.TrimSpace(thought.ChapterName)
				}
				if strings.TrimSpace(thought.Content) == "" {
					continue
				}
				lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(thought.Content, "\r\n", "\n"), "\r", "\n"), "\n")
				lines[0] = "- " + lines[0]
				for i := 1; i < len(lines); i++ {
					if lines[i] != "" {
						lines[i] = "  " + lines[i]
					}
				}
				list = append(list, strings.Join(lines, "\n"))
			}
			if len(list) > 0 {
				blocks = append(blocks, strings.Join(list, "\n"))
			}
		}
		if len(blocks) > 0 {
			title := cmp.Or(chapterName, strings.TrimSpace(ch.title), w.T("wereadBook.chapterFallback", "chapterUid", ch.uid))
			sections = append(sections, "## "+title+"\n\n"+strings.Join(blocks, "\n\n"))
		}
	}
	return strings.Join(sections, "\n\n") + "\n"
}
