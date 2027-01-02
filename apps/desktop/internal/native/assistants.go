package native

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"io/fs"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	"golang.org/x/image/draw"
)

const (
	halftonePitchDIPs         = 6.0
	halftoneGapDIPs           = 1.05
	halftoneSharpen           = 1.15
	halftoneGamma             = 0.9
	halftoneDurationSec       = 0.430
	halftoneSpreadMS          = 380.0
	halftoneJitterMS          = 90.0
	halftoneOriginXRatio      = 0.90
	halftoneOriginYRatio      = 0.96
	halftoneResizeSettleDelay = 120 * time.Millisecond
)

type coverAsset struct {
	img image.Image
	bmp *ui.Bitmap
}

type agentLineCue struct {
	agentID string
	id      string
	enter   bool
	text    string
	accent  string
}

type presenceLines struct {
	enter, rest string
}

var agentPronunciations = map[string]string{
	"reading-partner":     "Lín Zhīwēi",
	"root-reviewer":       "Zhōu Yàn",
	"question-mentor":     "Xǔ Wènqú",
	"insight-editor":      "Chén Yànshū",
	"concept-translator":  "Shěn Qīngyuán",
	"structure-navigator": "Gù Xíngjiǎn",
	"evidence-archivist":  "Liáng Zhèngyán",
	"reader-advocate":     "Yè Tīnglán",
	"final-copy-editor":   "Táng Jiǎn",
	"logic-auditor":       "Hé Mínghéng",
	"risk-examiner":       "Sū Dìngbái",
	"action-calibrator":   "Xià Guīníng",
}

var defaultAgentPresenceLines = map[string]presenceLines{
	"zh-CN": {enter: "我在，陪你慢慢看。", rest: "我先休息一下，有需要再叫我。"},
	"en":    {enter: "I'm here. Let's read this through.", rest: "I'll step back for now."},
	"ja":    {enter: "ここにいます。一緒に読みましょう。", rest: "いったん席を外します。"},
}

var agentPresenceLines = map[string]map[string]presenceLines{
	"zh-CN": {
		"reading-partner":     {enter: "我在，陪你慢慢看。", rest: "先走了，你继续读。"},
		"root-reviewer":       {enter: "铅笔备好了，开始拆。", rest: "三角尺放下了，回头见。"},
		"question-mentor":     {enter: "来了，看看哪里值得停一下。", rest: "问题先存着，想好了再聊。"},
		"insight-editor":      {enter: "我来收拾，散的交给我。", rest: "线索收好了，用的时候翻。"},
		"concept-translator":  {enter: "在的，哪里读不顺跟我说。", rest: "撤了，顺了就好。"},
		"structure-navigator": {enter: "地图打开了，不会让你迷路。", rest: "导航关了，路你已经认得。"},
		"evidence-archivist":  {enter: "把材料交过来，我逐条对。", rest: "账清了，经得起查。"},
		"reader-advocate":     {enter: "我看看你的困惑有没有被漏掉。", rest: "该留的都在了，撤了。"},
		"final-copy-editor":   {enter: "红笔带了，希望用不上。", rest: "能存了。"},
		"logic-auditor":       {enter: "给我看看你的推理链。", rest: "缝隙标完了，改不改你定。"},
		"risk-examiner":       {enter: "动手之前，先让我问几句。", rest: "边界画完了，出了线别怪我。"},
		"action-calibrator":   {enter: "看看你的\"接下来\"能不能落地。", rest: "能执行的都改好了，直接用。"},
	},
	"en": {
		"reading-partner":     {enter: "I'm in the margin.", rest: "I'll leave the margin to you."},
		"root-reviewer":       {enter: "Pencil ready. Let me take it apart.", rest: "The set square is down for now."},
		"question-mentor":     {enter: "I'm here. Let's find the next question.", rest: "I'll leave the questions waiting."},
		"insight-editor":      {enter: "I'll gather the useful threads.", rest: "The usable lines are saved."},
		"concept-translator":  {enter: "I'm here. Point me at the unclear term.", rest: "Clear enough for now."},
		"structure-navigator": {enter: "Map open. I will keep the route visible.", rest: "Navigation is off for now."},
		"evidence-archivist":  {enter: "Hand me the material. I'll trace it back.", rest: "The ledger is squared."},
		"reader-advocate":     {enter: "I'll watch for what the reader cared about.", rest: "The important traces are kept."},
		"final-copy-editor":   {enter: "Red pen ready. I hope I barely need it.", rest: "This can survive."},
		"logic-auditor":       {enter: "Show me the reasoning chain.", rest: "The gaps are marked."},
		"risk-examiner":       {enter: "Before action, let me ask about the boundary.", rest: "The boundaries are marked."},
		"action-calibrator":   {enter: "Let's make the next step executable.", rest: "The doable version is ready."},
	},
	"ja": {
		"reading-partner":     {enter: "余白で一緒に読んでいます。", rest: "しばらく静かにしておきます。"},
		"root-reviewer":       {enter: "前提から確かめましょう。", rest: "検討はいったんここまでです。"},
		"question-mentor":     {enter: "次の問いを見つけましょう。", rest: "問いはここに残しておきます。"},
		"insight-editor":      {enter: "使える線をまとめます。", rest: "残すべき言葉は整いました。"},
		"concept-translator":  {enter: "分かりにくい言葉を教えてください。", rest: "読み進められるところまで整いました。"},
		"structure-navigator": {enter: "地図を開きます。現在地を見ましょう。", rest: "道筋は見えました。"},
		"evidence-archivist":  {enter: "根拠まで一つずつ戻ります。", rest: "照合が終わりました。"},
		"reader-advocate":     {enter: "読者の大切な痕跡を確認します。", rest: "残すべき痕跡は守られています。"},
		"final-copy-editor":   {enter: "最終稿として読めるか見ます。", rest: "保存できる文章になりました。"},
		"logic-auditor":       {enter: "推論のつながりを見せてください。", rest: "論理の切れ目を示しました。"},
		"risk-examiner":       {enter: "行動の前に条件を確かめます。", rest: "適用範囲を示しました。"},
		"action-calibrator":   {enter: "次の一歩を実行できる形にします。", rest: "そのまま使える行動案になりました。"},
	},
}

