import { createHash, randomUUID } from 'node:crypto';
import { createReadStream, createWriteStream, existsSync } from 'node:fs';
import { lstat, mkdir, mkdtemp, readFile, readdir, rename, rm, writeFile } from 'node:fs/promises';
import { basename, dirname, isAbsolute, join, relative, resolve, sep } from 'node:path';
import { Transform } from 'node:stream';
import { pipeline } from 'node:stream/promises';
import { fileURLToPath } from 'node:url';
import { Worker } from 'node:worker_threads';
import { z } from 'zod';
import { logInfo } from './app/logger';
import { validateDatabaseBackupFile } from './db/backup-validation';
import {
  sanitizePortableDatabaseFile,
  type FullBackupSanitizeWorkerInput,
  type FullBackupSanitizeWorkerResult,
} from './full-backup-sanitize-worker';
import { loadSQLiteDatabase, resolveSQLitePackagePath } from './native/sqlite';
import {
  backupDatabaseFile,
  getDataDirectoryPath,
  replaceDatabaseFile,
  withDatabaseMaintenance,
} from './store/store-db';

const databaseName = 'yomitomo.sqlite';
const assetDirectories = ['ebooks', 'pdf', 'assets/pdf-thumbs'] as const;
const manifestName = 'manifest.json';
const fileIoConcurrency = 4;
const assetPathPattern =
  /^(?:ebooks\/[A-Za-z0-9_-]+\.(?:epub|mobi|azw3)|pdf\/[A-Za-z0-9_-]+\.pdf|assets\/pdf-thumbs\/[A-Za-z0-9_-]+\.jpg)$/;
const manifestSchema = z.object({
  format: z.literal('yomitomo-backup'),
  version: z.literal(1),
  createdAt: z.iso.datetime(),
  files: z.array(
    z.object({
      path: z.string().refine((path) => path === databaseName || assetPathPattern.test(path)),
      sha256: z.string().regex(/^[a-f0-9]{64}$/),
    }),
  ),
});

type BackupManifestFile = {
  path: string;
  sha256: string;
};

type PortableDatabaseSanitizer = (databasePath: string) => Promise<void>;

let portableDatabaseSanitizerOverride: PortableDatabaseSanitizer | null = null;

export async function createFullBackup(parentDirectory: string) {
  const parent = resolve(parentDirectory);
  const dataRoot = resolve(getDataDirectoryPath());
  const fromData = relative(dataRoot, parent);
  if (
    !fromData ||
    (!isAbsolute(fromData) && !fromData.startsWith(`..${sep}`) && fromData !== '..')
  ) {
    throw new Error('DATA_MANAGEMENT_BACKUP_INSIDE_DATA_DIRECTORY');
  }
  const target = join(parent, backupDirectoryName());
  return writeFullBackup(target, withDatabaseMaintenance);
}

export async function restoreFullBackup(
  sourceDirectory: string,
  beforeReplace?: () => Promise<void> | void,
) {
  const dataRoot = getDataDirectoryPath();
  const backupRoot = join(dataRoot, 'backups');
  await mkdir(backupRoot, { recursive: true });
  const staged = await mkdtemp(join(backupRoot, '.restore-'));
  const safetyBackup = join(backupRoot, backupDirectoryName());
  const replacedDirectories: string[] = [];
  try {
    await stageVerifiedBackup(resolve(sourceDirectory), staged);
    await sanitizePortableDatabase(join(staged, databaseName));
    await beforeReplace?.();
    await replaceDatabaseFile(join(staged, databaseName), {
      install: async () => {
        await writeFullBackup(safetyBackup);
        for (const directory of assetDirectories) {
          const target = join(dataRoot, directory);
          replacedDirectories.push(directory);
          await rm(target, { recursive: true, force: true });
          await mkdir(dirname(target), { recursive: true });
          await rename(join(staged, directory), target);
        }
      },
      rollback: async () => {
        const failures: unknown[] = [];
        for (const directory of replacedDirectories.toReversed()) {
          try {
            const target = join(dataRoot, directory);
            await rm(target, { recursive: true, force: true });
            await copyAssetDirectory(safetyBackup, dataRoot, directory);
          } catch (error) {
            failures.push(error);
          }
        }
        if (failures.length)
          throw new AggregateError(failures, 'DATA_MANAGEMENT_RESTORE_ROLLBACK_FAILED');
      },
    });
    return safetyBackup;
  } finally {
    await rm(staged, { recursive: true, force: true }).catch((error) => {
      logInfo('store.full_restore_cleanup_failed', { error: String(error) });
    });
  }
}

