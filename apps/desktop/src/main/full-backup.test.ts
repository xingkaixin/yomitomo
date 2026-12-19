import { createHash } from 'node:crypto';
import {
  copyFile,
  mkdir,
  mkdtemp,
  readFile,
  readdir,
  rename,
  rm,
  symlink,
  writeFile,
} from 'node:fs/promises';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { monitorEventLoopDelay, performance } from 'node:perf_hooks';
import SQLiteDatabase from 'better-sqlite3';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const paths = vi.hoisted(() => ({ root: '', userData: '' }));
vi.mock('electron', () => ({ app: { getPath: () => paths.userData } }));
vi.mock('./app/logger', () => ({ logInfo: vi.fn() }));
vi.mock('./native/sqlite', () => ({ loadSQLiteDatabase: () => SQLiteDatabase }));
vi.mock('node:fs/promises', async (importOriginal) => {
  const actual = await importOriginal<typeof import('node:fs/promises')>();
  return { ...actual, rename: vi.fn(actual.rename) };
});
import { createFullBackup, fullBackupTestApi, restoreFullBackup } from './full-backup';
import { sanitizePortableDatabaseFile } from './full-backup-sanitize-worker';
import {
  closeDatabase,
  getSqliteExecutor,
  readDatabaseLifecycle,
  withDatabaseLease,
} from './store/store-db';
const actualFs = await vi.importActual<typeof import('node:fs/promises')>('node:fs/promises');
const sqlitePackagePath = createRequire(import.meta.url).resolve('better-sqlite3/package.json');
const sanitizeWorkerUrl = new URL('./full-backup-sanitize-worker.ts', import.meta.url);

beforeEach(async () => {
  closeDatabase();
  fullBackupTestApi.setPortableDatabaseSanitizer(null);
  vi.mocked(rename).mockImplementation(actualFs.rename);
  paths.root = await mkdtemp(join(tmpdir(), 'yomitomo-full-backup-'));
  paths.userData = join(paths.root, 'device-one');
  await mkdir(paths.userData);
  await seedLibrary('original');
});
afterEach(async () => {
  fullBackupTestApi.setPortableDatabaseSanitizer(null);
  closeDatabase();
  await rm(paths.root, { recursive: true, force: true });
});

