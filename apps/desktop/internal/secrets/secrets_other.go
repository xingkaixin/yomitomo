//go:build !windows

package secrets

func readLegacyWindowsKeyring(service, account string) (string, bool, error) {
	return "", false, nil
}
