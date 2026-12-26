package reader

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/assistant"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type Invoke func(context.Context, string, ...any) (any, error)

type Options struct {
	NewAnnotationWindow func(route, title string, render func(), minimize func()) *mygo.Window
	WatchRuns           func(func(assistant.RunEvent)) func()
	WatchTranslation    func(func(string)) func()
	Invoke              Invoke
	OpenEvidence        func(articleID, annotationID string)
	SavePreferences     func(Preferences) error
	LoadDraft           func(annotationID string) (*string, error)
	SaveDraft           func(annotationID string, draft *string) error
	Review              func(context.Context, json.RawMessage, func(map[string]any))
	Agents              []store.Agent
	Article             *store.ArticleRecord
	ResolveSource       func(string) (string, error)
	User                store.UserProfile
	Settings            store.ResolvedAppSettings
	Preferences         Preferences
	Backgrounds         map[string]string
	Dark                bool
	Back                func()
	SaveAnnotation      func(store.AnnotationRecord) error
	SaveProgress        func(map[string]any) error
}

type View struct {
	initialAnnotation          string
	words                      Words
	toc, ask                   *ui.Signal[bool]
	related, deleting, message *ui.Signal[string]
	windows                    annotationWindows
	color, distillationColor   *ui.Signal[string]
	translated                 *ui.Signal[map[int]store.ArticleTranslationSegment]
	translation                *translations
	askQuote                   *ui.Signal[*Anchor]
	chat                       *readerChat

	opts            Options
	resources       *Resources
	doc             *Document
	sourcePath      string
	book            *bookView
	paper           *paper
	theme           Theme
	labels          labels
	fontSize, width *ui.Signal[float64]
	paperTone       *ui.Signal[paperColor]
	marks           *ui.Signal[[]mark]
	active          *ui.Signal[string]
	viewport        ui.Element
	draftField      *ui.TextAreaElement
	showChoices     func(ui.Point, []string)
	inlineDrafts    map[string]*ui.Signal[string]
	scroll          *ui.ScrollState
	selection       *ui.Signal[*Anchor]
	flash           *ui.Signal[*passageFlash]
	composing       *ui.Signal[bool]
	saveFailed      *ui.Signal[bool]
}

func New(resources *Resources, opts Options) (*View, error) {
	doc, err := parseDocument(opts.Article)
	if err != nil {
		return nil, err
	}
	marks, err := doc.marks(opts.Article.Annotations)
	if err != nil {
		return nil, err
	}
	for i, agent := range opts.Agents {
		for _, info := range resources.Personas[opts.Settings.UILanguage] {
			if agent.PresetID == info.ID && info.Name != "" {
				opts.Agents[i].Nickname, opts.Agents[i].Username = info.Name, info.Username
				break
			}
		}
	}
	lang, _, _ := strings.Cut(opts.Settings.UILanguage, "-")
	theme, mode := resources.Theme(opts.Settings.ThemeID), "light"
	if opts.Dark {
		mode = "dark"
	}
	font, width := opts.Preferences.FontSize, opts.Preferences.ContentWidth
	if font == 0 {
		font = resources.Defaults.FontSize
	}
	if width == 0 {
		width = resources.Defaults.ContentWidth
	}
	tone := resources.paper(mode, opts.Preferences.BackgroundColor, opts.Backgrounds[mode])
	l, ok := resources.Labels[lang]
	if !ok {
		l = resources.Labels["en"]
	}
	distColor := opts.Preferences.DistillationColor
	if distColor == "" {
		distColor = resources.Defaults.DistillationColor
	}
	return &View{
		words: resources.Locale(opts.Settings.UILanguage), toc: ui.NewSignal(false), ask: ui.NewSignal(false), askQuote: ui.NewSignal[*Anchor](nil),
		related: ui.NewSignal(""), deleting: ui.NewSignal(""), message: ui.NewSignal(""),
		color: ui.NewSignal(opts.User.AnnotationColor), distillationColor: ui.NewSignal(distColor),
		translated: ui.NewSignalFunc[map[int]store.ArticleTranslationSegment](nil, nil),
		opts:       opts, doc: doc, resources: resources, theme: theme, labels: l,
		fontSize: ui.NewSignal(min(28, max(16, font))), width: ui.NewSignal(min(1080, max(600, width))),
		paperTone: ui.NewSignal(tone), marks: ui.NewSignalFunc(marks, nil),
		scroll: ui.NewScrollState(), active: ui.NewSignal(""), selection: ui.NewSignal[*Anchor](nil), flash: ui.NewSignal[*passageFlash](nil),
		inlineDrafts: make(map[string]*ui.Signal[string]),
		composing:    ui.NewSignal(false), saveFailed: ui.NewSignal(false),
	}, nil
}

