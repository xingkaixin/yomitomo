package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	xhtml "golang.org/x/net/html"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

var (
	fxTwitterBaseURL = "https://api.fxtwitter.com"
	twitterOEmbedURL = "https://publish.twitter.com/oembed"
)

var (
	xPostPathRe   = regexp.MustCompile(`(?i)^/([a-z0-9_]{1,15})/(status|article)/([0-9]+)(?:/|$)`)
	xStatusHrefRe = regexp.MustCompile(`(?i)(?:^|/)([a-z0-9_]{1,15})/status/([0-9]+)(?:[/?#]|$)`)
	xFenceCodeRe  = regexp.MustCompile("(?s)^```([a-zA-Z0-9_+-]*)\\r?\\n(.*?)\\r?\\n?```$")
	multiNewline  = regexp.MustCompile(`\n\n+`)
)

func isXHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	switch h {
	case "x.com", "www.x.com", "mobile.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com":
		return true
	}
	return false
}

// ParseXPostURL recognizes x.com / twitter.com status and article URLs.
func ParseXPostURL(rawURL string) (username, kind, id string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !isXHost(u.Hostname()) {
		return "", "", "", false
	}
	m := xPostPathRe.FindStringSubmatch(u.Path)
	if len(m) != 4 {
		return "", "", "", false
	}
	return m[1], strings.ToLower(m[2]), m[3], true
}

// FetchXPost retrieves public X/Twitter post or X Article content via FxTwitter
// with a fallback to Twitter's oEmbed endpoint, matching Electron's defuddle extractor.
func FetchXPost(ctx context.Context, rawURL string) (store.ArticleRecord, error) {
	username, kind, id, ok := ParseXPostURL(rawURL)
	if !ok {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_INVALID_URL"}
	}
	if rec, err := fetchFxTwitterPost(ctx, rawURL, username, kind, id); err == nil {
		return rec, nil
	} else if ctx.Err() != nil {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_CANCELED"}
	}
	if rec, err := fetchTwitterOEmbed(ctx, rawURL, username, id); err == nil {
		return rec, nil
	} else if ctx.Err() != nil {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_CANCELED"}
	} else {
		return store.ArticleRecord{}, err
	}
}

type fxTwitterResponse struct {
	Code  int      `json:"code"`
	Tweet *fxTweet `json:"tweet"`
}

type fxTweet struct {
	URL       string     `json:"url"`
	ID        string     `json:"id"`
	Text      string     `json:"text"`
	RawText   *fxRawText `json:"raw_text"`
	Author    fxAuthor   `json:"author"`
	CreatedAt string     `json:"created_at"`
	Media     *fxMedia   `json:"media"`
	Article   *fxArticle `json:"article"`
	Quote     *fxTweet   `json:"quote"`
}

type fxRawText struct {
	Text   string    `json:"text"`
	Facets []fxFacet `json:"facets"`
}

type fxFacet struct {
	Type        string `json:"type"`
	Indices     []int  `json:"indices"`
	Original    string `json:"original"`
	Replacement string `json:"replacement"`
	Text        string `json:"text"`
}

type fxAuthor struct {
	Name       string `json:"name"`
	ScreenName string `json:"screen_name"`
}

type fxMedia struct {
	Photos []fxPhoto `json:"photos"`
}

type fxPhoto struct {
	URL     string `json:"url"`
	AltText string `json:"altText"`
}

type fxArticle struct {
	Title         string          `json:"title"`
	PreviewText   string          `json:"preview_text"`
	CreatedAt     string          `json:"created_at"`
	CoverMedia    *fxMediaEntity  `json:"cover_media"`
	MediaEntities []fxMediaEntity `json:"media_entities"`
	Content       fxArticleBody   `json:"content"`
}

type fxArticleBody struct {
	Blocks    []fxBlock   `json:"blocks"`
	EntityMap fxEntityMap `json:"entityMap"`
}

type fxBlock struct {
	Type              string          `json:"type"`
	Text              string          `json:"text"`
	InlineStyleRanges []fxInlineRange `json:"inlineStyleRanges"`
	EntityRanges      []fxEntityRange `json:"entityRanges"`
	Data              *fxBlockData    `json:"data"`
}

type fxInlineRange struct {
	Offset int    `json:"offset"`
	Length int    `json:"length"`
	Style  string `json:"style"`
}

type fxEntityRange struct {
	Offset int `json:"offset"`
	Length int `json:"length"`
	Key    int `json:"key"`
}

type fxBlockData struct {
	Mentions []fxBlockLink `json:"mentions"`
	URLs     []fxBlockLink `json:"urls"`
}

