//go:build darwin

package host

import (
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

const (
	nsWindowMiniaturizeButton     uintptr = 1
	nsWindowAnimationBehaviorNone int64   = 2
)

var (
	minBridgeOnce sync.Once
	minBridgeCls  objc.Class
	minBridgeMu   sync.Mutex
	minCallbacks  = map[objc.ID]func(){}

	selAlloc                = objc.RegisterName("alloc")
	selInit                 = objc.RegisterName("init")
	selRelease              = objc.RegisterName("release")
	selStandardWindowButton = objc.RegisterName("standardWindowButton:")
	selTarget               = objc.RegisterName("target")
	selAction               = objc.RegisterName("action")
	selSetTarget            = objc.RegisterName("setTarget:")
	selSetAction            = objc.RegisterName("setAction:")
	selAnimationBehavior    = objc.RegisterName("animationBehavior")
	selSetAnimationBehavior = objc.RegisterName("setAnimationBehavior:")
	selHandleMinimize       = objc.RegisterName("yomitomoHandleMinimize:")
)

func ensureMinimizeBridgeClass() objc.Class {
	minBridgeOnce.Do(func() {
		cls, err := objc.RegisterClass(
			"YomitomoDiscussionMinimizeBridge",
			objc.GetClass("NSObject"),
			nil,
			nil,
			[]objc.MethodDef{
				{
					Cmd: selHandleMinimize,
					Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
						minBridgeMu.Lock()
						cb := minCallbacks[self]
						minBridgeMu.Unlock()
						if cb != nil {
							go cb()
						}
					},
				},
			},
		)
		if err == nil {
			minBridgeCls = cls
		}
	})
	return minBridgeCls
}

// installDiscussionMinimizeHook intercepts the macOS yellow minimize button on
// discussion windows so clicking it docks into the reading surface's corner stack
// instead of miniaturizing into the macOS Dock.
func installDiscussionMinimizeHook(win *mygo.Window, onMinimize func()) func() {
	if win == nil || onMinimize == nil {
		return func() {}
	}
	var (
		installed        bool
		bridge           objc.ID
		btn              objc.ID
		nsWin            objc.ID
		origTarget       objc.ID
		origAction       objc.SEL
		origAnimBehavior int64
	)

	mygo.RunOnMain(func() {
		handle := win.NativeHandle()
		if handle == 0 {
			return
		}
		cls := ensureMinimizeBridgeClass()
		if cls == 0 {
			return
		}
		nsWin = objc.ID(handle)
		btn = nsWin.Send(selStandardWindowButton, nsWindowMiniaturizeButton)
		if btn == 0 {
			return
		}
		origTarget = btn.Send(selTarget)
		origAction = objc.Send[objc.SEL](btn, selAction)
		origAnimBehavior = objc.Send[int64](nsWin, selAnimationBehavior)

		bridge = objc.ID(cls).Send(selAlloc).Send(selInit)
		if bridge == 0 {
			return
		}
		minBridgeMu.Lock()
		minCallbacks[bridge] = onMinimize
		minBridgeMu.Unlock()

		// Suppress AppKit's default fade/scale animation so the reader's custom morph owns it.
		nsWin.Send(selSetAnimationBehavior, nsWindowAnimationBehaviorNone)
		btn.Send(selSetTarget, bridge)
		btn.Send(selSetAction, selHandleMinimize)
		installed = true
	})

	var cleanupOnce sync.Once
	return func() {
		cleanupOnce.Do(func() {
			if !installed {
				return
			}
			minBridgeMu.Lock()
			delete(minCallbacks, bridge)
			minBridgeMu.Unlock()
			mygo.RunOnMain(func() {
				if btn != 0 && btn.Send(selTarget) == bridge {
					btn.Send(selSetTarget, origTarget)
					btn.Send(selSetAction, origAction)
				}
				if nsWin != 0 {
					nsWin.Send(selSetAnimationBehavior, origAnimBehavior)
				}
				if bridge != 0 {
					bridge.Send(selRelease)
				}
			})
		})
	}
}
