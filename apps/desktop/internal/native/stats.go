package native

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/weread"
)

func (a *App) stat(key string, args ...any) string { return a.t("readingStats."+key, args...) }

func (a *App) stats() {
	w, t := a.stat, a.theme
	mode, source, revision := ui.NewSignal("reading"), ui.NewSignal("local"), ui.NewSignal(0)
	refresh := func() { revision.Set(revision.Peek() + 1) }
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Padding(26, 32, 48, 32)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1360), s.NoShrink(true), s.Gap(16)).Children(func() {
			ui.Row().Style(s.Gap(16), s.Align(s.Center), s.Padding(0, 14, 4, 14)).Children(func() {
				a.icon("stats", 20)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
					a.title(w("title"))
					ui.Text(func() string {
						if mode.Get() == "usage" {
							return w("description.usage")
						}
						return w("description." + source.Get())
					}).Style(s.TextColor(t.Muted.Color), s.FontSize(13))
				})
				ui.Show(func() bool { return mode.Get() == "reading" && source.Get() == "local" }, func() {
					a.menuItem("refresh", w("refresh"), refresh).Style(a.raised(), s.Radius(21), s.Gap(8))
				})
			})
			reading := ui.NewMemo(func() *readingOverview {
				revision.Get()
				if mode.Get() != "reading" || source.Get() != "local" {
					return nil
				}
				return a.readingOverview()
			})
			ui.Row().Style(s.Gap(18), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.Stroke.Color)).Children(func() {
				for _, tab := range []string{"reading", "usage"} {
					ui.Button(w("views."+tab)).Style(a.flat(), s.Height(40), s.Padding(0), s.FontWeight(s.Semibold), s.Radius(0), s.TextColor(t.Ink.Color), s.BorderWidth(0, 0, 2, 0), s.BorderColor(func() s.Color {
						if mode.Get() == tab {
							return t.Ink.Color
						}
						return s.Transparent
					})).OnClick(func() { mode.Set(tab) })
				}
				ui.Spacer()
				ui.Show(func() bool { return mode.Get() == "reading" && source.Get() == "local" }, func() {
					ui.Text(func() string {
						if o := reading.Get(); o != nil {
							return o.label
						}
						return ""
					}).Style(s.TextColor(t.Muted.Color), s.FontSize(12), s.MaxLines(1))
				})
			})
			ui.Show(func() bool { return mode.Get() == "reading" }, func() {
				ui.Row().Children(func() {
					a.tabs([]string{"local", "weread"}, source.Get, func(k string) string { return w("sources." + k) }, func(k string) { source.Set(k) })
				})
			})
			ui.Dynamic(func() {
				revision.Get()
				switch {
				case mode.Get() == "usage":
					a.usage(refresh)
				case source.Get() == "weread":
					a.wereadStats()
				default:
					if summary := reading.Get(); summary != nil {
						a.readingStats(summary)
					} else {
						a.hint(a.t("diagnostics.usageReadFailed"))
					}
				}
			})
		})
	})
}

type readingOverview struct {
	store.ReadingStatsSnapshot
	peak               store.ReadingActivityDay
	total, lit, streak int
	label              string
}

func (a *App) readingOverview() *readingOverview {
	w := a.stat
	out, err := a.invoke("article:stats-snapshot")
	snapshot, ok := out.(store.ReadingStatsSnapshot)
	if err != nil || !ok || len(snapshot.ActivityDays) == 0 {
		return nil
	}
	days := snapshot.ActivityDays
	start := snapshot.ActivityStartDate
	if start == "" {
		start = days[len(days)-1].Date
	}
	var peak store.ReadingActivityDay
	var total, lit, week, streak int
	for i, d := range days {
		if d.Date >= start || d.Score > 0 {
			total++
		}
		if d.Score == 0 {
			streak = 0
			continue
		}
		streak++
		lit++
		if d.Score > peak.Score {
			peak = d
		}
		if i >= len(days)-7 {
			week++
		}
	}
	status := w("overview.weekActiveStartToday", "count", week)
	if peak.Score > 0 {
		status = w("overview.weekActiveWithPeak", "count", week, "label", peak.Label)
	}
	snapshot.ActivityStartDate = start
	return &readingOverview{snapshot, peak, total, lit, streak, w("overview.recordedDays", "count", total) + " · " + status}
}