func (v *View) SetNavigation(annotationID string, open func(string, string)) {
	v.initialAnnotation = annotationID
	v.opts.OpenEvidence = open
}

func (v *View) ResumeAfterUnlock() {
	if c := v.chat; c != nil {
		for _, ev := range c.afterUnlock {
			c.receive(ev)
		}
		c.afterUnlock = nil
	}
	target := v.viewport
	if v.draftField != nil {
		target = v.draftField.Element
	}
	if target.Valid() {
		target.AutoFocus(ui.FocusOptions{PreventScroll: true})
	}
}

func (v *View) Show() {
	if v.opts.Settings.ThemeID == "system" {
		ctx := ui.Current()
		ui.Watch(func() bool { return ctx.Theme().Dark }, func(dark, _ bool) {
			if v.opts.Dark == dark {
				return
			}
			v.opts.Dark = dark
			mode := "light"
			if dark {
				mode = "dark"
			}
			v.paperTone.Set(v.resources.paper(mode, v.opts.Backgrounds[mode], ""))
		})
	}
	if resolve := v.opts.ResolveSource; resolve != nil {
		path, err := resolve(v.opts.Article.ID)
		if err != nil {
			v.missingSource()
			return
		}
		v.sourcePath = path
	}
	v.openSource()
}

func (v *View) openSource() {
	if p := v.doc.pdf; p != nil {
		p.View = v
		p.open()
		return
	}
	v.showReader()
}

func (v *View) header(headerHeight float32, back string, progress func() float64) {
	size, t := ui.Current().Size(), v.theme
	ui.Row().DragWindow().Style(s.Height(headerHeight), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.Track.Color)).Children(func() {
		ui.Button("").Label(back).Style(v.buttonStyle(), s.Position(s.Absolute), s.Left(78), s.Top((headerHeight-32)/2), s.Height(32)).OnClick(v.opts.Back).Children(func() {
			ui.Icon(v.resources.Icons.Back.SVG).Style(s.Width(16), s.Height(16))
			ui.Text(v.labels.Library)
		})
		v.headerActions(headerHeight)
		if v.doc.book != nil {
			v.bookHeader()
		} else {
			ui.Column().Style(s.MaxWidth(s.Percent(60)), s.Align(s.Center), s.Gap(5), s.Translate(28, 0)).Children(func() {
				ui.Text(v.opts.Article.Title).Style(s.Font(t.Serif), s.FontWeight(s.Semibold), s.FontSize(16), s.LineHeight(22.0/16), s.MaxLines(1))
				if v.opts.Article.Byline != "" && v.doc.pdf == nil {
					ui.Text(v.opts.Article.Byline).Style(s.FontSize(12), s.TextColor(t.Muted.Color), s.MaxLines(1))
				}
			})
		}

		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Bottom(0), s.Height(3), s.Background(t.Progress.Color), s.Radius(0, 2, 2, 0),
			s.Width(func() float32 { return size.Get().Width * float32(progress()) }))
	})
}