type fxBlockLink struct {
	FromIndex int    `json:"fromIndex"`
	ToIndex   int    `json:"toIndex"`
	Text      string `json:"text"`
}

type fxEntity struct {
	Type string       `json:"type"`
	Data fxEntityData `json:"data"`
}

type fxEntityData struct {
	URL        string        `json:"url"`
	Caption    string        `json:"caption"`
	Markdown   string        `json:"markdown"`
	MediaItems []fxMediaItem `json:"mediaItems"`
}

type fxMediaItem struct {
	MediaID json.RawMessage `json:"mediaId"`
}

func (m fxMediaItem) idString() string {
	var s string
	if json.Unmarshal(m.MediaID, &s) == nil {
		return s
	}
	return strings.TrimSpace(string(m.MediaID))
}

// fxEntityMap accepts both FxTwitter's array format ([{key, value}]) and DraftJS's map format.
type fxEntityMap map[string]fxEntity

func (m *fxEntityMap) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if trimmed[0] == '[' {
		var entries []struct {
			Key   json.RawMessage `json:"key"`
			Value fxEntity        `json:"value"`
		}
		if err := json.Unmarshal(trimmed, &entries); err != nil {
			return err
		}
		out := make(fxEntityMap, len(entries))
		for _, e := range entries {
			var ks string
			if json.Unmarshal(e.Key, &ks) != nil {
				ks = strings.TrimSpace(string(e.Key))
			}
			out[ks] = e.Value
		}
		*m = out
		return nil
	}
	var raw map[string]fxEntity
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return err
	}
	*m = fxEntityMap(raw)
	return nil
}

type fxMediaEntity struct {
	MediaID   json.RawMessage `json:"media_id"`
	MediaInfo fxMediaInfo     `json:"media_info"`
}

func (m fxMediaEntity) idString() string {
	var s string
	if json.Unmarshal(m.MediaID, &s) == nil {
		return s
	}
	return strings.TrimSpace(string(m.MediaID))
}

type fxMediaInfo struct {
	TypeName       string           `json:"__typename"`
	OriginalImgURL string           `json:"original_img_url"`
	PreviewImage   *fxPreviewImage  `json:"preview_image"`
	Variants       []fxVideoVariant `json:"variants"`
}

type fxPreviewImage struct {
	OriginalImgURL string `json:"original_img_url"`
}

type fxVideoVariant struct {
	ContentType string `json:"content_type"`
	BitRate     int    `json:"bit_rate"`
	URL         string `json:"url"`
}

