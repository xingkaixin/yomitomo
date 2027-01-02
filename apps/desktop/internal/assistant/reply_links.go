package assistant

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

var (
	mdLinkCitationRe = regexp.MustCompile(`\[([^\]\n]+)\]\(#([\w:–—-]+)\)`)
	bracketCiteRe    = regexp.MustCompile(`\[(b\d+(?:\s*[-–—]\s*b?\d+)?|(?:comment|annotation)_\w+)\]`)
	bareCiteRe       = regexp.MustCompile(`(?:^|[^\w#:/.\-\[])(b\d+(?:\s*[-–—]\s*b?\d+)?|(?:comment|annotation)_\w+)(?:$|[^\w])`)
	idInLabelRe      = regexp.MustCompile(`(?i)(?:^|[^\w])(?:b\d+(?:\s*[-–—]\s*b?\d+)?|(?:comment|annotation)_\w+)(?:$|[^\w])`)
	blockRangeRe     = regexp.MustCompile(`(?i)^b(\d+)(?:\s*[-–—]\s*b?(\d+))?$`)
	savedPassageRe   = regexp.MustCompile(`^passage:(\d+)-(\d+)$`)
	savedDiscussRe   = regexp.MustCompile(`^discussion:([\w-]+)$`)
)

func mayContainReplyLinkRef(s string) bool {
	if strings.Contains(s, "](#") || strings.Contains(s, "comment_") || strings.Contains(s, "annotation_") {
		return true
	}
	for i := 0; i < len(s)-1; i++ {
		if s[i] == 'b' && s[i+1] >= '0' && s[i+1] <= '9' {
			return true
		}
	}
	return false
}

type preparedAnnotation struct {
	id        string
	exact     string
	anchor    readingAnchor
	hasAnchor bool
	parseOK   bool
	start     int
	end       int
}

func (p *preparedAnnotation) isReadable(mergedVis []TextRange) bool {
	if mergedVis == nil {
		return true
	}
	if !p.parseOK {
		return false
	}
	left, right, ok := rangeVisibleMerged(p.start, p.end, mergedVis)
	return ok && left == p.start && right == p.end
}

type articleLinkResolver struct {
	blockIdx        *BlockIndex
	annotations     []preparedAnnotation
	annIdxByID      map[string]int
	annIdxByComment map[string]int
}

func newArticleLinkResolver(art *store.ArticleRecord, blockIdx *BlockIndex) *articleLinkResolver {
	r := &articleLinkResolver{blockIdx: blockIdx}
	if art == nil || len(art.Annotations) == 0 {
		return r
	}
	r.annotations = make([]preparedAnnotation, len(art.Annotations))
	r.annIdxByID = make(map[string]int, len(art.Annotations))
	totalComments := 0
	for i := range art.Annotations {
		totalComments += len(art.Annotations[i].Comments)
	}
	r.annIdxByComment = make(map[string]int, totalComments)

	for i := range art.Annotations {
		a := &art.Annotations[i]
		pa := &r.annotations[i]
		pa.id = a.ID
		var rawAnchor *struct {
			ChapterID       string `json:"chapterId"`
			Start           int    `json:"start"`
			End             int    `json:"end"`
			TextStartInBook *int   `json:"textStartInBook"`
			TextEndInBook   *int   `json:"textEndInBook"`
			Exact           string `json:"exact"`
		}
		if err := json.Unmarshal(a.Anchor, &rawAnchor); err == nil {
			pa.parseOK = true
			if rawAnchor != nil {
				pa.hasAnchor = true
				pa.exact = strings.TrimSpace(rawAnchor.Exact)
				pa.anchor = readingAnchor{
					ChapterID:       rawAnchor.ChapterID,
					Start:           rawAnchor.Start,
					End:             rawAnchor.End,
					TextStartInBook: rawAnchor.TextStartInBook,
					TextEndInBook:   rawAnchor.TextEndInBook,
				}
				pa.start, pa.end = pa.anchor.offsets()
			}
		}
		r.annIdxByID[a.ID] = i
		for _, c := range a.Comments {
			r.annIdxByComment[c.ID] = i
		}
	}
	return r
}

