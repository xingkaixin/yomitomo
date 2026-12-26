#!/usr/bin/env node
import { execFileSync } from 'node:child_process';
import { cpSync, existsSync, mkdirSync, rmSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = resolve(root, '../..');
const desktopDir = resolve(repoRoot, 'apps/desktop');
const resourcesDir = resolve(root, 'resources');

console.log('[prepare-resources] Building React renderer via vite.mygo.config.ts...');
execFileSync('pnpm', ['--dir', desktopDir, 'exec', 'vite', 'build', '--config', 'vite.mygo.config.ts'], {
  stdio: 'inherit',
});

// Stage frontend-dist into resources/frontend-dist so mygo build bundles it into
// Contents/Resources/frontend-dist (macOS) or <appDir>/frontend-dist (Windows/Linux).
const builtDist = resolve(root, 'internal/frontend/dist');
const stagedDist = resolve(resourcesDir, 'frontend-dist');
rmSync(stagedDist, { recursive: true, force: true });
mkdirSync(resourcesDir, { recursive: true });
cpSync(builtDist, stagedDist, { recursive: true });

// Stage localized release notes JSON.
const releaseNotesSrc = resolve(desktopDir, 'resources/release-notes');
const releaseNotesDst = resolve(resourcesDir, 'release-notes');
if (existsSync(releaseNotesSrc)) {
  rmSync(releaseNotesDst, { recursive: true, force: true });
  cpSync(releaseNotesSrc, releaseNotesDst, { recursive: true });
}

// Stage macOS arm64 native embedding bridge + ONNX Runtime 1.24.3 dylib if built.
const macNativeDir = resolve(resourcesDir, 'darwin-arm64');
const macBridge = resolve(root, 'native/yomitomo-embed/target/release/libyomitomo_embed.dylib');
const macOrt = resolve(
  repoRoot,
  'node_modules/.pnpm/onnxruntime-node@1.24.3/node_modules/onnxruntime-node/bin/napi-v6/darwin/arm64/libonnxruntime.1.24.3.dylib',
);
if (existsSync(macBridge) && existsSync(macOrt)) {
  mkdirSync(macNativeDir, { recursive: true });
  cpSync(macBridge, resolve(macNativeDir, 'libyomitomo_embed.dylib'));
  cpSync(macOrt, resolve(macNativeDir, 'libonnxruntime.1.24.3.dylib'));
  console.log('[prepare-resources] Staged darwin-arm64 ONNX embedding libraries.');
}

// Stage Windows x64 native embedding bridge + ONNX Runtime DLL if built.
const winNativeDir = resolve(resourcesDir, 'windows-amd64');
const winBridge = resolve(root, 'native/yomitomo-embed/target/x86_64-pc-windows-msvc/release/yomitomo_embed.dll');
const winOrt = resolve(
  repoRoot,
  'node_modules/.pnpm/onnxruntime-node@1.24.3/node_modules/onnxruntime-node/bin/napi-v6/win32/x64/onnxruntime.dll',
);
if (existsSync(winBridge) && existsSync(winOrt)) {
  mkdirSync(winNativeDir, { recursive: true });
  cpSync(winBridge, resolve(winNativeDir, 'yomitomo_embed.dll'));
  cpSync(winOrt, resolve(winNativeDir, 'onnxruntime.dll'));
  console.log('[prepare-resources] Staged windows-amd64 ONNX embedding libraries.');
}

console.log('[prepare-resources] Done.');
