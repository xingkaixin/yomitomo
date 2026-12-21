import { access, chmod, mkdir, mkdtemp, rm, symlink, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { performance } from 'node:perf_hooks';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const testState = vi.hoisted(() => ({
  userData: '',
  defaultSession: {
    clearCache: vi.fn(),
    clearCodeCaches: vi.fn(),
  },
}));

vi.mock('electron', () => ({
  app: {
    getPath: () => testState.userData,
  },
  session: {
    defaultSession: testState.defaultSession,
  },
}));

import {
  chromiumCacheMaintenanceMarkerPath,
  inspectChromiumCache,
  runPendingChromiumCacheCleanup,
} from './chromium-cache-maintenance';

describe('chromium cache maintenance', () => {
  beforeEach(async () => {
    testState.userData = await mkdtemp(join(tmpdir(), 'yomitomo-chromium-cache-test-'));
    testState.defaultSession.clearCache.mockReset();
    testState.defaultSession.clearCodeCaches.mockReset();
    testState.defaultSession.clearCache.mockResolvedValue(undefined);
    testState.defaultSession.clearCodeCaches.mockResolvedValue(undefined);
  });

  afterEach(async () => {
    await rm(testState.userData, { recursive: true, force: true });
    testState.userData = '';
  });

  it('clears pending cache and removes only generated cache directories', async () => {
    await writeBytes(join(testState.userData, 'Cache', 'entry.bin'), 64);
    await writeBytes(join(testState.userData, 'Code Cache', 'js', 'entry.bin'), 64);
    await writeBytes(join(testState.userData, 'GPUCache', 'shader.bin'), 32);
    await writeBytes(
      join(testState.userData, 'Partitions', 'yomitomo-import-old', 'cache.bin'),
      16,
    );
    await writeBytes(join(testState.userData, 'Partitions', 'other-partition', 'data.bin'), 16);
    await inspectChromiumCache({ thresholdBytes: 1, userDataPath: testState.userData });

    const result = await runPendingChromiumCacheCleanup({ userDataPath: testState.userData });

    expect(result.status).toBe('cleaned');
    expect(testState.defaultSession.clearCache).toHaveBeenCalledOnce();
    expect(testState.defaultSession.clearCodeCaches).toHaveBeenCalledWith({ urls: [] });
    expect(await pathExists(join(testState.userData, 'Cache'))).toBe(false);
    expect(await pathExists(join(testState.userData, 'Code Cache'))).toBe(false);
    expect(await pathExists(join(testState.userData, 'GPUCache'))).toBe(false);
    expect(await pathExists(join(testState.userData, 'Partitions', 'yomitomo-import-old'))).toBe(
      false,
    );
    expect(await pathExists(join(testState.userData, 'Partitions', 'other-partition'))).toBe(true);
    expect(await pathExists(chromiumCacheMaintenanceMarkerPath(testState.userData))).toBe(false);
  });

  it('does not block startup when the pending marker is corrupted', async () => {
    const logger = testLogger();
    await mkdir(dirname(chromiumCacheMaintenanceMarkerPath(testState.userData)), {
      recursive: true,
    });
    await writeFile(chromiumCacheMaintenanceMarkerPath(testState.userData), '{', 'utf8');

    const result = await runPendingChromiumCacheCleanup({
      logger,
      userDataPath: testState.userData,
    });

    expect(result).toEqual({ status: 'failed', reason: 'marker_read_failed' });
    expect(testState.defaultSession.clearCache).not.toHaveBeenCalled();
    expect(await pathExists(chromiumCacheMaintenanceMarkerPath(testState.userData))).toBe(false);
    expect(logger.error).toHaveBeenCalledWith(
      'chromium_cache.marker_read_failed',
      expect.any(SyntaxError),
      expect.objectContaining({
        markerPath: chromiumCacheMaintenanceMarkerPath(testState.userData),
      }),
    );
  });

  it('calculates exact footprint across nested dirs, missing roots, non-directory roots, and symlinks in deterministic order', async () => {
    const cacheDir = join(testState.userData, 'Cache');
    const externalFile = join(testState.userData, 'external-large.bin');
    await writeBytes(join(cacheDir, 'a', 'b', 'c.bin'), 100);
    await writeBytes(join(testState.userData, 'Code Cache', 'js', 'v8', 'chunk.bin'), 250);
    await writeBytes(join(testState.userData, 'GrShaderCache'), 42);
    await writeBytes(
      join(testState.userData, 'Partitions', 'yomitomo-import-1', 'nested', 'blob.bin'),
      50,
    );
    await writeBytes(join(testState.userData, 'Partitions', 'other-partition', 'ignored.bin'), 999);
    await writeBytes(externalFile, 4_096);
    await symlink(externalFile, join(cacheDir, 'linked-file.bin'));
    await symlink(cacheDir, join(cacheDir, 'self-cycle'));

    const result = await inspectChromiumCache({
      thresholdBytes: 1_000_000,
      userDataPath: testState.userData,
    });

    expect(result.status).toBe('skipped');
    expect(result.failedDirectoryCount).toBe(0);
    expect(result.totalBytes).toBe(442);
    expect(
      result.directories.map((dir) => ({
        bytes: dir.bytes,
        exists: dir.exists,
        failed: dir.failed,
        key: dir.key,
      })),
    ).toEqual([
      { bytes: 100, exists: true, failed: false, key: 'http-cache' },
      { bytes: 250, exists: true, failed: false, key: 'code-cache' },
      { bytes: 0, exists: false, failed: false, key: 'gpu-cache' },
      { bytes: 0, exists: false, failed: false, key: 'dawn-cache' },
      { bytes: 0, exists: false, failed: false, key: 'shader-cache' },
      { bytes: 42, exists: true, failed: false, key: 'gr-shader-cache' },
      { bytes: 50, exists: true, failed: false, key: 'legacy-import-partition:yomitomo-import-1' },
    ]);
  });

  it('isolates per-directory read errors without failing sibling cache directories', async () => {
    if (process.platform === 'win32' || process.getuid?.() === 0) return;

    const blockedDir = join(testState.userData, 'Code Cache', 'blocked');
    await writeBytes(join(testState.userData, 'Cache', 'good.bin'), 128);
    await writeBytes(join(blockedDir, 'secret.bin'), 64);
    await chmod(blockedDir, 0o000);

    try {
      const result = await inspectChromiumCache({
        thresholdBytes: 1_000_000,
        userDataPath: testState.userData,
      });

      expect(result.failedDirectoryCount).toBe(1);
      expect(result.totalBytes).toBe(128);
      expect(result.directories.map((dir) => dir.key)).toEqual([
        'http-cache',
        'code-cache',
        'gpu-cache',
        'dawn-cache',
        'shader-cache',
        'gr-shader-cache',
      ]);
      expect(result.directories[0]).toMatchObject({
        bytes: 128,
        exists: true,
        failed: false,
        key: 'http-cache',
      });
      expect(result.directories[1]).toMatchObject({
        bytes: 0,
        error: expect.any(String),
        exists: false,
        failed: true,
        key: 'code-cache',
      });
    } finally {
      await chmod(blockedDir, 0o700);
    }
  });

  it('walks a deep multi-thousand-file tree with bounded concurrency and exact byte totals', async () => {
    const cacheDirs = ['Cache', 'Code Cache', 'GPUCache', 'DawnCache'];
    const payload = Buffer.alloc(128, 1);
    const bucketsPerRoot = 10;
    const filesPerBucket = 60; // 4 * 10 * 60 = 2,400 files

    for (const dirName of cacheDirs) {
      for (let bucket = 0; bucket < bucketsPerRoot; bucket += 1) {
        const subDir = join(testState.userData, dirName, `bucket-${bucket}`);
        await mkdir(subDir, { recursive: true });
        await Promise.all(
          Array.from({ length: filesPerBucket }, (_, index) =>
            writeFile(join(subDir, `entry-${index}.bin`), payload),
          ),
        );
      }
    }

    // Nest deeper than CACHE_WALK_CONCURRENCY (24) to verify no worker-pool deadlock.
    let deepDir = join(testState.userData, 'ShaderCache');
    for (let depth = 0; depth < 30; depth += 1) {
      deepDir = join(deepDir, `d${depth}`);
    }
    await writeBytes(join(deepDir, 'leaf.bin'), 64);

    const expectedBytes = cacheDirs.length * bucketsPerRoot * filesPerBucket * 128 + 64;
    const startedAt = performance.now();
    const result = await inspectChromiumCache({
      thresholdBytes: expectedBytes + 1,
      userDataPath: testState.userData,
    });
    const elapsedMs = performance.now() - startedAt;

    expect(result.failedDirectoryCount).toBe(0);
    expect(result.totalBytes).toBe(expectedBytes);
    expect(elapsedMs).toBeLessThan(10_000);
  });
});

function testLogger() {
  return {
    error: vi.fn(),
    info: vi.fn(),
  };
}

async function writeBytes(path: string, byteLength: number) {
  await mkdir(dirname(path), { recursive: true });
  await writeFile(path, Buffer.alloc(byteLength), 'binary');
}

async function pathExists(path: string) {
  try {
    await access(path);
    return true;
  } catch {
    return false;
  }
}