describe('complete backup and migration', () => {
  it('moves the library and originals to another profile without machine credentials', async () => {
    const current = getSqliteExecutor();
    current.exec(
      `UPDATE app_settings SET app_lock_enabled = 1, app_lock_locked = 1, app_lock_lock_on_startup = 1`,
    );
    current.exec(
      `INSERT INTO providers (id, name, type, base_url, api_key, api_key_ref, model_name, created_at, updated_at) VALUES ('p1', 'Provider', 'openai', 'https://example.invalid', 'legacy-secret', 'keyring-ref', 'model', 'now', 'now')`,
    );
    current.exec(`INSERT INTO secret_deletion_tasks VALUES ('pending-key', 'now')`);
    const backup = await createFullBackup(paths.root);
    expect(current.prepare('SELECT api_key FROM providers').get()).toEqual({
      api_key: 'legacy-secret',
    });
    closeDatabase();
    paths.userData = join(paths.root, 'device-two');
    await mkdir(paths.userData);
    await seedLibrary('recipient');
    const previous = await restoreFullBackup(backup);
    expect(readTitle()).toBe('original');
    for (const file of ['ebooks/book.epub', 'pdf/paper.pdf', 'assets/pdf-thumbs/paper.jpg']) {
      expect(await readFile(join(paths.userData, file), 'utf8')).toBe(`original:${file}`);
      expect(await readFile(join(previous, file), 'utf8')).toBe(`recipient:${file}`);
    }
    expect(getSqliteExecutor().prepare('SELECT api_key, api_key_ref FROM providers').get()).toEqual(
      { api_key: '', api_key_ref: null },
    );
    expect(
      getSqliteExecutor()
        .prepare(
          'SELECT app_lock_enabled, app_lock_locked, app_lock_lock_on_startup FROM app_settings',
        )
        .get(),
    ).toEqual({ app_lock_enabled: 0, app_lock_locked: 0, app_lock_lock_on_startup: 0 });
    expect(getSqliteExecutor().prepare('SELECT * FROM secret_deletion_tasks').all()).toEqual([]);
    expect(
      (await readFile(join(backup, 'yomitomo.sqlite'))).includes(Buffer.from('legacy-secret')),
    ).toBe(false);
    await restoreFullBackup(previous);
    expect(readTitle()).toBe('recipient');
  });

  it.each(['ebooks/book.epub', 'yomitomo.sqlite'])(
    'rejects changed %s before replacing current data',
    async (file) => {
      const backup = await createFullBackup(paths.root);
      await writeFile(join(backup, file), 'damaged');
      await seedLibrary('current');
      await expect(restoreFullBackup(backup)).rejects.toThrow(
        'DATA_MANAGEMENT_BACKUP_CHECKSUM_FAILED',
      );
      expect(readTitle()).toBe('current');
      expect(await readFile(join(paths.userData, 'ebooks/book.epub'), 'utf8')).toBe(
        'current:ebooks/book.epub',
      );
    },
  );

  it('rejects traversal and symlink sources', async () => {
    const backup = await createFullBackup(paths.root);
    const manifestPath = join(backup, 'manifest.json');
    const original = await readFile(manifestPath, 'utf8');
    const manifest = JSON.parse(original);
    manifest.files[0].path = '../yomitomo.sqlite';
    await writeFile(manifestPath, JSON.stringify(manifest));
    await expect(restoreFullBackup(backup)).rejects.toThrow('DATA_MANAGEMENT_INVALID_FULL_BACKUP');
    await writeFile(manifestPath, original);
    await rm(join(backup, 'ebooks/book.epub'));
    await symlink(join(paths.userData, 'ebooks/book.epub'), join(backup, 'ebooks/book.epub'));
    await expect(restoreFullBackup(backup)).rejects.toThrow('DATA_MANAGEMENT_INVALID_FULL_BACKUP');
    expect(readTitle()).toBe('original');
  });

  it.each(['asset', 'database'])(
    'rolls back both originals and records when %s replacement fails',
    async (failure) => {
      const backup = await createFullBackup(paths.root);
      await seedLibrary('current');
      vi.mocked(rename).mockImplementation(async (from, to) => {
        if (failure === 'asset' && String(to) === join(paths.userData, 'pdf'))
          throw new Error('asset install failed');
        if (failure === 'database' && String(from).includes('yomitomo.sqlite.restore-'))
          throw new Error('database install failed');
        return actualFs.rename(from, to);
      });
      await expect(restoreFullBackup(backup)).rejects.toThrow(`${failure} install failed`);
      expect(readTitle()).toBe('current');
      for (const file of ['ebooks/book.epub', 'pdf/paper.pdf', 'assets/pdf-thumbs/paper.jpg']) {
        expect(await readFile(join(paths.userData, file), 'utf8')).toBe(`current:${file}`);
      }
      expect(readDatabaseLifecycle().state).toBe('open');
    },
  );

  it('waits for an active write before taking the database and asset snapshot', async () => {
    let complete!: () => void;
    const ready = new Promise<void>((resolve) => {
      complete = resolve;
    });
    const write = withDatabaseLease(async () => {
      await ready;
      await seedLibrary('completed');
    });
    const backup = createFullBackup(paths.root);
    await expect(withDatabaseLease(async () => undefined)).rejects.toThrow(
      'DATA_MANAGEMENT_DATABASE_REPLACING',
    );
    complete();
    await write;
    const saved = await backup;
    expect(await readFile(join(saved, 'ebooks/book.epub'), 'utf8')).toBe(
      'completed:ebooks/book.epub',
    );
    const db = new SQLiteDatabase(join(saved, 'yomitomo.sqlite'), { readonly: true });
    try {
      expect(db.prepare('SELECT title FROM articles').get()).toEqual({ title: 'completed' });
    } finally {
      db.close();
    }
  });

  it('rejects exporting inside the application data directory', async () => {
    await expect(createFullBackup(paths.userData)).rejects.toThrow(
      'DATA_MANAGEMENT_BACKUP_INSIDE_DATA_DIRECTORY',
    );
  });

  it('releases the database maintenance lock before worker sanitization runs', async () => {
    let leaseSucceededDuringSanitize = false;
    fullBackupTestApi.setPortableDatabaseSanitizer(async (databasePath) => {
      leaseSucceededDuringSanitize = await withDatabaseLease(async () => true);
      await fullBackupTestApi.runSanitizeWorker(sanitizeWorkerUrl, databasePath, sqlitePackagePath);
    });

    const backup = await createFullBackup(paths.root);
    expect(leaseSucceededDuringSanitize).toBe(true);
    expect(readDatabaseLifecycle().state).toBe('open');
    const manifest = JSON.parse(await readFile(join(backup, 'manifest.json'), 'utf8')) as {
      format: string;
      version: number;
      createdAt: string;
      files: { path: string; sha256: string }[];
    };
    expect(manifest.files[0]?.path).toBe('yomitomo.sqlite');
  });

  it('offloads portable database sanitization to a worker thread without blocking the main event loop', async () => {
    const current = getSqliteExecutor();
    current.exec(
      `UPDATE app_settings SET app_lock_enabled = 1, app_lock_locked = 1, app_lock_lock_on_startup = 1`,
    );
    current.exec(
      `INSERT INTO providers (id, name, type, base_url, api_key, api_key_ref, model_name, created_at, updated_at) VALUES ('p1', 'Provider', 'openai', 'https://example.invalid', 'worker-secret-token', 'keyring-ref', 'model', 'now', 'now')`,
    );
    current.exec(`INSERT INTO secret_deletion_tasks VALUES ('pending-key', 'now')`);

    fullBackupTestApi.setPortableDatabaseSanitizer((databasePath) =>
      fullBackupTestApi.runSanitizeWorker(sanitizeWorkerUrl, databasePath, sqlitePackagePath),
    );

    let timerTicks = 0;
    const timer = setInterval(() => {
      timerTicks += 1;
    }, 5);
    try {
      const backup = await createFullBackup(paths.root);
      expect(timerTicks).toBeGreaterThan(0);

      const sanitizedBytes = await readFile(join(backup, 'yomitomo.sqlite'));
      expect(sanitizedBytes.includes(Buffer.from('worker-secret-token'))).toBe(false);

      const db = new SQLiteDatabase(join(backup, 'yomitomo.sqlite'), { readonly: true });
      try {
        expect(db.prepare('SELECT api_key, api_key_ref FROM providers').get()).toEqual({
          api_key: '',
          api_key_ref: null,
        });
        expect(
          db
            .prepare(
              'SELECT app_lock_enabled, app_lock_locked, app_lock_lock_on_startup FROM app_settings',
            )
            .get(),
        ).toEqual({ app_lock_enabled: 0, app_lock_locked: 0, app_lock_lock_on_startup: 0 });
        expect(db.prepare('SELECT * FROM secret_deletion_tasks').all()).toEqual([]);
      } finally {
        db.close();
      }
    } finally {
      clearInterval(timer);
    }
  });

  it('preserves manifest structure with deterministic file ordering and matching digests', async () => {
    await writeFile(join(paths.userData, 'ebooks/zeta.epub'), 'zeta-epub');
    await writeFile(join(paths.userData, 'ebooks/alpha.epub'), 'alpha-epub');
    await writeFile(join(paths.userData, 'pdf/doc-b.pdf'), 'doc-b-pdf');
    await writeFile(join(paths.userData, 'pdf/doc-a.pdf'), 'doc-a-pdf');
    await writeFile(join(paths.userData, 'assets/pdf-thumbs/thumb-2.jpg'), 'thumb-2');
    await writeFile(join(paths.userData, 'assets/pdf-thumbs/thumb-1.jpg'), 'thumb-1');

    const backup = await createFullBackup(paths.root);
    const manifest = JSON.parse(await readFile(join(backup, 'manifest.json'), 'utf8')) as {
      format: string;
      version: number;
      createdAt: string;
      files: { path: string; sha256: string }[];
    };

    expect(manifest.format).toBe('yomitomo-backup');
    expect(manifest.version).toBe(1);
    expect(Number.isNaN(Date.parse(manifest.createdAt))).toBe(false);
    expect(manifest.files.map((file) => file.path)).toEqual([
      'yomitomo.sqlite',
      'ebooks/alpha.epub',
      'ebooks/book.epub',
      'ebooks/zeta.epub',
      'pdf/doc-a.pdf',
      'pdf/doc-b.pdf',
      'pdf/paper.pdf',
      'assets/pdf-thumbs/paper.jpg',
      'assets/pdf-thumbs/thumb-1.jpg',
      'assets/pdf-thumbs/thumb-2.jpg',
    ]);

    for (const entry of manifest.files) {
      const actualHash = createHash('sha256')
        .update(await readFile(join(backup, entry.path)))
        .digest('hex');
      expect(entry.sha256).toBe(actualHash);
    }
  });

  it('cleans up temporary and staged directories when bounded-concurrency transfer fails', async () => {
    for (let index = 0; index < 10; index += 1) {
      await writeFile(
        join(paths.userData, `ebooks/book_${index}.epub`),
        Buffer.alloc(64 * 1024, index + 1),
      );
    }
    const backup = await createFullBackup(paths.root);

    // Corrupt one asset out of >4 concurrent files and verify restore cleans up `.restore-*`.
    await writeFile(join(backup, 'ebooks/book_7.epub'), 'corrupted-payload');
    await expect(restoreFullBackup(backup)).rejects.toThrow(
      'DATA_MANAGEMENT_BACKUP_CHECKSUM_FAILED',
    );
    const backupEntries = await readdir(join(paths.userData, 'backups'));
    expect(backupEntries.filter((name) => name.startsWith('.restore-'))).toEqual([]);

    // Symlink in source assets rejects backup creation and leaves no `.incomplete-*` folder.
    await symlink(
      join(paths.userData, 'ebooks/book_0.epub'),
      join(paths.userData, 'ebooks/symlink_book.epub'),
    );
    await expect(createFullBackup(paths.root)).rejects.toThrow(
      'DATA_MANAGEMENT_INVALID_FULL_BACKUP',
    );
    const rootEntries = await readdir(paths.root);
    expect(rootEntries.filter((name) => name.includes('.incomplete-'))).toEqual([]);
  });

  it('benchmarks before-and-after event-loop lag and backup/restore duration on a multi-asset library', async () => {
    await seedMultiAssetBenchmarkLibrary(12, 256 * 1024);

    // Before: synchronous main-thread sanitization + sequential copy-then-hash.
    const beforeSanitizeCopy = join(paths.root, 'before-sanitize.sqlite');
    await copyFile(join(paths.userData, 'yomitomo.sqlite'), beforeSanitizeCopy);
    const beforeDelay = monitorEventLoopDelay({ resolution: 5 });
    beforeDelay.enable();
    await new Promise((resolve) => setTimeout(resolve, 10));
    const beforeSanitizeStart = performance.now();
    sanitizePortableDatabaseFile(beforeSanitizeCopy, SQLiteDatabase);
    const beforeSanitizeMs = performance.now() - beforeSanitizeStart;
    await new Promise((resolve) => setTimeout(resolve, 15));
    beforeDelay.disable();
    const beforeMaxLagMs = beforeDelay.max / 1e6;

    const beforeCopyDir = join(paths.root, 'before-copy');
    await mkdir(join(beforeCopyDir, 'ebooks'), { recursive: true });
    const beforeIoStart = performance.now();
    for (const name of await readdir(join(paths.userData, 'ebooks'))) {
      const target = join(beforeCopyDir, 'ebooks', name);
      await copyFile(join(paths.userData, 'ebooks', name), target);
      createHash('sha256')
        .update(await readFile(target))
        .digest('hex');
    }
    const beforeIoMs = performance.now() - beforeIoStart;

    // After: worker-thread sanitization + streamed concurrent copy-and-hash in full backup & restore.
    fullBackupTestApi.setPortableDatabaseSanitizer((databasePath) =>
      fullBackupTestApi.runSanitizeWorker(sanitizeWorkerUrl, databasePath, sqlitePackagePath),
    );
    const afterSanitizeCopy = join(paths.root, 'after-sanitize.sqlite');
    await copyFile(join(paths.userData, 'yomitomo.sqlite'), afterSanitizeCopy);
    const afterDelay = monitorEventLoopDelay({ resolution: 5 });
    afterDelay.enable();
    await new Promise((resolve) => setTimeout(resolve, 10));
    const afterSanitizeStart = performance.now();
    await fullBackupTestApi.runSanitizeWorker(
      sanitizeWorkerUrl,
      afterSanitizeCopy,
      sqlitePackagePath,
    );
    const afterSanitizeMs = performance.now() - afterSanitizeStart;
    await new Promise((resolve) => setTimeout(resolve, 15));
    afterDelay.disable();
    const afterMaxLagMs = afterDelay.max / 1e6;

    const backupStart = performance.now();
    const backup = await createFullBackup(paths.root);
    const backupMs = performance.now() - backupStart;

    const restoreStart = performance.now();
    await restoreFullBackup(backup);
    const restoreMs = performance.now() - restoreStart;

    expect(beforeSanitizeMs).toBeGreaterThan(0);
    expect(beforeIoMs).toBeGreaterThan(0);
    expect(afterSanitizeMs).toBeGreaterThan(0);
    expect(backupMs).toBeGreaterThan(0);
    expect(restoreMs).toBeGreaterThan(0);
    expect(afterMaxLagMs).toBeLessThanOrEqual(beforeMaxLagMs + 50);
  });
});

