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
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	backupCopyBufferSize = 256 << 10
	backupCopyMaxWorkers = 4
)

var databaseFilters = []mygo.FileFilter{{Name: "SQLite", Extensions: []string{"sqlite", "db"}}}

func (h *Host) dispatchData(ctx context.Context, channel string, args []json.RawMessage) (any, error) {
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
		docs, _ := mygo.App.Path(mygo.PathDocuments)
		label := nativeLabels(mygo.App.Locale())
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      h.callerOrMainWindow(ctx),
			Title:       label("备份 Yomitomo 数据库", "Yomitomo データベースをバックアップ", "Back up Yomitomo database"),
			DefaultPath: filepath.Join(docs, "yomitomo-backup-"+time.Now().UTC().Format("2006-01-02-15-04-05")+".sqlite"),
			Filters:     databaseFilters,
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
		label := nativeLabels(mygo.App.Locale())
		opts := mygo.OpenDialogOptions{Parent: h.callerOrMainWindow(ctx), Directory: full}
		if full {
			opts.DefaultPath, _ = mygo.App.Path(mygo.PathDocuments)
			opts.CreateDirectories = true
			opts.Title = label("选择 Yomitomo 完整备份文件夹", "Yomitomo の完全バックアップフォルダを選択", "Choose a complete Yomitomo backup folder")
			if create {
				opts.Title = label("选择完整备份的保存位置", "完全バックアップの保存先を選択", "Choose where to save a complete backup")
			}
		} else {
			opts.DefaultPath = filepath.Dir(h.store.Path())
			opts.Filters = databaseFilters
			opts.Title = label("恢复 Yomitomo 数据库", "Yomitomo データベースを復元", "Restore Yomitomo database")
		}
		paths, err := mygo.Dialog.Open(opts)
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
		h.logMu.Lock()
		defer h.logMu.Unlock()
		b, err := os.ReadFile(h.logPath)
		if os.IsNotExist(err) {
			return "", nil
		}
		return string(b), err
	case "log:clear":
		h.logMu.Lock()
		defer h.logMu.Unlock()
		return nil, os.WriteFile(h.logPath, nil, 0600)

	default:
		return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "unhandled data channel: " + channel}
	}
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
	docs, _ := mygo.App.Path(mygo.PathDocuments)
	dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      h.callerOrMainWindow(ctx),
		DefaultPath: filepath.Join(docs, filepath.Base(name)),
		Filters:     []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md"}}},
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

func backupWorkerCount(items int) int {
	n := min(backupCopyMaxWorkers, max(1, runtime.GOMAXPROCS(0)))
	if items < n {
		return max(1, items)
	}
	return n
}

func copyAndHash(src *os.Root, name, dst string) (string, error) {
	return copyAndHashBuf(src, name, dst, make([]byte, backupCopyBufferSize))
}

