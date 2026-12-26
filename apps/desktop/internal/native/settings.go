package native

import (
	"encoding/json"
	"runtime"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (a *App) settings(data *store.DesktopStore) {
	t := a.theme
	layout := ui.Row().Style(s.Height(s.Fill), s.Align(s.Stretch))
	size := layout.Size()
	compact := ui.NewMemo(func() bool { return size.Get().Width <= 899 })
	layout.Children(func() {
		ui.Dynamic(func() {
			rail := compact.Get()
			nav := ui.Column().Style(s.NoShrink(true), s.Gap(2), s.BorderWidth(0, 1, 0, 0), s.BorderColor(t.Faint.Color))
			if rail {
				nav.Style(s.Width(56), s.PaddingY(6), s.MarginRight(12), s.Align(s.Center))
			} else {
				nav.Style(s.Width(200), s.Padding(12, 12, 12, 8), s.MarginRight(16))
			}
			if runtime.GOOS != "windows" {
				nav.Style(s.MarginTop(func() float32 {
					if a.collapsed.Get() {
						return 28
					}
					return 0
				}))
			}
			nav.Children(func() {
				for _, section := range []struct{ key, icon string }{{"general", "general"}, {"models", "modelKey"}, {"dataSources", "sources"}, {"shortcuts", "keyboard"}, {"data", "database"}, {"about", "about"}} {
					key := section.key
					if key == "general" {
						key = "collection"
					}
					name := a.t("settings.sections." + key)
					tab := a.tab(func() bool { return a.section.Get() == section.key })
					selectTab := func() { a.section.Set(section.key) }
					if rail {
						a.iconButton(section.icon, name, selectTab).Style(tab, s.Width(36), s.Height(36), s.Padding(0))
					} else {
						a.menuItem(section.icon, name, selectTab).Style(tab, s.Height(32), s.Justify(s.Start), s.Gap(8), s.FontSize(13))
					}
				}
			})
		})
		ui.Dynamic(func() {
			section := a.section.Get()
			key := section
			if key == "general" {
				key = "collection"
			}
			if a.settingsScroll[section] == nil {
				a.settingsScroll[section] = ui.NewScrollState()
			}
			scroll := a.settingsScroll[section]
			ui.Watch(scroll.MaxY, func(bottom, previous float32) {
				if bottom > previous && previous > 0 && scroll.Y() >= previous {
					scroll.ScrollTo(0, bottom)
				}
			})
			ui.ScrollView().TrackScroll(scroll).Style(s.Grow(1), s.MinWidth(0), s.Padding(24, 32, 0, 32), s.Align(s.Center)).Children(func() {
				maxWidth := float32(616)
				if section == "dataSources" {
					maxWidth = 476
				}
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(maxWidth), s.Gap(8), s.NoShrink(true)).Children(func() {
					if section == "dataSources" {
						a.weReadSettings()
						return
					}
					ui.Text(a.t("settings.sections."+key)).Style(s.Font(t.Serif), s.FontSize(28), s.Height(36), s.LineHeight(36.0/28), s.FontWeight(s.Semibold), s.TextColor(t.Foreground.Color))
					description := a.t("settings." + section + ".description")
					if section == "about" {
						description = a.t("about.description")
					}
					if description != "" {
						ui.Text(description).Style(s.FontSize(13), s.LineHeight(20.0/13), s.TextColor(t.MutedForeground.Color), s.MarginBottom(-4))
					}
					switch section {
					case "general":
						a.general(data.Settings)
					case "models":
						a.models(data)
					case "shortcuts":
						a.shortcuts(data.Settings)
					case "data":
						a.storage(data.Settings)
					case "about":
						a.about()
					}
				})
			})
		})
	})
}

func (a *App) group(label string, makeRows func()) {
	t := a.theme
	if label != "" {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(t.MutedForeground.Color), s.MarginTop(20), s.Height(24), s.LineHeight(2), s.MarginBottom(-2))
	}
	ui.Column().Style(s.Padding(6, 16), s.BorderWidth(1), s.BorderColor(t.Stroke.Color), s.Radius(12), s.NoShrink(true),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: t.Shadow.Alpha(.06)}, s.BoxShadow{Y: 8, Blur: 16, Spread: -6, Color: t.Shadow.Alpha(.12)})).
		Draw(gradient(t.Card.Top.Color, t.Card.Bottom.Color, 12)).Children(makeRows)
}

