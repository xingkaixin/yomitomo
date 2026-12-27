package reader

import (
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type annotationWindowKey struct {
	id, route string
}

type annotationWindows struct {
	reader *ui.Context
	main   *mygo.Window
	open   map[annotationWindowKey]*mygo.Window
	docked *ui.Signal[[]string]
	locked *ui.Signal[bool]
	lock   func()
}

func (v *View) SetLock(locked *ui.Signal[bool], lock func()) {
	v.windows.locked, v.windows.lock = locked, lock
}

func (v *View) annotationWindows() {
	w := &v.windows
	w.reader, w.main = ui.Current(), mygo.CurrentWindow()
	w.open = make(map[annotationWindowKey]*mygo.Window)
	w.docked = ui.NewSignalFunc([]string(nil), slices.Equal[[]string])
	if w.locked == nil {
		w.locked = ui.NewSignal(false)
	}
	ui.OnCleanup(func() {
		for _, win := range w.open {
			win.Close()
		}
	})
	ui.Watch(w.locked.Get, func(locked, _ bool) {
		for key, win := range w.open {
			if locked {
				win.Hide()
			} else if key.route != "annotation-discussion" || !slices.Contains(w.docked.Peek(), key.id) {
				win.Show()
			}
		}
		if locked && len(w.open) > 0 {
			w.main.Focus()
		}
	})
	ui.WatchFunc(v.marks.Get, func(marks, _ []mark) {
		for key, win := range w.open {
			if !slices.ContainsFunc(marks, func(m mark) bool { return m.record.ID == key.id }) {
				win.Close()
			}
		}
	}, nil)
	v.capsules()
}

func (w *annotationWindows) undock(id string) {
	if i := slices.Index(w.docked.Peek(), id); i >= 0 {
		w.docked.Set(slices.Delete(slices.Clone(w.docked.Peek()), i, i+1))
	}
}

func (w *annotationWindows) dock(id string) {
	win := w.open[annotationWindowKey{id, "annotation-discussion"}]
	if win == nil || slices.Contains(w.docked.Peek(), id) {
		return
	}
	win.Hide()
	w.docked.Set(append(slices.Clone(w.docked.Peek()), id))
	if !w.locked.Peek() {
		w.main.Show()
		w.main.Focus()
	}
}

func (v *View) openDiscussion(id string) {
	title := strings.Join(strings.Fields(v.findMark(id).anchor.Exact), " ")
	if title == "" {
		title = v.opts.Article.Title
	}
	v.active.Set(id)
	v.openAnnotationWindow(annotationWindowKey{id, "annotation-discussion"}, v.words.T("discussion.windowTitle", "title", title), func() { v.thread(id) })
}

func (v *View) openAnnotationWindow(key annotationWindowKey, title string, show func()) {
	w := &v.windows
	if w.locked.Peek() {
		return
	}
	win := w.open[key]
	discussion := key.route == "annotation-discussion"
	if discussion {
		w.undock(key.id)
	}
	if win == nil {
		var minimize func()
		if discussion {
			minimize = func() { w.reader.Post(func() { w.dock(key.id) }) }
		}
		win = v.opts.NewAnnotationWindow(key.route, title, func() {
			ctx := ui.Current()
			ui.Watch(w.locked.Get, func(locked, _ bool) {
				label := title
				if locked {
					label = v.words.T("appLock.title")
				}
				mygo.CurrentWindow().SetTitle(label)
			})
			if w.lock != nil {
				ui.Watch(func() bool { return ctx.KeyDown(ui.KeyL) && ctx.Modifiers() == ui.Cmd }, func(down, _ bool) {
					if down {
						w.reader.Post(w.lock)
					}
				})
			}
			ui.Shortcut(ui.Cmd, ui.KeyW, func() { mygo.CurrentWindow().Close() })
			if discussion {
				ui.Shortcut(ui.Cmd, ui.KeyM, minimize)
			}
			t := v.theme
			surface := t.Background.Color
			if !discussion {
				surface = t.Desk.Color
			}
			ui.Column().Hidden(w.locked).AccessHidden(w.locked).IgnoreInput(w.locked).
				Style(s.Width(s.Fill), s.Height(s.Fill), s.Font(t.UI), s.FontSize(14), s.Background(surface), s.TextColor(t.Ink.Color), s.CaretColor(t.Ink.Color)).Children(show)
		}, minimize)
		w.open[key] = win
		win.OnClosed(func() {
			w.reader.Post(func() {
				delete(w.open, key)
				if discussion {
					w.undock(key.id)
				}
			})
		})
	}
	if win.IsMinimized() {
		win.Restore()
	}
	win.Show()
	win.Focus()
}
