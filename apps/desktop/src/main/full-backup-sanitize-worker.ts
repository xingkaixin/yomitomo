import { createRequire } from 'node:module';
import { parentPort, workerData } from 'node:worker_threads';
import type SQLiteDatabase from 'better-sqlite3';

type SQLiteDatabaseConstructor = typeof SQLiteDatabase;

export type FullBackupSanitizeWorkerInput = {
  databasePath: string;
  sqlitePackagePath: string;
};

export type FullBackupSanitizeWorkerResult =
  | { ok: true }
  | {
      ok: false;
      message: string;
    };

export function sanitizePortableDatabaseFile(
  databasePath: string,
  SQLiteDatabaseDriver: SQLiteDatabaseConstructor,
) {
  const database = new SQLiteDatabaseDriver(databasePath, { fileMustExist: true });
  try {
    database.pragma('secure_delete = ON');
    database.transaction(() => {
      database.exec("UPDATE providers SET api_key = '', api_key_ref = NULL");
      database.exec('UPDATE weread_accounts SET api_key_ref = NULL');
      const hasChatGptTable = database
        .prepare(
          "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'chatgpt_oauth_accounts'",
        )
        .get();
      if (hasChatGptTable) database.exec('DELETE FROM chatgpt_oauth_accounts');
      database.exec('DELETE FROM secret_deletion_tasks');
      database.exec(
        'UPDATE app_settings SET app_lock_enabled = 0, app_lock_locked = 0, app_lock_lock_on_startup = 0',
      );
    })();
    database.exec('VACUUM');
    database.pragma('wal_checkpoint(TRUNCATE)');
  } finally {
    database.close();
  }
}

if (parentPort) {
  const port = parentPort;
  try {
    const input = workerData as FullBackupSanitizeWorkerInput;
    const SQLiteDatabaseDriver = createRequire(input.sqlitePackagePath)(
      'better-sqlite3',
    ) as SQLiteDatabaseConstructor;
    sanitizePortableDatabaseFile(input.databasePath, SQLiteDatabaseDriver);
    // oxlint-disable-next-line unicorn/require-post-message-target-origin
    port.postMessage({ ok: true } satisfies FullBackupSanitizeWorkerResult);
  } catch (error) {
    // oxlint-disable-next-line unicorn/require-post-message-target-origin
    port.postMessage({
      ok: false,
      message: error instanceof Error ? error.message : String(error),
    } satisfies FullBackupSanitizeWorkerResult);
  }
}