func (a *App) readingStats(snapshot *readingOverview) {
	t, w := a.theme, a.stat
	days, start := snapshot.ActivityDays, snapshot.ActivityStartDate
	total, lit, streak, peak := snapshot.total, snapshot.lit, snapshot.streak, snapshot.peak
	counts, today := snapshot.Stats.Total, snapshot.Stats.Today
	ui.Row().Style(s.Padding(13, 18), s.Gap(10), s.Radius(12), s.Background(t.Well.Color)).Children(func() {
		for _, metric := range []struct {
			key        string
			all, delta int
		}{{"annotations", counts.Annotations, today.Annotations}, {"thoughts", counts.Thoughts, today.Thoughts}, {"distillations", counts.Distillations, today.Distillations}, {"aiComments", counts.AIComments, today.AIComments}} {
			ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(7)).Children(func() {
				ui.Text(w("metrics."+metric.key)).Style(s.FontWeight(s.Medium), s.FontSize(13), s.TextColor(t.Muted.Color))
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(strconv.Itoa(metric.all)).Style(s.Font(t.Serif), s.FontSize(22), s.FontWeight(s.Semibold))
					ui.Text(w("metrics.todayDelta", "count", metric.delta)).Style(s.TextColor(t.Muted.Color), s.FontSize(12))
				})
			})
		}
	})
	ui.Row().Style(s.Gap(16), s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(a.panel(), s.Grow(1), s.MinWidth(0), s.Padding(16), s.Gap(9)).Children(func() {
			a.trend(days, total)
		})
		ui.Column().Style(a.panel(), s.Width(290), s.Padding(16), s.Gap(12), s.NoShrink(true)).Children(func() {
			progress := streak
			if progress == 0 {
				progress = lit
			}
			progress = min(7, progress)
			ui.Column().Style(s.Background(t.Well.Color), s.Padding(14), s.Gap(6), s.Radius(10)).Children(func() {
				a.hint(w("activity.sevenDayProgress"))
				ui.Text(strconv.Itoa(progress)+"/7").Style(s.Font(t.Serif), s.FontSize(24), s.FontWeight(s.Bold))
				text := w("activity.sevenDayLit")
				if progress < 7 {
					text = w("activity.sevenDayRemaining", "count", 7-progress)
				}
				ui.Text(text).Style(s.TextColor(t.Link.Color), s.LineHeight(1.35), s.FontWeight(s.Semibold), s.FontSize(13))
			})
			ui.Row().Style(s.Gap(4)).Children(func() {
				for i := range 7 {
					color := t.Well.Color
					if i < progress {
						color = t.Link.Color
					}
					ui.Box().Style(s.Height(6), s.Grow(1), s.Radius(4), s.Background(color))
				}
			})
			ui.Text(w("activity.mapTitle")).Style(s.FontWeight(s.Semibold))
			desc := w("activity.map.collected", "count", lit)
			if lit == 0 {
				desc = w("activity.map.empty")
			} else if streak > 0 && streak < 7 {
				desc = w("activity.map.remaining", "count", lit, "remaining", 7-streak)
			}
			a.hint(desc)
			detail := func(d store.ReadingActivityDay) string {
				if d.Score == 0 && d.Date < start {
					return w("activity.title.unstarted", "date", d.Date)
				}
				if d.Score == 0 && d == days[len(days)-1] {
					return w("activity.title.today", "date", d.Date)
				}
				return w("activity.title.recorded", "date", d.Date, "thoughts", d.Thoughts, "annotations", d.Annotations, "distillations", d.Distillations, "special", "")
			}
			a.activityGrid(days, detail)
		})
	})
	a.group(w("insights.title"), func() {
		if lit == 0 {
			a.hint(w("insights.start"))
			a.hint(w("insights.trend"))
			return
		}
		interactions := peak.Articles + peak.Annotations + peak.Thoughts + peak.Distillations + peak.AIComments
		a.hint(w("insights.peak", "label", peak.Label, "count", interactions))
		for _, item := range []struct {
			k string
			n int
		}{{"distillations", counts.Distillations}, {"thoughts", counts.Thoughts}, {"annotations", counts.Annotations}, {"aiComments", counts.AIComments}} {
			if item.n > 0 {
				a.hint(w("insights."+item.k, "count", item.n))
			}
		}
	})
}

