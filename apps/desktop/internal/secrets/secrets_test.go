package secrets

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
)

func newMockVault(backing map[string]string) (*Vault, *atomic.Int64, *sync.Mutex) {
	var mu sync.Mutex
	var reads atomic.Int64
	v := NewVault("test.service")
	v.getRaw = func(ref string) ([]byte, error) {
		reads.Add(1)
		mu.Lock()
		defer mu.Unlock()
		val, ok := backing[ref]
		if !ok {
			return nil, mygo.ErrSecretNotFound
		}
		return []byte(val), nil
	}
	v.setRaw = func(ref string, value []byte) error {
		mu.Lock()
		defer mu.Unlock()
		backing[ref] = string(value)
		return nil
	}
	v.deleteRaw = func(ref string) error {
		mu.Lock()
		defer mu.Unlock()
		delete(backing, ref)
		return nil
	}
	return v, &reads, &mu
}

func TestVaultCacheWriteThroughAndInvalidation(t *testing.T) {
	backing := map[string]string{"existing": "alpha"}
	v, reads, _ := newMockVault(backing)

	// Cold Get hits backend once; subsequent Gets are served from memory.
	got, ok, err := v.Get("existing")
	if err != nil || !ok || got != "alpha" {
		t.Fatalf("cold Get: got=%q ok=%v err=%v", got, ok, err)
	}
	for range 10 {
		got, ok, err = v.Get("existing")
		if err != nil || !ok || got != "alpha" {
			t.Fatalf("cached Get: got=%q ok=%v err=%v", got, ok, err)
		}
	}
	if reads.Load() != 1 {
		t.Fatalf("expected 1 backend read, got %d", reads.Load())
	}

	// Set updates the cache immediately (write-through).
	if err := v.Set("existing", "beta"); err != nil {
		t.Fatal(err)
	}
	got, ok, err = v.Get("existing")
	if err != nil || !ok || got != "beta" || reads.Load() != 1 {
		t.Fatalf("after Set: got=%q ok=%v err=%v reads=%d", got, ok, err, reads.Load())
	}

	// Delete removes the entry from cache so subsequent Get reloads from backend.
	if err := v.Delete("existing"); err != nil {
		t.Fatal(err)
	}
	got, ok, err = v.Get("existing")
	if err != nil || ok || got != "" {
		t.Fatalf("after Delete: got=%q ok=%v err=%v", got, ok, err)
	}
	if reads.Load() != 2 {
		t.Fatalf("expected backend reload after Delete, got %d reads", reads.Load())
	}

	// Missing entries are also cached until Set writes them.
	if _, ok, err := v.Get("existing"); err != nil || ok || reads.Load() != 2 {
		t.Fatalf("expected negative cache hit, ok=%v err=%v reads=%d", ok, err, reads.Load())
	}
	if err := v.Set("existing", "gamma"); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := v.Get("existing"); err != nil || !ok || got != "gamma" {
		t.Fatalf("after re-Set: got=%q ok=%v err=%v", got, ok, err)
	}
}

func TestVaultDoesNotCacheTransientError(t *testing.T) {
	transient := errors.New("keychain locked")
	var attempts atomic.Int64
	v := NewVault("test.service")
	v.getRaw = func(ref string) ([]byte, error) {
		if attempts.Add(1) == 1 {
			return nil, transient
		}
		return []byte("recovered"), nil
	}

	if _, _, err := v.Get("k"); !errors.Is(err, transient) {
		t.Fatalf("expected transient error, got %v", err)
	}
	got, ok, err := v.Get("k")
	if err != nil || !ok || got != "recovered" {
		t.Fatalf("expected retry to succeed, got=%q ok=%v err=%v", got, ok, err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("expected 2 backend attempts, got %d", attempts.Load())
	}
}

func TestVaultConcurrentColdGetCoalescesAndGuardsStaleWrite(t *testing.T) {
	// 1. Concurrent cold Gets coalesce into a single backend read.
	var reads atomic.Int64
	gate := make(chan struct{})
	v := NewVault("test.service")
	v.getRaw = func(ref string) ([]byte, error) {
		reads.Add(1)
		<-gate
		return []byte("shared"), nil
	}
	const n = 16
	var wg sync.WaitGroup
	wg.Add(n)
	for range n {
		go func() {
			defer wg.Done()
			got, ok, err := v.Get("k")
			if err != nil || !ok || got != "shared" {
				t.Errorf("unexpected Get result: got=%q ok=%v err=%v", got, ok, err)
			}
		}()
	}
	close(gate)
	wg.Wait()
	if reads.Load() != 1 {
		t.Fatalf("expected 1 coalesced backend read, got %d", reads.Load())
	}

	// 2. A slow Get that raced with Set must not overwrite the newer value in cache.
	inRead := make(chan struct{})
	releaseRead := make(chan struct{})
	v2 := NewVault("test.service")
	v2.getRaw = func(ref string) ([]byte, error) {
		close(inRead)
		<-releaseRead
		return []byte("stale"), nil
	}
	v2.setRaw = func(ref string, value []byte) error { return nil }

	var wg2 sync.WaitGroup
	wg2.Add(1)
	go func() {
		defer wg2.Done()
		_, _, _ = v2.Get("race")
	}()
	<-inRead
	if err := v2.Set("race", "fresh"); err != nil {
		t.Fatal(err)
	}
	close(releaseRead)
	wg2.Wait()

	got, ok, err := v2.Get("race")
	if err != nil || !ok || got != "fresh" {
		t.Fatalf("stale Get overwrote Set value: got=%q ok=%v err=%v", got, ok, err)
	}
}
