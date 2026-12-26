#!/usr/bin/env node
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { resolve } from 'node:path';

const args = process.argv.slice(2);
const getArg = (flag) => {
  const i = args.indexOf(flag);
  return i >= 0 && i + 1 < args.length ? args[i + 1] : '';
};

const version = getArg('--version');
const outDir = resolve(getArg('--out') || 'build/transition');
const macApp = getArg('--mac-app');
const winExe = getArg('--win-exe');

if (!/^\d+\.\d+\.\d+$/.test(version) || (!macApp && !winExe)) {
  throw new Error('Provide --version X.Y.Z and either --mac-app or --win-exe');
}
mkdirSync(outDir, { recursive: true });

if (macApp) {
  const key = process.env.SPARKLE_ED_PRIVATE_KEY;
  if (!key) throw new Error('SPARKLE_ED_PRIVATE_KEY is required to sign the transition update');
  const temp = mkdtempSync(resolve(tmpdir(), 'yomitomo-transition-'));
  const zipName = `Yomitomo-${version}-mac-arm64.zip`;
  const feedName = 'appcast-mac-arm64.xml';
  const feedPath = resolve(temp, feedName);
  try {
    execFileSync('ditto', [
      '-c',
      '-k',
      '--sequesterRsrc',
      '--keepParent',
      macApp,
      resolve(temp, zipName),
    ]);
    execFileSync(
      getArg('--generate-appcast') || 'generate_appcast',
      [
        '--ed-key-file',
        '-',
        '-o',
        feedPath,
        '--versions',
        version,
        '--maximum-versions',
        '1',
        '--maximum-deltas',
        '0',
        '--download-url-prefix',
        `https://download.yomitomo.app/updates/releases/download/v${version}/`,
        temp,
      ],
      { input: key, stdio: ['pipe', 'inherit', 'inherit'] },
    );
    const feed = readFileSync(feedPath, 'utf8');
    if (
      !feed.includes(`<sparkle:version>${version}</sparkle:version>`) ||
      !feed.includes('sparkle:edSignature="')
    ) {
      throw new Error(
        'Sparkle did not sign this version. Check the bundle version and SUPublicEDKey.',
      );
    }
    copyFileSync(resolve(temp, zipName), resolve(outDir, zipName));
    copyFileSync(feedPath, resolve(outDir, feedName));
  } finally {
    rmSync(temp, { recursive: true, force: true });
  }
}

if (winExe) {
  const targetName = `Yomitomo-${version}-win-x64.exe`;
  const targetPath = resolve(outDir, targetName);
  if (resolve(winExe) !== targetPath) {
    copyFileSync(winExe, targetPath);
  }
  const bytes = readFileSync(targetPath);
  const sha512 = createHash('sha512').update(bytes).digest('base64');
  const size = bytes.length;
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
  console.log(
    `[transition] Created electron-updater manifest: ${ymlPath} (${targetName}, ${size} bytes)`,
  );
}