func (a *App) activityGrid(days []store.ReadingActivityDay, detail func(store.ReadingActivityDay) string) {
	t := a.theme
	focused, hovered := ui.NewSignal(len(days)-1), ui.NewSignal(-1)
	preview := func() int {
		if hovered.Get() >= 0 {
			return hovered.Get()
		}
		return focused.Get()
	}
	grid := ui.Column().Style(s.Gap(4)).TabStop(true).Label(a.stat("activity.mapAria"))
	grid.OnKey(func(e ui.KeyEvent) bool {
		delta := 0
		switch e.Key {
		case ui.KeyLeft:
			delta = -7
		case ui.KeyRight:
			delta = 7
		case ui.KeyUp:
			delta = -1
		case ui.KeyDown:
			delta = 1
		default:
			return false
		}
		hovered.Set(-1)
		focused.Set(max(0, min(len(days)-1, focused.Peek()+delta)))
		return true
	}).OnHover(func(on bool) {
		if !on {
			hovered.Set(-1)
		}
	}).Children(func() {
		for row := range 7 {
			ui.Row().Style(s.Gap(4)).Children(func() {
				for n := row; n < len(days); n += 7 {
					day := days[n]
					bg := t.Well.Color
					if day.Score > 0 {
						bg = t.Panel.Mix(t.Link.Color, .04+.04*float32(day.Level))
					}
					ui.Box().Style(s.Width(22), s.Height(20), s.Radius(5), s.Background(bg), s.Cursor(s.CursorPointer), s.BorderWidth(1), s.BorderColor(func() s.Color {
						if n == preview() {
							return t.Link.Color
						}
						return t.Faint.Color
					})).Label(detail(day)).OnHover(func(on bool) {
						if on {
							hovered.Set(n)
						}
					}).OnClick(func() { focused.Set(n); grid.Focus() }).Draw(func(p *ui.Painter, b ui.Rect) {
						if day.Score == 0 {
							return
						}
						ink := t.Link.Alpha(.24 + .16*float32(day.Level))
						p.StrokeDashed(ui.Rect{X: b.X + 2, Y: b.Y + 2, W: b.W - 4, H: b.H - 4}, ink, 4, 1)
						p.Fill(ui.Rect{X: b.X + 6, Y: b.Y + 5, W: 10, H: 10}, ink, 5)
						p.Fill(ui.Rect{X: b.X + 8, Y: b.Y + 7, W: 6, H: 6}, bg, 3)
					})
				}
			})
		}
	})
	ui.Text(func() string { return detail(days[preview()]) }).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(t.Muted.Color))
}