func (v *View) showReader() {
	t := v.theme
	ctx := ui.Current()
	size := ctx.Size()
	finding, query, current := ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal(0)
	found := ui.NewMemoFunc(func() []Anchor {
		if !finding.Get() {
			return nil
		}
		return v.doc.find(query.Get())
	}, slices.Equal[[]Anchor])
	ui.Watch(query.Get, func(_, _ string) { current.Set(0) })
	var searchInput *ui.TextInputElement
	openSearch := func() {
		if finding.Peek() {
			searchInput.Focus()
			searchInput.SetTextSelection(0, len([]rune(query.Peek())))
			return
		}
		v.dismiss()
		finding.Set(true)
	}
	ui.Shortcut(ui.Cmd, ui.KeyF, openSearch)
	margin := func() float32 {
		if v.doc.book == nil && size.Get().Width < 1101 {
			return layoutUnit(size.Get().Width * .04)
		}
		return 14
	}
	canvas := func() float32 { return float32(math.Round(float64(size.Get().Width - 2*margin()))) }
	// Foliate spreads reserve room for the annotation stack beyond the rail.
	const stackReserve = 56
	spread := func() bool {
		return v.doc.book != nil && canvas()-stackReserve >= float32(v.width.Get())*2+20+220
	}
	articleWidth := func() float32 {
		if spread() {
			return float32(v.width.Get()) * 2
		}
		return min(float32(v.width.Get()), canvas()-20-220)
	}
	padding := func() float32 { return layoutUnit(min(64, max(28, size.Get().Width*.046))) }
	left := func() float32 {
		room := canvas() - articleWidth()
		if spread() {
			room -= stackReserve
		}
		if room >= 2*(360+20) {
			return (canvas() - articleWidth()) / 2
		}
		return 0
	}
	headerHeight := float32(66)
	if v.opts.Article.Byline != "" && v.doc.pdf == nil {
		headerHeight = 2*12 + 22 + 5 + layoutUnit(12*1.4)
	}
	if p := v.doc.pdf; p != nil {
		p.setup(ctx, finding)
	} else {
		v.syncArticleText()
	}
	if v.opts.Article.SourceType == "web" {
		v.initTranslation("article", func() string { return "article" }, func() []translationBlock { return v.doc.article.translations })
	}
	if v.doc.book != nil {
		v.openBook(ctx, articleWidth, spread)
		v.bookTranslation()
		headerHeight = 82
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(t.Desk.Color), s.TextColor(t.Ink.Color), s.Font(t.UI), s.FontSize(14)).OnKey(v.key).Children(func() {
		v.header(headerHeight, v.labels.Library, v.progress)
		if p := v.doc.pdf; p != nil {
			p.canvas(found, current)
		} else if v.book != nil {
			v.viewport = ui.Row().Focusable().TabStop(false).AutoFocus().OnKey(v.pageKey).OnScroll(v.bookWheel()).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Start), s.PaddingX(margin), s.PaddingTop(18), s.PaddingBottom(24))
			v.viewport.Children(func() {
				ui.Dynamic(func() {
					doc := *v.doc
					doc.paragraphs = v.book.page().blocks
					ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Start), s.PaddingLeft(left), s.Gap(20), s.PaddingRight(func() float32 {
						if spread() && left() == 0 {
							return stackReserve
						}
						return 0
					})).Children(func() {
						sheet := ui.Column().Style(s.Width(articleWidth), s.NoShrink(true), s.Height(s.Fill), s.PaddingY(44), s.PaddingX(func() float32 { return (articleWidth() - 2) * .08 }),
							s.BorderWidth(1), s.Radius(6), s.BorderColor(t.Ink.Alpha(.07)), s.Background(func() s.Color { return v.paperTone.Get().Value.Color }),
						)
						sheet.Children(func() {
							v.body(&doc, found, current)
							v.bookEdges(sheet)
						})
						v.rail(left)
					})
				})
			})
		} else {
			v.viewport = ui.ScrollView().TabStop(false).AutoFocus().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.PaddingTop(70), s.PaddingX(margin), s.PaddingBottom(func() float32 {
				if size.Get().Width < 1101 {
					return 84
				}
				return 64
			})).TrackScroll(v.scroll).Children(func() {
				ui.Dynamic(func() {
					ui.Row().Style(s.Align(s.Start), s.NoShrink(true), s.PaddingLeft(left), s.Gap(20)).Children(func() {
						ui.Column().Style(s.Width(articleWidth), s.NoShrink(true),
							s.PaddingY(func() float32 { return paperPadding(size.Get().Width) }),
							s.BorderWidth(1), s.Radius(6), s.BorderColor(t.Ink.Alpha(.07)),
							s.Background(func() s.Color { return v.paperTone.Get().Value.Color }),
							s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: t.Shadow.Alpha(.06)}, s.BoxShadow{Y: 10, Blur: 28, Spread: -10, Color: t.Shadow.Alpha(.18)}, s.BoxShadow{Y: 28, Blur: 56, Spread: -28, Color: t.Shadow.Alpha(.2)}),
						).Children(func() {
							// Restore progress against the fully wrapped paper on its first layout.
							doc, bottom := v.articleLayout(ctx, articleWidth()-2-2*padding())
							v.body(doc, found, current)
							v.paper.scope.Style(s.PaddingX(padding), s.PaddingBottom(bottom))
						})
						v.rail(left)
					})
				})
			})
		}
		ui.Row().Style(v.panelStyle(), s.Position(s.Absolute), s.Top(88), s.Left(s.Percent(50)), s.TranslatePercent(-50, 0), s.Gap(3)).Children(func() {
			ui.Dynamic(func() {
				if finding.Get() {
					searchInput = v.search(finding, query, current, found)
					return
				}
				v.toolbar(openSearch)
			})
		})
		v.tableOfContents()
		if v.translation != nil {
			v.translation.confirmAction()
		}
		v.readerQuestions()
		v.actions()
		v.highlightChoices()
		v.discussion()
		ui.DialogFor(v.related, v.relations)
		v.notifications()
		ui.Show(func() bool { return v.saveFailed.Get() && !v.composing.Get() }, func() {
			ui.Text(v.labels.SaveFailed).Style(s.Position(s.Absolute), s.AlignSelf(s.Center), s.Bottom(18), s.Background(t.Panel.Color), s.Padding(10, 18), s.Radius(14), s.TextColor(t.Primary.Color))
		})
	})
	ui.Watch(func() Anchor {
		results := found.Get()
		if i := current.Get(); i < len(results) {
			return results[i]
		}
		return Anchor{}
	}, func(next, _ Anchor) {
		if next.End > 0 {
			v.reveal(next)
		}
	})
	if v.book == nil && v.doc.pdf == nil {
		v.trackProgress(ctx)
	}
	v.rememberAppearance(ctx)
}