func resolveAgentPresenceLine(presetID string, enabled bool, lang string) string {
	lines, ok := agentPresenceLines[lang][presetID]
	if !ok {
		lines, ok = defaultAgentPresenceLines[lang]
		if !ok {
			lines = defaultAgentPresenceLines["zh-CN"]
		}
	}
	if enabled {
		return lines.enter
	}
	return lines.rest
}

func (a *App) showAgentLineCue(agent store.Agent, presetID string, nextEnabled bool) {
	if a.agentCueCancel != nil {
		a.agentCueCancel()
		a.agentCueCancel = nil
	}
	lang := a.data.Peek().Settings.UILanguage
	cue := &agentLineCue{
		agentID: agent.ID,
		id:      fmt.Sprintf("%s-%t-%d", agent.ID, nextEnabled, time.Now().UnixNano()),
		enter:   nextEnabled,
		text:    resolveAgentPresenceLine(presetID, nextEnabled, lang),
		accent:  agent.AnnotationColor,
	}
	a.agentCue.Set(cue)
	if a.ctx != nil {
		id := cue.id
		a.agentCueCancel = a.ctx.After(2600*time.Millisecond, func() {
			if cur := a.agentCue.Peek(); cur != nil && cur.id == id {
				a.agentCue.Set(nil)
			}
		})
	}
}

func (a *App) loadCoverAsset(path string) *coverAsset {
	if path == "" || a.resources == nil || a.resources.Files == nil {
		return nil
	}
	a.coverMu.Lock()
	cached, ok := a.coverAssets[path]
	a.coverMu.Unlock()
	if ok {
		return cached
	}
	raw, err := fs.ReadFile(a.resources.Files, path)
	if err != nil {
		return nil
	}
	bmp, err := ui.DecodeBitmap(raw)
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	asset := &coverAsset{img: img, bmp: bmp}
	a.coverMu.Lock()
	a.coverAssets[path] = asset
	a.coverMu.Unlock()
	return asset
}

func (a *App) assistants(data *store.DesktopStore) {
	w := func(k string) string { return a.t("settings.agents." + k) }
	ui.ScrollView().TrackScroll(a.assistantScroll).Style(s.Grow(1), s.MinHeight(0), s.Padding(26, 32, 48, 32), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1360), s.Gap(22), s.NoShrink(true)).Children(func() {
			ui.Column().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				a.title(w("title"))
				a.hint(w("subtitle"))
				ui.Box().Style(s.MarginTop(14)).Children(func() {
					ui.Row().Style(s.Padding(3), s.Radius(10), s.Background(a.theme.Well.Color)).Children(func() {
						for _, k := range []string{"annotation", "review"} {
							icon := "reading"
							if k == "review" {
								icon = "select"
							}
							a.menuItem(icon, w("modes."+k), func() { a.agentMode.Set(k) }).Style(a.tab(func() bool { return k == a.agentMode.Get() }), s.Width(198), s.Justify(s.Center), s.Gap(8), s.Height(30), s.FontSize(13))
						}
					})
				})
			})
			grid := ui.Column().Style(s.Gap(20))
			columns := ui.NewMemo(func() int {
				width := grid.Size().Get().Width
				if width < 580 {
					return 1
				}
				if width <= 900 {
					return 2
				}
				return 3
			})
			grid.Children(func() {
				ui.Dynamic(func() {
					mode := a.agentMode.Get()
					snapshot := a.data.Peek()
					cfg := snapshot.Settings
					agents := map[string]store.Agent{}
					for _, agent := range snapshot.Agents {
						agents[agent.PresetID] = agent
					}
					route := cfg.ReadingAssistantProviderID
					if mode == "review" {
						route = cfg.ReviewAssistantProviderID
					}
					available := slices.ContainsFunc(snapshot.Providers, func(p store.LlmProvider) bool { return p.ID == cfg.TaskProviderID(route) })
					if !available {
						key := "routeNotice.noRoute"
						if len(snapshot.Providers) == 0 {
							key = "routeNotice.noProvider"
						}
						ui.Row().Style(a.panel(), s.Gap(12), s.Padding(13, 15), s.MarginX(6), s.Align(s.Center)).Children(func() {
							ui.Box().Style(s.Background(a.theme.Well.Color), s.Padding(8), s.Radius(20)).Children(func() { a.icon("agents", 18) })
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Text(a.t("settings.agents."+key+"Title", "mode", w("kindLabels."+mode))).Style(s.FontWeight(s.Semibold))
								a.hint(w(key + "Description"))
							})
							ui.Button(w("configureRoutes")).Style(a.primary(), s.Radius(20), s.FontSize(13)).OnClick(func() { a.Command("open-model-settings") })
						})
					}
					var people []reader.Persona
					for _, p := range a.resources.Personas[cfg.UILanguage] {
						if p.Kind == mode {
							people = append(people, p)
						}
					}
					n := columns.Get()
					for i := 0; i < len(people); i += n {
						ui.Row().Style(s.Gap(20), s.Align(s.Stretch)).Children(func() {
							for _, p := range people[i:min(i+n, len(people))] {
								agent, ok := agents[p.ID]
								a.assistantCard(p, agent, available && ok)
							}
							for j := len(people) - i; j < n; j++ {
								ui.Spacer()
							}
						})
					}
				})
			})
		})
	})
}

