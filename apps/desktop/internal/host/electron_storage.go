package host

import (
	"bytes"
	"context"
	"encoding/binary"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
	"github.com/syndtr/goleveldb/leveldb/util"
)

func (d *DesktopIPC) ElectronReaderStorage(ctx context.Context) (map[string]string, error) {
	if d.host.isAppLocked(ctx) {
		return nil, nil
	}
	return d.host.cachedElectronStorage()
}

func (h *Host) cachedElectronStorage() (map[string]string, error) {
	dir := filepath.Join(h.store.UserDataDir(), "Local Storage", "leveldb")
	h.electronStorageMu.Lock()
	defer h.electronStorageMu.Unlock()
	if h.electronStorageLoaded && h.electronStorageDir == dir {
		return maps.Clone(h.electronStorage), nil
	}
	entries, err := readElectronStorage(dir)
	if err != nil {
		return nil, err
	}
	h.electronStorageDir = dir
	h.electronStorage = entries
	h.electronStorageLoaded = true
	return maps.Clone(entries), nil
}

func readElectronStorage(dir string) (map[string]string, error) {
	entries := map[string]string{}
	if _, err := os.Stat(filepath.Join(dir, "CURRENT")); os.IsNotExist(err) {
		return entries, nil
	}
	db, err := leveldb.OpenFile(dir, &opt.Options{ReadOnly: true, ErrorIfMissing: true})
	if err != nil {
		return nil, err
	}
	defer db.Close()
	prefix := []byte("_file://\x00")
	it := db.NewIterator(util.BytesPrefix(prefix), nil)
	defer it.Release()
	for it.Next() {
		key, _ := chromiumString(bytes.TrimPrefix(it.Key(), prefix))
		switch key {
		case "yomitomo.desktop.readerSettings", "yomitomo.desktop.readerBackgroundsByTone", "yomitomo.desktop.pdfEyeCareMode":
		default:
			if !strings.HasPrefix(key, "annotation-distillation-draft:") {
				continue
			}
		}
		if value, ok := chromiumString(it.Value()); ok {
			entries[key] = value
		}
	}
	return entries, it.Error()
}

// Chromium prefixes DOM strings with 0 for UTF-16LE or 1 for Latin-1.
func chromiumString(raw []byte) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	data := raw[1:]
	switch raw[0] {
	case 0:
		if len(data)%2 != 0 {
			return "", false
		}
		units := make([]uint16, len(data)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(data[2*i:])
		}
		return string(utf16.Decode(units)), true
	case 1:
		ascii := true
		for _, b := range data {
			if b >= 0x80 {
				ascii = false
				break
			}
		}
		if ascii {
			return string(data), true
		}
		var value strings.Builder
		value.Grow(len(data))
		for _, b := range data {
			value.WriteRune(rune(b))
		}
		return value.String(), true
	default:
		return "", false
	}
}