func (r *articleLinkResolver) lookupReadableAnnotation(id string, mergedVis []TextRange) (*preparedAnnotation, bool) {
	idx, ok := r.annIdxByID[id]
	if !ok {
		return nil, false
	}
	pa := &r.annotations[idx]
	if !pa.isReadable(mergedVis) {
		return nil, false
	}
	return pa, true
}

func (r *articleLinkResolver) resolveText(text string, mergedVis []TextRange) string {
	if strings.TrimSpace(text) == "" || !mayContainReplyLinkRef(text) {
		return text
	}
	blockIdx := r.blockIdx
	resolveRef := func(rawRef, label string, isBare bool) string {
		ref := strings.TrimSpace(rawRef)
		if m := savedPassageRe.FindStringSubmatch(ref); len(m) == 3 {
			s, _ := strconv.Atoi(m[1])
			e, _ := strconv.Atoi(m[2])
			if blockIdx != nil && blockIdx.Snapshot != nil {
				if s >= 0 && e > s && e <= blockIdx.utf16Len {
					if cs, ce, ok := rangeVisibleMerged(s, e, mergedVis); ok && cs == s && ce == e {
						shown := pickLinkLabelLazy(label, func() string { return blockIdx.sliceUTF16(cs, ce) })
						return fmt.Sprintf("[%s](#passage:%d-%d)", shown, cs, ce)
					}
				}
			}
			if mergedVis == nil && label != "" {
				return fmt.Sprintf("[%s](#%s)", label, ref)
			}
			return label
		}
		if m := savedDiscussRe.FindStringSubmatch(ref); len(m) == 2 {
			if ann, ok := r.lookupReadableAnnotation(m[1], mergedVis); ok {
				shown := pickLinkLabel(label, ann.exact)
				return fmt.Sprintf("[%s](#discussion:%s)", shown, ann.id)
			}
			return label
		}
		if m := blockRangeRe.FindStringSubmatch(ref); len(m) == 3 && blockIdx != nil {
			firstID := "b" + m[1]
			lastID := firstID
			if m[2] != "" {
				lastID = "b" + m[2]
			}
			i1, ok1 := blockIdx.ByID[firstID]
			i2, ok2 := blockIdx.ByID[lastID]
			if ok1 && ok2 {
				s1, e1, text1, vis1 := blockIdx.clipBlock(&blockIdx.Blocks[i1], mergedVis)
				s2, e2, vis2 := s1, e1, vis1
				if i2 != i1 {
					s2, e2, _, vis2 = blockIdx.clipBlock(&blockIdx.Blocks[i2], mergedVis)
				}
				if vis1 && vis2 && s1 <= s2 {
					if cs, ce, ok := rangeVisibleMerged(s1, e2, mergedVis); ok {
						shown := pickLinkLabel(label, text1)
						return fmt.Sprintf("[%s](#passage:%d-%d)", shown, cs, ce)
					}
				}
			}
			if isBare {
				return rawRef
			}
			return label
		}
		if strings.HasPrefix(ref, "annotation_") || strings.HasPrefix(ref, "comment_") {
			var ann *preparedAnnotation
			var ok bool
			if strings.HasPrefix(ref, "comment_") {
				if idx, found := r.annIdxByComment[ref]; found {
					pa := &r.annotations[idx]
					if pa.isReadable(mergedVis) {
						ann, ok = pa, true
					}
				}
			} else {
				ann, ok = r.lookupReadableAnnotation(ref, mergedVis)
			}
			if ok {
				shown := pickLinkLabel(label, ann.exact)
				return fmt.Sprintf("[%s](#discussion:%s)", shown, ann.id)
			}
			if isBare {
				return rawRef
			}
			return label
		}
		if isBare {
			return rawRef
		}
		return label
	}

	out := text
	if strings.Contains(out, "](#") {
		out = mdLinkCitationRe.ReplaceAllStringFunc(out, func(match string) string {
			m := mdLinkCitationRe.FindStringSubmatch(match)
			if len(m) != 3 {
				return match
			}
			return resolveRef(m[2], m[1], false)
		})
	}
	if strings.Contains(out, "[") {
		out = replaceBracketOutsideLinks(out, func(id string) string {
			return resolveRef(id, "", true)
		})
	}
	out = replaceBareOutsideLinks(out, func(id string) string {
		return resolveRef(id, "", true)
	})
	return out
}