func fetchFxTwitterPost(ctx context.Context, rawURL, username, kind, id string) (store.ArticleRecord, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	apiURL := fmt.Sprintf("%s/%s/status/%s", strings.TrimRight(fxTwitterBaseURL, "/"), url.PathEscape(username), id)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return store.ArticleRecord{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Yomitomo/1.0)")
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return store.ArticleRecord{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return store.ArticleRecord{}, fmt.Errorf("fxtwitter HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxArticleHTMLBytes))
	if err != nil {
		return store.ArticleRecord{}, err
	}
	var payload fxTwitterResponse
	if err := json.Unmarshal(body, &payload); err != nil || payload.Tweet == nil {
		return store.ArticleRecord{}, fmt.Errorf("fxtwitter empty payload")
	}

	tweet := payload.Tweet
	screenName := strings.TrimSpace(tweet.Author.ScreenName)
	if screenName == "" {
		screenName = username
	}
	handle := "@" + screenName
	canonicalURL := xCanonicalURL(rawURL, screenName, kind, id, tweet.URL)

	if tweet.Article != nil && len(tweet.Article.Content.Blocks) > 0 {
		contentHTML := renderFxArticle(tweet.Article)
		plain := plainTextFromHTMLFragment(contentHTML)
		if plain == "" && !strings.Contains(strings.ToLower(contentHTML), "<img") {
			return store.ArticleRecord{}, fmt.Errorf("fxtwitter empty article")
		}
		title := strings.TrimSpace(tweet.Article.Title)
		if title == "" {
			title = fmt.Sprintf("Post by %s on X", handle)
		}
		excerpt := strings.TrimSpace(tweet.Article.PreviewText)
		leadImg := ""
		if tweet.Article.CoverMedia != nil {
			leadImg = strings.TrimSpace(tweet.Article.CoverMedia.MediaInfo.OriginalImgURL)
		}
		return buildWebArticleRecord(rawURL, canonicalURL, title, handle, excerpt, "X (Twitter)", "https://x.com/favicon.ico", leadImg, "", contentHTML, plain), nil
	}

	postHTML := renderFxTweet(tweet)
	if strings.TrimSpace(postHTML) == "" {
		return store.ArticleRecord{}, fmt.Errorf("fxtwitter empty tweet")
	}
	contentHTML := `<article><div class="twitter post"><div class="post-content">` + "\n" + postHTML + "\n</div></div></article>"
	plain := plainTextFromHTMLFragment(contentHTML)
	if plain == "" && !strings.Contains(strings.ToLower(contentHTML), "<img") {
		return store.ArticleRecord{}, fmt.Errorf("fxtwitter empty tweet")
	}
	title := fmt.Sprintf("Post by %s on X", handle)
	excerpt := compactExcerpt(tweet.Text, 140)
	return buildWebArticleRecord(rawURL, canonicalURL, title, handle, excerpt, "X (Twitter)", "https://x.com/favicon.ico", "", "", contentHTML, plain), nil
}

func fetchTwitterOEmbed(ctx context.Context, rawURL, username, id string) (store.ArticleRecord, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	endpoint := fmt.Sprintf("%s?url=%s&omit_script=true", twitterOEmbedURL, url.QueryEscape(rawURL))
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return store.ArticleRecord{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Yomitomo/1.0)")
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return store.ArticleRecord{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_REQUEST_FAILED", Message: fmt.Sprintf("oembed HTTP %d", resp.StatusCode)}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxArticleHTMLBytes))
	if err != nil {
		return store.ArticleRecord{}, err
	}
	var data struct {
		HTML       string `json:"html"`
		AuthorName string `json:"author_name"`
		AuthorURL  string `json:"author_url"`
	}
	if err := json.Unmarshal(body, &data); err != nil || strings.TrimSpace(data.HTML) == "" {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_RENDER_EMPTY"}
	}

	doc, err := xhtml.Parse(strings.NewReader("<html><body>" + data.HTML + "</body></html>"))
	if err != nil {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_PARSE_FAILED", Message: err.Error()}
	}
	bq := findTag(doc, "blockquote")
	if bq == nil {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_RENDER_EMPTY"}
	}
	var parts []string
	for c := bq.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode && c.Data == "p" {
			var buf bytes.Buffer
			_ = xhtml.Render(&buf, c)
			parts = append(parts, buf.String())
		}
	}
	if len(parts) == 0 {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_RENDER_EMPTY"}
	}
	contentHTML := `<article><div class="twitter post"><div class="post-content">` + "\n" + strings.Join(parts, "\n") + "\n</div></div></article>"
	plain := plainTextFromHTMLFragment(contentHTML)
	if plain == "" {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_RENDER_EMPTY"}
	}

	author := ""
	if u, err := url.Parse(strings.TrimSpace(data.AuthorURL)); err == nil {
		if seg := strings.Trim(u.Path, "/"); seg != "" && !strings.Contains(seg, "/") {
			author = "@" + seg
		}
	}
	if author == "" {
		author = strings.TrimSpace(data.AuthorName)
	}
	if author == "" && username != "" {
		author = "@" + username
	}
	title := fmt.Sprintf("Post by %s on X", author)
	canonicalURL := xCanonicalURL(rawURL, strings.TrimPrefix(author, "@"), "status", id, "")
	return buildWebArticleRecord(rawURL, canonicalURL, title, author, compactExcerpt(plain, 140), "X (Twitter)", "https://x.com/favicon.ico", "", "", contentHTML, plain), nil
}

func xCanonicalURL(rawURL, screenName, kind, id, apiURL string) string {
	if u, err := url.Parse(strings.TrimSpace(apiURL)); err == nil && (u.Scheme == "http" || u.Scheme == "https") && isXHost(u.Hostname()) {
		u.RawQuery = ""
		u.Fragment = ""
		return u.String()
	}
	if screenName != "" && id != "" {
		if kind != "article" {
			kind = "status"
		}
		return fmt.Sprintf("https://x.com/%s/%s/%s", screenName, kind, id)
	}
	if u, err := url.Parse(strings.TrimSpace(rawURL)); err == nil {
		u.Fragment = ""
		return u.String()
	}
	return rawURL
}

type htmlMarker struct {
	offset int
	close  bool
	tag    string
}

func applyTextMarkers(runes []rune, markers []htmlMarker) string {
	if len(markers) == 0 {
		return html.EscapeString(string(runes))
	}
	slices.SortStableFunc(markers, func(a, b htmlMarker) int {
		if a.offset != b.offset {
			if a.offset < b.offset {
				return -1
			}
			return 1
		}
		if a.close != b.close {
			if a.close {
				return -1
			}
			return 1
		}
		return 0
	})
	var sb strings.Builder
	pos := 0
	for _, m := range markers {
		off := maxInt(0, minInt(len(runes), m.offset))
		if off > pos {
			sb.WriteString(html.EscapeString(string(runes[pos:off])))
			pos = off
		}
		sb.WriteString(m.tag)
	}
	if pos < len(runes) {
		sb.WriteString(html.EscapeString(string(runes[pos:])))
	}
	return sb.String()
}

func utf16ToRuneOffset(text string, utf16Off int) int {
	if utf16Off <= 0 {
		return 0
	}
	u16 := 0
	runeIdx := 0
	for _, r := range text {
		if u16 >= utf16Off {
			break
		}
		u16 += utf16.RuneLen(r)
		runeIdx++
	}
	return runeIdx
}

func renderFxTweet(tweet *fxTweet) string {
	text := tweet.Text
	var facets []fxFacet
	if tweet.RawText != nil && tweet.RawText.Text != "" {
		text = tweet.RawText.Text
		for _, f := range tweet.RawText.Facets {
			if f.Type != "media" && len(f.Indices) == 2 {
				facets = append(facets, f)
			}
		}
	}

	var parts []string
	if text != "" {
		sepLocs := multiNewline.FindAllStringIndex(text, -1)
		bytePos := 0
		runePos := 0
		emitPara := func(byteStart, byteEnd int) {
			paraStr := text[byteStart:byteEnd]
			paraRunes := []rune(paraStr)
			paraStart := runePos
			paraEnd := runePos + len(paraRunes)
			runePos = paraEnd

			trimmedLeft := strings.TrimLeft(paraStr, " \t")
			isQuote := strings.HasPrefix(trimmedLeft, ">")
			contentRunes := paraRunes
			contentStart := paraStart
			if isQuote {
				afterGt := strings.TrimLeft(trimmedLeft[1:], " \t")
				delta := len(paraRunes) - len([]rune(afterGt))
				contentRunes = paraRunes[delta:]
				contentStart = paraStart + delta
			}

			var markers []htmlMarker
			for _, f := range facets {
				fStart, fEnd := f.Indices[0], f.Indices[1]
				if fEnd <= contentStart || fStart >= paraEnd {
					continue
				}
				relStart := maxInt(0, fStart-contentStart)
				relEnd := minInt(len(contentRunes), fEnd-contentStart)
				if relEnd <= relStart {
					continue
				}
				switch f.Type {
				case "bold":
					markers = append(markers, htmlMarker{relStart, false, "<strong>"}, htmlMarker{relEnd, true, "</strong>"})
				case "italic":
					markers = append(markers, htmlMarker{relStart, false, "<em>"}, htmlMarker{relEnd, true, "</em>"})
				case "mention":
					if f.Text != "" {
						href := "https://x.com/" + html.EscapeString(f.Text)
						markers = append(markers, htmlMarker{relStart, false, `<a href="` + href + `">`}, htmlMarker{relEnd, true, "</a>"})
					}
				case "url":
					target := f.Original
					if target == "" {
						target = f.Replacement
					}
					if target != "" {
						markers = append(markers, htmlMarker{relStart, false, `<a href="` + html.EscapeString(target) + `">`}, htmlMarker{relEnd, true, "</a>"})
					}
				}
			}

			rendered := strings.ReplaceAll(applyTextMarkers(contentRunes, markers), "\n", "<br>")
			if isQuote {
				parts = append(parts, "<blockquote><p>"+rendered+"</p></blockquote>")
			} else if strings.TrimSpace(rendered) != "" {
				parts = append(parts, "<p>"+rendered+"</p>")
			}
		}

		for _, loc := range sepLocs {
			emitPara(bytePos, loc[0])
			runePos += len([]rune(text[loc[0]:loc[1]]))
			bytePos = loc[1]
		}
		emitPara(bytePos, len(text))
	}

	if tweet.Media != nil {
		for _, photo := range tweet.Media.Photos {
			if strings.TrimSpace(photo.URL) != "" {
				parts = append(parts, fmt.Sprintf(`<img src="%s" alt="%s">`, html.EscapeString(photo.URL), html.EscapeString(photo.AltText)))
			}
		}
	}

	if tweet.Quote != nil && (strings.TrimSpace(tweet.Quote.Text) != "" || (tweet.Quote.RawText != nil && strings.TrimSpace(tweet.Quote.RawText.Text) != "")) {
		// Prevent infinite recursion on malformed payloads.
		q := *tweet.Quote
		q.Quote = nil
		if qHTML := renderFxTweet(&q); qHTML != "" {
			var qParts []string
			if q.Author.ScreenName != "" {
				qParts = append(qParts, fmt.Sprintf(`<p><strong>@%s</strong></p>`, html.EscapeString(q.Author.ScreenName)))
			}
			qParts = append(qParts, qHTML)
			parts = append(parts, "<blockquote>"+strings.Join(qParts, "\n")+"</blockquote>")
		}
	}

	return strings.Join(parts, "\n")
}

func renderFxArticle(article *fxArticle) string {
	var parts []string
	if article.CoverMedia != nil && strings.TrimSpace(article.CoverMedia.MediaInfo.OriginalImgURL) != "" {
		parts = append(parts, fmt.Sprintf(`<img src="%s" alt="Cover image">`, html.EscapeString(article.CoverMedia.MediaInfo.OriginalImgURL)))
	}

	blocks := article.Content.Blocks
	for i := 0; i < len(blocks); {
		b := blocks[i]
		if b.Type == "unordered-list-item" || b.Type == "ordered-list-item" {
			listType := b.Type
			tag := "ul"
			if listType == "ordered-list-item" {
				tag = "ol"
			}
			var items []string
			for i < len(blocks) && blocks[i].Type == listType {
				items = append(items, "<li>"+renderFxInlineBlock(blocks[i], article.Content.EntityMap)+"</li>")
				i++
			}
			parts = append(parts, "<"+tag+">"+strings.Join(items, "")+"</"+tag+">")
			continue
		}
		if rendered := renderFxArticleBlock(b, article.Content.EntityMap, article.MediaEntities); rendered != "" {
			parts = append(parts, rendered)
		}
		i++
	}
	return `<article class="x-article">` + strings.Join(parts, "\n") + `</article>`
}

func renderFxArticleBlock(b fxBlock, entities fxEntityMap, media []fxMediaEntity) string {
	switch b.Type {
	case "header-one":
		return "<h1>" + renderFxInlineBlock(b, entities) + "</h1>"
	case "header-two":
		return "<h2>" + renderFxInlineBlock(b, entities) + "</h2>"
	case "header-three":
		return "<h3>" + renderFxInlineBlock(b, entities) + "</h3>"
	case "blockquote":
		if strings.TrimSpace(b.Text) == "" {
			return ""
		}
		return "<blockquote><p>" + renderFxInlineBlock(b, entities) + "</p></blockquote>"
	case "code-block":
		return "<pre><code>" + html.EscapeString(b.Text) + "</code></pre>"
	case "atomic":
		return renderFxAtomicBlock(b, entities, media)
	default:
		if strings.TrimSpace(b.Text) == "" {
			return ""
		}
		return "<p>" + renderFxInlineBlock(b, entities) + "</p>"
	}
}

func renderFxAtomicBlock(b fxBlock, entities fxEntityMap, media []fxMediaEntity) string {
	if len(b.EntityRanges) == 0 {
		return ""
	}
	entity, ok := entities[fmt.Sprintf("%d", b.EntityRanges[0].Key)]
	if !ok {
		return ""
	}
	switch entity.Type {
	case "MEDIA":
		caption := strings.TrimSpace(entity.Data.Caption)
		var items []string
		for _, mi := range entity.Data.MediaItems {
			mid := mi.idString()
			for _, me := range media {
				if me.idString() != mid {
					continue
				}
				info := me.MediaInfo
				if info.TypeName == "ApiImage" && info.OriginalImgURL != "" {
					items = append(items, fmt.Sprintf(`<img src="%s" alt="%s">`, html.EscapeString(info.OriginalImgURL), html.EscapeString(caption)))
				} else if info.TypeName == "ApiVideo" && info.PreviewImage != nil && info.PreviewImage.OriginalImgURL != "" {
					bestURL := ""
					bestRate := -1
					for _, v := range info.Variants {
						if v.ContentType == "video/mp4" && v.BitRate > bestRate && v.URL != "" {
							bestRate = v.BitRate
							bestURL = v.URL
						}
					}
					if bestURL != "" {
						items = append(items, fmt.Sprintf(`<video src="%s" poster="%s" controls></video>`, html.EscapeString(bestURL), html.EscapeString(info.PreviewImage.OriginalImgURL)))
					} else {
						items = append(items, fmt.Sprintf(`<img src="%s" alt="%s">`, html.EscapeString(info.PreviewImage.OriginalImgURL), html.EscapeString(caption)))
					}
				}
				break
			}
		}
		if len(items) > 0 && caption != "" {
			return "<figure>" + strings.Join(items, "\n") + "<figcaption>" + html.EscapeString(caption) + "</figcaption></figure>"
		}
		if len(items) > 0 {
			var figs []string
			for _, item := range items {
				figs = append(figs, "<figure>"+item+"</figure>")
			}
			return strings.Join(figs, "\n")
		}
		if caption != "" {
			return "<figure><figcaption>" + html.EscapeString(caption) + "</figcaption></figure>"
		}
		return ""
	case "MARKDOWN":
		md := entity.Data.Markdown
		if m := xFenceCodeRe.FindStringSubmatch(md); len(m) == 3 {
			langAttr := ""
			if m[1] != "" {
				esc := html.EscapeString(m[1])
				langAttr = fmt.Sprintf(` class="language-%s" data-lang="%s"`, esc, esc)
			}
			return fmt.Sprintf("<pre><code%s>%s</code></pre>", langAttr, html.EscapeString(m[2]))
		}
		return "<pre><code>" + html.EscapeString(md) + "</code></pre>"
	default:
		return ""
	}
}

func renderFxInlineBlock(b fxBlock, entities fxEntityMap) string {
	if b.Text == "" {
		return ""
	}
	runes := []rune(b.Text)
	var markers []htmlMarker
	for _, r := range b.InlineStyleRanges {
		start := utf16ToRuneOffset(b.Text, r.Offset)
		end := utf16ToRuneOffset(b.Text, r.Offset+r.Length)
		if end <= start {
			continue
		}
		switch r.Style {
		case "Bold":
			markers = append(markers, htmlMarker{start, false, "<strong>"}, htmlMarker{end, true, "</strong>"})
		case "Italic":
			markers = append(markers, htmlMarker{start, false, "<em>"}, htmlMarker{end, true, "</em>"})
		case "Code":
			markers = append(markers, htmlMarker{start, false, "<code>"}, htmlMarker{end, true, "</code>"})
		case "Strikethrough":
			markers = append(markers, htmlMarker{start, false, "<del>"}, htmlMarker{end, true, "</del>"})
		}
	}
	for _, r := range b.EntityRanges {
		entity, ok := entities[fmt.Sprintf("%d", r.Key)]
		if !ok || entity.Type != "LINK" || entity.Data.URL == "" {
			continue
		}
		start := utf16ToRuneOffset(b.Text, r.Offset)
		end := utf16ToRuneOffset(b.Text, r.Offset+r.Length)
		if end <= start {
			continue
		}
		markers = append(markers, htmlMarker{start, false, `<a href="` + html.EscapeString(entity.Data.URL) + `">`}, htmlMarker{end, true, "</a>"})
	}
	if b.Data != nil {
		for _, m := range b.Data.Mentions {
			if m.Text != "" && m.ToIndex > m.FromIndex {
				href := "https://x.com/" + html.EscapeString(m.Text)
				markers = append(markers, htmlMarker{m.FromIndex, false, `<a href="` + href + `">`}, htmlMarker{m.ToIndex, true, "</a>"})
			}
		}
		for _, u := range b.Data.URLs {
			if u.Text != "" && u.ToIndex > u.FromIndex {
				markers = append(markers, htmlMarker{u.FromIndex, false, `<a href="` + html.EscapeString(u.Text) + `">`}, htmlMarker{u.ToIndex, true, "</a>"})
			}
		}
	}
	return applyTextMarkers(runes, markers)
}

// extractRenderedXArticle extracts an X Article or tweet thread from a live-rendered
// X.com DOM (e.g. from interactive browser capture), avoiding UI chrome and spinner SVGs.
func extractRenderedXArticle(pageURL string, baseURL *url.URL, doc *xhtml.Node) (store.ArticleRecord, bool) {
	if baseURL == nil || !isXHost(baseURL.Hostname()) {
		return store.ArticleRecord{}, false
	}
	if artNode := findByAttr(doc, "data-testid", "twitterArticleRichTextView"); artNode != nil {
		return extractRenderedXLongArticle(pageURL, baseURL, doc, artNode)
	}
	var tweets []*xhtml.Node
	var collect func(*xhtml.Node, bool)
	collect = func(n *xhtml.Node, inArticle bool) {
		if n.Type == xhtml.ElementNode && n.Data == "article" {
			if !inArticle && (attrVal(n, "data-testid") == "tweet" || findStatusHandle(n) != "") {
				tweets = append(tweets, n)
				return
			}
			inArticle = true
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			collect(c, inArticle)
		}
	}
	collect(doc, false)
	if len(tweets) == 0 {
		return store.ArticleRecord{}, false
	}

	mainHandle := extractTweetHandle(tweets[0])
	var parts []string
	for i, tw := range tweets {
		if i > 0 {
			h := extractTweetHandle(tw)
			if mainHandle == "" || !strings.EqualFold(h, mainHandle) {
				break
			}
		}
		if body := renderTweetDOM(tw, baseURL); body != "" {
			parts = append(parts, body)
		}
	}
	if len(parts) == 0 {
		return store.ArticleRecord{}, false
	}

	contentHTML := `<article><div class="twitter post"><div class="post-content">` + "\n" + strings.Join(parts, "\n<hr>\n") + "\n</div></div></article>"
	plain := plainTextFromHTMLFragment(contentHTML)
	if plain == "" && !strings.Contains(strings.ToLower(contentHTML), "<img") {
		return store.ArticleRecord{}, false
	}
	username, kind, id, _ := ParseXPostURL(pageURL)
	if mainHandle == "" && username != "" {
		mainHandle = "@" + username
	}
	title := fmt.Sprintf("Post by %s on X", mainHandle)
	if mainHandle == "" {
		title = "Post on X"
	}
	canonicalURL := xCanonicalURL(pageURL, strings.TrimPrefix(mainHandle, "@"), kind, id, "")
	return buildWebArticleRecord(pageURL, canonicalURL, title, mainHandle, compactExcerpt(plain, 140), "X (Twitter)", "https://x.com/favicon.ico", "", "", contentHTML, plain), true
}

func extractRenderedXLongArticle(pageURL string, baseURL *url.URL, doc, container *xhtml.Node) (store.ArticleRecord, bool) {
	var parts []string
	var leadImg string
	if readView := findByAttr(doc, "data-testid", "twitterArticleReadView"); readView != nil {
		if photo := findDescendantPhoto(readView, container); photo != "" {
			leadImg = upgradeXImageURL(resolveRelURL(baseURL, photo))
			parts = append(parts, fmt.Sprintf(`<img src="%s" alt="Cover image">`, html.EscapeString(leadImg)))
		}
	}
	stripNoiseNodes(container)
	normalizeMediaURLs(container, baseURL)
	var buf bytes.Buffer
	for c := container.FirstChild; c != nil; c = c.NextSibling {
		_ = xhtml.Render(&buf, c)
	}
	if body := strings.TrimSpace(buf.String()); body != "" {
		parts = append(parts, body)
	}
	if len(parts) == 0 {
		return store.ArticleRecord{}, false
	}
	contentHTML := `<article class="x-article">` + strings.Join(parts, "\n") + `</article>`
	plain := plainTextFromHTMLFragment(contentHTML)
	if plain == "" && !strings.Contains(strings.ToLower(contentHTML), "<img") {
		return store.ArticleRecord{}, false
	}

	title := ""
	if titleNode := findByAttr(doc, "data-testid", "twitter-article-title"); titleNode != nil {
		title = strings.Join(strings.Fields(extractPlainText(titleNode)), " ")
	}
	username, kind, id, _ := ParseXPostURL(pageURL)
	byline := ""
	if username != "" {
		byline = "@" + username
	}
	if title == "" {
		if byline != "" {
			title = fmt.Sprintf("Post by %s on X", byline)
		} else {
			title = "Untitled X Article"
		}
	}
	canonicalURL := xCanonicalURL(pageURL, username, kind, id, "")
	return buildWebArticleRecord(pageURL, canonicalURL, title, byline, compactExcerpt(plain, 180), "X (Twitter)", "https://x.com/favicon.ico", leadImg, "", contentHTML, plain), true
}

func renderTweetDOM(tweet *xhtml.Node, baseURL *url.URL) string {
	var parts []string
	textNode := findByAttr(tweet, "data-testid", "tweetText")
	if textNode == nil {
		textNode = findFirstAutoLangDiv(tweet)
	}
	if textNode != nil {
		if rendered := renderTweetTextNode(textNode, baseURL); rendered != "" {
			parts = append(parts, rendered)
		}
	}
	var imgs []*xhtml.Node
	var findPhotos func(*xhtml.Node)
	findPhotos = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && attrVal(n, "data-testid") == "tweetPhoto" {
			if img := findTag(n, "img"); img != nil {
				imgs = append(imgs, img)
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findPhotos(c)
		}
	}
	findPhotos(tweet)
	for _, img := range imgs {
		if src := strings.TrimSpace(attrVal(img, "src")); src != "" {
			up := upgradeXImageURL(resolveRelURL(baseURL, src))
			parts = append(parts, fmt.Sprintf(`<img src="%s" alt="%s">`, html.EscapeString(up), html.EscapeString(attrVal(img, "alt"))))
		}
	}
	return strings.Join(parts, "\n")
}

func renderTweetTextNode(n *xhtml.Node, baseURL *url.URL) string {
	var sb strings.Builder
	var walk func(*xhtml.Node)
	walk = func(cur *xhtml.Node) {
		switch cur.Type {
		case xhtml.TextNode:
			sb.WriteString(html.EscapeString(cur.Data))
		case xhtml.ElementNode:
			switch cur.Data {
			case "br":
				sb.WriteByte('\n')
			case "img":
				if alt := attrVal(cur, "alt"); alt != "" {
					sb.WriteString(html.EscapeString(alt))
				}
			case "a":
				href := resolveRelURL(baseURL, attrVal(cur, "href"))
				var inner strings.Builder
				for c := cur.FirstChild; c != nil; c = c.NextSibling {
					inner.WriteString(extractPlainText(c))
				}
				label := strings.Join(strings.Fields(inner.String()), " ")
				if href != "" && label != "" {
					sb.WriteString(fmt.Sprintf(`<a href="%s">%s</a>`, html.EscapeString(href), html.EscapeString(label)))
				} else {
					sb.WriteString(html.EscapeString(label))
				}
			default:
				for c := cur.FirstChild; c != nil; c = c.NextSibling {
					walk(c)
				}
			}
		}
	}
	walk(n)
	raw := strings.TrimSpace(sb.String())
	if raw == "" {
		return ""
	}
	var out []string
	for _, p := range multiNewline.Split(raw, -1) {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, "<p>"+strings.ReplaceAll(p, "\n", "<br>")+"</p>")
		}
	}
	return strings.Join(out, "\n")
}

