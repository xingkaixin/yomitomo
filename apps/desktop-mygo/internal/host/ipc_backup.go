package host

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/store"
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
		case "log":
			mygo.Shell.ShowItemInFolder(h.logPath)
		case "database":
			mygo.Shell.ShowItemInFolder(h.store.Path())
		default:
			_ = mygo.Shell.OpenPath(h.store.UserDataDir())
		}
		return nil, nil

	case "data:database-backup":
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      mygo.CallerWindow(ctx),
			Title:       "备份数据库",
			DefaultPath: "yomitomo-backup.sqlite",
		})
		if err != nil || dst == "" {
			return map[string]any{"canceled": true}, nil
		}
		if err := copyFileSimple(h.store.Path(), dst); err != nil {
			return nil, err
		}
		return map[string]any{"canceled": false, "filePath": dst}, nil

	case "data:database-restore":
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: mygo.CallerWindow(ctx),
			Title:  "恢复数据库",
		})
		if err != nil || len(paths) == 0 {
			return map[string]any{"canceled": true}, nil
		}
		backupPath := h.store.Path() + ".pre-restore.bak"
		_ = copyFileSimple(h.store.Path(), backupPath)
		_ = h.store.Close()
		if err := copyFileSimple(paths[0], h.store.Path()); err != nil {
			_ = h.store.Reopen(ctx)
			return nil, err
		}
		if err := h.store.Reopen(ctx); err != nil {
			_ = copyFileSimple(backupPath, h.store.Path())
			_ = h.store.Reopen(ctx)
			return nil, err
		}
		st, err := h.store.ReadFullStore(ctx)
		if err != nil {
			return nil, err
		}
		h.broadcastAll(evStoreUpdated, st)
		return map[string]any{"canceled": false, "backupPath": backupPath, "store": st}, nil

	case "data:full-backup":
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      mygo.CallerWindow(ctx),
			Title:       "完整数据备份",
			DefaultPath: "yomitomo-full-backup.zip",
		})
		if err != nil || dst == "" {
			return map[string]any{"canceled": true}, nil
		}
		if isInsideDir(dst, h.store.UserDataDir()) {
			return nil, &IPCError{Code: "DATA_MANAGEMENT_BACKUP_INSIDE_DATA_DIRECTORY", Message: "DATA_MANAGEMENT_BACKUP_INSIDE_DATA_DIRECTORY"}
		}
		if err := h.writeFullBackupZip(dst); err != nil {
			return nil, err
		}
		return map[string]any{"canceled": false, "filePath": dst}, nil

	case "data:full-restore":
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: mygo.CallerWindow(ctx),
			Title:  "恢复完整备份",
		})
		if err != nil || len(paths) == 0 {
			return map[string]any{"canceled": true}, nil
		}
		backupPath := h.store.Path() + ".pre-restore.bak"
		_ = copyFileSimple(h.store.Path(), backupPath)
		_ = h.store.Close()
		if err := h.extractFullBackupZip(paths[0]); err != nil {
			_ = h.store.Reopen(ctx)
			return nil, err
		}
		if err := h.store.Reopen(ctx); err != nil {
			return nil, err
		}
		st, err := h.store.ReadFullStore(ctx)
		if err != nil {
			return nil, err
		}
		h.broadcastAll(evStoreUpdated, st)
		return map[string]any{"canceled": false, "backupPath": backupPath, "store": st}, nil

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
	absTarget, err1 := filepath.Abs(targetPath)
	absDir, err2 := filepath.Abs(dirPath)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absDir, absTarget)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (h *Host) writeFullBackupZip(dstPath string) error {
	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()

	var manifestFiles []backupManifestFile
	addFile := func(diskPath, zipPath string) error {
		in, err := os.Open(diskPath)
		if err != nil {
			return err
		}
		defer in.Close()
		w, err := zw.Create(zipPath)
		if err != nil {
			return err
		}
		hasher := sha256.New()
		if _, err := io.Copy(io.MultiWriter(w, hasher), in); err != nil {
			return err
		}
		manifestFiles = append(manifestFiles, backupManifestFile{
			Path:   zipPath,
			SHA256: hex.EncodeToString(hasher.Sum(nil)),
		})
		return nil
	}

	if err := addFile(h.store.Path(), store.DBFileName); err != nil {
		return err
	}
	for _, sub := range []string{"ebooks", "pdf", filepath.Join("assets", "pdf-thumbs")} {
		root := filepath.Join(h.store.UserDataDir(), sub)
		if _, err := os.Stat(root); err != nil {
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(h.store.UserDataDir(), p)
			return addFile(p, filepath.ToSlash(rel))
		})
	}
	manifestBytes, _ := json.MarshalIndent(backupManifest{
		Format:    "yomitomo-backup",
		Version:   1,
		CreatedAt: store.NowISO(),
		Files:     manifestFiles,
	}, "", "  ")
	mw, err := zw.Create("manifest.json")
	if err != nil {
		return err
	}
	_, err = mw.Write(manifestBytes)
	return err
}

func (h *Host) extractFullBackupZip(srcPath string) error {
	zr, err := zip.OpenReader(srcPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	expectedHashes := map[string]string{}
	for _, f := range zr.File {
		if f.Name == "manifest.json" {
			rc, err := f.Open()
			if err == nil {
				var m backupManifest
				if json.NewDecoder(rc).Decode(&m) == nil && m.Format == "yomitomo-backup" {
					for _, mf := range m.Files {
						expectedHashes[mf.Path] = mf.SHA256
					}
				}
				rc.Close()
			}
			break
		}
	}
	base := filepath.Clean(h.store.UserDataDir())
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || f.Name == "manifest.json" {
			continue
		}
		target := filepath.Join(base, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(filepath.Clean(target), base+string(filepath.Separator)) && filepath.Clean(target) != filepath.Join(base, store.DBFileName) {
			return fmt.Errorf("invalid zip path: %s", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			return err
		}
		hasher := sha256.New()
		_, copyErr := io.Copy(io.MultiWriter(out, hasher), rc)
		out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if want, ok := expectedHashes[f.Name]; ok && want != "" {
			if got := hex.EncodeToString(hasher.Sum(nil)); got != want {
				return fmt.Errorf("backup checksum mismatch for %s", f.Name)
			}
		}
	}
	return nil
}

func copyFileSimple(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
