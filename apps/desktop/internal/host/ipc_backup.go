package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (h *Host) dispatchDataAndUpdates(ctx context.Context, channel string, args []json.RawMessage) (any, error) {
	switch channel {
	case "data:paths":
		return map[string]any{
			"dataDir":      h.store.UserDataDir(),
			"logFile":      h.logPath,
			"databaseFile": h.store.Path(),
		}, nil

	case "data:open-path":
		kind, _ := decodeArg[string](args, 0)
		switch kind {
		case "logFile":
			mygo.Shell.ShowItemInFolder(h.logPath)
		case "databaseFile":
			mygo.Shell.ShowItemInFolder(h.store.Path())
		case "dataDir":
			return nil, mygo.Shell.OpenPath(h.store.UserDataDir())
		default:
			return nil, errors.New("DATA_MANAGEMENT_UNKNOWN_PATH")
		}
		return nil, nil

	case "data:database-backup":
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      mygo.CallerWindow(ctx),
			Title:       "备份数据库",
			DefaultPath: "yomitomo-backup.sqlite",
		})
		if err != nil {
			return nil, err
		}
		if dst == "" {
			return map[string]any{"canceled": true}, nil
		}
		if err := h.store.BackupDatabase(ctx, dst); err != nil {
			return nil, err
		}
		return map[string]any{"canceled": false, "filePath": dst}, nil

	case "data:database-restore", "data:full-restore", "data:full-backup":
		full := channel != "data:database-restore"
		create := channel == "data:full-backup"
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: mygo.CallerWindow(ctx), Directory: full, CreateDirectories: create,
		})
		if err != nil {
			return nil, err
		}
		if len(paths) == 0 {
			return map[string]any{"canceled": true}, nil
		}
		if create {
			if isInsideDir(paths[0], h.store.UserDataDir()) {
				return nil, errors.New("DATA_MANAGEMENT_BACKUP_INSIDE_DATA_DIRECTORY")
			}
			if !h.maintenance.TryLock() {
				return nil, errors.New("DATA_MANAGEMENT_DATABASE_BUSY")
			}
			defer h.maintenance.Unlock()
			dst, err := h.writeFullBackup(ctx, paths[0])
			if err != nil {
				return nil, err
			}
			return map[string]any{"canceled": false, "filePath": dst}, nil
		}
		return h.restoreBackup(ctx, paths[0], full)

	case "log:path":
		return h.logPath, nil
	case "log:read":
		b, err := os.ReadFile(h.logPath)
		if err != nil {
			return "", nil
		}
		return string(b), nil
	case "log:clear":
		_ = os.WriteFile(h.logPath, nil, 0o644)
		return nil, nil

	// ── Auto-Updates (MyGo Updater) ─────────────────────────────────────────
	case "updates:get-status":
		h.mu.Lock()
		st := h.updateState
		h.mu.Unlock()
		return st, nil

	case "updates:check":
		if !mygo.App.IsPackaged() {
			return h.setUpdateState(map[string]any{
				"status":         "not-available",
				"currentVersion": AppVersion,
				"checkedAt":      store.NowISO(),
			}), nil
		}
		info, err := mygo.Updater.Check(ctx)
		if err != nil {
			return h.setUpdateState(map[string]any{
				"status":         "error",
				"currentVersion": AppVersion,
				"message":        err.Error(),
			}), nil
		}
		if info == nil {
			return h.setUpdateState(map[string]any{
				"status":         "not-available",
				"currentVersion": AppVersion,
				"checkedAt":      store.NowISO(),
			}), nil
		}
		h.mu.Lock()
		h.pendingUpdate = info
		h.mu.Unlock()
		return h.setUpdateState(map[string]any{
			"status":           "available",
			"currentVersion":   AppVersion,
			"availableVersion": info.Version,
			"releaseDate":      info.Date.Format("2006-01-02T15:04:05Z"),
			"checkedAt":        store.NowISO(),
		}), nil

	case "updates:download":
		h.mu.Lock()
		up := h.pendingUpdate
		h.mu.Unlock()
		if up != nil {
			go func() {
				err := up.Install(context.Background(), func(downloaded, total int64) {
					pct := 0.0
					if total > 0 {
						pct = float64(downloaded) * 100 / float64(total)
					}
					h.setUpdateState(map[string]any{
						"status":           "downloading",
						"currentVersion":   AppVersion,
						"availableVersion": up.Version,
						"progress": map[string]any{
							"percent":        pct,
							"transferred":    downloaded,
							"total":          total,
							"bytesPerSecond": 0,
						},
					})
				})
				if err != nil {
					h.setUpdateState(map[string]any{
						"status":           "download-error",
						"currentVersion":   AppVersion,
						"availableVersion": up.Version,
						"message":          err.Error(),
					})
				}
			}()
			return h.setUpdateState(map[string]any{
				"status":           "downloading",
				"currentVersion":   AppVersion,
				"availableVersion": up.Version,
			}), nil
		}
		return h.setUpdateState(map[string]any{
			"status":         "downloaded",
			"currentVersion": AppVersion,
		}), nil

	case "updates:install":
		return h.setUpdateState(map[string]any{
			"status":         "idle",
			"currentVersion": AppVersion,
		}), nil

	case "updates:simulate-available":
		return h.setUpdateState(map[string]any{
			"status":           "available",
			"currentVersion":   AppVersion,
			"availableVersion": AppVersion,
			"checkedAt":        store.NowISO(),
			"trigger":          "manual",
			"simulation":       "development",
		}), nil

	default:
		return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "unhandled data/updates channel: " + channel}
	}
}

