package native

import (
	"bytes"
	"context"
	"image"
	"io/fs"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	"golang.org/x/image/draw"
)

func (a *App) assistants(data *store.DesktopStore) {
	w := func(k string) string { return a.t("settings.agents." + k) }
	agents := map[string]store.Agent{}
	for _, agent := range data.Agents {
		agents[agent.PresetID] = agent
	}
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
					cfg := data.Settings
					route := cfg.ReadingAssistantProviderID
					if mode == "review" {
						route = cfg.ReviewAssistantProviderID
					}
					available := slices.ContainsFunc(data.Providers, func(p store.LlmProvider) bool { return p.ID == cfg.TaskProviderID(route) })
					if !available {
						key := "routeNotice.noRoute"
						if len(data.Providers) == 0 {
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
	enabled := ui.NewSignal(available && agent.Enabled)
	open := func() { a.agent = p; a.dialog.Set("agent") }
	ui.Column().Style(a.panel(), s.Width(0), s.Grow(1), s.MinWidth(0), s.Padding(0), s.Overflow(s.Clip)).Children(func() {
		ui.Dynamic(func() { a.portrait(p, enabled.Get(), false) })
		ui.Column().Style(s.Gap(14), s.Padding(18, 18, 18, 18), s.Grow(1)).Children(func() {
			ui.Text(p.Description).Style(s.TextColor(t.Muted.Color), s.LineHeight(1.5), s.MinHeight(42), s.Grow(1))
			ui.Row().Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Faint.Color), s.PaddingTop(12), s.Align(s.Center)).Children(func() {
				a.menuItem("reading", w("detail.introLabel"), open).Label(w("detail.open")).Style(s.Padding(0), s.FontSize(13), s.TextColor(t.Muted.Color))
				ui.Spacer()
				label := "toggleNeedsRoute"
				if available {
					label = "toggleJoin"
					if agent.Enabled {
						label = "toggleRest"
					}
				}
				ui.Switch(enabled, "").Label(w(label)).Disabled(!available)
				ui.Watch(enabled.Get, func(next, prev bool) {
					if !available || next == agent.Enabled {
						return
					}
					changed := agent
					changed.Enabled = next
					if !a.save("agent:save", changed) {
						enabled.Set(prev)
					}
				})
			})
		})
	})
}

func (a *App) agentForm() {
	a.portrait(a.agent, true, true)
	ui.ScrollView().Style(s.MinHeight(0), s.Padding(22, 28, 26, 28)).Children(func() {
		ui.Text(a.agent.Introduction).Style(s.FontSize(14), s.LineHeight(1.75), s.NoShrink(true))
	})
	a.iconButton("close", a.t("settings.agents.detail.close"), a.close).Style(a.raised(), s.Position(s.Absolute), s.Top(14), s.Right(14), s.Width(32), s.Height(32), s.Radius(16), s.Padding(0))
}