func (a *App) assistantCard(p reader.Persona, agent store.Agent, available bool) {
	t := a.theme
	w := func(k string) string { return a.t("settings.agents."+k, "name", p.Name) }
	current := agent
	enabled := ui.NewSignal(available && agent.Enabled)
	hovered := ui.NewSignal(false)
	open := func() { a.agent = p; a.dialog.Set("agent") }

	ui.Column().Style(
		a.panel(), s.Width(0), s.Grow(1), s.MinWidth(0), s.Padding(0), s.Overflow(s.Clip),
		s.Hover(s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Shadow.Alpha(.08)}, s.BoxShadow{Y: 14, Blur: 32, Spread: -8, Color: t.Shadow.Alpha(.2)})),
	).OnHover(func(on bool) { hovered.Set(on) }).Children(func() {
		a.assistantCardPortrait(p, agent.ID, enabled, hovered)
		ui.Column().Style(s.Gap(14), s.Padding(18, 18, 16, 18), s.Grow(1)).Children(func() {
			ui.Text(p.Description).Style(
				s.TextColor(func() s.Color {
					if enabled.Get() {
						return t.Foreground.Color
					}
					return t.Muted.Color
				}),
				s.FontSize(13), s.LineHeight(20.0/13), s.MinHeight(42), s.Grow(1),
			)
			ui.Row().Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Faint.Color), s.PaddingTop(12), s.Align(s.Center)).Children(func() {
				a.menuItem("reading", w("detail.introLabel"), open).Label(w("detail.open")).Style(
					s.Padding(4, 0), s.Height(26), s.FontSize(12), s.FontWeight(s.Medium),
					s.TextColor(func() s.Color {
						if enabled.Get() {
							return t.Foreground.Color
						}
						return t.Muted.Color
					}),
				)
				ui.Spacer()
				a.settingSwitch(enabled, "").Label(func() string {
					if !available {
						return w("toggleNeedsRoute")
					}
					if enabled.Get() {
						return w("toggleRest")
					}
					return w("toggleJoin")
				}).Disabled(!available)
				ui.Watch(enabled.Get, func(next, prev bool) {
					if !available || next == current.Enabled {
						return
					}
					changed := current
					changed.Enabled = next
					a.showAgentLineCue(current, p.ID, next)
					out, err := a.invoke("agent:save", changed)
					if err != nil {
						a.notify(noticeError, a.t("common.saveFailed"))
						enabled.Set(prev)
						return
					}
					current = changed
					// Update Agents in place so the cover ripple and presence bubble
					// keep playing without remounting the entire shell.
					snapshot := a.data.Peek()
					if res, ok := out.(map[string]any); ok {
						if list, ok := res["agents"].([]store.Agent); ok {
							snapshot.Agents = list
							for _, item := range list {
								if item.ID == changed.ID {
									current = item
									break
								}
							}
							return
						}
					}
					for i := range snapshot.Agents {
						if snapshot.Agents[i].ID == changed.ID {
							snapshot.Agents[i] = changed
							break
						}
					}
				})
			})
		})
	})
}

func (a *App) agentForm() {
	a.detailPortrait(a.agent)
	ui.ScrollView().Style(s.MinHeight(0), s.Padding(22, 28, 26, 28)).Children(func() {
		ui.Text(a.agent.Introduction).Style(s.FontSize(14), s.LineHeight(1.75), s.NoShrink(true))
	})
	a.iconButton("close", a.t("settings.agents.detail.close"), a.close).Style(a.raised(), s.Position(s.Absolute), s.Top(14), s.Right(14), s.Width(32), s.Height(32), s.Radius(16), s.Padding(0))
}

func (a *App) coverPath(person reader.Persona) string {
	locale := a.data.Peek().Settings.UILanguage
	path := a.resources.Covers[locale+"/"+person.ID]
	if path == "" {
		path = a.resources.Covers["zh-CN/"+person.ID]
	}
	return path
}

func (a *App) personaPronunciation(person reader.Persona) string {
	if a.data.Peek().Settings.UILanguage != "zh-CN" {
		return ""
	}
	return agentPronunciations[person.ID]
}