func (a *App) settingRow(icon, label, help string, control func()) ui.Element {
	t := a.theme
	return ui.Row().Style(s.Align(s.Center), s.Gap(12), s.PaddingY(13)).Children(func() {
		if icon != "" {
			ui.Box().Style(s.NoShrink(true), s.TextColor(t.MutedForeground.Color)).Children(func() { a.icon(icon, 20) })
		}
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(7), s.Align(s.Center)).Children(func() {
			ui.Text(label).Style(s.MinWidth(0), s.LineHeight(20.0/13), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(t.Foreground.Color))
			if help != "" {
				ui.Box().Focusable().Label(help).Tooltip(help).Style(s.NoShrink(true), s.Width(20), s.Height(20), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.TextColor(t.MutedForeground.Color),
					s.Hover(s.TextColor(t.Foreground.Color), s.Background(t.Well.Color)), s.Focused(s.BorderWidth(1), s.BorderColor(t.Muted.Color))).Children(func() { a.icon("help", 13) })
			}
		})
		control()
	})
}

func (a *App) settingSwitch(value *ui.Signal[bool], label string) ui.Element {
	t := a.theme
	return ui.SwitchBase(value).Label(label).Style(s.Width(36), s.Height(20), s.NoShrink(true), s.Radius(10), s.Cursor(s.CursorPointer),
		s.Background(t.WellBottom.Color), s.BorderColor(t.Faint.Color), s.BorderWidth(1), s.Disabled(s.Opacity(.55)), s.Checked(s.Background(t.Contrast.Color)),
		s.Focused(s.BorderColor(t.Muted.Color))).Draw(func(p *ui.Painter, b ui.Rect) {
		if value.Peek() {
			p.FillGradient(b, ui.LinearGradient{From: t.InkTop.Color, To: t.Contrast.Color, Angle: 180}, 10)
		}
	}).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Top(1), s.Left(func() float32 {
			if value.Get() {
				return 17
			}
			return 1
		}), s.Width(16), s.Height(16), s.Radius(8), s.Background(t.Panel.Color),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: t.Shadow.Alpha(.14)}, s.BoxShadow{Spread: .5, Color: t.Stroke.Color}))
	})
}

func (a *App) toggle(icon, label, help string, on bool, set func(bool) bool) {
	a.settingRow(icon, label, help, func() {
		value := ui.NewSignal(on)
		a.settingSwitch(value, label)
		ui.Watch(value.Get, func(next, _ bool) {
			if next != on {
				settings := a.data.Peek().Settings
				if !set(next) {
					value.Set(on)
				} else if next {
					a.resources.PlaySound("ui.toggle_on", settings)
				} else {
					a.resources.PlaySound("ui.toggle_off", settings)
				}
			}
		})
	})
}

func (a *App) tabs(keys []string, current func() string, name func(string) string, choose func(string)) {
	ui.Row().Style(s.Align(s.Center), s.Padding(3), s.Gap(2), s.Radius(10), s.NoShrink(true), s.Background(a.theme.WellBottom.Color)).Children(func() {
		for _, item := range keys {
			ui.Button(name(item)).Style(a.tab(func() bool { return current() == item }), s.Height(28), s.Padding(0, 12), s.FontSize(12), s.FontWeight(s.Medium), s.Radius(8)).OnClick(func() {
				if current() != item {
					a.sound("ui.segment_switch")
					choose(item)
				}
			})
		}
	})
}

