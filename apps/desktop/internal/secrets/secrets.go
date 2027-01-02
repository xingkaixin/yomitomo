package secrets

import (
	"errors"
	"sync"

	"github.com/egoist/mygo"
)

type vaultEntry struct {
	value string
	found bool
}

type inflightGet struct {
	done  chan struct{}
	value string
	found bool
	err   error
}

// Vault wraps mygo.Secrets using Yomitomo's existing Keychain/Credential Manager
// service name so secrets written by Electron (@napi-rs/keyring) remain readable.
type Vault struct {
	service string

	mu       sync.RWMutex
	gen      uint64
	cache    map[string]vaultEntry
	inflight map[string]*inflightGet

	getRaw    func(ref string) ([]byte, error)
	setRaw    func(ref string, value []byte) error
	deleteRaw func(ref string) error
}

func NewVault(service string) *Vault {
	return &Vault{
		service: service,
		cache:   map[string]vaultEntry{},
	}
}

func (v *Vault) Service() string { return v.service }

func (v *Vault) readBackend(ref string) ([]byte, error) {
	if v.getRaw != nil {
		return v.getRaw(ref)
	}
	return mygo.Secrets.Service(v.service).Get(ref)
}

func (v *Vault) writeBackend(ref string, value []byte) error {
	if v.setRaw != nil {
		return v.setRaw(ref, value)
	}
	return mygo.Secrets.Service(v.service).Set(ref, value)
}

func (v *Vault) deleteBackend(ref string) error {
	if v.deleteRaw != nil {
		return v.deleteRaw(ref)
	}
	return mygo.Secrets.Service(v.service).Delete(ref)
}

func (v *Vault) Get(ref string) (string, bool, error) {
	if ref == "" {
		return "", false, nil
	}

	v.mu.RLock()
	if entry, ok := v.cache[ref]; ok {
		v.mu.RUnlock()
		return entry.value, entry.found, nil
	}
	v.mu.RUnlock()

	// Coalesce concurrent cold lookups so parallel callers don't fan out into OS keyring IPC.
	v.mu.Lock()
	if entry, ok := v.cache[ref]; ok {
		v.mu.Unlock()
		return entry.value, entry.found, nil
	}
	if call, ok := v.inflight[ref]; ok {
		v.mu.Unlock()
		<-call.done
		return call.value, call.found, call.err
	}
	call := &inflightGet{done: make(chan struct{})}
	if v.inflight == nil {
		v.inflight = map[string]*inflightGet{}
	}
	v.inflight[ref] = call
	gen := v.gen
	v.mu.Unlock()

	val, found, err := v.loadFromOS(ref)
	call.value, call.found, call.err = val, found, err

	v.mu.Lock()
	if v.inflight[ref] == call {
		delete(v.inflight, ref)
	}
	// Skip caching if a concurrent Set/Delete happened while the OS read was in flight.
	if err == nil && v.gen == gen {
		if v.cache == nil {
			v.cache = map[string]vaultEntry{}
		}
		v.cache[ref] = vaultEntry{value: val, found: found}
	}
	v.mu.Unlock()
	close(call.done)

	return val, found, err
}

func (v *Vault) loadFromOS(ref string) (string, bool, error) {
	raw, err := v.readBackend(ref)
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
	_ = v.writeBackend(ref, []byte(legacy))
	return legacy, true, nil
}

func (v *Vault) Set(ref, value string) error {
	if err := v.writeBackend(ref, []byte(value)); err != nil {
		v.mu.Lock()
		v.gen++
		delete(v.cache, ref)
		delete(v.inflight, ref)
		v.mu.Unlock()
		return err
	}
	v.mu.Lock()
	v.gen++
	if v.cache == nil {
		v.cache = map[string]vaultEntry{}
	}
	v.cache[ref] = vaultEntry{value: value, found: true}
	delete(v.inflight, ref)
	v.mu.Unlock()
	return nil
}

func (v *Vault) Delete(ref string) error {
	v.mu.Lock()
	v.gen++
	delete(v.cache, ref)
	delete(v.inflight, ref)
	v.mu.Unlock()

	err := v.deleteBackend(ref)

	v.mu.Lock()
	v.gen++
	delete(v.cache, ref)
	delete(v.inflight, ref)
	v.mu.Unlock()
	return err
}
