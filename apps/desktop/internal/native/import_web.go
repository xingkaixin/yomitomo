package native

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type webImportState struct {
	status, address, title, id, failure string
}

func (v webImportState) busy() bool {
	return v.status == "parsing" || v.status == "interactiveCapturing"
}

func webImportFailure(err error) string {
	switch err.Error() {
	case "ARTICLE_IMPORT_INVALID_URL":
		return "invalidUrl"
	case "ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL":
		return "unsupportedProtocol"
	case "ARTICLE_IMPORT_UNSUPPORTED_CONTENT_TYPE":
		return "unsupportedContentType"
	case "ARTICLE_IMPORT_RESPONSE_TOO_LARGE":
		return "responseTooLarge"
	case "ARTICLE_IMPORT_TIMEOUT":
		return "timeout"
	case "ARTICLE_IMPORT_CHALLENGE_BLOCKED":
		return "challengeBlocked"
	case "ARTICLE_IMPORT_RENDER_EMPTY":
		return "renderEmpty"
	default:
		return "requestFailed"
	}
}

func (a *App) webImport(panel ui.Element) func() bool {
	ctx, t := ui.Current(), a.theme
	w := func(key string) string { return a.t("library.import.article." + key) }
	input, state := ui.NewSignal(""), ui.NewSignal(webImportState{})
	busy := func() bool { return state.Get().busy() }
	var cancel context.CancelFunc
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
		if state.Peek().status == "imported" {
			ctx.Post(a.refresh)
		}
	})
	run := func(address string, interactive bool) {
		if state.Peek().busy() {
			return
		}
		address = strings.TrimSpace(address)
		u, err := url.Parse(address)
		if err != nil || u.Scheme == "" {
			state.Set(webImportState{failure: "invalidUrl"})
			return
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			state.Set(webImportState{failure: "unsupportedProtocol"})
			return
		}
		if u.Hostname() == "" {
			state.Set(webImportState{failure: "invalidUrl"})
			return
		}
		status := "parsing"
		if interactive {
			status = "interactiveCapturing"
		}
		state.Set(webImportState{status: status, address: address})
		job, stop := context.WithCancel(context.Background())
		cancel = stop
		go func() {
			result, err := a.opts.Invoke(job, "article:import-url", map[string]any{"url": address, "requestId": store.RandomID("import"), "interactive": interactive})
			ctx.Post(func() {
				if job.Err() != nil {
					return
				}
				stop()
				if err != nil {
					state.Set(webImportState{failure: webImportFailure(err), address: address})
					return
				}
				out, _ := result.(map[string]any)
				status, _ := out["status"].(string)
				article, _ := out["article"].(*store.ArticleRecord)
				if article == nil {
					state.Set(webImportState{status: "canceled"})
					return
				}
				state.Set(webImportState{status: status, address: address, id: article.ID, title: article.Title})
				if status == "imported" {
					a.importSound(1)
				}
			})
		}()
	}
	submit := func() {
		if v := state.Peek(); v.title != "" {
			run(v.address, false)
		} else {
			run(input.Peek(), false)
		}
	}
	message := func(header bool) string {
		v := state.Get()
		if v.failure != "" {
			if header {
				return w("errorTitle")
			}
			return w(v.failure)
		}
		if !header && v.status == "interactiveCapturing" {
			return w("interactiveHint")
		}
		if v.status != "" {
			return w(v.status)
		}
		if header {
			return w("idleHeader")
		}
		return w("idleFooter")
	}
	surface := func(top, bottom s.Color, radius, shade float32) func(*ui.Painter, ui.Rect) {
		return func(p *ui.Painter, b ui.Rect) {
			inner := ui.Rect{X: b.X + 1, Y: b.Y + 1, W: b.W - 2, H: b.H - 2}
			if v := state.Peek(); v.failure != "" {
				p.Fill(inner, t.DangerSurface.Color, radius)
			} else if v.status == "duplicate" {
				p.Fill(inner, t.BrandSurface.Color, radius)
			} else {
				p.FillGradient(inner, ui.LinearGradient{From: top, To: bottom, Angle: 180}, radius)
				if shade > 0 {
					p.InsetShadow(inner, radius, 0, 1, 2, 0, t.Shadow.Alpha(shade))
				}
			}
		}
	}
	border := func() s.Color {
		v := state.Get()
		if v.failure != "" {
			return t.DangerLine.Color
		}
		if v.status == "duplicate" {
			return t.SelectedBorder.Color
		}
		return t.Stroke.Color
	}
	panel.Style(s.Width(560), s.Gap(16), s.Radius(16), s.BorderColor(border)).Draw(surface(t.Card.Top.Color, t.Card.Bottom.Color, 15, 0))
	ui.Row().Style(s.Align(s.Start), s.Gap(14)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			ui.Text(w("title")).Style(s.Font(t.Serif), s.FontSize(22), s.FontWeight(s.Regular), s.FixedLineHeight(25.52))
			ui.Text(func() string { return message(true) }).Style(s.FontSize(13), s.FixedLineHeight(18.85), s.TextColor(t.MutedForeground.Color), s.FontWeight(s.Medium))
		})
		a.iconButton("close", w("close"), a.close).Style(s.Height(32)).Disabled(busy)
	})
	box := ui.Column().Style(s.Padding(20), s.Align(s.Center), s.Radius(12), s.BorderWidth(1), s.BorderColor(border), s.Gap(12)).
		Draw(surface(t.Well.Color, t.WellBottom.Color, 11, .12))
	box.Children(func() {
		ui.Column().Style(s.Width(460), s.MaxWidth(s.Percent(100)), s.Gap(8)).Children(func() {
			ui.Text(w("urlLabel")).Style(s.FontSize(12), s.FixedLineHeight(14.4), s.FontWeight(s.Medium), s.TextColor(t.MutedForeground.Color))
			ui.Row().Style(s.Height(46), s.Align(s.Center)).Draw(func(p *ui.Painter, b ui.Rect) {
				inner := ui.Rect{X: b.X + 1, Y: b.Y + 1, W: b.W - 2, H: b.H - 2}
				p.FillGradient(inner, ui.LinearGradient{From: t.Field.Color, To: t.FieldBottom.Color, Angle: 180}, 11)
				p.InsetShadow(inner, 11, 0, 1, 2, 0, t.Shadow.Alpha(.08))
			}).Children(func() {
				field := a.input(input, w("urlLabel"), w("placeholder"), submit)
				field.Style(s.Width(s.Fill), s.Height(s.Fill), s.FontSize(13), s.FontWeight(s.Medium), s.PaddingLeft(40), s.Radius(12), s.Background(s.Transparent), s.Focused(s.BorderColor(t.Stroke.Color)))
				field.Disabled(func() bool { return busy() || state.Get().status == "imported" })
				field.OnChange(func() { state.Set(webImportState{}) })
				ui.Watch(func() string {
					v := state.Get()
					if v.title == "" {
						return ""
					}
					if field.Focused() && v.status != "imported" {
						return v.address
					}
					return v.title
				}, func(display, _ string) {
					if display != "" {
						input.Set(display)
					}
				})
				ui.Watch(state.Get, func(v, _ webImportState) {
					if v.status == "imported" {
						ui.OnCleanup(ctx.After(900*time.Millisecond, a.close))
					}
				})
				field.Focus()
				ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(15), s.Top(18), s.TextColor(t.MutedForeground.Color)).Children(func() {
					ui.Dynamic(func() {
						if state.Get().status == "imported" {
							a.icon("tick", 16)
						} else {
							a.icon("web", 16)
						}
					})
				})
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Dynamic(func() {
				if !busy() {
					ui.Button("").Label(w("parse")).Style(a.primary(), s.Radius(20), s.Height(40), s.MinWidth(124), s.FontWeight(s.Medium), s.PaddingX(16), s.Gap(8), s.Shadow(s.BoxShadow{Y: 2, Blur: 4, Color: t.Shadow.Alpha(.16)}, s.BoxShadow{Y: 5, Blur: 12, Spread: -4, Color: t.Shadow.Alpha(.26)})).
						OnClick(submit).Disabled(func() bool { return state.Get().status == "imported" }).
						Draw(gradient(t.InkTop.Color, t.Contrast.Color, 20)).
						Children(func() { a.icon("web", 16); ui.Text(w("parse")) })
					return
				}
				ui.Button(w("parsingButton")).Style(a.primary(), s.Height(40), s.MinWidth(124), s.Radius(20)).Disabled(true)
				ready := ui.NewSignal(false)
				ui.OnCleanup(ctx.After(650*time.Millisecond, func() { ready.Set(true) }))
				ui.Show(ready, func() {
					ui.Button(w("cancel")).Style(a.raised(), s.Height(40), s.MinWidth(118)).OnClick(func() { cancel(); state.Set(webImportState{status: "canceled"}) })
				})
			})
		})
		ui.Dynamic(func() {
			v := state.Get()
			if v.status != "" || v.failure != "" {
				a.importProgress(w("progress"), v)
			}
			if v.failure != "" {
				ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.Center), s.MarginTop(2)).Children(func() {
					action := func(icon, key string, fn func()) {
						ui.Button("").Label(w(key)).Style(a.raised(), s.FontWeight(s.Medium), s.FontSize(12), s.Radius(20), s.Height(40), s.PaddingX(12), s.Gap(8)).OnClick(fn).Children(func() { a.icon(icon, 14); ui.Text(w(key)) })
					}
					if v.address != "" && v.failure != "invalidUrl" && v.failure != "unsupportedProtocol" {
						action("refresh", "retry", func() { run(v.address, false) })
						if mygo.WebViewAvailable() {
							action("web", "openInBrowser", func() { run(v.address, true) })
						}
					}
					action("text", "pasteText", func() { a.files = nil; a.textSource = v.address; a.dialog.Set("import-text") })
				})
			}
			if v.status == "duplicate" {
				ui.Row().Style(s.Width(440), s.MaxWidth(s.Percent(100)), s.Gap(10), s.Align(s.Start), s.Radius(12), s.Padding(11, 12), s.BorderWidth(1), s.BorderColor(t.SelectedBorder.Color), s.TextColor(t.Warning.Color)).Children(func() {
					a.icon("warning", 16)
					ui.Column().Style(s.FontSize(12), s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Text(w("duplicateTitle")).Style(s.FontWeight(s.Semibold), s.FixedLineHeight(15), s.TextColor(t.Ink.Color))
						ui.Text(w("duplicateDescription")).Style(s.TextColor(t.MutedForeground.Color), s.FontWeight(s.Medium), s.FixedLineHeight(16.2))
					})
				})
			}
		})
	})
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(func() string { return message(false) }).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FixedLineHeight(17.4), s.FontWeight(s.Medium), s.TextColor(t.MutedForeground.Color))
		ui.Show(func() bool { return state.Get().status == "duplicate" }, func() {
			ui.Button("").Label(w("openDuplicate")).Style(a.raised(), s.NoShrink(true), s.Height(32), s.FontSize(12), s.FontWeight(s.Medium), s.Gap(6)).OnClick(func() { id := state.Peek().id; a.close(); a.open(id, "") }).Children(func() { a.icon("external", 14); ui.Text(w("openDuplicate")) })
		})
	})
	return busy
}

