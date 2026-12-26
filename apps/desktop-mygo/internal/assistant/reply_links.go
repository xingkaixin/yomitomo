package assistant

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/store"
)

var (
	mdLinkCitationRe = regexp.MustCompile(`\[([^\]\n]+)\]\(#([\w:–—-]+)\)`)
	bracketCiteRe    = regexp.MustCompile(`\[(b\d+(?:\s*[-–—]\s*b?\d+)?|(?:comment|annotation)_\w+)\]`)
	bareCiteRe       = regexp.MustCompile(`(?:^|[^\w#:/.\-\[])(b\d+(?:\s*[-–—]\s*b?\d+)?|(?:comment|annotation)_\w+)(?:$|[^\w])`)
	idInLabelRe      = regexp.MustCompile(`(?i)(?:^|[^\w])(?:b\d+(?:\s*[-–—]\s*b?\d+)?|(?:comment|annotation)_\w+)(?:$|[^\w])`)
	blockRangeRe     = regexp.MustCompile(`(?i)^b(\d+)(?:\s*[-–—]\s*b?(\d+))?$`)
	savedPassageRe   = regexp.MustCompile(`^passage:(\d+)-(\d+)$`)
	savedDiscussRe   = regexp.MustCompile(`^discussion:(\w+)$`)
)

// ResolveReplyLinks rewrites block IDs (b12, b12-b15) and discussion IDs
// (annotation_xxx, comment_xxx) into clickable #passage:<start>-<end> and
// #discussion:<annotationId> Markdown links matching assistant-reply-links.ts.
func ResolveReplyLinks(text string, art *store.ArticleRecord, blockIdx *BlockIndex, visible []TextRange) string {
	if strings.TrimSpace(text) == "" {
		return text
	}
	annByID := map[string]store.AnnotationRecord{}
	annByComment := map[string]string{}
	if art != nil {
		for _, a := range art.Annotations {
			annByID[a.ID] = a
			for _, c := range a.Comments {
				annByComment[c.ID] = a.ID
			}
		}
	}

	resolveRef := func(rawRef, label string, isBare bool) string {
		ref := strings.TrimSpace(rawRef)
		// Already-saved #passage:start-end
		if m := savedPassageRe.FindStringSubmatch(ref); len(m) == 3 {
			s, _ := strconv.Atoi(m[1])
			e, _ := strconv.Atoi(m[2])
			if blockIdx != nil && blockIdx.Snapshot != nil {
				textLen := utf8.RuneCountInString(blockIdx.Snapshot.Text)
				if s >= 0 && e > s && e <= textLen {
					if cs, ce, ok := RangeVisible(s, e, visible); ok {
						shown := pickLinkLabel(label, sliceRunes(blockIdx.Snapshot.Text, cs, ce))
						return fmt.Sprintf("[%s](#passage:%d-%d)", shown, cs, ce)
					}
				}
			}
			if len(visible) == 0 && label != "" {
				return fmt.Sprintf("[%s](#%s)", label, ref)
			}
			return label
		}
		// Already-saved #discussion:annotationId
		if m := savedDiscussRe.FindStringSubmatch(ref); len(m) == 2 {
			if ann, ok := annByID[m[1]]; ok {
				shown := pickLinkLabel(label, anchorQuote(ann.Anchor))
				return fmt.Sprintf("[%s](#discussion:%s)", shown, ann.ID)
			}
			return label
		}
		// Block or block range: bN or bN-bM
		if m := blockRangeRe.FindStringSubmatch(ref); len(m) == 3 && blockIdx != nil {
			firstID := "b" + m[1]
			lastID := firstID
			if m[2] != "" {
				lastID = "b" + m[2]
			}
			i1, ok1 := blockIdx.ByID[firstID]
			i2, ok2 := blockIdx.ByID[lastID]
			if ok1 && ok2 && blockIdx.Blocks[i1].Start <= blockIdx.Blocks[i2].Start {
				s := blockIdx.Blocks[i1].Start
				e := blockIdx.Blocks[i2].End
				if cs, ce, ok := RangeVisible(s, e, visible); ok {
					excerpt := blockIdx.Blocks[i1].Text
					shown := pickLinkLabel(label, excerpt)
					return fmt.Sprintf("[%s](#passage:%d-%d)", shown, cs, ce)
				}
			}
			if isBare {
				return rawRef
			}
			return label
		}
		// Annotation or comment ID
		if strings.HasPrefix(ref, "annotation_") || strings.HasPrefix(ref, "comment_") {
			annID := ref
			if strings.HasPrefix(ref, "comment_") {
				annID = annByComment[ref]
			}
			if ann, ok := annByID[annID]; ok {
				shown := pickLinkLabel(label, anchorQuote(ann.Anchor))
				return fmt.Sprintf("[%s](#discussion:%s)", shown, ann.ID)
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

	// Pass 1: explicit markdown links [label](#ref)
	out := mdLinkCitationRe.ReplaceAllStringFunc(text, func(match string) string {
		m := mdLinkCitationRe.FindStringSubmatch(match)
		if len(m) != 3 {
			return match
		}
		return resolveRef(m[2], m[1], false)
	})
	// Pass 2: bracketed citations [b12], [comment_xxx] (skip when followed by "(")
	out = replaceBracketOutsideLinks(out, func(id string) string {
		return resolveRef(id, "", true)
	})
	// Pass 3: bare citations b12, comment_xxx (avoid rewriting inside existing markdown links)
	out = replaceBareOutsideLinks(out, func(id string) string {
		return resolveRef(id, "", true)
	})
	return out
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
	// Skip already-resolved markdown links `[...](#...)`.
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
	trimmed := strings.TrimSpace(label)
	if trimmed != "" && !idInLabelRe.MatchString(trimmed) {
		return trimmed
	}
	cleaned := strings.NewReplacer("[", "", "]", "").Replace(fallbackText)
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

func sliceRunes(s string, start, end int) string {
	r := []rune(s)
	if start < 0 {
		start = 0
	}
	if end > len(r) {
		end = len(r)
	}
	if start >= end {
		return ""
	}
	return string(r[start:end])
}

func anchorQuote(raw json.RawMessage) string {
	var a struct {
		Exact string `json:"exact"`
	}
	_ = json.Unmarshal(raw, &a)
	return strings.TrimSpace(a.Exact)
}
