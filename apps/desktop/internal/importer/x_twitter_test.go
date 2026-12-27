package importer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func TestFetchXPostFxTwitterAndOEmbedFallback(t *testing.T) {
	fxMux := http.NewServeMux()
	fxMux.HandleFunc("/mitchellh/status/2052397933522506079", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 200,
			"tweet": {
				"url": "https://x.com/mitchellh/status/2052397933522506079",
				"id": "2052397933522506079",
				"text": "AI slop 🚀 is good.\n\nSee @ghostty at https://t.co/abc\n\n> Quoted thought",
				"raw_text": {
					"text": "AI slop 🚀 is good.\n\nSee @ghostty at https://t.co/abc\n\n> Quoted thought",
					"facets": [
						{"type": "italic", "indices": [3, 7]},
						{"type": "mention", "indices": [24, 32], "text": "ghostty"},
						{"type": "url", "indices": [36, 52], "original": "https://ghostty.org"}
					]
				},
				"author": {"screen_name": "mitchellh", "name": "Mitchell Hashimoto"},
				"media": {"photos": [{"url": "https://pbs.twimg.com/media/sample.jpg", "altText": "Demo"}]},
				"quote": {
					"text": "Context matters.",
					"author": {"screen_name": "someone"}
				}
			}
		}`))
	})
	fxMux.HandleFunc("/author/status/999", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 200,
			"tweet": {
				"url": "https://x.com/author/status/999",
				"id": "999",
				"author": {"screen_name": "author"},
				"article": {
					"title": "Deep Dive on Systems",
					"preview_text": "Notes from building tools.",
					"cover_media": {"media_info": {"__typename": "ApiImage", "original_img_url": "https://pbs.twimg.com/media/cover.jpg"}},
					"media_entities": [{"media_id": "42", "media_info": {"__typename": "ApiImage", "original_img_url": "https://pbs.twimg.com/media/diagram.png"}}],
					"content": {
						"blocks": [
							{"type": "header-two", "text": "Overview"},
							{"type": "unstyled", "text": "Read the docs here.", "inlineStyleRanges": [{"offset": 0, "length": 4, "style": "Bold"}], "entityRanges": [{"offset": 9, "length": 4, "key": 0}]},
							{"type": "unordered-list-item", "text": "First item"},
							{"type": "unordered-list-item", "text": "Second item"},
							{"type": "atomic", "text": " ", "entityRanges": [{"offset": 0, "length": 1, "key": 1}]},
							{"type": "atomic", "text": " ", "entityRanges": [{"offset": 0, "length": 1, "key": 2}]}
						],
						"entityMap": [
							{"key": "0", "value": {"type": "LINK", "data": {"url": "https://example.com/docs"}}},
							{"key": "1", "value": {"type": "MEDIA", "data": {"caption": "Architecture", "mediaItems": [{"mediaId": "42"}]}}},
							{"key": "2", "value": {"type": "MARKDOWN", "data": {"markdown": "` + "```go\\nfmt.Println(1)\\n```" + `"}}}
						]
					}
				}
			}
		}`))
	})
	fxMux.HandleFunc("/fallback/status/777", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	fxSrv := httptest.NewServer(fxMux)
	defer fxSrv.Close()

	oembedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"author_name": "Fallback Author",
			"author_url": "https://twitter.com/fallback",
			"html": "<blockquote class=\"twitter-tweet\"><p lang=\"en\">Recovered via oEmbed.</p>&mdash; Fallback</blockquote>"
		}`))
	}))
	defer oembedSrv.Close()

	oldFx, oldOEmbed := fxTwitterBaseURL, twitterOEmbedURL
	fxTwitterBaseURL, twitterOEmbedURL = fxSrv.URL, oembedSrv.URL
	t.Cleanup(func() {
		fxTwitterBaseURL, twitterOEmbedURL = oldFx, oldOEmbed
	})

	t.Run("long-form tweet with facets, emoji, photo and quote", func(t *testing.T) {
		rec, err := FetchXPost(context.Background(), "https://x.com/mitchellh/status/2052397933522506079?s=20")
		if err != nil {
			t.Fatalf("FetchXPost failed: %v", err)
		}
		if rec.Title != "Post by @mitchellh on X" || rec.Byline != "@mitchellh" || rec.SiteName != "X (Twitter)" {
			t.Fatalf("unexpected metadata: title=%q byline=%q site=%q", rec.Title, rec.Byline, rec.SiteName)
		}
		if rec.CanonicalURL != "https://x.com/mitchellh/status/2052397933522506079" {
			t.Fatalf("unexpected canonical URL: %q", rec.CanonicalURL)
		}
		for _, want := range []string{
			"<em>slop</em>",
			"🚀",
			`<a href="https://x.com/ghostty">@ghostty</a>`,
			`<a href="https://ghostty.org">https://t.co/abc</a>`,
			"<blockquote><p>Quoted thought</p></blockquote>",
			`<img src="https://pbs.twimg.com/media/sample.jpg" alt="Demo">`,
			"Context matters.",
		} {
			if !strings.Contains(rec.ContentHTML, want) {
				t.Fatalf("missing %q in ContentHTML:\n%s", want, rec.ContentHTML)
			}
		}
	})

	t.Run("X Article blocks, media and code", func(t *testing.T) {
		rec, err := FetchXPost(context.Background(), "https://x.com/author/article/999")
		if err != nil {
			t.Fatalf("FetchXPost article failed: %v", err)
		}
		if rec.Title != "Deep Dive on Systems" || rec.LeadImageURL != "https://pbs.twimg.com/media/cover.jpg" {
			t.Fatalf("unexpected article metadata: title=%q lead=%q", rec.Title, rec.LeadImageURL)
		}
		for _, want := range []string{
			"<h2>Overview</h2>",
			"<strong>Read</strong>",
			`<a href="https://example.com/docs">docs</a>`,
			"<ul><li>First item</li><li>Second item</li></ul>",
			`<figcaption>Architecture</figcaption>`,
			`<code class="language-go" data-lang="go">fmt.Println(1)</code>`,
		} {
			if !strings.Contains(rec.ContentHTML, want) {
				t.Fatalf("missing %q in article HTML:\n%s", want, rec.ContentHTML)
			}
		}
	})

	t.Run("falls back to Twitter oEmbed when FxTwitter fails", func(t *testing.T) {
		rec, err := FetchXPost(context.Background(), "https://twitter.com/fallback/status/777")
		if err != nil {
			t.Fatalf("FetchXPost oEmbed fallback failed: %v", err)
		}
		if rec.Byline != "@fallback" || !strings.Contains(rec.ContentHTML, "Recovered via oEmbed.") {
			t.Fatalf("unexpected oEmbed fallback result: %+v", rec)
		}
	})
}

