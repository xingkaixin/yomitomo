package native

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (a *App) weReadSettings() {
	t := a.theme
	w := func(key string) string { return a.t("settings.weread." + key) }
	a.title(w("trailPage"))
	a.hint(w("description"))
	out, err := a.invoke("weread:get-settings")
	if err != nil {
		a.hint(a.t("common.saveFailed"))
		return
	}
	state := ui.NewSignal(out.(store.WeReadSettings))
	save := func(patch map[string]any) bool {
		out, err := a.invoke("weread:save-settings", patch)
		if err != nil {
			a.notify(noticeError, w("saveFailed"))
			return false
		}
		state.Set(out.(store.WeReadState).Settings)
		return true
	}
	key, feedback := ui.NewSignal(""), ui.NewSignal("")
	reveal, testing := ui.NewSignal(false), ui.NewSignal(false)
	confirm := ui.NewSignal("")
	hasKey := func() bool { return strings.TrimSpace(key.Get()) != "" }
	saveKey := func() {
		if !hasKey() {
			return
		}
		if save(map[string]any{"apiKey": key.Peek()}) {
			reveal.Set(false)
			key.Set("")
			feedback.Set(w("saved"))
		}
	}
	test := func() {
		value := key.Peek()
		testing.Set(true)
		feedback.Set("")
		go func() {
			res, err := a.invoke("weread:test", value)
			a.ctx.Post(func() {
				testing.Set(false)
				result, _ := res.(map[string]any)
				if err == nil && result["ok"] == true {
					feedback.Set(w("testSuccess"))
				} else {
					feedback.Set(w("testFailedFallback"))
				}
			})
		}()
	}
	a.group(w("credentialGroup"), func() {
		ui.Row().Style(s.MarginTop(5), s.MarginBottom(4), s.FontSize(12), s.Align(s.Center)).Children(func() {
			ui.Text(w("apiKeyLabel"))
			ui.Spacer()
			ui.Show(func() bool { return state.Get().Configured }, func() { ui.Text(w("savedToKeychain")).Style(s.TextColor(t.Muted.Color)) })
		})
		ui.Row().Style(a.field(), s.Background(t.Desk.Color), s.Align(s.Center), s.Height(44), s.Padding(0, 6, 0, 12)).Children(func() {
			field := ui.TextInputBase(key).Password(func() bool { return !reveal.Get() }).Autofill(ui.AutofillNone).OnSubmit(saveKey)
			field.Placeholder(func() string {
				if state.Get().Configured {
					return w("configuredPlaceholder")
				}
				return w("emptyPlaceholder")
			})
			field.Label(w("apiKeyLabel")).Style(s.Grow(1), s.MinWidth(0), s.Height(42)).Disabled(testing)
			ui.Dynamic(func() {
				if reveal.Get() {
					a.iconButton("hideTranslation", w("hideApiKey"), func() { reveal.Set(false) })
					return
				}
				a.iconButton("showTranslation", w("showApiKey"), func() {
					if key.Peek() == "" && state.Peek().Configured {
						out, err := a.invoke("weread:read-api-key")
						if err != nil {
							feedback.Set(w("readStoredApiKeyFailed"))
							return
						}
						if out == "" {
							feedback.Set(w("noStoredApiKey"))
							return
						}
						key.Set(out.(string))
					}
					reveal.Set(true)
				})
			})
		})
		ui.Row().Style(s.MarginTop(20), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Button("").Label(w("save")).Style(a.primary(), s.Radius(19)).Disabled(func() bool { return testing.Get() || !hasKey() }).OnClick(saveKey).Children(func() { a.icon("file", 15); ui.Text(w("save")) })
			testLabel := func() string {
				if testing.Get() {
					return w("testing")
				}
				return w("test")
			}
			ui.Button("").Label(testLabel).Style(a.raised(), s.Radius(19)).Disabled(func() bool { return testing.Get() || (!hasKey() && !state.Get().Configured) }).OnClick(test).Children(func() { a.icon("refresh", 15); ui.Text(testLabel) })
			ui.Show(func() bool { return state.Get().Configured }, func() {
				ui.Button(w("remove")).Style(a.flat(), s.TextColor(t.Danger.Color)).Disabled(testing).OnClick(func() { confirm.Set("remove") })
			})
			a.menuItem("external", w("help"), func() {
				lang := map[string]string{"en": "en/", "ja": "ja/"}[a.data.Peek().Settings.UILanguage]
				_, _ = a.invoke("url:open", "https://yomitomo.app/"+lang+"docs/weread-api-key/?utm_source=desktop-app")
			}).Style(s.PaddingX(0), s.TextColor(t.Link.Color), s.FontSize(13))
		})
		ui.Text(feedback.Get).Style(s.MinHeight(22), s.MarginTop(8), s.FontSize(13), s.TextColor(t.Muted.Color))
	})
	method := ui.NewSignal(state.Peek().OpenMethod)
	a.group(w("openMethodGroup"), func() {
		ui.RadioGroup(func() {
			for _, id := range []string{"deeplink", "web", "in-app"} {
				label := id
				if id == "in-app" {
					label = "inApp"
				}
				ui.RadioBase(method, id).Label(w(label+"Label")).Style(s.Height(46), s.Gap(10), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(t.Ink.Color), s.Cursor(s.CursorPointer)).Tooltip(w(label + "Description")).Children(func() {
					ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.BorderColor(t.Stroke.Color), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Show(func() bool { return method.Get() == id }, func() {
							ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.BorderWidth(5), s.BorderColor(t.Ink.Color))
						})
					})
					ui.Text(w(label + "Label"))
					ui.Box().Style(s.TextColor(t.Muted.Color)).Children(func() { a.icon("about", 13) })
				})
			}
		}).Style(s.Gap(0), s.Align(s.Stretch)).Label(w("openMethodAria"))
	})
	signedIn := ui.NewSignal(false)
	ui.Watch(method.Get, func(next, _ string) {
		if prev := state.Peek().OpenMethod; prev != next && !save(map[string]any{"openMethod": next}) {
			method.Set(prev)
			return
		}
		if next != "in-app" {
			a.closeParkedWeRead()
		}
		if next == "in-app" {
			out, _ := a.invoke("weread:get-web-login")
			signedIn.Set(out == true)
		}
	})
	ui.Show(func() bool { return method.Get() == "in-app" }, func() {
		a.group(w("webLoginGroup"), func() {
			ui.Dynamic(func() {
				label := "webLoginSignedOut"
				if signedIn.Get() {
					label = "webLoginSignedIn"
				}
				a.settingRow("local", w(label), w(label+"Description"), func() {
					if signedIn.Peek() {
						ui.Button(w("webLogout")).Style(a.raised()).OnClick(func() { confirm.Set("webLogout") })
					}
				})
			})
		})
	})
	a.group(w("syncModeGroup"), func() {
		a.settingRow("", w("syncModeGroup"), w("autoSyncDescription"), func() {
			a.tabs([]string{"manual", "auto"}, func() string { return state.Get().SyncMode }, func(id string) string { return w(id + "SyncLabel") }, func(id string) { save(map[string]any{"syncMode": id}) })
		})
	})
	ui.Text(a.t("settings.dataSourcesPanel.comingSoon")).Style(s.FontSize(13), s.MarginTop(44), s.TextColor(t.Muted.Color), s.AlignSelf(s.Center))
	ui.DialogFor(confirm, func(action string, panel ui.Element) {
		panel.Style(a.panel(), s.Width(436), s.Gap(14), s.Padding(22))
		a.title(w(action + "ConfirmTitle"))
		a.hint(w(action + "ConfirmDescription"))
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Button(a.t("common.cancel")).Style(a.flat()).OnClick(func() { confirm.Set("") })
			ui.Button(w(action + "Confirm")).Style(a.primary()).OnClick(func() {
				if action == "remove" {
					if !save(map[string]any{"removeApiKey": true}) {
						return
					}
					reveal.Set(false)
					key.Set("")
					feedback.Set("")
				} else {
					a.closeParkedWeRead()
					if _, err := a.invoke("weread:clear-web-login"); err != nil {
						a.notify(noticeError, w("saveFailed"))
						return
					}
					signedIn.Set(false)
				}
				confirm.Set("")
			})
		})
	})
}
