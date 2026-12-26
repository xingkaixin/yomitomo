//go:build windows

package secrets

import (
	"errors"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	advapi32      = syscall.NewLazyDLL("advapi32.dll")
	procCredReadW = advapi32.NewProc("CredReadW")
	procCredFree  = advapi32.NewProc("CredFree")
)

const (
	credTypeGeneric = 1
	errorNotFound   = syscall.Errno(1168)
)

type winCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        [2]uint32
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// readLegacyWindowsKeyring reads entries written by Electron's @napi-rs/keyring
// (keyring-rs target format "<account>.<service>").
func readLegacyWindowsKeyring(service, account string) (string, bool, error) {
	target, err := syscall.UTF16PtrFromString(account + "." + service)
	if err != nil {
		return "", false, err
	}
	var cred *winCredential
	r, _, callErr := procCredReadW.Call(
		uintptr(unsafe.Pointer(target)),
		credTypeGeneric,
		0,
		uintptr(unsafe.Pointer(&cred)),
	)
	if r == 0 {
		if errors.Is(callErr, errorNotFound) {
			return "", false, nil
		}
		return "", false, callErr
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))

	if cred.CredentialBlob == nil || cred.CredentialBlobSize == 0 {
		return "", true, nil
	}
	raw := unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)
	// keyring-rs stores UTF-16LE when written via set_password on Windows.
	if len(raw)%2 == 0 {
		u16 := make([]uint16, len(raw)/2)
		for i := range u16 {
			u16[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
		}
		return string(utf16.Decode(u16)), true, nil
	}
	return string(raw), true, nil
}