async function writeFullBackup(
  target: string,
  withSnapshotLock: <T>(operation: () => Promise<T>) => Promise<T> = (operation) => operation(),
) {
  const temporary = `${target}.incomplete-${randomUUID()}`;
  try {
    const assetFiles = await withSnapshotLock(async () => {
      await mkdir(temporary, { recursive: true });
      await backupDatabaseFile(join(temporary, databaseName));
      const copied: BackupManifestFile[] = [];
      for (const directory of assetDirectories) {
        copied.push(...(await copyAssetDirectory(getDataDirectoryPath(), temporary, directory)));
      }
      return copied;
    });
    await sanitizePortableDatabase(join(temporary, databaseName));
    const files: BackupManifestFile[] = [
      { path: databaseName, sha256: await hashFile(join(temporary, databaseName)) },
      ...assetFiles,
    ];
    await writeFile(
      join(temporary, manifestName),
      JSON.stringify(
        {
          format: 'yomitomo-backup',
          version: 1,
          createdAt: new Date().toISOString(),
          files,
        },
        null,
        2,
      ),
    );
    await rename(temporary, target);
    return target;
  } catch (error) {
    await rm(temporary, { recursive: true, force: true });
    throw error;
  }
}

async function stageVerifiedBackup(source: string, staged: string) {
  await assertDirectory(source);
  await assertRegularFile(join(source, manifestName));
  const parsed = manifestSchema.safeParse(
    JSON.parse(await readFile(join(source, manifestName), 'utf8')),
  );
  if (!parsed.success) throw new Error('DATA_MANAGEMENT_INVALID_FULL_BACKUP');
  const paths = parsed.data.files.map((file) => file.path);
  if (!paths.includes(databaseName) || new Set(paths).size !== paths.length) {
    throw new Error('DATA_MANAGEMENT_INVALID_FULL_BACKUP');
  }
  for (const directory of assetDirectories) {
    await assertDirectory(join(source, directory));
    await mkdir(join(staged, directory), { recursive: true });
  }
  await assertDirectory(join(source, 'assets'));
  for (const file of parsed.data.files) {
    await assertRegularFile(join(source, file.path));
  }
  await runWithBoundedConcurrency(parsed.data.files, fileIoConcurrency, async (file) => {
    const from = join(source, file.path);
    const target = join(staged, file.path);
    const digest = await copyAndHashFile(from, target);
    if (digest !== file.sha256) {
      throw new Error('DATA_MANAGEMENT_BACKUP_CHECKSUM_FAILED');
    }
  });
  validateDatabaseBackupFile(join(staged, databaseName));
}

async function copyAssetDirectory(
  source: string,
  target: string,
  directory: string,
): Promise<BackupManifestFile[]> {
  const from = join(source, directory);
  const to = join(target, directory);
  await mkdir(to, { recursive: true });
  const info = await lstat(from).catch((error: NodeJS.ErrnoException) => {
    if (error.code === 'ENOENT') return null;
    throw error;
  });
  if (!info) return [];
  if (!info.isDirectory()) throw new Error('DATA_MANAGEMENT_INVALID_FULL_BACKUP');
  if (directory.startsWith('assets/')) await assertDirectory(join(source, 'assets'));
  const entries = (await readdir(from, { withFileTypes: true }))
    .filter((entry) => assetPathPattern.test(`${directory}/${entry.name}`))
    .toSorted((left, right) => (left.name < right.name ? -1 : left.name > right.name ? 1 : 0));
  const filesToCopy: { path: string; from: string; to: string }[] = [];
  for (const entry of entries) {
    if (!entry.isFile()) throw new Error('DATA_MANAGEMENT_INVALID_FULL_BACKUP');
    filesToCopy.push({
      path: `${directory}/${entry.name}`,
      from: join(from, entry.name),
      to: join(to, entry.name),
    });
  }
  return runWithBoundedConcurrency(filesToCopy, fileIoConcurrency, async (file) => ({
    path: file.path,
    sha256: await copyAndHashFile(file.from, file.to),
  }));
}

