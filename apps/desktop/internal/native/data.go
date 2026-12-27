package native

import (
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type backupReceipt struct {
	path string
	at   time.Time
}

var dataActions = map[string]struct{ channel, confirm, failure string }{
	"backup-database":       {"data:database-backup", "", "toast.backupFailedTitle"},
	"restore-database":      {"data:database-restore", "restoreDatabaseConfirm", "toast.restoreFailedTitle"},
	"full-backup":           {"data:full-backup", "", "fullBackupFailed"},
	"full-restore":          {"data:full-restore", "fullRestoreConfirm", "fullRestoreFailed"},
	"clear-log":             {"log:clear", "clearLogConfirm", "toast.clearLogFailedTitle"},
	"clear-browser-capture": {"article:clear-import-browser-session", "clearBrowserCaptureConfirm", "toast.clearBrowserCaptureFailedTitle"},
}

func (a *App) dataError(err error) string {
	if code, ok := strings.CutPrefix(err.Error(), "DATA_MANAGEMENT_"); ok {
		parts := strings.Split(strings.ToLower(code), "_")
		for i, part := range parts {
			if i > 0 && len(part) > 0 {
				parts[i] = strings.ToUpper(part[:1]) + part[1:]
			}
		}
		if reason := a.t("settings.data.errors." + strings.Join(parts, "")); reason != "" {
			return reason
		}
	}
	return a.t("settings.data.errorFallback")
}

func (a *App) runDataAction(command string) {
	if a.dataBusy.Peek() != "" {
		return
	}
	a.dataBusy.Set(command)
	if command == "full-backup" {
		a.backup.Set(backupReceipt{})
	}
	ctx, action := a.ctx, dataActions[command]
	go func() {
		output, err := a.invoke(action.channel)
		ctx.Post(func() {
			a.dataBusy.Set("")
			w := func(key string, args ...any) string { return a.t("settings.data."+key, args...) }
			if err != nil {
				a.notify(noticeError, w(action.failure), a.dataError(err))
				return
			}
			details, _ := output.(map[string]any)
			if details["canceled"] == true {
				switch command {
				case "backup-database":
					a.notify(noticeInfo, w("toast.backupCanceledTitle"), w("toast.backupCanceledDescription"))
				case "restore-database":
					a.notify(noticeInfo, w("toast.restoreCanceledTitle"), w("toast.restoreCanceledDescription"))
				}
				return
			}
			switch command {
			case "clear-log":
				a.notify(noticeSuccess, w("toast.logClearedTitle"), w("toast.logClearedDescription"))
				return
			case "clear-browser-capture":
				a.notify(noticeSuccess, w("toast.browserCaptureClearedTitle"), w("toast.browserCaptureClearedDescription"))
				return
			case "full-restore", "restore-database":
				a.current.Set(nil)
				a.refresh()
				title, detail := "toast.restoreDoneTitle", "toast.restoreDoneDescription"
				if command == "full-restore" {
					title, detail = "fullRestoreDone", "fullRestoreDoneDescription"
				}
				a.sound("sync.complete")
				a.notify(noticeSuccess, w(title), w(detail, "path", details["backupPath"]))
			case "full-backup", "backup-database":
				path, _ := details["filePath"].(string)
				title := "toast.backupDoneTitle"
				if command == "full-backup" {
					title = "fullBackupDone"
					a.backup.Set(backupReceipt{path, time.Now()})
				}
				a.sound("sync.complete")
				a.notify(noticeSuccess, w(title), w("toast.backupDoneDescription", "path", path))
			}
		})
	}()
}

func (a *App) storage(cfg store.ResolvedAppSettings) {
	t := a.theme
	w := func(key string, args ...any) string { return a.t("settings.data."+key, args...) }
	busy := func() bool { return a.dataBusy.Get() != "" }
	button := func(command, name, icon string) {
		style := a.raised()
		if command == "full-backup" || command == "backup-database" {
			style = a.primary()
		}
		label := w(name)
		ui.ButtonBase().Label(label).Style(style, s.Gap(8), s.PaddingX(16), s.Height(40), s.Radius(20), s.Cursor(s.CursorPointer), s.FontWeight(s.Medium), s.Disabled(s.Opacity(.55))).
			Disabled(busy).OnClick(func() { a.dataCommand(command) }).Children(func() {
			a.icon(icon, 15)
			ui.Text(func() string {
				if a.dataBusy.Get() == command && (command == "full-backup" || command == "full-restore") {
					return w(name + "Busy")
				}
				return label
			})
		})
	}
	backupGroup := func(full bool) {
		group, note := "databaseGroup", "backupNote"
		if full {
			group, note = "fullBackupGroup", "fullBackupNote"
		}
		a.group(w(group), func() {
			ui.Column().Style(s.PaddingY(10), s.Gap(14)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Padding(10, 12), s.Align(s.Start), s.Radius(10), s.TextColor(t.MutedForeground.Color), s.Background(t.WellBottom.Color)).Children(func() {
					a.icon("about", 16)
					ui.Text(w(note)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.LineHeight(17.0/12))
				})
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					if full {
						button("full-backup", "fullBackup", "export")
						button("full-restore", "fullRestore", "upload")
					} else {
						button("backup-database", "backupDatabase", "export")
						button("restore-database", "restoreDatabase", "upload")
					}
				})
				if full {
					a.backupReceipt()
				}
			})
		})
	}
	backupGroup(true)
	out, err := a.invoke("data:paths")
	paths, _ := out.(map[string]any)
	a.group(w("localGroup"), func() {
		if err != nil {
			a.hint(a.dataError(err))
			return
		}
		for _, item := range []struct{ key, icon string }{{"dataDir", "drive"}, {"logFile", "logFile"}, {"databaseFile", "database"}} {
			path, _ := paths[item.key].(string)
			label := w(item.key)
			ui.Row().Style(s.Gap(12), s.Height(67), s.Align(s.Center), s.TextColor(t.MutedForeground.Color)).Children(func() {
				a.icon(item.icon, 18)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Text(label).Style(s.TextColor(t.Foreground.Color), s.FontSize(13), s.LineHeight(20.0/13), s.FontWeight(s.Medium))
					ui.Text(path).Tooltip(path).Style(s.Font("JetBrains Mono"), s.FontSize(12), s.LineHeight(17.0/12), s.MaxLines(1))
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					a.iconButton("copy", w("copyPath", "label", label), func() {
						ui.Current().Clipboard().SetText(path)
						a.sound("action.copy_success")
						a.notify(noticeSuccess, a.t("common.copied"))
					}).Style(s.Width(40), s.Height(40))
					a.iconButton("folderOpen", w("openPath", "label", label), func() {
						if _, err := a.invoke("data:open-path", item.key); err != nil {
							a.notify(noticeError, a.dataError(err))
						}
					}).Style(s.Width(30), s.Height(30))
				})
			})
		}
	})
	a.group(w("retentionGroup"), func() {
		ui.Column().Style(s.Gap(14), s.PaddingY(10)).Children(func() {
			ui.Row().Label(w("retentionAria")).Style(s.Gap(2), s.Padding(3), s.Radius(10), s.Background(t.WellBottom.Color)).Children(func() {
				for _, days := range []int{90, 30, 15} {
					selected := cfg.LogRetentionDays == days
					ui.Button(w("retentionDays", "count", days)).Style(a.tab(func() bool { return selected }), s.Height(28), s.FontSize(12), s.Basis(0), s.Grow(1), s.Padding(0), s.FontWeight(s.Medium), s.Radius(8)).
						Disabled(busy).OnClick(func() {
						if !selected && a.setting("logRetentionDays", days) {
							a.sound("ui.segment_switch")
							a.notify(noticeSuccess, w("retentionSavedDays", "count", days))
						}
					})
				}
			})
			ui.Row().Children(func() { button("clear-log", "clearLog", "remove") })
		})
	})
	a.group(w("browserCaptureGroup"), func() {
		a.settingRow("", w("browserCaptureTitle"), w("browserCaptureDescription"), func() { button("clear-browser-capture", "clearBrowserCapture", "remove") })
	})
	backupGroup(false)
}

