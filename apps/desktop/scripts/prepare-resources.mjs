#!/usr/bin/env node
import { execFileSync } from 'node:child_process';
import { cpSync, existsSync, mkdirSync, rmSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const desktopDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const resourcesDir = resolve(desktopDir, 'resources');
const allowMissingNative =
  process.argv.includes('--allow-missing-native') ||
  process.env.YOMITOMO_ALLOW_MISSING_EMBED === '1';

function firstExisting(paths) {
  return paths.find((candidate) => existsSync(candidate)) || '';
}

function defaultTargetPlatform() {
  const explicit = (process.env.MYGO_PLATFORM || process.env.TARGET_PLATFORM || '')
    .trim()
    .toLowerCase();
  if (explicit) return explicit.replace('/', '-');
  if (process.platform === 'darwin') return 'darwin-arm64';
  if (process.platform === 'win32') return 'windows-amd64';
  return '';
}

function stageNativeTarget({
  platform,
  bridgeCandidates,
  ortPath,
  bridgeOutName,
  ortOutName,
  required,
}) {
  const bridge = firstExisting(bridgeCandidates);
  const hasOrt = existsSync(ortPath);
  if (bridge && hasOrt) {
    const outDir = resolve(resourcesDir, platform);
    mkdirSync(outDir, { recursive: true });
    cpSync(bridge, resolve(outDir, bridgeOutName));
    cpSync(ortPath, resolve(outDir, ortOutName));
    console.log(`[prepare-resources] Staged ${platform} ONNX embedding libraries.`);
    return;
  }
  if (!required || allowMissingNative) return;

  const missing = [];
  if (!bridge) missing.push(`native bridge (${bridgeCandidates.join(' or ')})`);
  if (!hasOrt) missing.push(`ONNX Runtime (${ortPath})`);
  throw new Error(
    `[prepare-resources] Missing ${platform} embedding libraries: ${missing.join(', ')}. ` +
      'Build native/yomitomo-embed first with: cargo build --release --manifest-path native/yomitomo-embed/Cargo.toml ' +
      '(or pass --allow-missing-native / YOMITOMO_ALLOW_MISSING_EMBED=1 for local dev packaging).',
  );
}

console.log('[prepare-resources] Building React renderer via vite.config.ts...');
execFileSync('pnpm', ['--dir', desktopDir, 'exec', 'vite', 'build'], {
  stdio: 'inherit',
});

// Stage frontend-dist into resources/frontend-dist so mygo build bundles it into
// Contents/Resources/frontend-dist (macOS) or <appDir>/frontend-dist (Windows/Linux).
const builtDist = resolve(desktopDir, 'internal/frontend/dist');
const stagedDist = resolve(resourcesDir, 'frontend-dist');
rmSync(stagedDist, { recursive: true, force: true });
mkdirSync(resourcesDir, { recursive: true });
cpSync(builtDist, stagedDist, { recursive: true });

const targetPlatform = defaultTargetPlatform();

stageNativeTarget({
  platform: 'darwin-arm64',
  bridgeCandidates: [
    resolve(
      desktopDir,
      'native/yomitomo-embed/target/aarch64-apple-darwin/release/libyomitomo_embed.dylib',
    ),
    resolve(desktopDir, 'native/yomitomo-embed/target/release/libyomitomo_embed.dylib'),
  ],
  ortPath: resolve(
    desktopDir,
    'node_modules/onnxruntime-node/bin/napi-v6/darwin/arm64/libonnxruntime.1.24.3.dylib',
  ),
  bridgeOutName: 'libyomitomo_embed.dylib',
  ortOutName: 'libonnxruntime.1.24.3.dylib',
  required: targetPlatform === 'darwin-arm64',
});

stageNativeTarget({
  platform: 'windows-amd64',
  bridgeCandidates: [
    resolve(
      desktopDir,
      'native/yomitomo-embed/target/x86_64-pc-windows-msvc/release/yomitomo_embed.dll',
    ),
    resolve(desktopDir, 'native/yomitomo-embed/target/release/yomitomo_embed.dll'),
  ],
  ortPath: resolve(
    desktopDir,
    'node_modules/onnxruntime-node/bin/napi-v6/win32/x64/onnxruntime.dll',
  ),
  bridgeOutName: 'yomitomo_embed.dll',
  ortOutName: 'onnxruntime.dll',
  required: targetPlatform === 'windows-amd64',
});

console.log('[prepare-resources] Done.');
