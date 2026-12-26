//go:build !darwin && !windows

package host

import "github.com/egoist/mygo"

func installDiscussionMinimizeHook(_ *mygo.Window, _ func()) func() {
	return func() {}
}