func (h *Host) setUpdateState(next map[string]any) map[string]any {
	h.mu.Lock()
	h.updateState = next
	h.mu.Unlock()
	h.emitMain(evUpdatesStatus, next)
	return next
}

func (h *Host) handleSaveMarkdownFile(ctx context.Context, args []json.RawMessage) (any, error) {
	input, err := decodeArg[struct {
		DefaultFileName string `json:"defaultFileName"`
		Content         string `json:"content"`
	}](args, 0)
	if err != nil {
		return nil, err
	}
	name := input.DefaultFileName
	if name == "" {
		name = "yomitomo-export.md"
	}
	dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      mygo.CallerWindow(ctx),
		Title:       "导出 Markdown",
		DefaultPath: name,
	})
	if err != nil || dst == "" {
		return map[string]any{"canceled": true}, nil
	}
	if err := os.WriteFile(dst, []byte(input.Content), 0o644); err != nil {
		return nil, err
	}
	return map[string]any{"canceled": false, "filePath": dst}, nil
}

type backupManifestFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type backupManifest struct {
	Format    string               `json:"format"`
	Version   int                  `json:"version"`
	CreatedAt string               `json:"createdAt"`
	Files     []backupManifestFile `json:"files"`
}

func isInsideDir(targetPath, dirPath string) bool {
	absTarget, err1 := filepath.EvalSymlinks(targetPath)
	absDir, err2 := filepath.EvalSymlinks(dirPath)
	if err1 != nil || err2 != nil {
		return true
	}
	rel, err := filepath.Rel(absDir, absTarget)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

var assetDirectories = []string{"ebooks", "pdf", "assets/pdf-thumbs"}
var backupAsset = regexp.MustCompile(`^(?:ebooks/[A-Za-z0-9_-]+\.(?:epub|mobi|azw3)|pdf/[A-Za-z0-9_-]+\.pdf|assets/pdf-thumbs/[A-Za-z0-9_-]+\.jpg)$`)
var invalidFullBackup = errors.New("DATA_MANAGEMENT_INVALID_FULL_BACKUP")

func backupName() string {
	return "yomitomo-backup-" + strings.NewReplacer(":", "-", ".", "-").Replace(store.NowISO()) + "-" + store.RandomID("b")[2:10]
}

func copyAndHash(src *os.Root, name, dst string) (string, error) {
	info, err := src.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return "", invalidFullBackup
	}
	file, err := src.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	digest := sha256.New()
	var writer io.Writer = digest
	var out *os.File
	if dst != "" {
		out, err = os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return "", err
		}
		writer = io.MultiWriter(out, digest)
	}
	_, err = io.Copy(writer, file)
	if out != nil {
		err = errors.Join(err, out.Close())
	}
	return hex.EncodeToString(digest.Sum(nil)), err
}