func (a *App) portrait(person reader.Persona, full, detail bool) {
	r, t := a.resources, a.theme
	locale := a.data.Peek().Settings.UILanguage
	path := r.Covers[locale+"/"+person.ID]
	if path == "" {
		path = r.Covers["zh-CN/"+person.ID]
	}
	aspect := float32(4.0 / 3.0)
	if detail {
		aspect = 16.0 / 9
	}
	photo := ui.Column().Style(s.Width(s.Fill), s.AspectRatio(aspect), s.NoShrink(true), s.Background(t.HalftonePaper.Color), s.Overflow(s.Clip))
	photo.Children(func() {
		cover := ui.NewAsync(func() int { return int(math.Round(float64(photo.Size().Get().Width) / 6)) }, func(_ context.Context, cols int) (*ui.Bitmap, error) {
			if cols == 0 || path == "" {
				return nil, nil
			}
			raw, err := fs.ReadFile(r.Files, path)
			if err != nil {
				return nil, nil
			}
			if full {
				img, _ := ui.DecodeBitmap(raw)
				return img, nil
			}
			src, _, err := image.Decode(bytes.NewReader(raw))
			if err != nil {
				return nil, nil
			}
			return halftone(src, max(12, cols), t.HalftoneInk.Color, t.HalftonePaper.Color), nil
		})
		ui.Dynamic(func() {
			if img := cover.Get(); img != nil {
				ui.Image(img).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			}
		})
		if !detail {
			ui.Text(person.Role).Style(s.Position(s.Absolute), s.Right(12), s.Top(12), s.MaxWidth(s.Percent(90)), s.FontSize(11), s.Background(t.Panel.Alpha(.9)), s.Radius(10), s.Padding(4, 9))
		}
		shade, ink := t.HalftonePaper.Color, t.HalftoneInk.Color
		if full {
			shade, ink = r.Light.Contrast.Color, r.Light.OnContrast.Color
		}
		ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(84), s.Padding(18), s.Justify(s.End)).Draw(func(canvas *ui.Painter, b ui.Rect) {
			end, opacity := float32(.58), float32(.96)
			if full {
				end, opacity = 1, .68
			}
			canvas.FillGradient(b, ui.LinearGradient{Angle: 180, From: shade.Alpha(0), To: shade.Alpha(opacity), End: end}, 0)
		}).Children(func() {
			ui.Text(person.Name).Style(s.Font(t.Serif), s.FontSize(20), s.FontWeight(s.Semibold), s.TextColor(ink))
		})
	})
}

// Match the six-point dot grid and local contrast of agent-cover-particles.tsx.
func halftone(src image.Image, cols int, ink, paper s.Color) *ui.Bitmap {
	rows := (3*cols + 3) / 4
	grid := image.NewRGBA(image.Rect(0, 0, cols, rows))
	b := src.Bounds()
	scale := min(float64(b.Dx())/float64(cols), float64(b.Dy())/float64(rows))
	center := b.Min.Add(b.Size().Div(2))
	half := image.Pt(int(float64(cols)*scale/2), int(float64(rows)*scale/2))
	draw.BiLinear.Scale(grid, grid.Bounds(), src, image.Rectangle{Min: center.Sub(half), Max: center.Add(half)}, draw.Src, nil)
	lum := make([]float64, cols*rows)
	for i := range lum {
		c := grid.Pix[i*4:]
		lum[i] = (.2126*float64(c[0]) + .7152*float64(c[1]) + .0722*float64(c[2])) / 255
	}
	sharp := make([]float64, len(lum))
	for i, l := range lum {
		x, y := i%cols, i/cols
		var sum, n float64
		for r := max(0, y-1); r <= min(y+1, rows-1); r++ {
			for c := max(0, x-1); c <= min(x+1, cols-1); c++ {
				sum += lum[r*cols+c]
				n++
			}
		}
		sharp[i] = l + 1.15*(l-sum/n)
	}
	sorted := slices.Sorted(slices.Values(sharp))
	lo := sorted[len(sorted)*4/100]
	span := max(.22, sorted[len(sorted)*96/100]-lo)
	clamp := func(v float64) float64 { return max(0, min(1, v)) }
	const pitch = 12
	out := image.NewRGBA(image.Rect(0, 0, cols*pitch, rows*pitch))
	for i, l := range sharp {
		x, y := i%cols, i/cols
		tone := .72*clamp((l-lo)/span) + .28*clamp(l)
		density, radius := 1-tone, .42
		if paper.R < ink.R {
			density, radius = tone, .37
		}
		dist := math.Hypot(((float64(x)+.5)/float64(cols)-.5)*1.1, ((float64(y)+.5)/float64(rows)-.42)*1.15)
		size := math.Pow(density, .9) * (1 - .2*clamp((dist-.42)/.55)) * pitch * radius
		for j := range pitch {
			for k := range pitch {
				mix := float32(clamp(size + .5 - math.Hypot(float64(k)-5.5, float64(j)-5.5)))
				color := paper.Mix(ink, mix)
				pos := out.PixOffset(x*pitch+k, y*pitch+j)
				out.Pix[pos], out.Pix[pos+1], out.Pix[pos+2], out.Pix[pos+3] = color.R, color.G, color.B, 255
			}
		}
	}
	return ui.NewBitmap(out)
}