async function seedMultiAssetBenchmarkLibrary(assetCount: number, assetSizeBytes: number) {
  const db = getSqliteExecutor();
  const payload = 'x'.repeat(2048);
  db.transaction(() => {
    const insert = db.prepare(
      `INSERT INTO articles (id, url, canonical_url, source_type, title, content_hash, created_at, updated_at) VALUES (?, ?, ?, 'web', ?, ?, 'now', 'now')`,
    );
    for (let index = 0; index < 800; index += 1) {
      const id = `bench_${index}`;
      insert.run(
        id,
        `https://example.com/${id}`,
        `https://example.com/${id}`,
        `${id}:${payload}`,
        id,
      );
    }
    db.exec(
      `DELETE FROM articles WHERE id LIKE 'bench_%' AND CAST(SUBSTR(id, 7) AS INTEGER) < 400`,
    );
  })();
  db.pragma('wal_checkpoint(FULL)');

  const chunk = Buffer.alloc(assetSizeBytes, 0x61);
  for (let index = 0; index < assetCount; index += 1) {
    await writeFile(join(paths.userData, `ebooks/bench_${index}.epub`), chunk);
  }
}

function readTitle() {
  return getSqliteExecutor().prepare('SELECT title FROM articles').pluck().get();
}

async function seedLibrary(title: string) {
  const db = getSqliteExecutor();
  db.prepare(
    `INSERT INTO articles (id, url, canonical_url, source_type, title, content_hash, created_at, updated_at) VALUES ('book', 'file:book.epub', 'file:book.epub', 'ebook', ?, 'hash', 'now', 'now') ON CONFLICT(id) DO UPDATE SET title = excluded.title`,
  ).run(title);
  for (const directory of ['ebooks', 'pdf', 'assets/pdf-thumbs'])
    await mkdir(join(paths.userData, directory), { recursive: true });
  for (const file of ['ebooks/book.epub', 'pdf/paper.pdf', 'assets/pdf-thumbs/paper.jpg'])
    await writeFile(join(paths.userData, file), `${title}:${file}`);
}