func (a *App) detailPortrait(person reader.Persona) {
	t := a.theme
	path := a.coverPath(person)
	pinyin := a.personaPronunciation(person)

	asset := ui.NewAsync(func() string { return path }, func(_ context.Context, p string) (*coverAsset, error) {
		return a.loadCoverAsset(p), nil
	})
	ui.Column().Style(s.Width(s.Fill), s.AspectRatio(16.0/9), s.NoShrink(true), s.Background(t.Well.Color), s.Overflow(s.Clip)).Children(func() {
		ui.Dynamic(func() {
			if c := asset.Get(); c != nil && c.bmp != nil {
				ui.Image(c.bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			}
		})
		ui.Column().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Padding(40, 18, 16, 18), s.Gap(2)).Draw(func(p *ui.Painter, b ui.Rect) {
			p.FillGradient(b, ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: s.RGBA(0, 0, 0, 0), At: 0},
					{Color: s.RGBA(0, 0, 0, .14), At: .42},
					{Color: s.RGBA(0, 0, 0, .62), At: 1},
				},
			}, 0)
		}).Children(func() {
			ui.Text(person.Name).Style(s.Font(t.Serif), s.FontSize(20), s.FontWeight(s.Semibold), s.LineHeight(28.0/20), s.TextColor(s.Hex("#ffffff")))
			if pinyin != "" {
				ui.Text(pinyin).Style(s.FontSize(12), s.FontWeight(s.Medium), s.Italic(true), s.LetterSpacing(.48), s.TextColor(s.RGBA(255, 255, 255, .74)))
			}
		})
	})
}

type halftoneGrid struct {
	w, h       float32
	dark       bool
	cols, rows int
	pitch      float32
	scale      float32
	sx, sy     float32
	rgb        [][3]uint8
	sharpLum   []float32
	dot        []float32
	p          []float32
	start      []time.Time
	staticBmp  *ui.Bitmap
}

type coverRippleRuntime struct {
	grid          *halftoneGrid
	lastEnabled   bool
	target        float32
	animating     bool
	needsSchedule bool
	reverseNow    bool
	lastFrame     time.Time
	resizeGen     uint64
	resizeCancel  func()
	pendingW      float32
	pendingH      float32
}