func (a *App) trend(all []store.ReadingActivityDay, total int) {
	w, t := a.stat, a.theme
	ui.Text(w("chart.trendTitle")).Style(s.Font(t.Serif), s.FontWeight(s.Semibold), s.FontSize(17))
	key := "descriptionEarly"
	if total >= 21 {
		key = "descriptionMature"
	} else if total >= 7 {
		key = "descriptionBuilding"
	}
	a.hint(w("chart."+key, "count", total))
	rangeKey := ui.NewSignal("recordedDays")
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		a.tabs([]string{"recordedDays", "window"}, rangeKey.Get, func(k string) string { return w("chart."+k, "count", total) }, func(k string) { rangeKey.Set(k) })
		ui.Spacer()
		for i, k := range []string{"distillations", "thoughts", "annotations"} {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Background(t.Chart[i].Color), s.Radius(4))
				ui.Text(w("metrics." + k)).Style(s.FontSize(11))
			})
		}
	})
	ui.Dynamic(func() {
		count := total
		if rangeKey.Get() == "window" {
			count = 21
		}
		days := all[max(0, len(all)-max(1, count)):]
		value := func(d store.ReadingActivityDay, i int) int {
			return [3]int{d.Distillations, d.Thoughts, d.Annotations}[i]
		}
		largest := 1
		for _, d := range days {
			largest = max(largest, d.Annotations, d.Distillations, d.Thoughts)
		}
		axis := s.Of(s.Font(t.UI), s.FontSize(11))
		focus := ui.NewSignal(-1)
		graph := ui.Box().Style(s.Height(238), s.Width(s.Fill))
		graph.OnHover(func(on bool) {
			if !on {
				focus.Set(-1)
			}
		}).OnPointerMove(func(x, y float32) {
			width := graph.Size().Peek().Width - 44
			if width > 0 {
				focus.Set(max(0, min(len(days)-1, int(math.Round(float64((x-28)/width*float32(len(days)-1)))))))
			}
		}).Draw(func(p *ui.Painter, b ui.Rect) {
			left, right, base := b.X+28, b.X+b.W-16, b.Y+b.H-26
			if right <= left {
				return
			}
			dx := func(i int) float32 {
				if len(days) == 1 {
					return (left + right) / 2
				}
				return left + (right-left)*float32(i)/float32(len(days)-1)
			}
			dy := func(n float32) float32 { return base - (b.H-42)*n/float32(largest) }
			for i := 0; i <= 4; i++ {
				num := float32(i*largest) / 4
				y := dy(num)
				for x := left; x < right; x += 7 {
					p.Line(x, y, x+2, y, 1, t.Stroke.Color)
				}
				p.Text(a.ctx.ShapeText(strconv.FormatFloat(float64(num), 'f', -1, 32), axis, 0), b.X, y-7, t.Muted.Color)
			}
			for j, c := range t.Chart {
				for i, d := range days {
					x, y := dx(i), dy(float32(value(d, j)))
					if i > 0 {
						p.Line(dx(i-1), dy(float32(value(days[i-1], j))), x, y, 1.7, c.Color)
					}
					if len(days) < 24 || i == focus.Get() {
						p.Fill(ui.Rect{X: x - 3.5, Y: y - 3.5, W: 7, H: 7}, c.Color, 4)
						p.Fill(ui.Rect{X: x - 1.5, Y: y - 1.5, W: 3, H: 3}, t.Panel.Color, 2)
					}
				}
			}
			for i := 0; i < len(days); i += max(1, (len(days)+5)/6) {
				tick := a.ctx.ShapeText(days[i].Label, axis, 0)
				p.Text(tick, dx(i)-tick.Width/2, base+10, t.Muted.Color)
			}
		})
		ui.Text(func() string {
			if focus.Get() < 0 {
				return ""
			}
			d := days[focus.Get()]
			return w("activity.title.recorded", "date", d.Date, "thoughts", d.Thoughts, "annotations", d.Annotations, "distillations", d.Distillations, "special", "")
		}).Style(s.FontSize(12), s.TextColor(t.Muted.Color))
	})
}