async function sanitizePortableDatabase(databasePath: string) {
  if (portableDatabaseSanitizerOverride) {
    await portableDatabaseSanitizerOverride(databasePath);
    return;
  }
  const workerUrl = fullBackupSanitizeWorkerUrl();
  if (existsSync(fileURLToPath(workerUrl))) {
    await runSanitizeWorker(workerUrl, databasePath, resolveSQLitePackagePath());
    return;
  }
  sanitizePortableDatabaseFile(databasePath, loadSQLiteDatabase());
}

async function runSanitizeWorker(workerUrl: URL, databasePath: string, sqlitePackagePath: string) {
  const worker = new Worker(workerUrl, {
    workerData: { databasePath, sqlitePackagePath } satisfies FullBackupSanitizeWorkerInput,
  });
  try {
    await new Promise<void>((resolvePromise, rejectPromise) => {
      worker.once('message', (result: FullBackupSanitizeWorkerResult) => {
        if (result.ok) {
          resolvePromise();
          return;
        }
        rejectPromise(new Error(result.message));
      });
      worker.once('error', rejectPromise);
      worker.once('exit', (code) => {
        rejectPromise(
          new Error(`Full backup sanitize worker exited unexpectedly with code ${code}`),
        );
      });
    });
  } finally {
    worker.removeAllListeners();
    await worker.terminate();
  }
}

function fullBackupSanitizeWorkerUrl() {
  const currentDir = dirname(fileURLToPath(import.meta.url));
  return new URL(
    basename(currentDir) === 'chunks'
      ? '../full-backup-sanitize-worker.js'
      : './full-backup-sanitize-worker.js',
    import.meta.url,
  );
}

async function assertDirectory(path: string) {
  if (!(await lstat(path)).isDirectory()) throw new Error('DATA_MANAGEMENT_INVALID_FULL_BACKUP');
}

async function assertRegularFile(path: string) {
  if (!(await lstat(path)).isFile()) throw new Error('DATA_MANAGEMENT_INVALID_FULL_BACKUP');
}

async function runWithBoundedConcurrency<T, R>(
  items: readonly T[],
  concurrency: number,
  task: (item: T, index: number) => Promise<R>,
): Promise<R[]> {
  if (items.length === 0) return [];
  const results: R[] = [];
  let nextIndex = 0;
  let failed = false;
  let firstError: unknown;
  const workerCount = Math.min(concurrency, items.length);

  async function worker() {
    while (!failed && nextIndex < items.length) {
      const index = nextIndex;
      nextIndex += 1;
      try {
        results[index] = await task(items[index], index);
      } catch (error) {
        if (!failed) {
          failed = true;
          firstError = error;
        }
        return;
      }
    }
  }

  await Promise.allSettled(Array.from({ length: workerCount }, () => worker()));
  if (failed) throw firstError;
  return results;
}

async function copyAndHashFile(sourcePath: string, targetPath: string) {
  const hash = createHash('sha256');
  const hashTap = new Transform({
    transform(chunk, _encoding, callback) {
      hash.update(chunk);
      callback(null, chunk);
    },
  });
  await pipeline(createReadStream(sourcePath), hashTap, createWriteStream(targetPath));
  return hash.digest('hex');
}

async function hashFile(path: string) {
  const hash = createHash('sha256');
  for await (const chunk of createReadStream(path)) hash.update(chunk);
  return hash.digest('hex');
}

function backupDirectoryName() {
  return `yomitomo-backup-${new Date().toISOString().replace(/[:.]/g, '-')}-${randomUUID().slice(0, 8)}`;
}

export const fullBackupTestApi = {
  copyAndHashFile,
  runSanitizeWorker,
  setPortableDatabaseSanitizer(sanitizer: PortableDatabaseSanitizer | null) {
    portableDatabaseSanitizerOverride = sanitizer;
  },
};
