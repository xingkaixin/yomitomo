package store

import (
	"cmp"
	"encoding/json"
	"path"
	"regexp"
	"strings"
)

// Match packages/shared/src/sources/ebook-title-cleanup.ts. A stored display
// title can be a user's edit and must never pass through cleanup again.
func ebookDisplayTitle(title, byline string, metadata json.RawMessage) string {
	var meta struct{ DisplayTitle, OriginalTitle, FileName string }
	if json.Unmarshal(metadata, &meta) != nil {
		return title
	}
	if meta.DisplayTitle != "" {
		return meta.DisplayTitle
	}
	return CleanEbookTitle(cmp.Or(meta.OriginalTitle, title), meta.FileName, byline)
}

func (a ArticleSummaryRecord) DisplayTitle() string {
	if a.Ebook != nil {
		return ebookDisplayTitle(a.Title, a.Byline, a.Ebook.Metadata)
	}
	return a.Title
}

func (a *ArticleRecord) DisplayTitle() string {
	if a.Ebook != nil {
		return ebookDisplayTitle(a.Title, a.Byline, a.Ebook.Metadata)
	}
	return a.Title
}

var (
	beforeNumber   = regexp.MustCompile(`([㐀-鿿]) +([0-9])`)
	afterNumber    = regexp.MustCompile(`([0-9]) +([㐀-鿿])`)
	ebookExtension = regexp.MustCompile(`(?i)\.(epub|azw3|mobi)$`)
	fileSource     = regexp.MustCompile(`(?i)\s*[\[(（【]\s*(z-library|z-lib(\.org)?|zlibrary)\s*[\])）】]\s*`)
	fileSourceTail = regexp.MustCompile(`(?i)\s*[-_—–]\s*(z-library|z-lib(\.org)?|zlibrary)\s*$`)
	promotion      = regexp.MustCompile(`推荐|豆瓣|评分|畅销|经典|荣获|大奖|奥斯卡|普利策|雨果奖|星云奖|出品|力荐|震惊全球|首度披露|作者经典之作|横扫|勇夺|揭露`)
	creatorPromo   = regexp.MustCompile(`全新长篇|长篇历史小说|历史小说|心灵之旅|作品系列`)
	producer       = regexp.MustCompile(`[，,、\s]+[^，,、\s]{1,18}出品$`)
	publisher      = regexp.MustCompile(`(浦睿文化|读客熊猫君|读客|磨铁文化|果麦文化|后浪|湛庐文化|理想国)出品$`)
	endorsed       = regexp.MustCompile(`[，,、\s]*[^\s，,、]{1,18}力荐$`)
)

func normalizedTitle(title string) string {
	title = strings.Join(strings.Fields(title), " ")
	title = beforeNumber.ReplaceAllString(title, "$1$2")
	return afterNumber.ReplaceAllString(title, "$1$2")
}

func CleanEbookTitle(original, fileName, creator string) string {
	title := normalizedTitle(original)
	creator = normalizedTitle(creator)
	switch strings.ToLower(title) {
	case "", "未知", "unknown", "untitled", "untitled book", "无题":
	default:
		if display := withoutPromotions(title, creator); display != "" {
			return display
		}
	}
	name := path.Base(strings.ReplaceAll(fileName, `\`, "/"))
	if name == "/" || name == "." {
		name = ""
	}
	name = normalizedTitle(ebookExtension.ReplaceAllString(name, ""))
	name = fileSourceTail.ReplaceAllString(fileSource.ReplaceAllString(name, " "), "")
	if creator != "" {
		suffix := regexp.QuoteMeta(creator) + `\s*$`
		name = regexp.MustCompile(`(?i)\s*[-_—–]\s*`+suffix).ReplaceAllString(name, "")
		name = regexp.MustCompile(`(?i)\s*[-_]\s*`+suffix).ReplaceAllString(name, "")
	}
	return cmp.Or(normalizedTitle(name), title, "未命名电子书")
}

func withoutPromotions(title, creator string) string {
	for _, pair := range [][2]string{{"（", "）"}, {"(", ")"}, {"【", "】"}, {"[", "]"}, {"「", "」"}, {"『", "』"}} {
		open, close := pair[0], pair[1]
		var text strings.Builder
		for title != "" {
			before, rest, found := strings.Cut(title, open)
			text.WriteString(before)
			if !found {
				break
			}
			content, tail, closed := strings.Cut(rest, close)
			if !promotion.MatchString(content) && !(creator != "" && strings.Contains(normalizedTitle(content), creator+"作品系列")) {
				text.WriteString(open + content)
				if closed {
					text.WriteString(close)
				}
			}
			title = tail
		}
		title = text.String()
	}
	if creator != "" {
		if before, after, found := strings.Cut(title, creator); found && strings.TrimSpace(before) != "" && creatorPromo.MatchString(after) {
			title = strings.TrimRight(before, " ,，、:：;；.。!！?？|｜-—–_([{（【「『")
		}
	}
	title = producer.ReplaceAllString(title, "")
	title = publisher.ReplaceAllString(title, "")
	return normalizedTitle(endorsed.ReplaceAllString(title, ""))
}