func extractTweetHandle(tweet *xhtml.Node) string {
	if nameEl := findByAttr(tweet, "data-testid", "User-Name"); nameEl != nil {
		for _, tok := range strings.Fields(extractPlainText(nameEl)) {
			if strings.HasPrefix(tok, "@") && len(tok) > 1 && len(tok) <= 16 {
				return tok
			}
		}
	}
	if h := findStatusHandle(tweet); h != "" {
		return "@" + h
	}
	return ""
}

func findStatusHandle(root *xhtml.Node) string {
	var found string
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if found != "" {
			return
		}
		if n.Type == xhtml.ElementNode && n.Data == "a" {
			if m := xStatusHrefRe.FindStringSubmatch(attrVal(n, "href")); len(m) == 3 {
				found = m[1]
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

func findByAttr(root *xhtml.Node, key, val string) *xhtml.Node {
	if root.Type == xhtml.ElementNode && attrVal(root, key) == val {
		return root
	}
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if found := findByAttr(c, key, val); found != nil {
			return found
		}
	}
	return nil
}

func findFirstAutoLangDiv(root *xhtml.Node) *xhtml.Node {
	if root.Type == xhtml.ElementNode && root.Data == "div" && attrVal(root, "dir") == "auto" && attrVal(root, "lang") != "" {
		return root
	}
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if found := findFirstAutoLangDiv(c); found != nil {
			return found
		}
	}
	return nil
}

func findDescendantPhoto(root, exclude *xhtml.Node) string {
	if root == exclude {
		return ""
	}
	if root.Type == xhtml.ElementNode && attrVal(root, "data-testid") == "tweetPhoto" {
		if img := findTag(root, "img"); img != nil {
			return strings.TrimSpace(attrVal(img, "src"))
		}
	}
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if src := findDescendantPhoto(c, exclude); src != "" {
			return src
		}
	}
	return ""
}

func upgradeXImageURL(src string) string {
	if !strings.Contains(src, "pbs.twimg.com") {
		return src
	}
	u, err := url.Parse(src)
	if err != nil {
		return src
	}
	q := u.Query()
	q.Set("name", "large")
	u.RawQuery = q.Encode()
	return u.String()
}

func plainTextFromHTMLFragment(fragment string) string {
	doc, err := xhtml.Parse(strings.NewReader("<html><body>" + fragment + "</body></html>"))
	if err != nil {
		return ""
	}
	body := findTag(doc, "body")
	if body == nil {
		return ""
	}
	return strings.Join(strings.Fields(extractPlainText(body)), " ")
}

func compactExcerpt(text string, limit int) string {
	clean := strings.Join(strings.Fields(text), " ")
	r := []rune(clean)
	if len(r) > limit {
		return string(r[:limit])
	}
	return clean
}