func (a *App) backupReceipt() {
	t := a.theme
	w := func(k string) string { return a.t("settings.data." + k) }
	ui.Dynamic(func() {
		receipt := a.backup.Get()
		if receipt.path == "" && a.dataBusy.Get() != "full-backup" {
			return
		}
		head, ink := "fullBackupBusy", t.Foreground.Color
		top, bottom, edge := t.Well.Color, t.WellBottom.Color, t.Stroke.Color
		if receipt.path != "" {
			head, ink = "fullBackupDone", t.Link.Color
			top, bottom, edge = t.Distill.Top.Color, t.Distill.Bottom.Color, t.Distill.Edge.Color
		}
		ui.Column().Role(ui.RoleStatus).Style(s.Radius(10), s.MarginTop(12), s.BorderWidth(1), s.BorderColor(edge), s.Padding(12, 14), s.Gap(6), s.FontSize(12), s.LineHeight(1.45), s.TextColor(t.MutedForeground.Color)).
			Draw(gradient(top, bottom, 10)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.MarginBottom(2)).Children(func() {
				ui.Text(w(head)).Style(s.FontSize(13), s.TextColor(ink), s.FontWeight(s.Semibold))
				ui.Spacer()
				if !receipt.at.IsZero() {
					format := "2006年1月2日 15:04"
					switch a.data.Peek().Settings.UILanguage {
					case "en":
						format = "Jan 2, 2006, 3:04 PM"
					case "ja":
						format = "2006/01/02 15:04"
					}
					ui.Text(receipt.at.Format(format)).Style(s.Font("JetBrains Mono"), s.FontSize(11))
				}
			})
			row := func(label, value string, mono bool) {
				ui.Row().Style(s.Gap(12)).Children(func() {
					ui.Text(w("fullBackupReceipt." + label)).Style(s.NoShrink(true))
					body := ui.Text(value).Style(s.Grow(1), s.MinWidth(0), s.TextColor(t.Foreground.Color))
					if mono {
						body.Style(s.Font("JetBrains Mono"))
					}
				})
			}
			row("scope", w("fullBackupReceipt.scopeValue"), false)
			if receipt.path != "" {
				row("folder", filepath.Base(receipt.path), true)
				row("path", receipt.path, true)
			}
		})
	})
}