func (a *App) importProgress(label string, v webImportState) {
	ctx, t := ui.Current(), a.theme
	initial, fill := 0.0, t.Contrast.Color
	switch {
	case v.busy():
		initial = .08
	case v.status == "duplicate":
		initial, fill = 1, t.Warning.Color
	case v.status == "imported":
		initial = 1
	}
	progress := ui.NewSignal(initial)
	if v.busy() {
		// Keep the same estimate as the web import dialog until the host finishes.
		ui.Watch(progress.Get, func(f, _ float64) {
			if f < .94 {
				ui.OnCleanup(ctx.After(180*time.Millisecond, func() { progress.Set(min(.94, f+max(.008, (.94-f)*.08))) }))
			}
		})
	}
	percent := func() int { return int(progress.Get()*100 + .5) }
	ui.Column().Style(s.Width(280), s.MaxWidth(s.Percent(100)), s.MarginTop(2), s.Gap(7), s.TextAlign(s.Center)).Children(func() {
		ui.ProgressBar(progress).Label(label).Style(s.Height(4), s.Radius(2), s.Background(t.Faint.Color), s.TextColor(fill))
		if sprite := a.resources.MediaImage("rabbit-walk.webp"); sprite != nil && initial < 1 {
			ui.Box().IgnoreInput(true).AccessHidden(true).Style(s.Position(s.Absolute), s.Width(23), s.Height(22), s.Top(-19), s.Left(func() s.Length { return s.Percent(float32(percent())) }), s.X(-11.5)).Draw(func(p *ui.Painter, r ui.Rect) {
				var frame float32
				if !p.ReduceMotion() {
					frame = float32(p.Now().UnixMilli() / 50 % 12)
					p.RepaintAfter(50 * time.Millisecond)
				}
				p.Clip(r, 0, func() { p.Image(sprite, ui.Rect{X: r.X - frame*r.W, Y: r.Y, W: 12 * r.W, H: r.H}, ui.FillBox) })
			})
		}
		ui.Text(func() string { return strconv.Itoa(percent()) + "%" }).Style(s.FontSize(11), s.FixedLineHeight(11), s.TextColor(t.MutedForeground.Color), s.FontWeight(s.Medium))
	})
}
