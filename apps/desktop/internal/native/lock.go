package native

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (a *App) lockSettings(cfg store.ResolvedAppSettings) {
	w := func(key string) string { return a.t("settings.general.appLock" + key) }
	a.group(w("Group"), func() {
		a.settingRow("local", w("EnabledTitle"), w("EnabledDescription"), func() {
			value := ui.NewSignal(cfg.AppLockEnabled)
			a.settingSwitch(value, w("EnabledTitle"))
			ui.Watch(value.Get, func(next, _ bool) {
				if next != cfg.AppLockEnabled {
					value.Set(cfg.AppLockEnabled)
					a.dialog.Set("app-lock")
				}
			})
		})
		a.settingRow("", w("ShortcutTitle"), w("ShortcutDescription"), func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				a.keycap(shortcutModifier())
				ui.Text("+")
				a.keycap("L")
			})
		})
		a.settingRow("", w("StartupTitle"), w("StartupDescription"), func() {
			value := ui.NewSignal(cfg.AppLockLockOnStartup)
			a.settingSwitch(value, w("StartupTitle")).Disabled(!cfg.AppLockEnabled)
			ui.Watch(value.Get, func(next, _ bool) {
				if next != cfg.AppLockLockOnStartup && !a.setting("appLockLockOnStartup", next) {
					value.Set(cfg.AppLockLockOnStartup)
				}
			})
		})
	})
}

func (a *App) lockDialog(panel ui.Element) {
	t := a.theme
	panel.Style(s.Width(420), s.Radius(16), s.Gap(18))
	w := func(key string) string { return a.t("settings.general.appLock" + key) }
	enabled := a.data.Peek().Settings.AppLockEnabled
	first := ui.NewSignal("")
	ui.Dynamic(func() {
		chosen := first.Get()
		step, label, action := "Enable", "PinPlaceholder", "EnableDialogNext"
		if enabled {
			step, label, action = "Disable", "DisablePinPlaceholder", "DisableDialogConfirm"
		} else if chosen != "" {
			step, label, action = "Confirm", "ConfirmPinPlaceholder", "EnableDialogConfirm"
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Box().Style(s.Width(38), s.Height(38), s.Radius(19), s.Background(t.Well.Color), s.Align(s.Center), s.Justify(s.Center)).Children(func() { a.icon("local", 20) })
			ui.Text(w(step+"DialogTitle")).Tooltip(w(step+"DialogDescription")).Style(s.Font(t.Serif), s.FontSize(20), s.FontWeight(s.Semibold))
		})
		a.pinInput(w(label), w(action), !enabled, true, func(pin string) string {
			if !enabled {
				if chosen == "" {
					first.Set(pin)
					return ""
				}
				if chosen != pin {
					return w("PinMismatch")
				}
				if _, err := a.invoke("appLock:setPin", map[string]string{"pin": chosen, "confirmPin": pin}); err != nil {
					return a.pinError(err, w("SaveError"))
				}
			}
			input := map[string]any{"enabled": !enabled}
			if enabled {
				input["pin"] = pin
			}
			result, err := a.invoke("appLock:setEnabled", input)
			if err != nil {
				return a.pinError(err, w("SaveError"))
			}
			data := result.(store.DesktopStore)
			a.close()
			a.data.Set(&data)
			return ""
		})
	})
}

func (a *App) pinError(err error, fallback string) string {
	if retry, ok := err.(interface{ RetryAfter() time.Duration }); ok && retry.RetryAfter() > 0 {
		return a.t("appLock.retryAfter", "seconds", int((retry.RetryAfter()+time.Second-1)/time.Second))
	}
	if err.Error() == "APP_LOCK_PIN_INVALID" {
		return a.t("appLock.invalidPin")
	}
	return fallback
}

func (a *App) pinInput(label, action string, auto, settings bool, accept func(string) string) {
	t := a.theme
	value, message := ui.NewSignal(""), ui.NewSignal("")
	invalid := func() bool { return len(value.Get()) != 4 }
	var field *ui.OneTimeCodeElement
	submit := func(pin string) {
		if len(pin) != 4 {
			return
		}
		if problem := accept(pin); problem != "" {
			value.Set("")
			message.Set(problem)
			field.Focus()
		}
	}
	send := func() { submit(value.Peek()) }
	ui.Row().Style(s.Justify(s.Center)).Children(func() {
		field = ui.OneTimeCodeInput(value).Length(4).Masked(true).Autofill(ui.AutofillNone).OnSubmit(send)
		field.Label(label).Style(s.Width(200), s.Height(48), s.Gap(8), s.BorderColor(t.Stroke.Color), s.FontWeight(s.Bold), s.TextColor(t.Ink.Color), s.CaretColor(t.Ink.Color))
		if auto {
			field.OnComplete(submit)
		}
		field.Focus()
	})
	ui.Watch(value.Get, func(v, _ string) {
		if v != "" {
			message.Set("")
		}
	})
	feedback := ui.Text(message.Get).Role(ui.RoleAlert).Style(s.MinHeight(20), s.FontSize(13), s.LineHeight(1.5), s.TextColor(t.Danger.Color))
	if settings {
		a.submitRow(action, invalid, send)
		return
	}
	feedback.Style(s.MarginTop(10), s.MaxWidth(298), s.FontWeight(s.Bold), s.TextAlign(s.Center))
	ui.Button(action).Style(a.primary(), s.MinWidth(128), s.MarginTop(16), s.FontWeight(s.Bold), s.Disabled(s.Opacity(.45))).Disabled(invalid).OnClick(send)
}