// Match the legacy reader's subpixel rounding before line heights and
// paragraph margins accumulate over a full article.
func layoutUnit(value float32) float32 {
	return float32(math.Floor(float64(value)*128) / 128)
}

func paperPadding(width float32) float32 {
	return layoutUnit(min(56, max(34, width*.04)))
}

// DOM scrollHeight and clientHeight are integer CSS pixels. Using the
// fractional paper height would shift the saved position on each round trip.
func (v *View) progress() float64 {
	if p := v.doc.pdf; p != nil {
		return p.progress()
	}
	if v.book != nil {
		return v.book.page().fraction
	}
	y, limit := v.scroll.Y(), v.scroll.MaxY()
	if limit <= 0 || y >= limit {
		return 1
	}
	return min(1, max(0, float64(y)/max(1, math.Round(float64(limit)))))
}

func (v *View) trackProgress(ctx *ui.Context) {
	var saved struct {
		Kind     string
		Progress float64
	}
	hasSaved := json.Unmarshal(v.opts.Article.ReadingProgress, &saved) == nil && saved.Kind == "scroll"
	saved.Progress = min(1, max(0, saved.Progress))
	var cancel func()
	save := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		next := v.progress()
		if hasSaved && math.Abs(saved.Progress-next) < .01 {
			return
		}
		if err := v.opts.SaveProgress(map[string]any{"kind": "scroll", "progress": next}); err != nil {
			v.saveFailed.Set(true)
			return
		}
		hasSaved, saved.Progress = true, next
	}
	// The first frame measures the paper. A one-screen article is already complete.
	ui.OnFrame(func(ui.Frame) bool {
		if v.paper.scope.Bounds().H == 0 {
			return true
		}
		if id := v.initialAnnotation; id != "" {
			v.initialAnnotation = ""
			if i := slices.IndexFunc(v.marks.Peek(), func(m mark) bool { return m.record.ID == id }); i >= 0 {
				v.navigate(i)
				return false
			}
		}
		limit := math.Round(float64(v.scroll.MaxY()))
		if limit <= 0 {
			save()
		} else if hasSaved && saved.Progress == 1 {
			v.scroll.ScrollTo(0, v.scroll.MaxY())
		} else if hasSaved && saved.Progress > 0 {
			v.scroll.ScrollTo(0, float32(saved.Progress*limit))
		}
		return false
	})
	ui.Watch(v.scroll.Y, func(_, _ float32) {
		if cancel != nil {
			cancel()
		}
		cancel = ctx.After(450*time.Millisecond, save)
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			save()
		}
	})
}

func (v *View) save(a Anchor, text string) {
	author := v.author()
	now := store.NowISO()
	raw, _ := json.Marshal(a)
	rec := store.AnnotationRecord{ID: store.RandomID("annotation"), Anchor: raw, Author: author, Color: v.color.Peek(), CreatedAt: now, UpdatedAt: now, Comments: []store.CommentRecord{}}
	if strings.TrimSpace(text) != "" {
		rec.Comments = append(rec.Comments, store.CommentRecord{ID: store.RandomID("comment"), Author: author, Content: text, CreatedAt: now})
	}
	if err := v.opts.SaveAnnotation(rec); err != nil {
		v.saveFailed.Set(true)
		return
	}
	v.saveFailed.Set(false)
	v.sound("reader.annotation_created")
	marks := slices.Clone(v.marks.Peek())
	i, _ := slices.BinarySearchFunc(marks, a, func(m mark, anchor Anchor) int { return compareAnchors(m.anchor, anchor) })
	v.marks.Set(slices.Insert(marks, i, mark{rec, a}))
	v.active.Set(rec.ID)
	if len(rec.Comments) > 0 {
		v.invite(rec.ID, rec.Comments[0])
	}
	if v.composing.Peek() {
		v.composing.Set(false)
	} else {
		v.dismiss()
	}
}
