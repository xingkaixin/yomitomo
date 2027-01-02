package store

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

func (s *Store) IsDatabaseFile(path string) bool {
	source, err := os.Stat(s.path)
	if err != nil {
		return false
	}
	target, err := os.Stat(path)
	return err == nil && os.SameFile(source, target)
}

func (s *Store) BackupDatabase(ctx context.Context, target string) error {
	if s.IsDatabaseFile(target) {
		return errors.New("DATA_MANAGEMENT_BACKUP_TARGET_IS_CURRENT_DATABASE")
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if info, err := os.Stat(target + suffix); err == nil && info.Size() > 0 {
			return errors.New("DATA_MANAGEMENT_DATABASE_BUSY")
		}
	}
	// Hold RLock while the dedicated backup connection is open so Close/Reopen wait
	// for its file handles to release while concurrent WAL readers keep running.
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.db == nil {
		return errors.New("database is closed")
	}
	// Use a separate connection so BEGIN IMMEDIATE + io.Copy does not occupy s.db's
	// serialization gate and stall concurrent reads.
	backupDB, err := sqlite.Open(ctx, s.path, sqlite.OpenOptions{
		ReadOnly:    s.readOnly,
		BusyTimeout: 5 * time.Second,
	})
	if err != nil {
		return err
	}
	defer backupDB.Close()
	file, err := os.CreateTemp(filepath.Dir(target), ".backup-*.sqlite")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = s.snapshot(ctx, backupDB, file)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), target)
}

func (s *Store) snapshot(ctx context.Context, db *sqlite.DB, dst *os.File) error {
	// MyGo disallows VACUUM INTO. Checkpoint first and hold BEGIN IMMEDIATE while copying.
	rows, err := db.Query(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	if err != nil {
		return err
	}
	if len(rows.Values) != 1 || asInt64(rows.Values[0][0]) != 0 {
		return errors.New("DATA_MANAGEMENT_DATABASE_BUSY")
	}
	return db.TransactionFunc(ctx, func(_ *sqlite.Tx) error {
		// A writer may have committed between the checkpoint and BEGIN IMMEDIATE.
		if info, err := os.Stat(s.path + "-wal"); err == nil {
			if info.Size() > 0 {
				return errors.New("DATA_MANAGEMENT_DATABASE_BUSY")
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		source, err := os.Open(s.path)
		if err != nil {
			return err
		}
		defer source.Close()
		_, err = io.Copy(dst, source)
		return err
	})
}

// PrepareBackup operates only on a staged copy, never on the selected backup or the live store.
func PrepareBackup(ctx context.Context, path string, portable bool) error {
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{ReadOnly: true})
	if err != nil {
		return errors.New("DATA_MANAGEMENT_INVALID_SQLITE_DATABASE")
	}
	rows, err := db.Query(ctx, "PRAGMA integrity_check")
	if err != nil {
		db.Close()
		return errors.New("DATA_MANAGEMENT_INVALID_SQLITE_DATABASE")
	}
	if len(rows.Values) != 1 || asString(rows.Values[0][0]) != "ok" {
		db.Close()
		return errors.New("DATA_MANAGEMENT_DATABASE_INTEGRITY_FAILED")
	}
	tables, err := db.Query(ctx, `SELECT
    count(*) FILTER (WHERE name IN ('articles','app_settings')),
    count(*) FILTER (WHERE name IN ('__yomitomo_migrations','__yomitomo_metadata'))
   FROM sqlite_schema WHERE type = 'table'`)
	db.Close()
	if err != nil || len(tables.Values) != 1 || asInt64(tables.Values[0][0]) != 2 || asInt64(tables.Values[0][1]) == 0 {
		return errors.New("DATA_MANAGEMENT_NOT_YOMITOMO_BACKUP")
	}
	st, err := Open(ctx, path, "", false)
	if err != nil {
		return err
	}
	defer st.Close()
	if portable {
		if err := st.sanitizeBackup(ctx); err != nil {
			return err
		}
	}
	return st.Close()
}

func (s *Store) sanitizeBackup(ctx context.Context) error {
	if _, err := s.db.Execute(ctx, "PRAGMA secure_delete = ON"); err != nil {
		return err
	}
	statements := []sqlite.Statement{
		{SQL: "UPDATE providers SET api_key = '', api_key_ref = NULL"},
		{SQL: "UPDATE weread_accounts SET api_key_ref = NULL"},
		{SQL: "DELETE FROM secret_deletion_tasks"},
		{SQL: "UPDATE app_settings SET app_lock_enabled = 0, app_lock_locked = 0, app_lock_lock_on_startup = 0"},
	}
	if s.ObjectExists(ctx, "chatgpt_oauth_accounts") {
		statements = append(statements, sqlite.Statement{SQL: "DELETE FROM chatgpt_oauth_accounts"})
	}
	if _, err := s.db.Transaction(ctx, statements); err != nil {
		return err
	}
	if _, err := s.db.Execute(ctx, "VACUUM"); err != nil {
		return err
	}
	_, err := s.db.Query(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}
