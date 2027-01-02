// Package native presents the library and settings through MyGo widgets.
package native

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type readingSurface interface {
	Show()
	ResumeAfterUnlock()
}

type Options struct {
	WeReadView   func() ui.NativeWebView
	WatchUpdates func(func(any)) func()
	FetchImage   func(ctx context.Context, rawURL string) ([]byte, string)
	ReadOnly     bool
	Resources    *reader.Resources
	Store        store.DesktopStore
	Invoke       reader.Invoke
	MakeReader   func(*store.ArticleRecord, func()) (*reader.View, error)
	UseWeb       func(id, annotation string) error
	Window       func() *mygo.Window
}

type App struct {
	parkedWeRead                   string
	shelvesScroll, assistantScroll *ui.ScrollState
	settingsScroll                 map[string]*ui.ScrollState
	ctx                            *ui.Context
	memoryTab                      *ui.Signal[string]
	agentMode                      *ui.Signal[string]
	agentCue                       *ui.Signal[*agentLineCue]
	agentCueCancel                 func()
	coverMu                        sync.Mutex
	coverAssets                    map[string]*coverAsset
	coverBitmaps                   *coverBitmapCache
	articleCoverSrcs               *articleCoverSrcCache
	remoteImageMu                  sync.Mutex
	remoteImages                   *remoteImageCache
	remoteImageSem                 chan struct{}
	cloneFrom                      string
	provider                       store.LlmProvider
	agent                          reader.Persona
	dropping, notice               *ui.Signal[*notice]
	dedicatedSound                 time.Time
	textSource                     string
	targets                        []store.ContentRef
	opts                           Options
	data                           *ui.Signal[*store.DesktopStore]
	current                        *ui.Signal[readingSurface]
	route, section, dialog         *ui.Signal[string]
	collapsed                      *ui.Signal[bool]
	locked                         *ui.Signal[bool]
	replaying                      *ui.Signal[bool]
	updateState                    *ui.Signal[updateState]
	updateDialog                   *ui.Signal[*updateDialogModel]
	handledManualUpdate            string
	handledDownloadedUpdate        string
	afterUpdateChecked             bool
	weReadSyncing                  *ui.Signal[bool]
	dataBusy                       *ui.Signal[string]
	backup                         *ui.Signal[backupReceipt]
	search                         *ui.Signal[bool]
	query                          *ui.Signal[string]
	catalog                        *ui.Signal[catalogQuery]
	catalogResults                 *ui.Async[*catalogPage]
	selection                      *ui.Signal[map[store.ContentRef]bool]
	target                         store.LibraryCatalogEntity
	resources                      *reader.Resources
	words                          reader.Words
	theme                          reader.Theme
}

func New(opts Options) *App {
	pageSize := 12
	if size := opts.Store.Settings.LibraryPageSize; size != nil && *size > 0 {
		pageSize = *size
	}
	return &App{
		shelvesScroll: ui.NewScrollState(), assistantScroll: ui.NewScrollState(), settingsScroll: map[string]*ui.ScrollState{},
		memoryTab: ui.NewSignal("distillations"), agentMode: ui.NewSignal("annotation"), agentCue: ui.NewSignal[*agentLineCue](nil), coverAssets: map[string]*coverAsset{}, coverBitmaps: newCoverBitmapCache(maxCoverBitmapEntries), articleCoverSrcs: newArticleCoverSrcCache(maxArticleCoverSrcEntries), remoteImages: newRemoteImageCache(maxRemoteImageEntries), remoteImageSem: make(chan struct{}, 6), opts: opts, resources: opts.Resources, data: ui.NewSignal(&opts.Store), current: ui.NewSignal[readingSurface](nil),
		route: ui.NewSignal("library"), section: ui.NewSignal("general"), dialog: ui.NewSignal(""), notice: ui.NewSignal[*notice](nil), dropping: ui.NewSignal[*notice](nil),
		weReadSyncing: ui.NewSignal(false),
		dataBusy:      ui.NewSignal(""), backup: ui.NewSignal(backupReceipt{}),
		locked:       ui.NewSignal(opts.Store.Settings.AppLockEnabled && opts.Store.Settings.AppLockLocked),
		replaying:    ui.NewSignal(false),
		updateState:  ui.NewSignalFunc(updateState{}, nil),
		updateDialog: ui.NewSignal[*updateDialogModel](nil),
		collapsed:    ui.NewSignal(false), search: ui.NewSignal(false), query: ui.NewSignal(""),
		catalog:   ui.NewSignal(catalogQuery{Sort: "recent", Status: "all", Page: 1, PageSize: pageSize}),
		selection: ui.NewSignalFunc[map[store.ContentRef]bool](nil, nil),
	}
}