// ResolveReplyLinks rewrites block IDs (b12, b12-b15) and discussion IDs
// (annotation_xxx, comment_xxx) into clickable #passage:<start>-<end> and
// #discussion:<annotationId> Markdown links matching assistant-reply-links.ts.
func ResolveReplyLinks(text string, art *store.ArticleRecord, blockIdx *BlockIndex, visible []TextRange) string {
	if strings.TrimSpace(text) == "" || !mayContainReplyLinkRef(text) {
		return text
	}
	resolver := newArticleLinkResolver(art, blockIdx)
	return resolver.resolveText(text, MergeRanges(visible))
}

func replaceBracketOutsideLinks(s string, fn func(string) string) string {
	locs := bracketCiteRe.FindAllStringSubmatchIndex(s, -1)
	if len(locs) == 0 {
		return s
	}
	var sb strings.Builder
	pos := 0
	for _, loc := range locs {
		start, end, idStart, idEnd := loc[0], loc[1], loc[2], loc[3]
		if end < len(s) && s[end] == '(' {
			continue
		}
		sb.WriteString(s[pos:start])
		sb.WriteString(fn(s[idStart:idEnd]))
		pos = end
	}
	sb.WriteString(s[pos:])
	return sb.String()
}

func replaceBareOutsideLinks(s string, fn func(string) string) string {
	locs := mdLinkCitationRe.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return replaceBareSegment(s, fn)
	}
	var sb strings.Builder
	pos := 0
	for _, loc := range locs {
		if loc[0] > pos {
			sb.WriteString(replaceBareSegment(s[pos:loc[0]], fn))
		}
		sb.WriteString(s[loc[0]:loc[1]])
		pos = loc[1]
	}
	if pos < len(s) {
		sb.WriteString(replaceBareSegment(s[pos:], fn))
	}
	return sb.String()
}

func replaceBareSegment(seg string, fn func(string) string) string {
	return bareCiteRe.ReplaceAllStringFunc(seg, func(match string) string {
		sub := bareCiteRe.FindStringSubmatchIndex(match)
		if len(sub) < 4 {
			return match
		}
		prefix := match[:sub[2]]
		id := match[sub[2]:sub[3]]
		suffix := match[sub[3]:]
		return prefix + fn(id) + suffix
	})
}

func pickLinkLabel(label, fallbackText string) string {
	return pickLinkLabelLazy(label, func() string { return fallbackText })
}

func pickLinkLabelLazy(label string, fallbackText func() string) string {
	trimmed := strings.TrimSpace(label)
	if trimmed != "" && !idInLabelRe.MatchString(trimmed) {
		return trimmed
	}
	cleaned := strings.NewReplacer("[", "", "]", "").Replace(fallbackText())
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	if cleaned == "" {
		if trimmed != "" {
			return trimmed
		}
		return "原文"
	}
	runes := []rune(cleaned)
	if len(runes) > 16 {
		return "「" + string(runes[:16]) + "…」"
	}
	return "「" + cleaned + "」"
}

func anchorQuote(raw json.RawMessage) string {
	var a struct {
		Exact string `json:"exact"`
	}
	_ = json.Unmarshal(raw, &a)
	return strings.TrimSpace(a.Exact)
}
