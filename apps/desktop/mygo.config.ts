import pkg from './package.json' with { type: 'json' };

const publicKey = process.env.MYGO_UPDATER_PUBLIC_KEY?.trim();
if (!publicKey && process.env.MYGO_UPDATER_PRIVATE_KEY) {
  throw new Error('Set MYGO_UPDATER_PUBLIC_KEY when building signed updates.');
}

export default {
  name: 'Yomitomo',
  slug: 'yomitomo',
  identifier: 'app.yomitomo.desktop',
  version: pkg.version,
  updates: publicKey ? { publicKey, url: 'https://download.yomitomo.app/updates' } : undefined,
  copyright: 'Copyright © 2026 Yomitomo',
  publisher: 'Yomitomo',
  main: './cmd/yomitomo',
  out: 'build',
  icon: 'resources/icon.png',
  buildCommand: 'node scripts/prepare-resources.mjs',
  macos: {
    icon: 'resources/icon.icns',
    minimumSystemVersion: '13.0',
    formats: ['dmg'],
    infoPlist: {
      CFBundleDisplayName: 'Yomitomo',
      LSApplicationCategoryType: 'public.app-category.productivity',
      NSHighResolutionCapable: true,
      // Sparkle only signs the transition ZIP when the app declares Electron’s public key.
      SUPublicEDKey: '87a6aKP7MeF4C7IkoHWrmD4M36q0PVi/KUdj1NF4iWQ=',
    },
  },
  windows: {
    icon: 'resources/icon.ico',
    displayName: 'Yomitomo',
    installDirName: 'Yomitomo',
    installerInclude: 'packaging/windows/electron-migration.nsh',
  },
};