func (a *App) Show() {
	ctx := ui.Current()
	a.ctx = ctx
	if a.opts.WatchUpdates != nil {
		ui.OnCleanup(a.opts.WatchUpdates(func(raw any) {
			next := decodeUpdateState(raw)
			ctx.Post(func() { a.applyUpdateState(next) })
		}))
	}
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { a.Command("quick-search") })
	// A regular Shortcut is suspended while a modal owns the keyboard.
	ui.Watch(func() bool { return ctx.KeyDown(ui.KeyL) && ctx.Modifiers() == ui.Cmd }, func(down, _ bool) {
		if down {
			a.lock()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyN, func() { a.Command("import-web") })
	debouncedQuery := a.debouncedSignal(a.query, searchDebounceDelay)
	ui.Watch(debouncedQuery.Get, func(next, _ string) { a.changeCatalog(func(q *catalogQuery) { q.Query = next }) })
	ui.Dynamic(func() {
		// A background import refreshes the library. Remounting the active
		// reader here would discard its open file and selection.
		view := a.current.Get()
		data := a.data.Peek()
		if view == nil {
			data = a.data.Get()
		}
		cfg := data.Settings
		a.words = a.resources.Locale(cfg.UILanguage)
		a.theme = a.resources.Theme(cfg.ThemeID)
		t := a.theme
		ui.Show(a.locked, a.lockScreen)
		// Never load the library before startup unlock. During a session,
		// hide its entire tree (including dialogs) to retain unsaved drafts.
		if cfg.AppLockEnabled && cfg.AppLockLocked {
			return
		}
		ui.Column().Hidden(a.locked).IgnoreInput(a.locked).AccessHidden(a.locked).
			Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(t.Desk.Color), s.TextColor(t.Ink.Color), s.Font(t.UI), s.FontSize(14), s.CaretColor(t.Ink.Color)).Children(func() {
			showOnboarding := !a.opts.ReadOnly && (cfg.OnboardingCompletedAt == nil || a.replaying.Get())
			if showOnboarding {
				welcome := a.newOnboarding()
				welcome.show(cfg, cfg.ThemeID == "dark" || cfg.ThemeID == "system" && ctx.Theme().Dark)
			} else {
				a.checkAfterUpdate()
				if view != nil {
					view.Show()
				} else {
					a.shell(data)
				}
				a.quickSearch()
				ui.DynamicOn(a.dialog.Get, a.dialogView)
			}
			a.notices()
		})
	})
}

func (a *App) shell(data *store.DesktopStore) {
	window, t := ui.Current().Size(), a.theme
	toggleX, top := float32(12), float32(8)
	switch runtime.GOOS {
	case "darwin":
		toggleX = 78
	case "windows":
		toggleX, top = 8, 36
	}
	initial := float32(1)
	if a.collapsed.Peek() {
		initial = 0
	}
	slide := ui.NewAnimated(initial, ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)})
	ui.Watch(a.collapsed.Get, func(closed, _ bool) {
		if closed {
			slide.Animate(0, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.25, 1, .5, 1)})
		} else {
			slide.Set(1)
		}
	})
	inset := func() float32 { return 8 * slide.Get() }
	panelTop := func() float32 {
		if runtime.GOOS == "windows" {
			return top
		}
		return inset()
	}
	radius := func() float32 { return 12 * slide.Get() }
	recede := ui.NewAnimated(float32(0), ui.Animation{Duration: 340 * time.Millisecond, Ease: ui.CubicBezier(.2, .9, .1, 1)})
	ui.Watch(func() bool {
		return !a.ctx.Preferences().ReduceMotion && (a.search.Get() || a.dialog.Get() != "")
	}, func(open, _ bool) {
		if open {
			recede.Set(1)
		} else {
			recede.Set(0)
		}
	})
	backdrop := s.Blur(func() float32 {
		_, blur := a.dialogBackdrop(a.dialog.Get())
		return blur
	})
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch), backdrop).Children(func() {
		ui.Box().Hidden(func() bool { return slide.Get() == 0 }).AccessHidden(a.collapsed).IgnoreInput(a.collapsed).Style(s.Position(s.Absolute), s.Top(top), s.Bottom(8), s.Left(8), s.Width(216)).Children(func() { a.sidebar(data) })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MarginLeft(func() float32 { return 232 * slide.Get() }), s.MarginTop(panelTop), s.MarginRight(inset), s.MarginBottom(inset), s.BorderColor(func() s.Color {
			if a.collapsed.Get() {
				return s.Transparent
			}
			return t.Faint.Color
		}), s.BorderWidth(1), s.Radius(radius), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: t.Shadow.Alpha(.04)}),
			s.Scale(func() float32 { return 1 - .015*recede.Get() }), s.Blur(func() float32 { return 2.5 * recede.Get() })).
			Draw(func(p *ui.Painter, b ui.Rect) {
				p.FillGradient(b, ui.LinearGradient{From: t.SurfaceTop.Color, To: t.SurfaceBottom.Color, Angle: 180}, radius())
			}).Children(func() {
			ui.Dynamic(func() {
				switch a.route.Get() {
				case "library":
					a.libraryDropTarget()
				case "settings":
					a.settings(data)
				case "agents":
					a.assistants(data)
				case "readingMemory":
					a.memory()
				case "stats":
					a.stats()
				}
			})
		})
	})
	ui.Row().DragWindow().Style(backdrop, s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(func() float32 {
		if runtime.GOOS == "windows" {
			return window.Get().Width
		}
		if a.collapsed.Get() {
			return toggleX + 36
		}
		return 228
	}), s.Height(36), s.Align(s.Center), s.PaddingLeft(toggleX)).Children(func() {
		ui.Dynamic(func() {
			label := "nav.collapseSidebar"
			if a.collapsed.Get() {
				label = "nav.expandSidebar"
			}
			a.iconButton("toc", a.t(label), func() {
				if a.collapsed.Peek() {
					a.sound("ui.panel_open")
				} else {
					a.sound("ui.panel_close")
				}
				a.collapsed.Set(!a.collapsed.Peek())
			}).Style(s.Width(28), s.Height(28))
		})
	})
}

