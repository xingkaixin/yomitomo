package native

import (
	"fmt"
	"io/fs"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/memory"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (a *App) modelLabel(key string, fields ...any) string {
	return a.t("settings.models."+key, fields...)
}

func (a *App) logo(provider store.LlmProvider) {
	path := a.resources.Logos[provider.Logo]
	raw, _ := fs.ReadFile(a.resources.Files, path)
	size := s.Of(s.Width(30), s.Height(30), s.Radius(6), s.NoShrink(true))
	if strings.HasSuffix(path, ".svg") {
		if src, err := ui.ParseSVG(raw); err == nil {
			ui.Image(src).Style(size)
			return
		}
	}
	if len(raw) > 0 {
		if img, err := ui.DecodeBitmap(raw); err == nil {
			ui.Image(img).Fit(ui.Contain).Style(size)
			return
		}
	}
	a.icon("layers", 22)
}

func (a *App) models(data *store.DesktopStore) {
	t, w, cfg := a.theme, a.modelLabel, data.Settings
	names := map[string]string{}
	ids := []string{""}
	a.group(w("providerGroup"), func() {
		for _, p := range data.Providers {
			names[p.ID] = p.Name + " · " + p.ModelName
			ids = append(ids, p.ID)
			edit := func() { a.provider = p; a.cloneFrom = ""; a.dialog.Set("provider") }
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.PaddingY(6)).Children(func() {
				a.logo(p)
				ui.Button(p.Name).Style(a.flat(), s.TextColor(t.Ink.Color), s.Justify(s.Start), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0)).OnClick(edit)
				ui.Text(p.ModelName).Style(s.FontSize(12), s.TextColor(t.Muted.Color), s.MaxWidth(s.Percent(45)), s.MaxLines(1))
				open := ui.NewSignal(false)
				menu := a.iconButton("more", w("openProviderMenu", "name", p.Name), func() { open.Set(!open.Peek()) })
				ui.Popover(menu, open, func(panel ui.Element) {
					panel.Style(a.panel())
					a.menuItem("edit", w("edit"), func() { open.Set(false); edit() })
					a.menuItem("copy", w("cloneProvider"), func() {
						open.Set(false)
						a.provider = p
						a.provider.ID = ""
						a.provider.CreatedAt = ""
						a.provider.Name = w("cloneProviderName", "name", p.Name)
						a.cloneFrom = p.ID
						a.dialog.Set("provider")
					})
					a.menuItem("remove", w("deleteProvider"), func() { open.Set(false); a.provider = p; a.dialog.Set("remove-provider") }).Label(w("deleteProviderAria", "name", p.Name)).Style(s.TextColor(t.Danger.Color))
				}, ui.Placement{Align: s.End})
			})
		}
		a.menuItem("add", w("addProvider"), func() { a.provider = store.LlmProvider{}; a.cloneFrom = ""; a.dialog.Set("provider") }).Label(w("addProviderAria")).Style(s.Height(46), s.FontSize(16), s.FontWeight(s.Semibold))
		ui.Text(w("addProviderFootnote")).Style(s.Padding(8, 8, 6, 8), s.TextColor(t.Muted.Color), s.FontSize(13))
	})
	ui.Text(w("routeGroup")).Style(s.MarginTop(20), s.FontSize(12), s.TextColor(t.Muted.Color), s.FontWeight(s.Semibold))
	a.hint(w("routePrivacyNotice"))
	a.group("", func() {
		route := func(task, key, icon string, value *string) {
			label := w(task + "RouteTitle")
			a.settingRow(icon, label, w(task+"RouteDescription"), func() {
				current := ""
				if value != nil {
					current = *value
				}
				name := func(id string) string {
					if id != "" && names[id] != "" {
						return names[id]
					}
					if task == "default" {
						return w("chooseProvider")
					}
					return w("inheritDefaultModel")
				}
				if len(ids) == 1 {
					ui.Button(name("")).Style(a.raised()).Disabled(true)
					return
				}
				a.choice(w("providerSelectAria", "title", label), 236, ids, func() string { return current }, name, func(next string) {
					if next == "" {
						a.setting(key, nil)
					} else {
						a.setting(key, next)
					}
				})
			})
		}
		route("default", "defaultProviderId", "reading", cfg.DefaultProviderID)
		expanded := ui.NewSignal(cfg.ReadingAssistantProviderID != nil || cfg.ReviewAssistantProviderID != nil || cfg.BilingualTranslationProviderID != nil)
		a.menuItem("down", w("taskOverrides"), func() { expanded.Set(!expanded.Peek()) }).Style(s.Height(48))
		ui.Show(expanded.Get, func() {
			route("reading", "readingAssistantProviderId", "reading", cfg.ReadingAssistantProviderID)
			route("review", "reviewAssistantProviderId", "select", cfg.ReviewAssistantProviderID)
			route("translation", "bilingualTranslationProviderId", "translate", cfg.BilingualTranslationProviderID)
		})
	})
	a.localMemorySettings()
}