func copyAndHashBuf(src *os.Root, name, dst string, buf []byte) (string, error) {
	info, err := src.Lstat(name)
	if err != nil {
		if os.IsNotExist(err) {
			return "", err
		}
		return "", invalidFullBackup
	}
	if !info.Mode().IsRegular() {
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
	_, err = io.CopyBuffer(writer, file, buf)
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

	// Hold exclusive maintenance lock only while snapshotting SQLite so normal IPCs
	// stay available during VACUUM/integrity_check and multi-GB asset copying.
	if !h.maintenance.TryLock() {
		return "", errors.New("DATA_MANAGEMENT_DATABASE_BUSY")
	}
	err = h.store.BackupDatabase(ctx, dbPath)
	h.maintenance.Unlock()
	if err != nil {
		return "", err
	}

	// Keep a shared RLock across asset reads so restoreBackup cannot swap asset
	// directories out from under the backup while normal RLock IPCs still proceed.
	if !h.maintenance.TryRLock() {
		return "", errors.New("DATA_MANAGEMENT_DATABASE_BUSY")
	}
	defer h.maintenance.RUnlock()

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

	var assetNames []string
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
			if backupAsset.MatchString(name) {
				assetNames = append(assetNames, name)
			}
		}
	}

	if len(assetNames) > 0 {
		type assetResult struct {
			file    backupManifestFile
			skipped bool
		}
		results := make([]assetResult, len(assetNames))
		var (
			nextIdx  atomic.Int64
			failed   atomic.Bool
			errMu    sync.Mutex
			firstErr error
			wg       sync.WaitGroup
		)
		setErr := func(e error) {
			errMu.Lock()
			if firstErr == nil {
				firstErr = e
			}
			errMu.Unlock()
			failed.Store(true)
		}
		workers := backupWorkerCount(len(assetNames))
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				buf := make([]byte, backupCopyBufferSize)
				for {
					if failed.Load() {
						return
					}
					i := int(nextIdx.Add(1) - 1)
					if i >= len(assetNames) {
						return
					}
					name := assetNames[i]
					sum, copyErr := copyAndHashBuf(data, name, filepath.Join(stage, name), buf)
					if copyErr != nil {
						// Asset may have been removed by an article deletion after releasing exclusive lock.
						if os.IsNotExist(copyErr) {
							results[i].skipped = true
							continue
						}
						setErr(copyErr)
						return
					}
					results[i].file = backupManifestFile{Path: name, SHA256: sum}
				}
			}()
		}
		wg.Wait()
		if firstErr != nil {
			return "", firstErr
		}
		for _, res := range results {
			if !res.skipped {
				manifest.Files = append(manifest.Files, res.file)
			}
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
	seen := make(map[string]bool, len(manifest.Files))
	for _, file := range manifest.Files {
		if seen[file.Path] || file.Path != store.DBFileName && !backupAsset.MatchString(file.Path) {
			return invalidFullBackup
		}
		seen[file.Path] = true
	}
	if !seen[store.DBFileName] {
		return invalidFullBackup
	}

	var (
		nextIdx  atomic.Int64
		failed   atomic.Bool
		errMu    sync.Mutex
		firstErr error
		wg       sync.WaitGroup
	)
	setErr := func(e error) {
		errMu.Lock()
		if firstErr == nil {
			firstErr = e
		}
		errMu.Unlock()
		failed.Store(true)
	}
	workers := backupWorkerCount(len(manifest.Files))
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			buf := make([]byte, backupCopyBufferSize)
			for {
				if failed.Load() {
					return
				}
				i := int(nextIdx.Add(1) - 1)
				if i >= len(manifest.Files) {
					return
				}
				file := manifest.Files[i]
				sum, copyErr := copyAndHashBuf(root, file.Path, filepath.Join(stage, file.Path), buf)
				if copyErr != nil {
					if os.IsNotExist(copyErr) {
						setErr(invalidFullBackup)
					} else {
						setErr(copyErr)
					}
					return
				}
				if sum != file.SHA256 {
					setErr(errors.New("DATA_MANAGEMENT_BACKUP_CHECKSUM_FAILED"))
					return
				}
			}
		}()
	}
	wg.Wait()
	return firstErr
}

func (h *Host) isRestoreBusy() bool {
	h.mu.Lock()
	busy := len(h.streamCancels) > 0 || len(h.importCancels) > 0
	h.mu.Unlock()
	return busy || len(h.assistant.ListActiveRuns("")) > 0 || h.store.ReadOnly()
}

func (h *Host) restoreBackup(ctx context.Context, source string, full bool) (map[string]any, error) {
	if h.store.IsDatabaseFile(source) {
		return nil, errors.New("DATA_MANAGEMENT_RESTORE_SOURCE_IS_CURRENT_DATABASE")
	}
	if h.isRestoreBusy() {
		return nil, errors.New("DATA_MANAGEMENT_DATABASE_BUSY")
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
			if os.IsNotExist(err) {
				return nil, invalidFullBackup
			}
			return nil, err
		}
	}
	if err := store.PrepareBackup(ctx, dbPath, full); err != nil {
		return nil, err
	}

	// Stage full safety backup before acquiring exclusive lock so asset copying and
	// VACUUM do not block normal IPCs; only DB replacement and dir swap hold Lock().
	backupPath := filepath.Join(parent, backupName()+".sqlite")
	if full {
		backupPath, err = h.writeFullBackup(ctx, parent)
		if err != nil {
			return nil, err
		}
	}

	var st store.DesktopStore
	if !h.maintenance.TryLock() {
		if full {
			_ = os.RemoveAll(backupPath)
		}
		return nil, errors.New("DATA_MANAGEMENT_DATABASE_BUSY")
	}
	if h.isRestoreBusy() {
		h.maintenance.Unlock()
		if full {
			_ = os.RemoveAll(backupPath)
		}
		return nil, errors.New("DATA_MANAGEMENT_DATABASE_BUSY")
	}
	if !full {
		err = h.store.BackupDatabase(ctx, backupPath)
	}
	if err == nil {
		st, err = h.installBackup(ctx, stage, full)
	}
	h.maintenance.Unlock()
	if err != nil {
		if full {
			_ = os.RemoveAll(backupPath)
		}
		return nil, err
	}

	h.closeAllAnnotationWindows()
	h.assistant.TextStore().ClearCache()
	h.memory.ClearSessions()
	h.configureWeReadAutoSync()
	if h.telemetry != nil {
		h.telemetry.Check("manual")
	}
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
		h.refreshAppLockCache(context.Background())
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
			h.appLockLoaded.Store(false)
			return empty, errors.New("DATA_MANAGEMENT_RESTORE_ROLLBACK_FAILED")
		}
		h.refreshAppLockCache(context.Background())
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
	st, err := h.store.ReadShellStore(ctx)
	if err != nil {
		return rollback(err)
	}
	h.syncAppLockCache(st.Settings)
	_ = os.RemoveAll(old)
	return st, nil
}