func (a *App) assistantCardPortrait(person reader.Persona, agentID string, enabled, cardHovered *ui.Signal[bool]) {
	t := a.theme
	path := a.coverPath(person)
	pinyin := a.personaPronunciation(person)

	asset := ui.NewAsync(func() string { return path }, func(_ context.Context, p string) (*coverAsset, error) {
		return a.loadCoverAsset(p), nil
	})

	initialEnabled := enabled.Peek()
	initialTarget := float32(0)
	if initialEnabled {
		initialTarget = 1
	}
	rt := &coverRippleRuntime{lastEnabled: initialEnabled, target: initialTarget}
	animating := ui.NewSignal(false)
	var stage ui.Element

	cancelPendingResize := func() {
		rt.resizeGen++
		if rt.resizeCancel != nil {
			rt.resizeCancel()
			rt.resizeCancel = nil
		}
		rt.pendingW, rt.pendingH = 0, 0
	}
	ui.OnCleanup(cancelPendingResize)

	ui.Watch(enabled.Get, func(next, prev bool) {
		if next == rt.lastEnabled {
			return
		}
		cancelPendingResize()
		wasEnabled := rt.lastEnabled
		rt.lastEnabled = next
		nextTarget := float32(0)
		if next {
			nextTarget = 1
		}
		rt.target = nextTarget
		if a.ctx != nil && a.ctx.Preferences().ReduceMotion {
			rt.animating = false
			rt.needsSchedule = false
			rt.reverseNow = false
			animating.Set(false)
			if rt.grid != nil {
				fillFloat32(rt.grid.p, nextTarget)
			}
			stage.Repaint()
			return
		}
		if rt.animating {
			// Mid-flight reversal starts immediately from each cell's current progress.
			rt.reverseNow = true
			rt.needsSchedule = false
		} else {
			if rt.grid != nil {
				prevVal := float32(0)
				if wasEnabled {
					prevVal = 1
				}
				fillFloat32(rt.grid.p, prevVal)
			}
			rt.needsSchedule = true
			rt.reverseNow = false
		}
		rt.animating = true
		rt.lastFrame = time.Time{}
		animating.Set(true)
		stage.Repaint()
	})

	nameplateMix := ui.AnimateTo(func() float32 {
		if enabled.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.CubicBezier(.23, 1, .32, 1)})

	badgeOpacity := ui.AnimateTo(func() float32 {
		if animating.Get() {
			return .4
		}
		return 1
	}, ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseInOut})

	coverZoom := ui.AnimateTo(func() float32 {
		if enabled.Get() && cardHovered.Get() && !animating.Get() {
			return 1.02
		}
		return 1
	}, ui.Animation{Duration: 380 * time.Millisecond, Ease: ui.CubicBezier(.23, 1, .32, 1)})

	photo := ui.Column().Style(
		s.Width(s.Fill), s.AspectRatio(4.0/3.0), s.NoShrink(true),
		s.Background(t.HalftonePaper.Color), s.Overflow(s.Clip),
	)
	photo.Children(func() {
		// Interactive cover stage: halftone dot grid <-> full photo corner ripple
		stage = ui.Box().Style(
			s.Position(s.Absolute), s.Insets(0),
			s.Scale(coverZoom.Get),
		).Draw(func(p *ui.Painter, b ui.Rect) {
			if b.W <= 0 || b.H <= 0 {
				return
			}
			paper := p.Theme().Resolve(t.HalftonePaper.Color)
			ink := p.Theme().Resolve(t.HalftoneInk.Color)
			dark := p.Theme().Dark
			p.Fill(b, paper, 0)

			c := asset.Peek()
			if c == nil || c.bmp == nil || c.img == nil {
				return
			}

			// Fast path: already enabled and settled -> draw photo directly.
			if rt.target == 1 && !rt.animating {
				p.Image(c.bmp, b, ui.Cover)
				return
			}

			now := p.Now()
			sizeChanged := rt.grid == nil || math.Abs(float64(rt.grid.w-b.W)) >= 1 || math.Abs(float64(rt.grid.h-b.H)) >= 1
			if sizeChanged {
				if rt.grid != nil && !rt.animating && rt.grid.staticBmp != nil && rt.grid.dark == dark {
					// During active resize/slide, blit the cached halftone scaled on GPU
					// and defer CPU re-rasterization off the UI thread until bounds settle.
					p.Image(rt.grid.staticBmp, b, ui.Cover)
					if math.Abs(float64(rt.pendingW-b.W)) >= 1 || math.Abs(float64(rt.pendingH-b.H)) >= 1 {
						rt.pendingW, rt.pendingH = b.W, b.H
						rt.resizeGen++
						gen := rt.resizeGen
						if rt.resizeCancel != nil {
							rt.resizeCancel()
							rt.resizeCancel = nil
						}
						if a.ctx != nil {
							targetW, targetH, targetDark, targetInk, targetPaper, targetP, img := b.W, b.H, dark, ink, paper, rt.target, c.img
							ctx := a.ctx
							rt.resizeCancel = ctx.After(halftoneResizeSettleDelay, func() {
								rt.resizeCancel = nil
								go func() {
									nextGrid := sampleHalftoneGrid(img, targetW, targetH, targetDark, targetInk, targetPaper, targetP, nil)
									if nextGrid == nil {
										return
									}
									ctx.Post(func() {
										if rt.resizeGen != gen || rt.animating || rt.target != targetP {
											return
										}
										rt.grid = nextGrid
										rt.pendingW, rt.pendingH = 0, 0
										stage.Repaint()
									})
								}()
							})
						}
					}
					return
				}
				initialP := rt.target
				if rt.animating && rt.grid == nil {
					initialP = 1 - rt.target
				}
				rt.grid = sampleHalftoneGrid(c.img, b.W, b.H, dark, ink, paper, initialP, rt.grid)
			} else {
				if rt.resizeCancel != nil {
					cancelPendingResize()
				}
				if rt.grid.dark != dark {
					computeHalftoneDots(rt.grid, dark, ink, paper)
				}
			}

			if rt.grid == nil {
				p.Image(c.bmp, b, ui.Cover)
				return
			}

			if rt.animating {
				if p.ReduceMotion() {
					fillFloat32(rt.grid.p, rt.target)
					rt.animating = false
					rt.needsSchedule = false
					rt.reverseNow = false
					if a.ctx != nil {
						a.ctx.Post(func() { animating.Set(false) })
					}
				} else {
					if rt.reverseNow {
						for i := range rt.grid.start {
							rt.grid.start[i] = now
						}
						rt.reverseNow = false
					} else if rt.needsSchedule {
						scheduleHalftoneRipple(rt.grid, now)
						rt.needsSchedule = false
					}
					dt := time.Duration(0)
					if !rt.lastFrame.IsZero() {
						dt = now.Sub(rt.lastFrame)
					}
					rt.lastFrame = now
					if stepHalftoneGrid(rt.grid, rt.target, now, dt) {
						p.AnimationFrame()
					} else {
						rt.animating = false
						if a.ctx != nil {
							a.ctx.Post(func() { animating.Set(false) })
						}
					}
				}
			}

			drawHalftoneCoverFrame(p, b, c.bmp, rt.grid, ink, paper)
		})
		ui.Effect(func() {
			_ = asset.Get()
			stage.Repaint()
		})

		// Role badge
		ui.Text(person.Role).Style(
			s.Position(s.Absolute), s.Right(12), s.Top(12), s.MaxWidth(s.Percent(90)),
			s.FontSize(11), s.FontWeight(s.Medium), s.LineHeight(16.0/11),
			s.Background(t.Panel.Alpha(.92)), s.Radius(6), s.Padding(2, 7),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Shadow.Alpha(.08)}),
			s.TextColor(func() s.Color {
				if enabled.Get() {
					return t.Foreground.Color
				}
				return t.Muted.Color
			}),
			s.Opacity(badgeOpacity.Get),
		)

		// Presence line speech bubble on toggle
		ui.Dynamic(func() {
			cue := a.agentCue.Get()
			if cue == nil || cue.agentID != agentID {
				return
			}
			a.agentLineBubble(cue)
		})

		// Nameplate with smooth scrim & text color transition
		nameplate := ui.Column().IgnoreInput(true).Style(
			s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0),
			s.Padding(40, 18, 16, 18), s.Gap(2),
		).Draw(func(p *ui.Painter, b ui.Rect) {
			m := nameplateMix.Peek()
			paper := p.Theme().Resolve(t.HalftonePaper.Color)
			if inv := 1 - m; inv > 0.005 {
				midAlpha := float32(.90)
				tailAlpha := float32(.35)
				if p.Theme().Dark {
					midAlpha, tailAlpha = .88, .32
				}
				p.FillGradient(b, ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: paper.Alpha(0), At: 0},
						{Color: paper.Alpha(tailAlpha * inv), At: .22},
						{Color: paper.Alpha(midAlpha * inv), At: .52},
						{Color: paper.Alpha(.98 * inv), At: 1},
					},
				}, 0)
			}
			if m > 0.005 {
				p.FillGradient(b, ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: s.RGBA(0, 0, 0, 0), At: 0},
						{Color: s.RGBA(0, 0, 0, .14*m), At: .42},
						{Color: s.RGBA(0, 0, 0, .62*m), At: 1},
					},
				}, 0)
			}
		}).Children(func() {
			mixColor := func(from, to s.Color) s.Color {
				m := nameplateMix.Get()
				if m <= 0.001 {
					return from
				}
				if m >= 0.999 {
					return to
				}
				// Resolve adaptive LightDark colors before mixing so animations do not consume global LightDark slots.
				if a.ctx != nil {
					from = a.ctx.Theme().Resolve(from)
				}
				return from.Mix(to, m)
			}
			ui.Text(person.Name).Style(
				s.Font(t.Serif), s.FontSize(20), s.FontWeight(s.Semibold), s.LineHeight(28.0/20),
				s.TextColor(func() s.Color { return mixColor(t.Foreground.Color, s.Hex("#ffffff")) }),
			)
			if pinyin != "" {
				ui.Text(pinyin).Style(
					s.FontSize(12), s.FontWeight(s.Medium), s.Italic(true), s.LetterSpacing(.48),
					s.TextColor(func() s.Color { return mixColor(t.MutedForeground.Color, s.RGBA(255, 255, 255, .74)) }),
				)
			}
		})
		ui.Effect(func() {
			_ = nameplateMix.Get()
			nameplate.Repaint()
		})
	})
}

