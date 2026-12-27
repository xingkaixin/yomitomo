//go:build windows

package host

import (
	"sync"
	"syscall"

	"github.com/egoist/mygo"
)

const (
	wmSysCommand  = 0x0112
	wmNCDestroy   = 0x0082
	scMinimize    = 0xF020
	minSubclassID = uintptr(0x594D)
)

var (
	comctl32            = syscall.NewLazyDLL("comctl32.dll")
	procSetWinSubclass  = comctl32.NewProc("SetWindowSubclass")
	procRemoveSubclass  = comctl32.NewProc("RemoveWindowSubclass")
	procDefSubclassProc = comctl32.NewProc("DefSubclassProc")

	winMinMu        sync.Mutex
	winMinCallbacks = map[uintptr]func(){}
	winMinProc      uintptr
)

func init() {
	winMinProc = syscall.NewCallback(discussionSubclassProc)
}

func discussionSubclassProc(hwnd, msg, wParam, lParam, subclassID, refData uintptr) uintptr {
	if msg == wmSysCommand && (wParam&0xFFF0) == scMinimize {
		winMinMu.Lock()
		cb := winMinCallbacks[hwnd]
		winMinMu.Unlock()
		if cb != nil {
			go cb()
			return 0
		}
	}
	if msg == wmNCDestroy {
		_, _, _ = procRemoveSubclass.Call(hwnd, winMinProc, minSubclassID)
		winMinMu.Lock()
		delete(winMinCallbacks, hwnd)
		winMinMu.Unlock()
	}
	ret, _, _ := procDefSubclassProc.Call(hwnd, msg, wParam, lParam)
	return ret
}

func installDiscussionMinimizeHook(win *mygo.Window, onMinimize func()) func() {
	if win == nil || onMinimize == nil {
		return func() {}
	}
	var hwnd uintptr
	var installed bool
	mygo.RunOnMain(func() {
		hwnd = win.NativeHandle()
		if hwnd == 0 {
			return
		}
		winMinMu.Lock()
		winMinCallbacks[hwnd] = onMinimize
		winMinMu.Unlock()
		r, _, _ := procSetWinSubclass.Call(hwnd, winMinProc, minSubclassID, 0)
		if r == 0 {
			winMinMu.Lock()
			delete(winMinCallbacks, hwnd)
			winMinMu.Unlock()
			return
		}
		installed = true
	})

	var once sync.Once
	return func() {
		once.Do(func() {
			if !installed || hwnd == 0 {
				return
			}
			winMinMu.Lock()
			delete(winMinCallbacks, hwnd)
			winMinMu.Unlock()
			mygo.RunOnMain(func() {
				_, _, _ = procRemoveSubclass.Call(hwnd, winMinProc, minSubclassID)
			})
		})
	}
}
