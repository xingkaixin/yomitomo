//go:build windows

package host

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

func hostOSRelease() string {
	v := windows.RtlGetVersion()
	if v == nil {
		return "unknown"
	}
	return fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}

func hostTimezoneIANA() string {
	if tz := strings.TrimSpace(os.Getenv("TZ")); tz != "" && strings.Contains(tz, "/") {
		return tz
	}
	return ""
}