func (h *Host) writeFullBackup(ctx context.Context, parent string) (string, error) {
	stage, err := os.MkdirTemp(parent, ".backup-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	dbPath := filepath.Join(stage, store.DBFileName)
	if err := h.store.BackupDatabase(ctx, dbPath); err != nil {
		return "", err
	}
	if err := store.PrepareBackup(ctx, dbPath, true); err != nil {
		return "", err
	}
	staged, err := os.OpenRoot(stage)
	if err != nil {
		return "", err
	}
	hash, err := copyAndHash(staged, store.DBFileName, "")
	staged.Close()
	if err != nil {
		return "", err
	}
	manifest := backupManifest{Format: "yomitomo-backup", Version: 1, CreatedAt: store.NowISO(), Files: []backupManifestFile{{Path: store.DBFileName, SHA256: hash}}}
	data, err := os.OpenRoot(h.store.UserDataDir())
	if err != nil {
		return "", err
	}
	defer data.Close()
	for _, dir := range assetDirectories {
		if err := os.MkdirAll(filepath.Join(stage, dir), 0700); err != nil {
			return "", err
		}
		info, err := data.Lstat(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.IsDir() {
			return "", invalidFullBackup
		}
		entries, err := fs.ReadDir(data.FS(), dir)
		if err != nil {
			return "", err
		}
		for _, entry := range entries {
			name := dir + "/" + entry.Name()
			if !backupAsset.MatchString(name) {
				continue
			}
			hash, err := copyAndHash(data, name, filepath.Join(stage, name))
			if err != nil {
				return "", err
			}
			manifest.Files = append(manifest.Files, backupManifestFile{Path: name, SHA256: hash})
		}
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(stage, "manifest.json"), raw, 0600); err != nil {
		return "", err
	}
	target := filepath.Join(parent, backupName())
	return target, os.Rename(stage, target)
}

func stageFullBackup(source, stage string) error {
	root, err := os.OpenRoot(source)
	if err != nil {
		return invalidFullBackup
	}
	defer root.Close()
	raw, err := root.ReadFile("manifest.json")
	var manifest backupManifest
	if err != nil || json.Unmarshal(raw, &manifest) != nil || manifest.Format != "yomitomo-backup" || manifest.Version != 1 {
		return invalidFullBackup
	}
	if _, err := time.Parse(time.RFC3339, manifest.CreatedAt); err != nil {
		return invalidFullBackup
	}
	for _, dir := range assetDirectories {
		if err := os.MkdirAll(filepath.Join(stage, dir), 0700); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, file := range manifest.Files {
		if seen[file.Path] || file.Path != store.DBFileName && !backupAsset.MatchString(file.Path) {
			return invalidFullBackup
		}
		seen[file.Path] = true
		sum, err := copyAndHash(root, file.Path, filepath.Join(stage, file.Path))
		if err != nil {
			return err
		}
		if sum != file.SHA256 {
			return errors.New("DATA_MANAGEMENT_BACKUP_CHECKSUM_FAILED")
		}
	}
	if !seen[store.DBFileName] {
		return invalidFullBackup
	}
	return nil
}

func (h *Host) restoreBackup(ctx context.Context, source string, full bool) (map[string]any, error) {
	if h.store.IsDatabaseFile(source) {
		return nil, errors.New("DATA_MANAGEMENT_RESTORE_SOURCE_IS_CURRENT_DATABASE")
	}
	parent := filepath.Join(h.store.UserDataDir(), "backups")
	if err := os.MkdirAll(parent, 0700); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(parent, ".restore-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	dbPath := filepath.Join(stage, store.DBFileName)
	if full {
		if err := stageFullBackup(source, stage); err != nil {
			return nil, err
		}
	} else {
		root, err := os.OpenRoot(filepath.Dir(source))
		if err != nil {
			return nil, err
		}
		_, err = copyAndHash(root, filepath.Base(source), dbPath)
		root.Close()
		if err != nil {
			return nil, err
		}
	}
	if err := store.PrepareBackup(ctx, dbPath, full); err != nil {
		return nil, err
	}
	if !h.maintenance.TryLock() {
		return nil, errors.New("DATA_MANAGEMENT_DATABASE_BUSY")
	}
	defer h.maintenance.Unlock()
	h.mu.Lock()
	busy := len(h.streamCancels) > 0 || len(h.importCancels) > 0
	h.mu.Unlock()
	if busy || len(h.assistant.ListActiveRuns("")) > 0 || h.store.ReadOnly() {
		return nil, errors.New("DATA_MANAGEMENT_DATABASE_BUSY")
	}
	backupPath := filepath.Join(parent, backupName()+".sqlite")
	if full {
		backupPath, err = h.writeFullBackup(ctx, parent)
	} else {
		err = h.store.BackupDatabase(ctx, backupPath)
	}
	if err != nil {
		return nil, err
	}
	st, err := h.installBackup(ctx, stage, full)
	if err != nil {
		return nil, err
	}
	h.closeAllAnnotationWindows()
	h.assistant.TextStore().ClearCache()
	h.memory.ClearSessions()
	h.configureWeReadAutoSync()
	h.broadcastAll(evStoreUpdated, st)
	return map[string]any{"canceled": false, "backupPath": backupPath, "store": st}, nil
}

func (h *Host) installBackup(ctx context.Context, stage string, full bool) (store.DesktopStore, error) {
	var empty store.DesktopStore
	old, err := os.MkdirTemp(filepath.Dir(stage), ".previous-")
	if err != nil {
		return empty, err
	}
	if err := h.store.Close(); err != nil {
		_ = os.Remove(old)
		_ = h.store.Reopen(context.Background())
		return empty, err
	}
	type move struct{ from, to string }
	var moved []move
	rename := func(from, to string) error {
		if err := os.MkdirAll(filepath.Dir(to), 0700); err != nil {
			return err
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
		moved = append(moved, move{from, to})
		return nil
	}
	rollback := func(cause error) (store.DesktopStore, error) {
		_ = h.store.Close()
		var failed bool
		for i := len(moved) - 1; i >= 0; i-- {
			if err := os.Rename(moved[i].to, moved[i].from); err != nil {
				failed = true
			}
		}
		if failed || h.store.Reopen(context.Background()) != nil {
			return empty, errors.New("DATA_MANAGEMENT_RESTORE_ROLLBACK_FAILED")
		}
		_ = os.RemoveAll(old)
		return empty, cause
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		path := h.store.Path() + suffix
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			continue
		}
		if err := rename(path, filepath.Join(old, store.DBFileName+suffix)); err != nil {
			return rollback(err)
		}
	}
	if err := rename(filepath.Join(stage, store.DBFileName), h.store.Path()); err != nil {
		return rollback(err)
	}
	dirs := []string{"assistant-sessions"}
	if full {
		dirs = append(dirs, assetDirectories...)
	}
	for _, dir := range dirs {
		current := filepath.Join(h.store.UserDataDir(), dir)
		if _, err := os.Lstat(current); !os.IsNotExist(err) {
			if err := rename(current, filepath.Join(old, dir)); err != nil {
				return rollback(err)
			}
		}
		if dir != "assistant-sessions" {
			if err := rename(filepath.Join(stage, dir), current); err != nil {
				return rollback(err)
			}
		}
	}
	if err := h.store.Reopen(ctx); err != nil {
		return rollback(err)
	}
	st, err := h.store.ReadFullStore(ctx)
	if err != nil {
		return rollback(err)
	}
	_ = os.RemoveAll(old)
	return st, nil
}
