//go:build darwin || linux

package host

import (
	"bytes"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

func hostOSRelease() string {
	var u unix.Utsname
	if err := unix.Uname(&u); err != nil {
		return "unknown"
	}
	raw := make([]byte, 0, len(u.Release))
	for _, b := range u.Release {
		if b == 0 {
			break
		}
		raw = append(raw, byte(b))
	}
	if v := strings.TrimSpace(string(bytes.TrimSpace(raw))); v != "" {
		return v
	}
	return "unknown"
}

func hostTimezoneIANA() string {
	if tz := strings.TrimSpace(os.Getenv("TZ")); tz != "" && !strings.HasPrefix(tz, ":") && strings.Contains(tz, "/") {
		return tz
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if idx := strings.Index(target, "zoneinfo/"); idx >= 0 {
			if tz := strings.TrimSpace(target[idx+len("zoneinfo/"):]); tz != "" {
				return tz
			}
		}
	}
	return ""
}
