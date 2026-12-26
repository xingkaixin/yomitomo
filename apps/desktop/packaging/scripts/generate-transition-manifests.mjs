#!/usr/bin/env node
/**
 * Generates Electron-compatible transition release metadata so existing Electron
 * installations seamlessly auto-upgrade to the MyGo desktop app:
 *
 * - Windows (`electron-updater`): writes `latest.yml` pointing at `Yomitomo-<ver>-win-x64.exe`
 * - macOS (`Sparkle 2.10.1`): zips `Yomitomo.app` as `Yomitomo-<ver>-mac-arm64.zip`
 *   ready for `apps/desktop/scripts/generate-sparkle-release.mjs` (`appcast-mac-arm64.xml`).
 */
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { copyFileSync, existsSync, mkdirSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { basename, resolve } from 'node:path';

const args = process.argv.slice(2);
const getArg = (flag) => {
  const i = args.indexOf(flag);
  return i >= 0 && i + 1 < args.length ? args[i + 1] : '';
};

const version = getArg('--version') || '0.20.0';
const outDir = resolve(getArg('--out') || 'build/transition');
const macApp = getArg('--mac-app');
const winExe = getArg('--win-exe');

mkdirSync(outDir, { recursive: true });

if (macApp && existsSync(macApp)) {
  const zipName = `Yomitomo-${version}-mac-arm64.zip`;
  const zipPath = resolve(outDir, zipName);
  execFileSync('ditto', ['-c', '-k', '--sequesterRsrc', '--keepParent', macApp, zipPath], {
    stdio: 'inherit',
  });
  console.log(`[transition] Created Sparkle zip: ${zipPath}`);
  console.log(
    `[transition] Next: run SPARKLE_ED_PRIVATE_KEY=... node apps/desktop/scripts/generate-sparkle-release.mjs on ${outDir} to produce appcast-mac-arm64.xml`,
  );
}

if (winExe && existsSync(winExe)) {
  const targetName = `Yomitomo-${version}-win-x64.exe`;
  const targetPath = resolve(outDir, targetName);
  if (resolve(winExe) !== targetPath) {
    copyFileSync(winExe, targetPath);
  }
  const bytes = readFileSync(targetPath);
  const sha512 = createHash('sha512').update(bytes).digest('base64');
  const size = statSync(targetPath).size;
  const releaseDate = new Date().toISOString();
  const yml = [
    `version: ${version}`,
    `files:`,
    `  - url: ${targetName}`,
    `    sha512: ${sha512}`,
    `    size: ${size}`,
    `path: ${targetName}`,
    `sha512: ${sha512}`,
    `releaseDate: '${releaseDate}'`,
    '',
  ].join('\n');
  const ymlPath = resolve(outDir, 'latest.yml');
  writeFileSync(ymlPath, yml, 'utf8');
  console.log(`[transition] Created electron-updater manifest: ${ymlPath} (${basename(targetPath)}, ${size} bytes)`);
}