func (a *App) usage(refresh func()) {
	w := func(k string, args ...any) string { return a.t("diagnostics."+k, args...) }
	ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Text(w("usageCaption", "days", 70)).Style(s.TextColor(a.theme.Muted.Color), s.FontSize(12), s.MinWidth(0))
		a.menuItem("refresh", a.stat("refresh"), refresh).Style(a.raised(), s.Radius(20), s.Gap(7))
	})
	now := time.Now()
	from := time.Date(now.Year(), now.Month(), now.Day()-69, 0, 0, 0, 0, now.Location()).UTC()
	out, err := a.invoke("assistant-executions:summary", store.AssistantExecutionQuery{From: from.Format(time.RFC3339Nano)})
	data, ok := out.(store.AssistantExecutionSummary)
	if err != nil || !ok {
		a.hint(w("usageReadFailed"))
		return
	}
	totals := data.Totals
	cost := func(micro int64) string { return fmt.Sprintf("$%.2f", float64(micro)/1e6) }
	ui.Row().Style(s.Gap(12)).Children(func() {
		for _, row := range []struct {
			k string
			v any
		}{{"estimatedCost", cost(totals.EstimatedCost)}, {"totalTokens", totals.Usage.TotalTokens}, {"callCount", totals.RunCount}} {
			ui.Column().Style(a.panel(), s.Width(0), s.Grow(1), s.Padding(18), s.Gap(8)).Children(func() {
				a.hint(w(row.k))
				ui.Text(fmt.Sprint(row.v)).Style(s.FontSize(19), s.FontWeight(s.Semibold), s.Font(a.theme.Serif))
			})
		}
	})
	if totals.MissingCostCount > 0 {
		a.hint(w("missingCostNote", "count", totals.MissingCostCount))
	}
	ui.Text(w("byAgent")).Style(s.FontWeight(s.Semibold))
	a.hint(w("sortByEstimatedCost"))
	if len(data.ByAgent) == 0 {
		a.group("", func() { a.hint(w("noUsage", "days", 70)) })
		return
	}
	for _, row := range data.ByAgent {
		usage, _ := row["usage"].(store.ExecutionUsage)
		price, _ := row["estimatedCostMicros"].(int64)
		agent, _ := row["agentNickname"].(string)
		if agent == "" {
			agent = a.stat("metrics.aiComments")
		}
		a.group("", func() {
			a.settingRow("agents", agent, "", func() { ui.Text(cost(price)) })
			a.hint(fmt.Sprintf("%s %v · %s %d · %s %d · %s %d", w("callCount"), row["runCount"], w("usageInput"), usage.InputTokens, w("usageOutput"), usage.OutputTokens, w("usageTotal"), usage.TotalTokens))
		})
	}
}

type wereadPeriod struct {
	Mode        string
	PeriodStart int64
	FetchedAt   string
	Data        struct {
		TotalReadTime, ReadDays, DayAverageReadTime, AuthorCount int64
		PreferCategoryWord, PreferTimeWord                       string
		ReadStat                                                 []struct{ Stat, Counts string }
		ReadTimes                                                map[string]int64
		ReadLongest                                              []struct {
			Title, Author, Cover string
			ReadTime             int64
		}
	}
}