func (a *App) Command(command string) {
	if a.locked.Peek() || (!a.opts.ReadOnly && (a.data.Peek().Settings.OnboardingCompletedAt == nil || a.replaying.Peek())) {
		return
	}
	switch command {
	case "lock-app":
		a.lock()
	case "weread-updated":
		if a.route.Peek() == "library" && a.current.Peek() == nil && a.dialog.Peek() == "" {
			a.refresh()
		}
	case "quick-search":
		if a.dialog.Peek() == "" {
			a.search.Set(true)
		}
	case "open-settings", "open-model-settings", "open-about":
		a.current.Set(nil)
		a.section.Set(map[string]string{"open-settings": "general", "open-model-settings": "models", "open-about": "about"}[command])
		a.route.Set("settings")
	case "import-web", "import-pdf", "import-ebook", "import-text":
		a.textSource = ""
		a.dialog.Set(command)
	case "backup-database", "restore-database", "sync-weread", "check-updates":
		a.dataCommand(command)
	}
}

func (a *App) refresh() {
	result, err := a.invoke("store:get")
	snapshot, _ := result.(map[string]any)
	data, ok := snapshot["store"].(store.DesktopStore)
	if err != nil || !ok {
		a.notify(noticeError, a.t("common.saveFailed"))
		return
	}
	if data.Settings.AppLockEnabled && data.Settings.AppLockLocked {
		a.locked.Set(true)
		return
	}
	a.clearEmptyArticleCoverSrcs()
	a.data.Set(&data)
}

const searchDebounceDelay = 150 * time.Millisecond

func (a *App) debouncedSignal(src *ui.Signal[string], delay time.Duration) *ui.Signal[string] {
	debounced := ui.NewSignal(src.Peek())
	var cancel func()
	clear := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(clear)
	ui.Watch(src.Get, func(next, prev string) {
		if next == prev {
			return
		}
		clear()
		if next == "" || a.ctx == nil || delay <= 0 {
			debounced.Set(next)
			return
		}
		cancel = a.ctx.After(delay, func() {
			cancel = nil
			debounced.Set(next)
		})
	})
	return debounced
}

func (a *App) ReturnToLibrary() {
	a.current.Set(nil)
	a.refresh()
}

func (a *App) open(id, annotation string) {
	out, err := a.invoke("article:get", id)
	article, ok := out.(*store.ArticleRecord)
	if err != nil || !ok || article == nil {
		a.notify(noticeError, a.t("library.articleLoadFailed"))
		return
	}
	view, err := a.opts.MakeReader(article, a.ReturnToLibrary)
	if errors.Is(err, reader.ErrUnsupported) {
		a.closeParkedWeRead()
		if err := a.opts.UseWeb(id, annotation); err != nil {
			a.notify(noticeError, a.t("library.articleLoadFailed"))
		}
		return
	}
	if err != nil {
		a.notify(noticeError, a.t("library.articleLoadFailed"))
		return
	}
	view.SetNavigation(annotation, a.open)
	view.SetLock(a.locked, a.lock)
	a.current.Set(view)
}

func (a *App) invoke(channel string, input ...any) (any, error) {
	return a.opts.Invoke(context.Background(), channel, input...)
}