func (a *App) localMemorySettings() {
	t := a.theme
	w := func(k string, args ...any) string { return a.modelLabel("localMemory."+k, args...) }
	ui.Text(w("title")).Style(s.MarginTop(20), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(t.Muted.Color))
	a.hint(w("description"))
	ctx := ui.Current()
	result, _ := a.invoke("reading-memory:model:status")
	initial, _ := result.(map[string]any)
	status := ui.NewSignalFunc(initial, nil)
	run := func(action string, args ...any) {
		value, err := a.invoke("reading-memory:"+action, args...)
		if err != nil {
			a.notify(noticeError, w("actionFailed"))
			return
		}
		state, _ := value.(map[string]any)
		status.Set(state)
	}
	source := ui.NewSignal("modelscope")
	ui.Dynamic(func() {
		state := status.Get()
		m, ok := state["model"].(memory.ModelStatus)
		if !ok {
			a.hint(w("loadFailed"))
			return
		}
		semantic, _ := state["semantic"].(map[string]any)
		projection, _ := state["projection"].(map[string]any)
		coverage, _ := semantic["coverage"].(map[string]any)
		indexed, _ := coverage["indexedEntryCount"].(int64)
		if m.Status == "checking" || m.Status == "downloading" || semantic["state"] == "building" || semantic["state"] == "rebuilding" || projection["state"] == "building" || projection["state"] == "stale" {
			ui.OnCleanup(ctx.After(time.Second, func() { run("model:status") }))
		}
		a.group("", func() {
			a.settingRow("", w("model"), m.Directory, func() {
				ui.Text(w("lifecycle."+m.Status)).Style(s.FontSize(12), s.TextColor(t.Muted.Color))
				if m.Status == "checking" {
					return
				}
				if m.Status == "downloading" {
					ui.Button(w("cancelDownload")).Style(a.raised()).OnClick(func() { run("model:cancel") })
					return
				}
				if m.Status == "available" || m.DownloadedBytes > 0 || indexed > 0 {
					ui.Button(w("remove")).Style(a.raised()).OnClick(func() { a.dialog.Set("remove-model") })
				}
				if m.Status != "available" {
					ui.Button(w("download")).Style(a.primary(), s.Radius(20)).OnClick(func() { run("model:download", source.Peek()) })
				}
			})
			mb := func(bytes int64) string { return fmt.Sprintf("%.1f MB", float64(bytes)/1e6) }
			if m.DownloadedBytes > 0 && m.Status != "available" {
				a.hint(w("downloadProgress", "downloaded", mb(m.DownloadedBytes), "total", mb(m.DownloadSizeBytes)))
			} else {
				a.hint(mb(m.DownloadSizeBytes))
			}
			if m.Failure != nil {
				a.hint(w("failure." + *m.Failure))
			}
			if m.Status != "available" {
				a.settingRow("", w("downloadSource"), w("downloadSourceHint"), func() {
					a.choice(w("downloadSource"), 150, []string{"modelscope", "huggingface"}, source.Get, func(k string) string {
						if k == "huggingface" {
							return "Hugging Face"
						}
						return "ModelScope"
					}, func(k string) { source.Set(k) })
				})
			}
			for _, kind := range []string{"projection", "semantic"} {
				section, _ := state[kind].(map[string]any)
				coverage, _ := section["coverage"].(map[string]any)
				count, total := "projectedAssetCount", "eligibleAssetCount"
				if kind == "semantic" {
					count, total = "indexedEntryCount", "eligibleEntryCount"
				}
				a.settingRow("", w(kind), "", func() {
					ui.Text(w(kind+"Coverage", "count", coverage[count], "total", coverage[total])).Style(s.FontSize(12), s.TextColor(t.Muted.Color))
					value, _ := section["state"].(string)
					ui.Text(w(kind+"State."+value)).Style(s.FontSize(12), s.FontWeight(s.Semibold))
				})
			}
			ui.Row().Style(s.Justify(s.End), s.Gap(6)).Children(func() {
				if m.Status == "available" {
					action := "pause"
					if semantic["indexingPaused"] == true {
						action = "resume"
					}
					ui.Button(w(action)).Style(a.flat()).OnClick(func() { run("index:" + action) })
					ui.Button(w("rebuild")).Style(a.flat()).OnClick(func() { run("index:rebuild") })
				}
				a.iconButton("refresh", w("refresh"), func() { run("model:status") })
			})
		})
	})
}