func (a *App) translationPreview(style, source, translation string) {
	t := a.theme
	ui.Column().Group().Style(s.Padding(12, 14), s.Gap(8), s.MarginTop(-1), s.MarginBottom(13), s.Background(t.WellBottom.Color), s.Radius(8), s.Font(t.Serif), s.Align(s.Start)).Children(func() {
		ui.Text(source).Style(s.FontSize(14), s.LineHeight(22.0/14))
		el := ui.Text(translation).Style(s.TextColor(t.Muted.Color), s.FontSize(13), s.LineHeight(22.0/13), s.MaxWidth(s.Fill), s.Padding(3, 8), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Radius(8))
		switch style {
		case "blur":
			el.Style(s.Blur(2.5), s.Opacity(.76), s.GroupHover(s.Blur(0), s.Opacity(1)))
		case "blockquote":
			el.Style(s.BorderWidth(0, 0, 0, 3), s.BorderColor(t.Primary.Alpha(.62)), s.Padding(4, 9, 4, 8), s.Radius(0))
		case "weakened":
			el.Style(s.TextColor(t.Muted.Alpha(.74)))
		case "border":
			el.Style(s.BorderColor(t.Primary.Alpha(.38)))
		default:
			el.Style(s.DottedUnderline(true), s.UnderlineOffset(5), s.DecorationColor(t.Primary.Alpha(.72)))
		}
	})
}

func (a *App) general(cfg store.ResolvedAppSettings) {
	w := func(key string) string { return a.t("settings.general." + key) }
	labels := map[string]string{"zh-CN": "Zh", "en": "En", "ja": "Ja"}
	keys := []string{"zh-CN", "en", "ja"}
	a.group(w("languageGroup"), func() {
		a.settingRow("globe", w("languageTitle"), w("languageDescription"), func() {
			a.tabs(keys, func() string { return cfg.UILanguage }, func(key string) string { return w("language" + labels[key]) }, func(next string) { a.setting("uiLanguage", next) })
		})
		a.toggle("capture", w("saveImagesTitle"), w("saveImagesDescription"), cfg.SaveArticleImages, func(v bool) bool { return a.setting("saveArticleImages", v) })
		a.toggle("telemetry", w("telemetryTitle"), w("telemetryDescription"), cfg.TelemetryEnabled, func(v bool) bool { return a.setting("telemetryEnabled", v) })
	})
	a.group(w("translationGroup"), func() {
		a.settingRow("translate", w("translationTargetTitle"), w("translationTargetDescription"), func() {
			a.choice(w("translationTargetTitle"), 168, keys, func() string { return cfg.BilingualTranslationTargetLanguage }, func(k string) string { return w("translationLanguage" + labels[k]) }, func(v string) { a.setting("bilingualTranslationTargetLanguage", v) }).Style(s.Height(36))
		})
		a.settingRow("", w("translationStyleTitle"), w("translationStyleDescription"), func() {
			a.choice(w("translationStyleTitle"), 168, []string{"dashedLine", "blur", "blockquote", "weakened", "border"}, func() string { return cfg.BilingualTranslationStyle }, func(k string) string {
				if k == "" {
					k = "dashedLine"
				}
				return w("translationStyle" + strings.ToUpper(k[:1]) + k[1:])
			}, func(v string) { a.setting("bilingualTranslationStyle", v) }).Style(s.Height(36))
		}).Style(s.Align(s.Start))
		a.translationPreview(cfg.BilingualTranslationStyle, w("translationStylePreviewSource"), w("translationStylePreviewTranslation"))
		a.toggle("", w("translationAiContextTitle"), w("translationAiContextDescription"), cfg.BilingualTranslationAiContextAware, func(v bool) bool { return a.setting("bilingualTranslationAiContextAware", v) })
	})
	a.group(w("soundGroup"), func() {
		a.toggle("volume", w("soundEffectsTitle"), w("soundEffectsDescription"), cfg.SoundEffectsEnabled, func(v bool) bool {
			saved := a.setting("soundEffectsEnabled", v)
			if saved && v {
				a.sound("settings.sound_preview")
			}
			return saved
		})
		a.settingRow("", w("soundVolumeTitle"), w("soundVolumeDescription"), func() {
			a.volumeControl(cfg, w("soundVolumeTitle"))
		})
	})
	a.lockSettings(cfg)
}