func (a *App) wereadStats() {
	w := func(k string, args ...any) string { return a.stat("weread."+k, args...) }
	initial := time.Now()
	mode, month := ui.NewSignal("monthly"), ui.NewSignal(initial)
	busy, refresh := ui.NewSignal(false), ui.NewSignal(0)
	duration := func(seconds int64) string {
		hours, minutes := seconds/3600, seconds/60%60
		if hours == 0 {
			return w("duration.minutes", "count", minutes)
		}
		if minutes == 0 {
			return w("duration.hours", "count", hours)
		}
		return w("duration.hoursMinutes", "hours", hours, "minutes", minutes)
	}
	ui.Dynamic(func() {
		m := mode.Get()
		base := month.Get().Unix()
		key := weread.StatsPeriodStart(m, &base)
		from := time.Unix(key, 0)
		until := from.AddDate(0, 0, 6)
		offset := func(n int) {
			switch m {
			case "weekly":
				month.Set(from.AddDate(0, 0, n*7))
			case "monthly":
				month.Set(from.AddDate(0, n, 0))
			case "annually":
				month.Set(from.AddDate(n, 0, 0))
			}
		}
		refresh.Get()
		var cache struct{ Snapshots []wereadPeriod }
		value, err := a.invoke("weread:get-reading-stats")
		raw, _ := value.(json.RawMessage)
		if err != nil || json.Unmarshal(raw, &cache) != nil {
			a.hint(w("cacheReadFailed"))
			return
		}
		i := slices.IndexFunc(cache.Snapshots, func(p wereadPeriod) bool { return p.Mode == m && p.PeriodStart == key })
		action := w("query." + m)
		if i >= 0 {
			action = w("queryAgain")
		}
		ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true)).Children(func() {
			a.tabs([]string{"weekly", "monthly", "annually", "overall"}, mode.Get, func(k string) string { return w("mode." + k) }, func(k string) { mode.Set(k); month.Set(initial) })
			if m != "overall" {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					a.iconButton("back", w("previousPeriod"), func() { offset(-1) })
					ui.Text(w("period."+m, "year", from.Year(), "month", int(from.Month()), "startMonth", int(from.Month()), "startDay", from.Day(), "endMonth", int(until.Month()), "endDay", until.Day()))
					a.iconButton("reply", w("nextPeriod"), func() { offset(1) }).Disabled(key >= weread.StatsPeriodStart(m, nil))
				})
			}
			a.menuItem("search", action, func() {
				busy.Set(true)
				window := a.ctx
				timestamp := base * 1000
				go func() {
					_, err := a.invoke("weread:query-reading-stats", map[string]any{"mode": m, "baseTime": timestamp})
					window.Post(func() {
						busy.Set(false)
						if err != nil {
							a.notify(noticeError, w("queryFailed"))
							return
						}
						refresh.Set(refresh.Peek() + 1)
					})
				}()
			}).Style(a.raised(), s.Radius(22), s.Gap(8)).Disabled(busy.Get)
		})
		if i < 0 {
			ui.Column().Style(a.panel(), s.Padding(28), s.Gap(10)).Children(func() {
				ui.Text(w("emptyTitle", "period", w("periodNoun."+m))).Style(s.FontSize(18), s.FontWeight(s.Semibold))
				a.hint(w("emptyDescription", "action", action))
			})
			return
		}
		snap := cache.Snapshots[i]
		d := snap.Data
		a.hint(w("queriedAt", "date", a.shortDate(snap.FetchedAt)))
		a.group(w("overview"), func() {
			a.settingRow("time", w("readDays"), "", func() { ui.Text(w("days", "count", d.ReadDays)) })
			a.settingRow("reading", w("dailyAverage"), "", func() { ui.Text(duration(d.DayAverageReadTime)) })
			if len(d.ReadStat) == 0 {
				a.settingRow("reading", w("readStat.阅读时长"), "", func() { ui.Text(duration(d.TotalReadTime)) })
			}
			for _, entry := range d.ReadStat {
				label := w("readStat." + entry.Stat)
				if label == "" {
					label = entry.Stat
				}
				a.settingRow("", label, "", func() { ui.Text(entry.Counts) })
			}
			if d.PreferCategoryWord != "" {
				a.hint(d.PreferCategoryWord)
			}
			if d.PreferTimeWord != "" {
				a.hint(d.PreferTimeWord)
			}
		})
		if len(d.ReadTimes) > 0 {
			keys := make([]string, 0, len(d.ReadTimes))
			maxTime := int64(1)
			for k, v := range d.ReadTimes {
				keys = append(keys, k)
				maxTime = max(maxTime, v)
			}
			slices.Sort(keys)
			a.group(w("distribution"), func() {
				ui.Row().Style(s.Height(138), s.Align(s.End), s.Gap(3), s.PaddingY(8)).Children(func() {
					for _, k := range keys {
						value := d.ReadTimes[k]
						ui.Box().Style(s.Grow(1), s.Height(float32(max(1, value*120/maxTime))), s.Radius(4), s.Background(a.theme.Chart[1].Color)).Tooltip(k + " · " + duration(value))
					}
				})
			})
		}
		if len(d.ReadLongest) > 0 {
			a.group(w("topBooks"), func() {
				for _, book := range d.ReadLongest {
					name := book.Title
					if name == "" {
						name = w("untitledBook")
					}
					if book.Cover != "" {
						coverBook := store.WeReadBookRecord{Title: name, Cover: book.Cover}
						ui.Row().Style(s.Align(s.Center), s.Gap(12), s.PaddingY(4)).Children(func() {
							a.smallCover(store.LibraryCatalogEntity{Weread: &coverBook}, 29, 40)
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text(name).Style(s.FontWeight(s.Medium), s.MaxLines(1))
								if book.Author != "" {
									a.hint(book.Author)
								}
							})
							ui.Text(duration(book.ReadTime)).Style(s.TextColor(a.theme.Muted.Color), s.FontSize(13), s.NoShrink(true))
						})
					} else {
						a.settingRow("ebook", name, book.Author, func() { ui.Text(duration(book.ReadTime)) })
					}
				}
			})
		}
	})
}