func TestXShellRejectedAndRenderedXDOMExtracted(t *testing.T) {
	shellHTML := `<!doctype html><html><head><title>X</title><script>boot()</script></head><body><div id="loading-x-anim-svgs"><svg aria-hidden="true" viewBox="0 0 24 24"><path d="M0 0h24v24H0z"/></svg></div><noscript><h1>JavaScript is not available.</h1></noscript></body></html>`
	if !IsSpaShellHTML(shellHTML) {
		t.Fatal("expected X loading shell to be detected as SPA shell")
	}
	if _, err := ExtractHTMLArticle("https://x.com/mitchellh/status/2052397933522506079", shellHTML); err == nil {
		t.Fatal("expected unhydrated X loading shell to fail instead of saving spinner SVGs")
	}

	brokenStub := &store.ArticleRecord{
		Title:       "X",
		ContentHash: "abc",
		ContentHTML: `<div id="loading-x-anim-svgs"><svg aria-hidden="true" viewBox="0 0 24 24"><path d="M0 0"/></svg></div>`,
	}
	if CanReuseWebArticle(brokenStub) {
		t.Fatal("expected broken spinner-only stub to be replaceable on re-import")
	}

	spaWithNoscript := `<html><head><script src="app.js"></script></head><body><div id="react-root"><!-- mount --><noscript>Enable JS</noscript></div></body></html>`
	if !IsSpaShellHTML(spaWithNoscript) {
		t.Fatal("expected SPA mount containing comment and noscript to be detected")
	}

	renderedThread := `<!doctype html><html><head><title>Mitchell on X</title></head><body>
		<article data-testid="tweet">
			<div data-testid="User-Name"><a href="/mitchellh">Mitchell</a><a href="/mitchellh">@mitchellh</a></div>
			<div data-testid="tweetText"><span>First post in thread.</span></div>
			<div data-testid="tweetPhoto"><img src="https://pbs.twimg.com/media/pic1?format=jpg&amp;name=small" alt="Pic 1"></div>
			<button aria-label="Like"><svg aria-hidden="true"><path d="M1 1"/></svg><span>2683</span></button>
		</article>
		<article data-testid="tweet">
			<div data-testid="User-Name"><a href="/mitchellh">@mitchellh</a></div>
			<div data-testid="tweetText"><span>Second self-reply.</span></div>
		</article>
		<article data-testid="tweet">
			<div data-testid="User-Name"><a href="/otheruser">@otheruser</a></div>
			<div data-testid="tweetText"><span>Reply by someone else.</span></div>
		</article>
	</body></html>`

	rec, err := ExtractHTMLArticle("https://x.com/mitchellh/status/2052397933522506079", renderedThread)
	if err != nil {
		t.Fatalf("ExtractHTMLArticle rendered thread failed: %v", err)
	}
	if rec.Byline != "@mitchellh" {
		t.Fatalf("unexpected byline %q", rec.Byline)
	}
	if !strings.Contains(rec.ContentHTML, "First post in thread.") ||
		!strings.Contains(rec.ContentHTML, "Second self-reply.") ||
		!strings.Contains(rec.ContentHTML, "name=large") {
		t.Fatalf("missing thread content or upgraded photo in:\n%s", rec.ContentHTML)
	}
	if strings.Contains(rec.ContentHTML, "Reply by someone else.") || strings.Contains(rec.ContentHTML, "2683") {
		t.Fatalf("unexpected reply or UI counter leaked into ContentHTML:\n%s", rec.ContentHTML)
	}
}
