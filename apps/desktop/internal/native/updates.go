package native

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
)

type updateProgress struct {
	Percent        float64 `json:"percent"`
	Transferred    float64 `json:"transferred"`
	Total          float64 `json:"total"`
	BytesPerSecond float64 `json:"bytesPerSecond"`
}

type updateState struct {
	Status           string          `json:"status"`
	CurrentVersion   string          `json:"currentVersion"`
	AvailableVersion string          `json:"availableVersion"`
	CheckedAt        string          `json:"checkedAt"`
	ReleaseDate      string          `json:"releaseDate"`
	Trigger          string          `json:"trigger"`
	Simulation       string          `json:"simulation"`
	Message          string          `json:"message"`
	Progress         *updateProgress `json:"progress"`
}

type releaseHighlight struct {
	Type        string `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type releaseNote struct {
	Version    string             `json:"version"`
	Highlights []releaseHighlight `json:"highlights"`
}

type updateDialogModel struct {
	scene      string
	version    string
	highlights []releaseHighlight
	loading    bool
}

func decodeUpdateState(raw any) updateState {
	var st updateState
	data, err := json.Marshal(raw)
	if err != nil {
		return st
	}
	_ = json.Unmarshal(data, &st)
	return st
}

func decodeReleaseNote(raw any) *releaseNote {
	if raw == nil {
		return nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var note releaseNote
	if json.Unmarshal(data, &note) != nil || note.Version == "" {
		return nil
	}
	return &note
}

func parseVersionParts(raw string) []int {
	core := strings.TrimSpace(raw)
	core, _, _ = strings.Cut(core, "-")
	core, _, _ = strings.Cut(core, "+")
	if core == "" {
		return nil
	}
	segments := strings.Split(core, ".")
	parts := make([]int, 0, len(segments))
	for _, seg := range segments {
		n, err := strconv.Atoi(seg)
		if err != nil {
			return nil
		}
		parts = append(parts, n)
	}
	return parts
}

func compareVersions(a, b string) int {
	left, right := parseVersionParts(a), parseVersionParts(b)
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	n := max(len(left), len(right))
	for i := range n {
		var da, db int
		if i < len(left) {
			da = left[i]
		}
		if i < len(right) {
			db = right[i]
		}
		if da != db {
			if da < db {
				return -1
			}
			return 1
		}
	}
	return 0
}

func shouldShowAfterUpdate(lastSeen, current string) bool {
	if strings.TrimSpace(lastSeen) == "" {
		return false
	}
	return compareVersions(lastSeen, current) < 0
}

func selectReleaseHighlights(note *releaseNote, scene string) []releaseHighlight {
	if note == nil {
		return nil
	}
	if scene != "before-update" {
		return note.Highlights
	}
	out := make([]releaseHighlight, 0, min(4, len(note.Highlights)))
	for _, hl := range note.Highlights {
		if hl.Type == "fixed" {
			continue
		}
		out = append(out, hl)
		if len(out) == 4 {
			break
		}
	}
	return out
}

func normalizedPercent(p *updateProgress) int {
	if p == nil || math.IsNaN(p.Percent) || math.IsInf(p.Percent, 0) {
		return 0
	}
	return int(math.Round(min(100, max(0, p.Percent))))
}

func formatBytes(bytes float64) string {
	units := []string{"B", "KB", "MB", "GB"}
	if bytes <= 0 || math.IsNaN(bytes) || math.IsInf(bytes, 0) {
		return "0 B"
	}
	idx := min(int(math.Floor(math.Log(max(bytes, 1))/math.Log(1024))), len(units)-1)
	value := bytes / math.Pow(1024, float64(idx))
	if value >= 10 || idx == 0 {
		return fmt.Sprintf("%.0f %s", value, units[idx])
	}
	return fmt.Sprintf("%.1f %s", value, units[idx])
}

func isUpdateCardStatus(status string) bool {
	switch status {
	case "available", "downloading", "download-error", "downloaded":
		return true
	default:
		return false
	}
}

func (a *App) applyUpdateState(next updateState) {
	a.updateState.Set(next)
	if next.AvailableVersion == "" {
		return
	}
	key := next.CheckedAt
	if key == "" {
		key = next.AvailableVersion
	}
	if next.Status == "available" && next.Trigger == "manual" && a.handledManualUpdate != key {
		a.handledManualUpdate = key
		a.openBeforeUpdateDialog(next.AvailableVersion)
		return
	}
	if next.Status == "downloaded" && a.handledDownloadedUpdate != key {
		a.handledDownloadedUpdate = key
		current := a.updateDialog.Peek()
		if current == nil || current.scene != "before-update" || current.version != next.AvailableVersion {
			a.openBeforeUpdateDialog(next.AvailableVersion)
		}
	}
}

func (a *App) openBeforeUpdateDialog(version string) {
	if version == "" {
		return
	}
	a.updateDialog.Set(&updateDialogModel{scene: "before-update", version: version, loading: true})
	a.dialog.Set("update-release")
	ctx, lang := a.ctx, a.data.Peek().Settings.UILanguage
	go func() {
		raw, _ := a.invoke("release-notes:get", map[string]any{"version": version, "source": "remote", "language": lang})
		note := decodeReleaseNote(raw)
		highlights := selectReleaseHighlights(note, "before-update")
		ctx.Post(func() {
			cur := a.updateDialog.Peek()
			if cur == nil || cur.scene != "before-update" || cur.version != version {
				return
			}
			a.updateDialog.Set(&updateDialogModel{scene: "before-update", version: version, highlights: highlights})
		})
	}()
}

func (a *App) checkAfterUpdate() {
	if a.afterUpdateChecked {
		return
	}
	a.afterUpdateChecked = true
	info, _ := a.invoke("app:info")
	data, _ := info.(map[string]any)
	version, _ := data["desktopVersion"].(string)
	if version == "" {
		return
	}
	cfg := a.data.Peek().Settings
	lastSeen := ""
	if cfg.LastSeenVersion != nil {
		lastSeen = *cfg.LastSeenVersion
	}
	if !a.opts.ReadOnly && lastSeen != version {
		_, _ = a.invoke("settings:save", map[string]any{"lastSeenVersion": version})
	}
	if !shouldShowAfterUpdate(lastSeen, version) {
		return
	}
	ctx, lang := a.ctx, cfg.UILanguage
	go func() {
		raw, _ := a.invoke("release-notes:get", map[string]any{"version": version, "source": "local", "language": lang})
		note := decodeReleaseNote(raw)
		highlights := selectReleaseHighlights(note, "after-update")
		ctx.Post(func() {
			a.updateDialog.Set(&updateDialogModel{scene: "after-update", version: version, highlights: highlights})
			a.dialog.Set("update-release")
		})
	}()
}

func (a *App) triggerUpdateAction(method string) {
	ctx := a.ctx
	go func() {
		result, err := a.invoke("updates:"+method, nil)
		next := decodeUpdateState(result)
		ctx.Post(func() {
			if err != nil {
				a.notify(noticeError, a.t("about.updateState.error"))
				return
			}
			if method == "download" && next.Status == "downloading" && a.updateState.Peek().Status == "downloaded" {
				return
			}
			a.applyUpdateState(next)
			if method == "check" {
				switch next.Status {
				case "not-available":
					a.notify(noticeSuccess, a.t("about.updateToast.notAvailableTitle"), a.t("about.updateToast.notAvailableDescription"))
				case "error":
					a.notify(noticeError, a.updateStateCopy(next))
				case "unsupported":
					a.notify(noticeInfo, a.updateStateCopy(next))
				}
			}
		})
	}()
}

func (a *App) updateStateCopy(st updateState) string {
	switch st.Status {
	case "":
		return a.t("about.updateState.idle")
	case "checking":
		return a.t("about.updateState.checking")
	case "available":
		return a.t("about.updateState.available", "version", "v"+st.AvailableVersion)
	case "not-available":
		return a.t("about.updateState.notAvailable")
	case "downloading":
		return a.t("about.updateState.downloading", "percent", normalizedPercent(st.Progress))
	case "download-error":
		return a.t("about.updateState.downloadError")
	case "downloaded":
		return a.t("about.updateState.downloaded")
	case "error":
		if msg := a.updateErrorMessage(st.Message); msg != "" {
			return msg
		}
		return a.t("about.updateState.error")
	case "unsupported":
		if msg := a.updateErrorMessage(st.Message); msg != "" {
			return msg
		}
		return a.t("about.updateState.unsupported")
	default:
		return a.t("about.updateState.idle")
	}
}

func (a *App) updateErrorMessage(code string) string {
	if code == "" {
		return ""
	}
	rest, ok := strings.CutPrefix(code, "UPDATE_")
	if !ok {
		return code
	}
	parts := strings.Split(strings.ToLower(rest), "_")
	for i := 1; i < len(parts); i++ {
		if len(parts[i]) > 0 {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	if msg := a.t("about.updateState.errors." + strings.Join(parts, "")); msg != "" {
		return msg
	}
	return ""
}

func (a *App) updateActionSpec(st updateState) (label, method, icon string, disabled bool) {
	switch st.Status {
	case "available":
		return a.t("about.updateAction.download"), "download", "download", false
	case "download-error":
		return a.t("about.updateAction.retryDownload"), "download", "download", false
	case "downloaded":
		return a.t("about.updateAction.install"), "install", "refresh", false
	case "downloading":
		return fmt.Sprintf("%d%%", normalizedPercent(st.Progress)), "check", "refresh", true
	case "checking":
		return a.t("about.updateAction.check"), "check", "refresh", true
	case "unsupported":
		return a.t("about.updateAction.check"), "check", "refresh", true
	default:
		return a.t("about.updateAction.check"), "check", "refresh", false
	}
}

func (a *App) updateCard() {
	t := a.theme
	ui.Dynamic(func() {
		st := a.updateState.Get()
		if !isUpdateCardStatus(st.Status) || st.AvailableVersion == "" {
			return
		}
		icon, labelKey, accent := "party", "nav.updateAvailable", t.Link.Color
		switch st.Status {
		case "downloading":
			icon, labelKey = "download", "nav.updateDownloading"
		case "downloaded":
			icon, labelKey, accent = "tick", "nav.updateReady", t.Success.Color
		case "download-error":
			icon, labelKey, accent = "warning", "nav.updateFailed", t.Danger.Color
		}
		pct := normalizedPercent(st.Progress)
		label := a.t(labelKey) + " · Yomitomo " + st.AvailableVersion
		ui.ButtonBase().Label(label).Style(a.raised(), s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(4), s.Padding(8, 10), s.Margin(4, 4, 4, 4), s.Radius(10), s.Cursor(s.CursorPointer)).
			OnClick(func() { a.openBeforeUpdateDialog(st.AvailableVersion) }).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.TextColor(accent), s.FontSize(12), s.FontWeight(s.Medium)).Children(func() {
				a.icon(icon, 13)
				ui.Text(a.t(labelKey)).Style(s.MaxLines(1))
				if st.Status == "downloading" {
					ui.Spacer()
					ui.Text(fmt.Sprintf("%d%%", pct)).Style(s.Font("JetBrains Mono"), s.FontSize(11))
				}
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(4), s.TextColor(t.Foreground.Color), s.FontSize(12)).Children(func() {
				ui.Text("Yomitomo "+st.AvailableVersion).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.FontWeight(s.Medium))
				ui.Box().Style(s.TextColor(t.Muted.Color)).Children(func() { a.icon("reply", 13) })
			})
			if st.Status == "downloading" {
				ui.Box().Style(s.Height(3), s.Radius(2), s.Background(t.Faint.Color), s.Overflow(s.Clip)).Children(func() {
					ui.Box().Style(s.Height(s.Fill), s.Width(s.Percent(float32(pct))), s.Background(t.Link.Color))
				})
			}
		})
	})
}

func (a *App) downloadDetails(p *updateProgress) string {
	if p == nil || p.Total <= 0 {
		return a.t("updateDialog.preparingDownload")
	}
	transferred := min(p.Total, max(0, p.Transferred))
	if p.BytesPerSecond > 0 {
		return a.t("updateDialog.progressDetails", "transferred", formatBytes(transferred), "total", formatBytes(p.Total), "speed", formatBytes(p.BytesPerSecond))
	}
	return a.t("updateDialog.progressDetailsWaitingSpeed", "transferred", formatBytes(transferred), "total", formatBytes(p.Total))
}

func (a *App) updateReleaseDialog(panel ui.Element) {
	t := a.theme
	panel.Style(s.Width(480), s.Padding(0), s.Gap(0), s.Radius(16), s.Overflow(s.Clip))
	ui.Dynamic(func() {
		model := a.updateDialog.Get()
		if model == nil {
			return
		}
		st := a.updateState.Get()
		isAfter := model.scene == "after-update"
		downloadStatus := "idle"
		if !isAfter {
			switch st.Status {
			case "downloading", "downloaded":
				downloadStatus = st.Status
			case "download-error":
				downloadStatus = "error"
			}
		}
		isDownloaded := !isAfter && downloadStatus == "downloaded"
		hasHighlights := len(model.highlights) > 0

		badge := a.t("updateDialog.beforeBadge")
		if isAfter {
			badge = a.t("updateDialog.afterBadge")
		} else if isDownloaded {
			badge = a.t("updateDialog.readyBadge")
		}

		lead := a.t("updateDialog.beforeLead")
		switch {
		case isDownloaded:
			lead = a.t("updateDialog.readyLead")
		case isAfter && hasHighlights:
			lead = a.t("updateDialog.afterLeadWithHighlights")
		case isAfter:
			lead = a.t("updateDialog.afterLead")
		case hasHighlights:
			lead = a.t("updateDialog.beforeLeadWithHighlights")
		}

		cfg := a.data.Peek().Settings
		dark := cfg.ThemeID == "dark" || (cfg.ThemeID == "system" && ui.Current().Theme().Dark)
		coverName := "updater-cover-lighter.webp"
		if dark {
			coverName = "updater-cover-darker.webp"
		}
		cover := a.resources.MediaImage(coverName)

		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 24, 20, 24), s.Gap(6), s.Overflow(s.Clip), s.Background(t.Well.Color), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.Stroke.Color)).Children(func() {
			if cover != nil {
				ui.Image(cover).Fit(ui.Cover).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Opacity(.9))
			}
			ui.Text(badge).Style(s.AlignSelf(s.Start), s.Padding(3, 9), s.Radius(99), s.Background(t.Card.Top.Alpha(.88)), s.TextColor(t.Link.Color), s.FontSize(11), s.FontWeight(s.Semibold))
			ui.Text("v"+model.version).Style(s.Font(t.Serif), s.FontSize(28), s.FontWeight(s.Semibold), s.TextColor(t.Foreground.Color), s.LineHeight(1.15))
			ui.Text(a.t("updateDialog.tagline")).Style(s.FontSize(13), s.TextColor(t.MutedForeground.Color))
		})

		ui.Column().Style(s.Padding(18, 24, 16, 24), s.Gap(12)).Children(func() {
			ui.Text(lead).Style(s.FontSize(13), s.LineHeight(1.55), s.TextColor(t.MutedForeground.Color))
			if hasHighlights {
				ui.ScrollView().Style(s.MaxHeight(280)).Children(func() {
					ui.Column().Style(s.Gap(12), s.NoShrink(true)).Children(func() {
						for _, hl := range model.highlights {
							iconName, tint := "sparkles", t.Link.Color
							switch hl.Type {
							case "changed":
								iconName, tint = "refresh", t.Accent.Color
							case "deprecated":
								iconName, tint = "circleOff", t.Warning.Color
							case "fixed":
								iconName, tint = "wrench", t.Success.Color
							}
							ui.Row().Style(s.Gap(10), s.Align(s.Start)).Children(func() {
								ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(4), s.Padding(3, 8), s.Radius(99), s.Background(tint.Alpha(.12)), s.TextColor(tint), s.FontSize(11), s.FontWeight(s.Medium)).Children(func() {
									a.icon(iconName, 12)
									ui.Text(a.t("updateDialog.type." + hl.Type))
								})
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
									ui.Text(hl.Title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(t.Foreground.Color), s.LineHeight(1.4))
									if hl.Description != "" {
										ui.Text(hl.Description).Style(s.FontSize(12), s.TextColor(t.MutedForeground.Color), s.LineHeight(1.5))
									}
								})
							})
						}
					})
				})
			} else if model.loading {
				ui.Text(a.t("about.loading")).Style(s.FontSize(12), s.TextColor(t.MutedForeground.Color))
			}
		})

		ui.Row().Style(s.Padding(12, 24, 20, 24), s.Gap(10), s.Align(s.Center), s.Justify(s.End), s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Faint.Color)).Children(func() {
			if isAfter {
				ui.Button("").Label(a.t("updateDialog.start")).Style(a.primary(), s.Height(38), s.PaddingX(18), s.Gap(6)).OnClick(func() {
					a.updateDialog.Set(nil)
					a.close()
				}).Children(func() {
					a.icon("edit", 15)
					ui.Text(a.t("updateDialog.start"))
				})
				return
			}
			secondaryKey := "updateDialog.later"
			if downloadStatus == "downloading" {
				secondaryKey = "updateDialog.backgroundDownload"
			} else if downloadStatus == "downloaded" {
				secondaryKey = "updateDialog.restartLater"
			}
			ui.Button(a.t(secondaryKey)).Style(a.flat(), s.Height(38), s.PaddingX(14)).OnClick(func() {
				a.updateDialog.Set(nil)
				a.close()
			})
			switch downloadStatus {
			case "downloaded":
				ui.Button("").Label(a.t("updateDialog.install")).Style(a.primary(), s.Height(38), s.PaddingX(16), s.Gap(6)).OnClick(func() {
					if st.Simulation == "development" && !a.opts.ReadOnly {
						_, _ = a.invoke("settings:save", map[string]any{"lastSeenVersion": "0.0.0"})
					}
					a.triggerUpdateAction("install")
				}).Children(func() {
					a.icon("refresh", 15)
					ui.Text(a.t("updateDialog.install"))
				})
			case "downloading":
				pct := normalizedPercent(st.Progress)
				details := a.downloadDetails(st.Progress)
				ui.Column().Style(s.MinWidth(210), s.Gap(4)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.FontSize(12)).Children(func() {
						ui.Text(a.t("updateDialog.downloading", "percent", pct)).Style(s.FontWeight(s.Medium), s.TextColor(t.Foreground.Color))
						ui.Text(details).Style(s.FontSize(11), s.TextColor(t.MutedForeground.Color))
					})
					ui.Box().Style(s.Height(6), s.Radius(3), s.Background(t.Faint.Color), s.Overflow(s.Clip)).Children(func() {
						ui.Box().Style(s.Height(s.Fill), s.Width(s.Percent(float32(pct))), s.Background(t.Link.Color))
					})
				})
			case "error":
				ui.Button("").Label(a.t("updateDialog.retryDownload")).Style(a.primary(), s.Height(38), s.PaddingX(16), s.Gap(6)).OnClick(func() {
					a.triggerUpdateAction("download")
				}).Children(func() {
					a.icon("refresh", 15)
					ui.Text(a.t("updateDialog.retryDownload"))
				})
			default:
				ui.Button("").Label(a.t("updateDialog.updateNow")).Style(a.primary(), s.Height(38), s.PaddingX(16), s.Gap(6)).OnClick(func() {
					a.triggerUpdateAction("download")
				}).Children(func() {
					a.icon("updateArrow", 15)
					ui.Text(a.t("updateDialog.updateNow"))
				})
			}
		})
	})
}

func (a *App) licensesDialog(panel ui.Element) {
	t := a.theme
	packages := a.resources.Licenses
	panel.Style(s.Width(640), s.MaxHeight(s.Percent(86)), s.Padding(22), s.Gap(14))
	query := ui.NewSignal("")
	expanded := ui.NewSignal("")

	a.importHeader(a.t("about.licenses.close"), func() string { return a.t("about.licenses.title") }, func() string {
		return a.t("about.licenses.dialogDescription", "count", len(packages))
	}, nil)

	a.input(query, a.t("about.licenses.searchLabel"), a.t("about.licenses.searchPlaceholder"), nil).Focus()

	ui.ScrollView().Style(s.Grow(1), s.MinHeight(240), s.MaxHeight(460)).Children(func() {
		ui.Dynamic(func() {
			needle := strings.ToLower(strings.TrimSpace(query.Get()))
			ui.Column().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
				if needle == "" || strings.Contains("yomitomo mit", needle) {
					ui.Row().Style(s.Padding(10, 12), s.Radius(10), s.BorderWidth(1), s.BorderColor(t.Stroke.Color), s.Background(t.Well.Color), s.Align(s.Center), s.Gap(8)).Children(func() {
						a.icon("pkg", 15)
						ui.Text("Yomitomo").Style(s.FontWeight(s.Semibold), s.FontSize(13))
						ui.Text(a.t("about.licenses.source")).Style(s.FontSize(12), s.TextColor(t.MutedForeground.Color))
						ui.Spacer()
						ui.Text("MIT").Style(s.Font("JetBrains Mono"), s.FontSize(12), s.TextColor(t.MutedForeground.Color))
					})
				}
				for _, pkg := range packages {
					if needle != "" && !strings.Contains(strings.ToLower(pkg.Name+" "+pkg.Versions+" "+pkg.License), needle) {
						continue
					}
					a.licenseRow(pkg, expanded)
				}
			})
		})
	})
}

func (a *App) licenseRow(pkg reader.LicensePackage, expanded *ui.Signal[string]) {
	t := a.theme
	key := pkg.Name + "::" + pkg.Versions + "::" + pkg.License
	open := func() bool { return expanded.Get() == key }
	ui.Column().Style(s.Radius(10), s.BorderWidth(1), s.BorderColor(t.Stroke.Color), s.Background(t.Card.Top.Color), s.NoShrink(true)).Children(func() {
		ui.ButtonBase().Label(pkg.Name+" "+pkg.Versions+" "+pkg.License).Style(s.Width(s.Fill), s.Padding(9, 12), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(t.Well.Color))).
			OnClick(func() {
				if expanded.Peek() == key {
					expanded.Set("")
				} else {
					expanded.Set(key)
				}
			}).Children(func() {
			ui.Dynamic(func() {
				if open() {
					a.icon("down", 14)
				} else {
					a.icon("reply", 14)
				}
			})
			ui.Text(pkg.Name).Style(s.FontWeight(s.Medium), s.FontSize(13), s.MaxLines(1))
			ui.Text(pkg.Versions).Style(s.Font("JetBrains Mono"), s.FontSize(12), s.TextColor(t.MutedForeground.Color), s.MaxLines(1))
			ui.Spacer()
			ui.Text(pkg.License).Style(s.Font("JetBrains Mono"), s.FontSize(11), s.TextColor(t.MutedForeground.Color))
		})
		ui.Show(open, func() {
			ui.Column().Style(s.Padding(8, 14, 12, 34), s.Gap(6), s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Faint.Color), s.FontSize(12)).Children(func() {
				detail := func(label, value string) {
					ui.Row().Style(s.Gap(10)).Children(func() {
						ui.Text(label).Style(s.TextColor(t.MutedForeground.Color), s.Width(64), s.NoShrink(true))
						ui.Text(value).Style(s.Grow(1), s.MinWidth(0), s.TextColor(t.Foreground.Color))
					})
				}
				detail(a.t("about.licenses.package"), pkg.Name)
				detail(a.t("about.licenses.version"), pkg.Versions)
				detail(a.t("about.licenses.license"), pkg.License)
				if pkg.Homepage != "" {
					ui.Button("").Label("Homepage").Style(a.raised(), s.AlignSelf(s.Start), s.Height(30), s.PaddingX(10), s.Gap(6), s.MarginTop(4), s.FontSize(12)).
						OnClick(func() { _, _ = a.invoke("url:open", pkg.Homepage) }).Children(func() {
						ui.Text("Homepage")
						a.icon("external", 13)
					})
				}
			})
		})
	})
}

func localizedResourceURLs(lang string) (homepage, docs, releaseNotes string) {
	prefix := ""
	switch lang {
	case "en":
		prefix = "/en"
	case "ja":
		prefix = "/ja"
	}
	base := "https://yomitomo.app" + prefix
	return base + "/?utm_source=desktop-app",
		base + "/docs/?utm_source=desktop-app",
		base + "/changelogs/?utm_source=desktop-app"
}
