package secrets

import (
	"errors"

	"github.com/egoist/mygo"
)

// Vault wraps mygo.Secrets using Yomitomo's existing Keychain/Credential Manager
// service name so secrets written by Electron (@napi-rs/keyring) remain readable.
type Vault struct {
	service string
}

func NewVault(service string) *Vault {
	return &Vault{service: service}
}

func (v *Vault) Service() string { return v.service }

func (v *Vault) Get(ref string) (string, bool, error) {
	if ref == "" {
		return "", false, nil
	}
	raw, err := mygo.Secrets.Service(v.service).Get(ref)
	if err == nil {
		return string(raw), true, nil
	}
	if !errors.Is(err, mygo.ErrSecretNotFound) {
		return "", false, err
	}
	// On Windows, @napi-rs/keyring (keyring-rs) stores generic credentials under
	// "<account>.<service>" while mygo.Secrets uses "<service>/<account>".
	legacy, ok, legacyErr := readLegacyWindowsKeyring(v.service, ref)
	if legacyErr != nil || !ok {
		return "", false, legacyErr
	}
	// Best-effort forward migration into mygo.Secrets' canonical slot.
	_ = mygo.Secrets.Service(v.service).Set(ref, []byte(legacy))
	return legacy, true, nil
}

func (v *Vault) Set(ref, value string) error {
	return mygo.Secrets.Service(v.service).Set(ref, []byte(value))
}

func (v *Vault) Delete(ref string) error {
	return mygo.Secrets.Service(v.service).Delete(ref)
}