func (a *App) agentLineBubble(cue *agentLineCue) {
	t := a.theme
	accent := t.Primary.Color
	if parsed, err := s.ParseHex(cue.accent); err == nil {
		accent = parsed
	}
	op := ui.Keyframes([]ui.Keyframe{
		{At: 0, Value: 0},
		{At: 140 * time.Millisecond, Value: 0},
		{At: 428 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.22, 1, .36, 1)},
		{At: 2012 * time.Millisecond, Value: 1},
		{At: 2540 * time.Millisecond, Value: 0, Ease: ui.CubicBezier(.22, 1, .36, 1)},
	})
	sc := ui.Keyframes([]ui.Keyframe{
		{At: 0, Value: .9},
		{At: 140 * time.Millisecond, Value: .9},
		{At: 428 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.22, 1, .36, 1)},
		{At: 2012 * time.Millisecond, Value: 1},
		{At: 2540 * time.Millisecond, Value: .96, Ease: ui.CubicBezier(.22, 1, .36, 1)},
	})
	bg := t.Panel.Color
	fg := t.MutedForeground.Color
	if cue.enter {
		panel := t.Panel.Color
		if a.ctx != nil {
			panel = a.ctx.Theme().Resolve(panel)
		}
		bg = panel.Mix(accent, .08)
		fg = t.Foreground.Color
	}
	ui.Box().IgnoreInput(true).Style(
		s.Position(s.Absolute), s.Top(s.Percent(50)), s.Left(s.Percent(50)),
		s.TranslatePercent(-50, -50), s.MaxWidth(s.Percent(88)),
		s.Padding(8, 12), s.Radius(12),
		s.BorderWidth(1), s.BorderColor(accent.Alpha(.22)),
		s.Background(bg),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Shadow.Alpha(.12)}, s.BoxShadow{Y: 12, Blur: 28, Spread: -8, Color: t.Shadow.Alpha(.22)}),
		s.Opacity(op.Get), s.Scale(sc.Get),
	).Children(func() {
		ui.Text(cue.text).Style(s.FontSize(12), s.FontWeight(s.Medium), s.LineHeight(1.4), s.TextColor(fg), s.TextAlign(s.Center))
	})
}