func (a *App) save(channel string, value any) bool {
	if _, err := a.invoke(channel, value); err != nil {
		a.notify(noticeError, a.t("common.saveFailed"))
		return false
	}
	a.refresh()
	return true
}

func (a *App) setting(name string, value any) bool {
	return a.save("settings:save", map[string]any{name: value})
}

func (a *App) t(key string, args ...any) string { return a.words.T(key, args...) }

func (a *App) sound(id string) {
	// The renderer gives a dedicated confirmation sound precedence for 350 ms.
	switch id {
	case "island.success":
		if time.Since(a.dedicatedSound) < 350*time.Millisecond {
			return
		}
	case "action.copy_success", "library.collection_drop", "library.delete_item", "library.import_success_multiple", "library.import_success_single", "reader.distillation_committed", "sync.complete":
		a.dedicatedSound = time.Now()
	}
	a.resources.PlaySound(id, a.data.Peek().Settings)
}

func shortcutModifier() string {
	if runtime.GOOS == "darwin" {
		return "⌘"
	}
	return "Ctrl"
}

func (a *App) sidebar(data *store.DesktopStore) {
	t := a.theme
	padding := float32(36)
	if runtime.GOOS == "windows" {
		padding = 12
	}
	ui.Column().Style(s.Width(216), s.Height(s.Fill), s.NoShrink(true), s.Padding(padding, 4, 4, 4), s.Gap(2)).Children(func() {
		ui.ButtonBase().Group().Label("Yomitomo · "+a.t("brandPronounce")).Style(s.Height(28), s.MarginLeft(8), s.MarginBottom(18), s.Padding(0), s.Gap(6), s.AlignSelf(s.Start), s.Align(s.Center),
			s.Cursor(s.CursorPointer), s.Font(t.Serif), s.FontSize(17), s.FontWeight(s.Semibold), s.LineHeight(22.0/17), s.TextColor(t.Foreground.Color), s.Hover(s.TextColor(t.Link.Color)), s.FocusVisible(s.TextColor(t.Link.Color))).OnClick(func() { a.sound("brand.pronunciation") }).Children(func() {
			ui.Text("Yomitomo")
			ui.Icon(a.resources.Symbols["volume"].SVG).Style(s.Width(14), s.Height(14), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)))
		})
		ui.Button("").Label(a.t("quickSearch.title")).Style(a.raised(), s.Height(34), s.Padding(0, 10), s.Gap(10), s.MarginBottom(6), s.TextColor(t.Muted.Color), s.Justify(s.Start)).OnClick(func() { a.search.Set(true) }).Children(func() {
			a.icon("search", 16)
			ui.Text(a.t("quickSearch.title")).Style(s.FontSize(13))
			ui.Spacer()
			a.keycap(shortcutModifier() + "+K")
		})
		for _, route := range []string{"library", "readingMemory", "agents", "stats"} {
			ui.Button(a.t("nav."+route)).Style(a.tab(func() bool { return a.route.Get() == route }), s.Height(34), s.Justify(s.Start), s.PaddingX(10)).OnClick(func() {
				a.route.Set(route)
				if route == "library" {
					a.collection("")
				}
			})
		}
		ui.Spacer()
		a.updateCard()
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.PaddingX(4), s.Height(40)).Children(func() {
			ui.Button("").Label(a.t("nav.profile")).Style(a.raised(), s.Width(32), s.Height(32), s.Padding(0), s.Radius(16)).OnClick(func() { a.dialog.Set("profile") }).Children(func() { a.avatar(data.User.Avatar, data.User.Nickname, 32) })
			ui.Spacer()
			ui.Row().Style(s.Padding(2), s.Background(t.Well.Color), s.BorderColor(t.Stroke.Color), s.BorderWidth(1), s.Radius(15)).Children(func() {
				for _, tone := range []string{"system", "light", "dark"} {
					a.iconButton(tone, a.t("theme."+tone), func() {
						if data.Settings.ThemeID == tone || !a.setting("themeId", tone) {
							return
						}
						if tone == "dark" || tone == "system" && mygo.Theme.IsDark() {
							a.sound("ui.theme_to_dark")
						} else {
							a.sound("ui.theme_to_light")
						}
					}).Style(a.tab(func() bool { return data.Settings.ThemeID == tone }), s.Width(28), s.Height(26), s.Radius(12), s.Padding(0))
				}
			})
			if data.Settings.AppLockEnabled {
				a.iconButton("local", a.t("appLock.lockNow", "shortcut", shortcutModifier()+"+L"), a.lock)
			}
			a.iconButton("settings", a.t("nav.settings"), func() { a.Command("open-settings") }).Style(a.tab(func() bool { return a.route.Get() == "settings" }), s.Width(32), s.Height(32), s.Padding(0))
		})
	})
}