func (a *App) lock() {
	if a.locked.Peek() || !a.data.Peek().Settings.AppLockEnabled {
		return
	}
	if _, err := a.invoke("appLock:setLocked", map[string]bool{"locked": true}); err != nil {
		a.notify(noticeError, a.t("appLock.lockFailed"))
		return
	}
	a.parkedWeRead = ""
	a.locked.Set(true)
	a.sound("app_lock.locked")
}

func (a *App) unlock(pin string) string {
	result, err := a.invoke("appLock:unlock", map[string]string{"pin": pin})
	if err != nil {
		a.sound("island.error")
		return a.pinError(err, a.t("appLock.verifyFailed"))
	}
	if a.data.Peek().Settings.AppLockLocked {
		data := result.(store.DesktopStore)
		a.data.Set(&data)
	}
	a.locked.Set(false)
	a.sound("app_lock.unlocked")
	if view := a.current.Peek(); view != nil {
		view.ResumeAfterUnlock()
	}
	return ""
}

func (a *App) lockScreen() {
	t := a.theme
	prompt := ui.NewSignal(false)
	ui.Column().Role(ui.RoleDialog).Label(a.t("appLock.title")).Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Background(t.Desk.Color), s.TextColor(t.Ink.Color), s.Font(t.UI)).Children(func() {
		ui.Column().Style(a.panel(), s.Width(360), s.Padding(28), s.Align(s.Center), s.Shadow(s.BoxShadow{Y: 24, Blur: 70, Color: t.Ink.Alpha(.16)})).Children(func() {
			ui.Box().Style(s.Width(52), s.Height(52), s.Align(s.Center), s.Justify(s.Center), s.Radius(26), s.Background(t.Desk.Color), s.BorderColor(t.Stroke.Color), s.BorderWidth(1)).Children(func() { a.icon("local", 24) })
			ui.Text(a.t("appLock.title")).Style(s.MarginTop(16), s.FontWeight(s.Bold), s.FontSize(24), s.LineHeight(1.15))
			ui.Show(prompt, func() {
				ui.Text(a.t("appLock.pinDescription")).Style(s.MarginTop(10), s.MarginBottom(18), s.MaxWidth(280), s.FontSize(13), s.LineHeight(1.55), s.TextColor(t.Muted.Color))
				a.pinInput(a.t("appLock.pinLabel"), a.t("appLock.unlock"), true, false, a.unlock)
			}, func() { a.unlockSlide(func() { prompt.Set(true) }) })
		})
	})
}

func (a *App) unlockSlide(next func()) {
	t := a.theme
	const travel = 280 - 44 - 2*5
	offset := ui.NewAnimated(0, ui.Animation{Duration: 250 * time.Millisecond})
	ui.Watch(offset.Settled, func(atRest, _ bool) {
		if atRest && offset.Peek() == travel {
			next()
		}
	})
	var start float32
	dragged := false
	ui.Row().Style(s.Width(280), s.Height(52), s.MarginTop(22), s.Radius(26), s.BorderWidth(1), s.BorderColor(t.Stroke.Color), s.Background(t.Desk.Color), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		label := a.t("appLock.slideLabel")
		ui.Text(label).Style(s.FontWeight(s.Bold), s.FontSize(14), s.TextColor(t.Muted.Color), s.Opacity(func() float32 { return max(0, 1-offset.Get()/44) }))
		b := ui.Button("").Label(label).Style(a.primary(), s.Position(s.Absolute), s.Left(func() float32 { return 4 + offset.Get() }), s.Width(44), s.Height(44), s.Padding(0), s.Radius(22)).
			OnPointer(func(e ui.PointerEvent) {
				if e.Button != 0 {
					return
				}
				switch e.Kind {
				case ui.PointerPress:
					dragged = false
					start = e.Window.X - offset.Peek()
				case ui.PointerMove:
					x := e.Window.X - start
					if x > 3 || x < -3 {
						dragged = true
					}
					offset.Jump(min(travel, max(0, x)))
				case ui.PointerRelease:
					if e.Window.X-start >= travel {
						next()
						return
					}
					// A release outside the handle has no click. Suppress only
					// the drag's own click, never the next keyboard activation.
					a.ctx.Post(func() { dragged = false })
					offset.Set(0)
				case ui.PointerCancel:
					dragged = false
					offset.Set(0)
				}
			}).OnClick(func() {
			if !dragged {
				offset.Animate(travel, ui.Animation{Duration: 160 * time.Millisecond})
				if offset.Settled() {
					next()
				}
			}
		}).Children(func() { a.icon("reply", 22) })
		b.Focus()
	})
}
