package reader

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
)

type draftChange struct {
	id, title, inserted string
	start, end          int
	decision            string
}

type draftPreview struct {
	message  *reviewMessage
	organize bool
	draft    string
	changes  []draftChange
	current  int
}

const quoteMarks = "\"'“”‘’「」『』"

func compactTarget(text string, quotes bool) (string, []int) {
	var out strings.Builder
	var offsets []int
	for i, r := range text {
		if unicode.IsSpace(r) || quotes && strings.ContainsRune(quoteMarks, r) {
			continue
		}
		out.WriteRune(r)
		offsets = append(offsets, i)
	}
	return out.String(), offsets
}

func proposalTarget(draft, target string) (int, int, string) {
	if i := strings.Index(draft, target); i >= 0 {
		end := i + len(target)
		if strings.Contains(draft[end:], target) {
			return 0, 0, "targetAmbiguous"
		}
		return i, end, ""
	}
	for _, quotes := range []bool{false, true} {
		key, _ := compactTarget(target, quotes)
		if key == "" {
			continue
		}
		source, offsets := compactTarget(draft, quotes)
		at := strings.Index(source, key)
		if at < 0 {
			continue
		}
		if strings.Contains(source[at+len(key):], key) {
			return 0, 0, "targetAmbiguous"
		}
		first := utf8.RuneCountInString(source[:at])
		start, last := offsets[first], offsets[first+utf8.RuneCountInString(key)-1]
		_, width := utf8.DecodeRuneInString(draft[last:])
		end := last + width
		if quotes {
			start = len(strings.TrimRight(draft[:start], quoteMarks))
			end = len(draft) - len(strings.TrimLeft(draft[end:], quoteMarks))
		}
		return start, end, ""
	}
	return 0, 0, "targetNotFound"
}

var insertInstruction = regexp.MustCompile(`^在[“"'](.{1,160}?)[”"']之后[，,、\s]*(?:补充|加入|新增|插入)(?:[^：:\n]{0,24})?[：:]\s*([\s\S]+)$`)

func proposalChange(draft string, p reviewItem, selection int) (draftChange, string) {
	c := draftChange{id: p.text("id"), title: p.text("title")}
	target := strings.TrimSpace(p.text("targetText"))
	var problem string
	switch p.text("kind") {
	case "insert":
		content := strings.TrimSpace(p.text("content"))
		anchor := strings.TrimSpace(p.text("insertAfterText"))
		if m := insertInstruction.FindStringSubmatch(content); m != nil && anchor == "" {
			anchor, content = strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
			for _, pair := range []string{"“”", "\"\"", "''", "‘’", "「」", "『』"} {
				ends := []rune(pair)
				if strings.HasPrefix(content, string(ends[0])) && strings.HasSuffix(content, string(ends[1])) {
					content = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(content, string(ends[0])), string(ends[1])))
					break
				}
			}
		}
		if content == "" {
			return c, "missingInsertContent"
		}
		if strings.Contains(strings.Join(strings.Fields(draft), ""), strings.Join(strings.Fields(content), "")) {
			return c, "duplicateInsert"
		}
		at := len(draft)
		switch {
		case selection >= 0 && selection <= len(draft):
			at = selection
		case anchor != "":
			_, at, problem = proposalTarget(draft, anchor)
			if problem == "targetAmbiguous" {
				return c, problem
			}
			if problem != "" {
				return c, "insertAnchorNotFound"
			}
			at = len(draft) - len(strings.TrimLeft(draft[at:], "，。；：、,.!?！？;:"))
		case p.text("sourceDraftHash") != importer.HashText(draft):
			return c, "insertAnchorNotFound"
		}
		c.start, c.end = at, at
		if r, _ := utf8.DecodeLastRuneInString(draft[:at]); at > 0 && !unicode.IsSpace(r) {
			content = "\n" + content
		}
		if r, _ := utf8.DecodeRuneInString(draft[at:]); at < len(draft) && !unicode.IsSpace(r) {
			content += "\n"
		}
		c.inserted = content
	case "replace", "delete":
		if p.text("kind") == "replace" {
			c.inserted = strings.TrimSpace(p.text("replacementText"))
			if target == "" || c.inserted == "" {
				return c, "missingReplaceTarget"
			}
		} else if target == "" {
			return c, "missingDeleteTarget"
		}
		c.start, c.end, problem = proposalTarget(draft, target)
	default:
		return c, "targetNotFound"
	}
	return c, problem
}

func draftChanges(draft string, proposals []reviewItem, selection int) ([]draftChange, string) {
	var changes []draftChange
	for _, p := range proposals {
		if status := p.text("status"); status != "" && status != "pending" {
			continue
		}
		c, problem := proposalChange(draft, p, selection)
		if problem != "" {
			return nil, problem
		}
		changes = append(changes, c)
	}
	slices.SortStableFunc(changes, func(a, b draftChange) int {
		if a.start != b.start {
			return cmp.Compare(a.start, b.start)
		}
		return cmp.Compare(a.end, b.end)
	})
	for i := 1; i < len(changes); i++ {
		if changes[i-1].end > changes[i].start {
			return nil, "conflictingChanges"
		}
	}
	return changes, ""
}

func (p *draftPreview) result() string {
	var out strings.Builder
	at, lastInsert := 0, -1
	for _, c := range p.changes {
		if c.decision != "accepted" {
			continue
		}
		out.WriteString(p.draft[at:c.start])
		if c.start == c.end {
			if c.start == lastInsert && !strings.HasPrefix(c.inserted, "\n") && !strings.HasSuffix(out.String(), "\n") {
				out.WriteByte('\n')
			}
			lastInsert = c.start
		}
		out.WriteString(c.inserted)
		at = c.end
	}
	out.WriteString(p.draft[at:])
	return out.String()
}