func (a *App) shortcuts(cfg store.ResolvedAppSettings) {
	w := func(k string) string { return a.t("settings.shortcuts." + k) }
	a.group(w("messageGroup"), func() {
		a.settingRow("keyboard", w("messageAria"), w("messageHint"), func() {
			a.tabs([]string{"enter", "mod-enter"}, func() string { return cfg.MessageSendShortcut }, func(key string) string {
				if key == "enter" {
					return w("enterTitle")
				}
				return w("modEnterTitle")
			}, func(key string) { a.setting("messageSendShortcut", key) })
		})
	})
	keys := cfg.SelectionActionShortcuts
	a.group(w("selectionGroup"), func() {
		for _, entry := range []struct{ key, value string }{{"copy", keys.Copy}, {"annotate", keys.Annotate}, {"ask", keys.Ask}, {"readerChat", keys.ReaderChat}} {
			a.settingRow("keyboard", w(entry.key+"Label"), w(entry.key+"Description"), func() {
				capture := ui.NewSignal(false)
				button := ui.Button(func() string {
					if capture.Get() {
						return w("recording")
					}
					if entry.value == "" {
						return w("disabled")
					}
					return entry.value
				}).Label(w(entry.key+"Label")).Style(a.raised(), s.MinWidth(72))
				button.OnClick(func() { button.Focus(); capture.Set(true) }).OnFocusLeave(func() { capture.Set(false) }).OnKey(func(event ui.KeyEvent) bool {
					if !capture.Peek() {
						return false
					}
					if event.Key == ui.KeyEscape {
						capture.Set(false)
						return true
					}
					code := (ui.KeyShortcut{Key: event.Key, Mods: event.Mods}).Accelerator()
					if code == "" {
						return false
					}
					code = strings.ReplaceAll(code, "Super+", "Meta+")
					if ui.Cmd == ui.Super {
						code = strings.ReplaceAll(code, "Meta+", "Mod+")
					} else {
						code = strings.ReplaceAll(code, "Ctrl+", "Mod+")
					}
					if event.Key == ui.KeyBackspace || event.Key == ui.KeyDelete {
						code = ""
					}
					if slices.Contains([]string{"Mod+A", "Mod+Alt+N", "Mod+C", "Mod+F", "Mod+H", "Mod+K", "Mod+L", "Mod+M", "Mod+N", "Mod+Q", "Mod+Shift+N", "Mod+Shift+Z", "Mod+V", "Mod+W", "Mod+X", "Mod+Z"}, code) {
						a.notice.Set(a.t("settings.shortcuts.reservedShortcut", "shortcut", code))
						return true
					}
					if code != "" && entry.key != "readerChat" && code != entry.value && slices.Contains([]string{keys.Copy, keys.Annotate, keys.Ask}, code) {
						a.notice.Set(a.t("settings.shortcuts.conflict", "shortcut", code, "action", w("otherAction")))
						return true
					}
					a.setting("selectionActionShortcuts", map[string]string{entry.key: code})
					return true
				})
			})
		}
		ui.Button(w("reset")).Style(a.flat(), s.AlignSelf(s.End)).OnClick(func() { a.setting("selectionActionShortcuts", store.DefaultSettings().SelectionActionShortcuts) })
	})
}

func (a *App) dataCommand(command string) {
	switch command {
	case "restore-database", "full-restore":
		a.dialog.Set(command)
	case "backup-database", "full-backup":
		a.runBackup(command)
	case "sync-weread":
		if a.weReadSyncing.Peek() {
			return
		}
		a.weReadSyncing.Set(true)
		ctx := a.ctx
		go func() {
			out, err := a.invoke("weread:sync")
			ctx.Post(func() {
				a.weReadSyncing.Set(false)
				if err != nil {
					a.notice.Set(a.t("library.weReadSyncFailed"))
					return
				}
				state, _ := out.(store.WeReadState)
				bookmarks, reviews := 0, 0
				for _, book := range state.Books {
					bookmarks += book.BookmarkCount
					reviews += book.ReviewCount
				}
				a.notice.Set(a.t("library.weReadSyncSuccess") + "\n" + a.t("library.weReadSyncSuccessDescription", "books", len(state.Books), "bookmarks", bookmarks, "reviews", reviews))
				a.sound("sync.complete")
			})
		}()
	case "check-updates":
		ctx := a.ctx
		go func() {
			result, err := a.invoke("updates:check")
			var state struct{ Status string }
			raw, _ := json.Marshal(result)
			_ = json.Unmarshal(raw, &state)
			ctx.Post(func() {
				key := state.Status
				if err != nil {
					key = "error"
				} else if key == "not-available" {
					key = "notAvailable"
				}
				a.notice.Set(a.t("about.updateState." + key))
			})
		}()
	}
}

