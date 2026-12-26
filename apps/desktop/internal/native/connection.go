package native

import (
	"context"
	"net/url"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/llm"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type providerInput struct {
	store.LlmProvider
	CloneFrom string `json:"cloneApiKeyFromProviderId,omitempty"`
	RemoveKey bool   `json:"removeApiKey"`
}

func (a *App) connection(p store.LlmProvider) {
	w, t := a.modelLabel, a.theme
	name, endpoint, model, effort := ui.NewSignal(p.Name), ui.NewSignal(p.BaseURL), ui.NewSignal(p.ModelName), ui.NewSignal(p.ReasoningEffort)
	key, reveal, remove := ui.NewSignal(""), ui.NewSignal(false), ui.NewSignal(false)
	names := ui.NewSignalFunc(slices.Clone(p.ModelNames), slices.Equal[[]string])
	busy, info := ui.NewSignal(""), ui.NewSignal(w("connectionIdle"))
	var initial llm.ChatGptAccountState
	chatGPT := p.PresetID == "chatgpt"
	if chatGPT {
		result, _ := a.invoke("provider:chatgpt-auth-status")
		initial, _ = result.(llm.ChatGptAccountState)
	}
	account := ui.NewSignal(initial)
	type thinking struct {
		levels   []string
		fallback string
	}
	choices := ui.NewMemo(func() *thinking {
		req := p
		req.ModelName = model.Get()
		result, _ := a.invoke("provider:thinking-levels", req)
		fields, _ := result.(map[string]any)
		levels, _ := fields["supportedEfforts"].([]string)
		fallback, _ := fields["defaultEffort"].(string)
		return &thinking{levels, fallback}
	})
	ui.Watch(choices.Get, func(next, _ *thinking) {
		if !slices.Contains(next.levels, effort.Peek()) {
			effort.Set(next.fallback)
		}
	})
	makeInput := func() providerInput {
		v := p
		v.Name, v.BaseURL, v.ModelName = strings.TrimSpace(name.Peek()), strings.TrimSpace(endpoint.Peek()), strings.TrimSpace(model.Peek())
		v.APIKey = strings.TrimSpace(key.Peek())
		v.ReasoningEffort = effort.Peek()
		v.ModelNames = names.Peek()
		if slices.Contains(v.ModelNames, v.ModelName) {
			v.ModelInputMode = "list"
		} else {
			v.ModelInputMode = "custom"
		}
		return providerInput{LlmProvider: v, CloneFrom: a.cloneFrom, RemoveKey: remove.Peek() && v.APIKey == ""}
	}
	invalid := func() bool {
		u, err := url.Parse(strings.TrimSpace(endpoint.Get()))
		return busy.Get() != "" || strings.TrimSpace(name.Get()) == "" || strings.TrimSpace(model.Get()) == "" || err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || chatGPT && account.Get().Status != "connected"
	}
	save := func() {
		if invalid() {
			return
		}
		if a.save("provider:save", makeInput()) {
			a.close()
		} else {
			info.Set(w("saveFailed"))
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	window := ui.Current()
	perform := func(action, label string) {
		if busy.Peek() != "" {
			return
		}
		in := makeInput()
		busy.Set(action)
		info.Set(w(label))
		go func() {
			result, err := a.opts.Invoke(ctx, "provider:"+action, in)
			window.Post(func() {
				if ctx.Err() != nil {
					return
				}
				busy.Set("")
				if err != nil {
					fault := map[string]string{"test": "testFailed", "list-models": "fetchModelsFailed", "chatgpt-sign-in": "chatGptSignInFailed", "chatgpt-disconnect": "chatGptDisconnectFailed"}
					info.Set(w(fault[action]))
					return
				}
				switch action {
				case "test":
					response, _ := result.(map[string]any)
					if response["ok"] == true {
						info.Set(w("testSuccess"))
					} else if response["message"] == "PROVIDER_API_KEY_REQUIRED" {
						info.Set(w("providerApiKeyRequired"))
					} else {
						info.Set(w("testFailed"))
					}
				case "list-models":
					list, _ := result.([]llm.ModelInfo)
					if len(list) == 0 {
						info.Set(w("noModelsFetched"))
						return
					}
					all := slices.Clone(names.Peek())
					for _, item := range list {
						if item.ID != "" && !slices.Contains(all, item.ID) {
							all = append(all, item.ID)
						}
					}
					names.Set(all)
					info.Set(w("fetchedModels", "count", len(list)))
				case "chatgpt-sign-in", "chatgpt-disconnect":
					state, _ := result.(llm.ChatGptAccountState)
					account.Set(state)
					info.Set(w("connectionIdle"))
				}
			})
		}()
	}
	caption := func(label string) { ui.Text(strings.ToUpper(label)).Style(s.FontSize(12), s.FontWeight(s.Semibold)) }
	ui.ScrollView().Style(s.MinHeight(0), s.MaxHeight(414)).Children(func() {
		ui.Column().Style(s.Gap(10), s.NoShrink(true), s.PaddingY(8)).Children(func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.MarginBottom(8)).Children(func() {
				a.logo(p)
				ui.Column().Style(s.MinWidth(0)).Children(func() {
					ui.Text(name.Get).Style(s.Font(t.Serif), s.FontWeight(s.Bold), s.FontSize(19), s.MaxLines(1))
					ui.Text(func() string {
						if u, err := url.Parse(endpoint.Get()); err == nil {
							return u.Host
						}
						return ""
					}).Style(s.FontSize(12), s.TextColor(t.Muted.Color), s.MaxLines(1))
				})
			})
			caption(w("providerName"))
			a.input(name, w("providerName"), "", nil).Style(s.Height(44))
			ui.Row().Style(s.Align(s.Start), s.Gap(16)).Children(func() {
				ui.Column().Style(s.Gap(9), s.Width(0), s.Grow(1)).Children(func() {
					caption("Base URL")
					a.input(endpoint, "Base URL", "", nil).Style(s.Height(44)).Disabled(chatGPT)
				})
				ui.Column().Style(s.Gap(9), s.Width(0), s.Grow(1)).Children(func() {
					caption(w("model"))
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						a.input(model, w("model"), w("customModelName"), nil).Style(s.Height(44), s.MinWidth(0), s.Grow(1))
						open := ui.NewSignal(false)
						b := a.iconButton("down", w("chooseModel"), func() { open.Set(!open.Peek()) }).Style(a.raised(), s.Width(36), s.Height(40), s.Padding(0))
						ui.Popover(b, open, func(panel ui.Element) {
							panel.Style(a.panel(), s.Width(306), s.Gap(6))
							search := ui.NewSignal("")
							a.input(search, w("searchModel"), w("searchModel"), nil)
							ui.ScrollView().Style(s.MaxHeight(205)).Children(func() {
								ui.Dynamic(func() {
									q := strings.ToLower(search.Get())
									for _, id := range names.Get() {
										if strings.Contains(strings.ToLower(id), q) {
											a.menuItem("", id, func() { model.Set(id); open.Set(false) }).Style(s.NoShrink(true))
										}
									}
								})
							})
							a.menuItem("refresh", w("fetchModel"), func() { open.Set(false); perform("list-models", "fetchingModel") })
						}, ui.Placement{Align: s.End})
					})
				})
			})
			ui.Dynamic(func() {
				levels := choices.Get().levels
				if len(levels) == 0 {
					return
				}
				caption(w("thinking"))
				a.choice(w("thinking"), 230, levels, effort.Get, func(id string) string { return w("thinkingEfforts." + id) }, func(id string) { effort.Set(id) })
			})
			if chatGPT {
				ui.Dynamic(func() {
					state := account.Get()
					if state.Status == "connected" {
						a.settingRow("profile", state.Email, w("chatGptSharedAccountHint"), func() {
							ui.Button(w("chatGptDisconnect")).Style(a.raised()).OnClick(func() { perform("chatgpt-disconnect", "saving") })
						})
					} else {
						a.hint(w("chatGptSignInHint"))
						if busy.Get() == "chatgpt-sign-in" {
							ui.Button(w("cancel")).Style(a.raised()).OnClick(func() { _, _ = a.invoke("provider:chatgpt-cancel-sign-in") })
						} else {
							ui.Button(w("chatGptSignIn")).Style(a.raised()).OnClick(func() { perform("chatgpt-sign-in", "chatGptWaitingBrowser") })
						}
					}
				})
			} else {
				caption("API Key")
				placeholder := ""
				if p.HasAPIKey {
					placeholder = w("apiKeyStoredPlaceholder")
				}
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					a.input(key, "API Key", placeholder, nil).Password(func() bool { return !reveal.Get() }).Style(s.Grow(1), s.MinWidth(0), s.Height(44)).Disabled(remove.Get)
					ui.Button(func() string {
						if reveal.Get() {
							return w("hideApiKey")
						}
						return w("showApiKey")
					}).Style(a.flat()).Disabled(remove.Get).OnClick(func() { reveal.Set(!reveal.Peek()) })
				})
				if p.HasAPIKey {
					ui.Checkbox(remove, w("removeStoredKey"))
					ui.Watch(remove.Get, func(on, _ bool) {
						if on {
							key.Set("")
						}
					})
				}
			}
		})
	})
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Faint.Color), s.PaddingTop(14)).Children(func() {
		ui.Text(info.Get).Style(s.FontSize(12), s.TextColor(t.Muted.Color), s.MinWidth(0), s.Grow(1), s.MaxLines(2))
		ui.Button(w("test")).Style(a.raised()).Disabled(invalid).OnClick(func() { perform("test", "testing") })
		ui.Button(w("cancel")).Style(a.raised()).OnClick(a.close)
		ui.Button(w("save")).Style(a.primary()).Disabled(invalid).OnClick(save)
	})
}
