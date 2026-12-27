//go:build !darwin && !linux && !windows

package host

func hostOSRelease() string    { return "unknown" }
func hostTimezoneIANA() string { return "" }