func (a *App) runBackup(command string) {
	op := map[string]string{"backup-database": "database-backup", "restore-database": "database-restore", "full-restore": "full-restore", "full-backup": "full-backup"}[command]
	result, err := a.invoke("data:" + op)
	if err != nil {
		a.notice.Set(a.t("settings.data.errorFallback"))
		return
	}
	details, _ := result.(map[string]any)
	if details["canceled"] == true {
		return
	}
	if path, restored := details["backupPath"]; restored {
		a.current.Set(nil)
		a.refresh()
		a.notice.Set(a.t("settings.data.restoreDone", "path", path))
	} else {
		a.notice.Set(a.t("settings.data.backupDone", "path", details["filePath"]))
		a.sound("sync.complete")
	}
}

func (a *App) storage(cfg store.ResolvedAppSettings) {
	w := func(key string) string { return a.t("settings.data." + key) }
	out, _ := a.invoke("data:paths")
	paths, _ := out.(map[string]any)
	a.group(w("localGroup"), func() {
		for _, key := range []string{"dataDir", "databaseFile", "logFile"} {
			path, _ := paths[key].(string)
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.PaddingY(8)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() { ui.Text(w(key)); a.hint(path) })
				a.iconButton("copy", w("copyPath"), func() { ui.Current().Clipboard().SetText(path); a.notice.Set(a.t("common.copied")) })
				a.iconButton("external", w("openPath"), func() { _, _ = a.invoke("data:open-path", key) })
			})
		}
	})
	a.group(w("retentionGroup"), func() {
		a.settingRow("time", w("retentionAria"), "", func() {
			a.choice(w("retentionAria"), 140, []string{"7", "30", "60", "90", "180", "365"}, func() string { return strconv.Itoa(cfg.LogRetentionDays) }, func(v string) string { return a.t("settings.data.retentionDays", "count", v, "days", v) }, func(v string) { n, _ := strconv.Atoi(v); a.setting("logRetentionDays", n) })
		})
	})
	for _, group := range []struct{ label, note, backup, restore, save, load string }{{"databaseGroup", "backupNote", "backupDatabase", "restoreDatabase", "backup-database", "restore-database"}, {"fullBackupGroup", "fullBackupNote", "fullBackup", "fullRestore", "full-backup", "full-restore"}} {
		a.group(w(group.label), func() {
			a.hint(w(group.note))
			ui.Row().Style(s.Gap(8), s.PaddingY(8)).Children(func() {
				ui.Button(w(group.backup)).Style(a.raised()).OnClick(func() { a.dataCommand(group.save) })
				ui.Button(w(group.restore)).Style(a.raised()).OnClick(func() { a.dataCommand(group.load) })
			})
		})
	}
}

func (a *App) about() {
	info, _ := a.invoke("app:info")
	data, _ := info.(map[string]any)
	version, _ := data["desktopVersion"].(string)
	a.group(a.t("about.versionGroup"), func() {
		a.settingRow("about", "Yomitomo  "+version, "", func() {
			ui.Button(a.t("about.updateAction.check")).Style(a.raised()).OnClick(func() { a.Command("check-updates") })
		})
	})
	a.group(a.t("about.resourcesGroup"), func() {
		for _, link := range []struct{ key, url string }{{"github", "https://github.com/xingkaixin/yomitomo"}, {"feedback", "https://github.com/xingkaixin/yomitomo/issues"}} {
			a.menuItem("external", a.t("about."+link.key+".title"), func() { _, _ = a.invoke("url:open", link.url) })
		}
	})
}