func (a *App) providerForm() {
	w, p := a.modelLabel, a.provider
	heading := "newProvider"
	if p.ID != "" {
		heading = "editProvider"
	} else if a.cloneFrom != "" {
		heading = "cloneProviderTitle"
	}
	var initial *store.LlmProvider
	if p.ID != "" || a.cloneFrom != "" {
		initial = &p
	}
	selected := ui.NewSignal(initial)
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		a.hint(w("editorKicker"))
		ui.Spacer()
		a.iconButton("close", w("closeProviderEditor"), a.close).Style(a.raised(), s.Width(36), s.Height(36), s.Padding(0), s.Radius(18))
	})
	ui.Dynamic(func() {
		picked := selected.Get()
		a.title(w(heading))
		if picked == nil {
			a.hint(w("chooseProviderDescription"))
		} else {
			a.hint(w("connectionDescription"))
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(12), s.PaddingY(10), s.BorderWidth(1, 0, 1, 0), s.BorderColor(a.theme.Faint.Color)).Children(func() {
			ui.Button("1   " + w("chooseProviderStep")).Label(w("chooseProviderStep")).Style(a.flat()).Disabled(p.ID != "" || a.cloneFrom != "").OnClick(func() { selected.Set(nil) })
			ui.Box().Style(s.Height(1), s.Grow(1), s.Background(a.theme.Stroke.Color))
			ui.Text("2   " + w("connectionStep")).Style(s.FontSize(13))
		})
		if picked != nil {
			a.connection(*picked)
			return
		}
		search := ui.NewSignal("")
		a.input(search, w("searchProvider"), w("searchProvider"), nil)
		ui.ScrollView().Style(s.MinHeight(0), s.Gap(8), s.MaxHeight(380)).Children(func() {
			ui.Dynamic(func() {
				term := strings.ToLower(strings.TrimSpace(search.Get()))
				var matches []store.LlmProvider
				for _, preset := range a.resources.Providers {
					name := w("providerPresets." + preset.PresetID)
					if name != "" {
						preset.Name = name
					}
					if strings.Contains(strings.ToLower(preset.PresetID+" "+preset.Name+" "+preset.Type), term) {
						matches = append(matches, preset)
					}
				}
				if len(matches) == 0 {
					a.hint(w("noMatchedProvider"))
				}
				for row := 0; row < len(matches); row += 2 {
					ui.Row().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
						for _, preset := range matches[row:min(row+2, len(matches))] {
							ui.Button("").Label(preset.Name).Style(a.raised(), s.Width(0), s.Grow(1), s.Height(56), s.Justify(s.Start), s.Gap(14), s.Background(a.theme.Field.Color)).OnClick(func() { selected.Set(&preset) }).Children(func() {
								a.logo(preset)
								ui.Column().Style(s.Gap(3), s.MinWidth(0), s.Grow(1)).Children(func() {
									ui.Text(preset.Name).Style(s.FontWeight(s.Semibold))
									ui.Text(preset.Type+" · "+w("presetModelCount", "count", len(preset.ModelNames))).Style(s.FontSize(11), s.TextColor(a.theme.Muted.Color), s.MaxLines(1))
								})
								a.icon("reply", 14)
							})
						}
						if row+1 == len(matches) {
							ui.Spacer()
						}
					})
				}
			})
		})
	})
}
