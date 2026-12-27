package native

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/weread"
)

func compactWidth(width float32) float32 {
	if width <= 1020 {
		return min(400, max(300, .38*width))
	}
	return 480
}

func (b *weReadBook) setMode(mode string) {
	if b.mode.Peek() == mode {
		return
	}
	// MyGo places the view itself. The shared reader uses the compact flag
	// to block WeRead progress writes while previewing a quote.
	if mode == "" {
		b.selected.Set(nil)
		_, _ = b.invoke("weread:close-reader")
	} else {
		_, _ = b.invoke("weread:set-reader-bounds", &weread.Bounds{Compact: mode == "compact"})
	}
	b.mode.Set(mode)
}

func (b *weReadBook) openTarget(target weread.OpenTarget, mode string) bool {
	target.BookID = b.book.BookID
	if b.method == "in-app" {
		b.setMode(mode)
	}
	if b.openWeReadTarget(b.method, target) {
		return true
	}
	b.setMode("")
	return false
}

func (a *App) closeParkedWeRead() {
	if a.parkedWeRead != "" {
		a.parkedWeRead = ""
		_, _ = a.invoke("weread:close-reader")
	}
}

func (a *App) openWeReadTarget(method string, target weread.OpenTarget) bool {
	if _, err := a.invoke("weread:open", target); err != nil {
		if method == "deeplink" {
			a.notify(noticeError, a.t("wereadBook.nativeAppMissing"))
		} else {
			a.notify(noticeError, a.t("wereadBook.openFailed"))
		}
		return false
	}
	return true
}

func (b *weReadBook) webReader() {
	x, y := ui.NewSignal[float32](20), ui.NewSignal[float32](20)
	ui.Dynamic(func() {
		mode := b.mode.Get()
		if mode == "" || b.locked.Get() || b.search.Get() || b.dialog.Get() != "" {
			return
		}
		view := b.opts.WeReadView()
		if view == nil {
			return
		}
		if mode == "full" {
			ui.WebView(view).Style(s.Position(s.Absolute), s.Top(66), s.Bottom(0), s.Left(0), s.Right(0))
			return
		}
		ui.Shortcut(0, ui.KeyLeft, func() { _, _ = b.invoke("weread:turn-reader-page", "left") })
		ui.Shortcut(0, ui.KeyRight, func() { _, _ = b.invoke("weread:turn-reader-page", "right") })
		size := b.ctx.Size()
		width := func() float32 { return compactWidth(size.Get().Width) }
		height := func() float32 { return min(620, size.Get().Height-120) }
		right := func() float32 {
			w := size.Get().Width
			left := float32(248)
			if w <= 1020 {
				left = 188
			}
			return max(16, min(x.Get(), w-left-width()-16))
		}
		bottom := func() float32 { return max(16, min(y.Get(), size.Get().Height-66-height()-16)) }
		var startX, startY float32
		drag := func(e ui.PointerEvent) {
			if e.Button != 0 {
				return
			}
			switch e.Kind {
			case ui.PointerPress:
				startX, startY = e.Window.X+right(), e.Window.Y+bottom()
			case ui.PointerMove:
				x.Set(startX - e.Window.X)
				y.Set(startY - e.Window.Y)
			}
		}
		ui.Column().Style(b.panel(), s.Position(s.Absolute), s.Right(right), s.Bottom(bottom), s.Width(width), s.Height(height), s.Padding(0, 4, 4, 4), s.Radius(14)).Children(func() {
			ui.Row().Style(s.Height(36), s.Padding(0, 2, 0, 10), s.Align(s.Center), s.Gap(2), s.TextColor(b.theme.Muted.Color)).Children(func() {
				ui.Text(b.t("wereadBook.weReadFallback")).Style(s.Grow(1), s.LineHeight(3), s.FontSize(12), s.FontWeight(s.Medium), s.Cursor(s.CursorGrab)).OnPointer(drag)
				b.iconButton("expand", b.t("wereadBook.readerExpand"), func() { b.setMode("full") }).Style(s.Width(26), s.Height(26))
				b.iconButton("close", b.t("wereadBook.readerClose"), func() { b.setMode("") }).Style(s.Width(26), s.Height(26))
			})
			ui.WebView(view).Style(s.Grow(1), s.MinHeight(0), s.Radius(10))
		})
	})
}