func clamp01f(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func smoothstep32(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

func fillFloat32(dst []float32, v float32) {
	for i := range dst {
		dst[i] = v
	}
}

func lerpU8(a, b uint8, t float32) uint8 {
	return uint8(float32(a) + (float32(b)-float32(a))*t)
}

func sampleHalftoneGrid(src image.Image, w, h float32, dark bool, ink, paper s.Color, initialP float32, prev *halftoneGrid) *halftoneGrid {
	b := src.Bounds()
	imgW, imgH := float32(b.Dx()), float32(b.Dy())
	if w <= 0 || h <= 0 || imgW <= 0 || imgH <= 0 {
		return nil
	}

	cols := max(12, int(math.Round(float64(w)/halftonePitchDIPs)))
	pitch := w / float32(cols)
	rows := int(math.Ceil(float64(h) / float64(pitch)))
	if rows <= 0 {
		return nil
	}

	scale := max(w/imgW, h/imgH)
	sx := (imgW - w/scale) * 0.5
	sy := (imgH - h/scale) * 0.5

	gridImg := image.NewRGBA(image.Rect(0, 0, cols, rows))
	srcRect := image.Rect(
		b.Min.X+int(math.Floor(float64(sx))),
		b.Min.Y+int(math.Floor(float64(sy))),
		b.Min.X+int(math.Ceil(float64(sx+float32(cols)*pitch/scale))),
		b.Min.Y+int(math.Ceil(float64(sy+float32(rows)*pitch/scale))),
	).Intersect(b)
	if srcRect.Empty() {
		srcRect = b
	}
	draw.BiLinear.Scale(gridImg, gridImg.Bounds(), src, srcRect, draw.Src, nil)

	count := cols * rows
	rgb := make([][3]uint8, count)
	lum := make([]float64, count)
	for i := range count {
		pix := gridImg.Pix[i*4:]
		r, g, bl := pix[0], pix[1], pix[2]
		rgb[i] = [3]uint8{r, g, bl}
		lum[i] = (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(bl)) / 255.0
	}

	// Local unsharp mask preserves eyes, glasses, and facial structure at halftone grid resolution.
	sharpLum := make([]float32, count)
	for r := range rows {
		for c := range cols {
			i := r*cols + c
			var sum, n float64
			for dy := max(0, r-1); dy <= min(rows-1, r+1); dy++ {
				for dx := max(0, c-1); dx <= min(cols-1, c+1); dx++ {
					sum += lum[dy*cols+dx]
					n++
				}
			}
			center := lum[i]
			sharpLum[i] = float32(center + halftoneSharpen*(center-sum/n))
		}
	}

	var p []float32
	var start []time.Time
	if prev != nil && prev.cols == cols && prev.rows == rows {
		p = prev.p
		start = prev.start
	} else {
		p = make([]float32, count)
		fillFloat32(p, initialP)
		start = make([]time.Time, count)
	}

	g := &halftoneGrid{
		w:        w,
		h:        h,
		dark:     dark,
		cols:     cols,
		rows:     rows,
		pitch:    pitch,
		scale:    scale,
		sx:       sx,
		sy:       sy,
		rgb:      rgb,
		sharpLum: sharpLum,
		dot:      make([]float32, count),
		p:        p,
		start:    start,
	}
	computeHalftoneDots(g, dark, ink, paper)
	return g
}

func computeHalftoneDots(g *halftoneGrid, dark bool, ink, paper s.Color) {
	g.dark = dark
	count := g.cols * g.rows
	sorted := slices.Sorted(slices.Values(g.sharpLum))
	pLo := float64(sorted[count*4/100])
	pHi := float64(sorted[count*96/100])
	span := max(0.22, pHi-pLo)

	maxRadius := 0.42
	if dark {
		maxRadius = 0.37
	}

	for r := range g.rows {
		ny := (float64(r)+0.5)/float64(g.rows) - 0.42
		for c := range g.cols {
			i := r*g.cols + c
			nx := (float64(c)+0.5)/float64(g.cols) - 0.5
			lum := float64(g.sharpLum[i])
			normLum := clamp01f((lum - pLo) / span)
			absLum := clamp01f(lum)
			toneLum := normLum*0.72 + absLum*0.28
			density := 1 - toneLum
			if dark {
				density = toneLum
			}
			edgeDist := math.Hypot(nx*1.1, ny*1.15)
			focusWeight := 1 - 0.2*clamp01f((edgeDist-0.42)/0.55)
			g.dot[i] = float32(math.Pow(clamp01f(density), halftoneGamma)*focusWeight*maxRadius) * g.pitch
		}
	}
	g.staticBmp = rasterizeStaticHalftone(g, ink, paper)
}

func rasterizeStaticHalftone(g *halftoneGrid, ink, paper s.Color) *ui.Bitmap {
	const dpr = 2.0
	bw := max(1, int(math.Round(float64(g.w)*dpr)))
	bh := max(1, int(math.Round(float64(g.h)*dpr)))
	out := image.NewRGBA(image.Rect(0, 0, bw, bh))
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = paper.R, paper.G, paper.B, 255
	}
	for r := range g.rows {
		y0 := math.Round(float64(r) * float64(g.pitch) * dpr)
		y1 := math.Round(float64(r+1) * float64(g.pitch) * dpr)
		cy := (y0 + y1) * 0.5
		for c := range g.cols {
			radius := float64(g.dot[r*g.cols+c]) * dpr
			if radius <= 0.22 {
				continue
			}
			x0 := math.Round(float64(c) * float64(g.pitch) * dpr)
			x1 := math.Round(float64(c+1) * float64(g.pitch) * dpr)
			cx := (x0 + x1) * 0.5

			minX := max(0, int(math.Floor(cx-radius-1)))
			maxX := min(bw-1, int(math.Ceil(cx+radius+1)))
			minY := max(0, int(math.Floor(cy-radius-1)))
			maxY := min(bh-1, int(math.Ceil(cy+radius+1)))
			outer := radius + 0.5
			outer2 := outer * outer
			for py := minY; py <= maxY; py++ {
				dy := float64(py) + 0.5 - cy
				dy2 := dy * dy
				if dy2 >= outer2 {
					continue
				}
				for px := minX; px <= maxX; px++ {
					dx := float64(px) + 0.5 - cx
					dist2 := dx*dx + dy2
					if dist2 >= outer2 {
						continue
					}
					cov := clamp01f(outer - math.Sqrt(dist2))
					mix := float32(cov)
					col := paper.Mix(ink, mix)
					pos := out.PixOffset(px, py)
					out.Pix[pos], out.Pix[pos+1], out.Pix[pos+2], out.Pix[pos+3] = col.R, col.G, col.B, 255
				}
			}
		}
	}
	return ui.NewBitmap(out)
}

func scheduleHalftoneRipple(g *halftoneGrid, now time.Time) {
	ox := float64(g.w) * halftoneOriginXRatio
	oy := float64(g.h) * halftoneOriginYRatio
	maxDist := max(1.0, math.Hypot(max(ox, float64(g.w)-ox), max(oy, float64(g.h)-oy)))
	for r := range g.rows {
		cy := (float64(r)+0.5)*float64(g.pitch) - oy
		for c := range g.cols {
			i := r*g.cols + c
			cx := (float64(c)+0.5)*float64(g.pitch) - ox
			dist := math.Hypot(cx, cy) / maxDist
			delayMS := dist*halftoneSpreadMS + rand.Float64()*halftoneJitterMS
			g.start[i] = now.Add(time.Duration(delayMS * float64(time.Millisecond)))
		}
	}
}

func stepHalftoneGrid(g *halftoneGrid, target float32, now time.Time, dt time.Duration) bool {
	stepSec := min(max(dt.Seconds(), 0), 0.05)
	delta := float32(stepSec / halftoneDurationSec)
	moving := false
	for i, cur := range g.p {
		if cur == target {
			continue
		}
		moving = true
		if now.Before(g.start[i]) {
			continue
		}
		if target == 1 {
			g.p[i] = min(1, cur+delta)
		} else {
			g.p[i] = max(0, cur-delta)
		}
	}
	return moving
}

func drawHalftoneCoverFrame(p *ui.Painter, box ui.Rect, bmp *ui.Bitmap, g *halftoneGrid, ink, paper s.Color) {
	allFull, allZero := true, true
	for _, pv := range g.p {
		if pv < 1 {
			allFull = false
		}
		if pv > 0 {
			allZero = false
		}
		if !allFull && !allZero {
			break
		}
	}
	if allFull {
		p.Image(bmp, box, ui.Cover)
		return
	}
	if allZero && g.staticBmp != nil {
		p.Image(g.staticBmp, box, ui.Cover)
		return
	}

	p.Fill(box, paper, 0)
	for r := range g.rows {
		y0 := float32(math.Round(float64(r) * float64(g.pitch)))
		y1 := float32(math.Round(float64(r+1) * float64(g.pitch)))
		ch := y1 - y0
		for c := range g.cols {
			i := r*g.cols + c
			x0 := float32(math.Round(float64(c) * float64(g.pitch)))
			x1 := float32(math.Round(float64(c+1) * float64(g.pitch)))
			cw := x1 - x0
			pv := g.p[i]

			if pv >= 1 {
				src := ui.Rect{X: g.sx + x0/g.scale, Y: g.sy + y0/g.scale, W: cw / g.scale, H: ch / g.scale}
				dst := ui.Rect{X: box.X + x0, Y: box.Y + y0, W: cw, H: ch}
				p.ImageRegion(bmp, src, dst)
				continue
			}

			e := smoothstep32(pv)
			a := smoothstep32(min(1, max(0, e/0.55)))
			bf := smoothstep32(min(1, max(0, (e-0.45)/0.55)))

			cell := min(cw, ch)
			full := cell - halftoneGapDIPs*(1-bf)
			baseDot := g.dot[i] * 2
			size := baseDot + (full-baseDot)*a

			if size > 0.45 && bf < 0.995 {
				rgb := g.rgb[i]
				col := s.RGBA(lerpU8(ink.R, rgb[0], a), lerpU8(ink.G, rgb[1], a), lerpU8(ink.B, rgb[2], a), 1)
				cx := box.X + x0 + cw*0.5
				cy := box.Y + y0 + ch*0.5
				half := size * 0.5
				radius := half*(1-a) + 0.5*a*(1-bf)
				p.Fill(ui.Rect{X: cx - half, Y: cy - half, W: size, H: size}, col, radius)
			}

			if bf >= 1.0/255.0 {
				src := ui.Rect{X: g.sx + x0/g.scale, Y: g.sy + y0/g.scale, W: cw / g.scale, H: ch / g.scale}
				dst := ui.Rect{X: box.X + x0, Y: box.Y + y0, W: cw, H: ch}
				p.ImageRegion(bmp, src, dst, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, bf)})
			}
		}
	}
}
