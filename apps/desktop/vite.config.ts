import { copyFileSync, cpSync, existsSync, mkdirSync, readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { OfflineAudioContext, encoder } from '@descript/web-audio-js';
import react from '@vitejs/plugin-react';
import { agentPersonalities } from '@yomitomo/shared/agent-presets';
import {
  createInteractionSoundSynth,
  INTERACTION_SOUND_IDS,
  type InteractionSoundId,
  type MinimalAudioContext,
} from '@yomitomo/shared/sound-synth';
import { defineConfig, runnerImport, type Plugin } from 'vite';

const root = dirname(fileURLToPath(import.meta.url));
const rendererRoot = resolve(root, 'src/renderer');
const mygoDistDir = resolve(root, 'internal/frontend/dist');
const mygoBridgeEntry = resolve(root, 'src/mygo/mygo-bridge.ts');
const pdfiumWasmSrc = resolve(root, 'node_modules/@embedpdf/pdfium/dist/pdfium.wasm');
const fontsSrcDir = resolve(rendererRoot, 'src/assets/fonts');

// Inject the MyGo desktop bridge as the very first side-effect import of main.tsx
// so window.yomitomoDesktop is installed before any module reads it.
function mygoBridgeInjectionPlugin(): Plugin {
  const mainEntry = resolve(rendererRoot, 'src/main.tsx');
  return {
    name: 'yomitomo-mygo-bridge',
    enforce: 'pre',
    transform(code, id) {
      if (resolve(id.split('?')[0]) !== mainEntry) return null;
      return {
        code: `import ${JSON.stringify(mygoBridgeEntry)};\n${code}`,
        map: null,
      };
    },
  };
}

// WKWebView does not expose -webkit-app-region via CSS.supports; MyGo reads --app-region instead.
function mygoAppRegionCssPlugin(): Plugin {
  const appRegionPattern = /-webkit-app-region\s*:\s*(drag|no-drag)\s*;?/g;
  const fontsCssPath = resolve(rendererRoot, 'src/styles/fonts.css');
  const addMyGoAppRegion = (source: string) =>
    source.includes('-webkit-app-region')
      ? source.replace(appRegionPattern, (match, mode: string) => {
          const semi = match.endsWith(';') ? '' : ';';
          return `${match}${semi}--app-region:${mode};`;
        })
      : source;
  return {
    name: 'yomitomo-mygo-css-compat',
    enforce: 'pre',
    transform(code, id) {
      const cleanId = resolve(id.split('?')[0]);
      let next = code;
      if (cleanId === fontsCssPath) {
        next = next.replaceAll('./assets/fonts/', '../assets/fonts/');
      }
      if (cleanId.endsWith('.css')) {
        next = addMyGoAppRegion(next);
      }
      return next === code ? null : { code: next, map: null };
    },
    generateBundle(_options, bundle) {
      for (const item of Object.values(bundle)) {
        if (item.type === 'asset' && item.fileName.endsWith('.css')) {
          const css =
            typeof item.source === 'string'
              ? item.source
              : Buffer.from(item.source).toString('utf8');
          const rewritten = addMyGoAppRegion(
            css.replace(/url\((["']?)\.\/styles\/assets\/fonts\//g, 'url($1/styles/assets/fonts/'),
          );
          if (rewritten !== css) {
            item.source = rewritten;
          }
          continue;
        }
        // packages/reader-ui embeds -webkit-app-region rules inside JS stylesheet strings.
        if (item.type === 'chunk' && item.code.includes('-webkit-app-region')) {
          item.code = addMyGoAppRegion(item.code);
        }
      }
    },
  };
}

function dropEmbedPdfFallbackWasm(): Plugin {
  return {
    name: 'drop-embedpdf-fallback-wasm',
    generateBundle(_options, bundle) {
      for (const [key, item] of Object.entries(bundle)) {
        if (item.fileName && /^assets\/pdfium-[^/]+\.wasm$/.test(item.fileName)) {
          delete bundle[key];
        }
      }
    },
  };
}

async function renderEffect(id: InteractionSoundId) {
  const sampleRate = 44100;
  let render!: OfflineAudioContext['startRendering'];
  // Fix the synth's pitch and noise variation so identical builds emit identical audio.
  let seed = 2933;
  const synth = createInteractionSoundSynth({
    random: () => {
      seed = (seed * 16807) % 2147483647;
      return seed / 2147483647;
    },
    // The engine declares both channel indices as required on connect(),
    // though it defaults them to zero like the browser.
    getAudioContextConstructor: () =>
      class extends OfflineAudioContext {
        constructor() {
          super(1, sampleRate, sampleRate);
          render = () => this.startRendering();
        }
      } as unknown as new () => MinimalAudioContext,
  });
  if (!synth.play(id, { volume: 1 })) throw new Error(`Failed to render ${id}`);
  const samples: Float32Array = (await render()).getChannelData(0);
  const end = samples.findLastIndex((sample) => Math.abs(sample) > 1 / 32768);
  if (end < 0) throw new Error(`Silent effect: ${id}`);
  const buffer = await encoder.encode({ sampleRate, channelData: [samples.subarray(0, end + 1)] });
  return new Uint8Array(buffer);
}

function runtimeAssetsPlugin(): Plugin {
  return {
    name: 'copy-runtime-assets-for-mygo',
    async generateBundle(_options, bundle) {
      const {
        module: { nativeReaderResources, recordedSoundEffects },
      } = await runnerImport<typeof import('./src/mygo/native-reader-resources')>(
        resolve(root, 'src/mygo/native-reader-resources.ts'),
        { ssr: { noExternal: [/^@yomitomo\//] } },
      );
      const logos: Record<string, string> = {};
      const covers: Record<string, string> = {};
      const media: Record<string, string> = {};
      for (const asset of Object.values(bundle)) {
        if (asset.type !== 'asset') continue;
        for (const path of asset.originalFileNames) {
          const match = path.match(/agent-personas\/([^/]+)\/[^/]+\/(.+)-cover\.webp$/);
          if (match) covers[match[1] + '/' + match[2]] = asset.fileName;
          const avatar = path.match(/agent-personas\/([^/]+)\/[^/]+\/([^/]+\.webp)$/);
          if (avatar && !match) media[avatar[1] + '/' + avatar[2]] = asset.fileName;
          const local = path.match(/assets\/(?:onboarding|audio|reading-library|update)\/([^/]+)$/);
          if (local) media[local[1]] = asset.fileName;
          const logo = path.match(/assets\/providers\/([^/]+)$/);
          if (logo) logos[logo[1]] = asset.fileName;
        }
      }
      const sounds = Object.fromEntries(
        Object.entries(recordedSoundEffects).map(([key, effect]) => [
          key,
          { ...effect, urls: effect.urls.map((url) => media[url.slice(url.lastIndexOf('/') + 1)]) },
        ]),
      );
      for (const id of INTERACTION_SOUND_IDS) {
        if (id.startsWith('web.')) continue;
        const fileName = `sounds/${id}.wav`;
        this.emitFile({ type: 'asset', fileName, source: await renderEffect(id) });
        sounds[id] = { urls: [fileName], baseVolume: 1 };
      }
      const noticesPath = resolve(root, '../../THIRD_PARTY_NOTICES.md');
      const licenses = existsSync(noticesPath)
        ? readFileSync(noticesPath, 'utf8')
            .split('\n')
            .map((line) => line.trim())
            .filter(
              (line) =>
                line.startsWith('| ') && !line.includes('| Package |') && !line.includes('| --- |'),
            )
            .map((line) => {
              const cells = line
                .slice(1, -1)
                .split('|')
                .map((cell) => cell.trim());
              if (cells.length !== 4) return null;
              return {
                name: cells[0] || '',
                versions: cells[1] || '',
                license: cells[2] || '',
                homepage: cells[3]?.match(/\((https?:\/\/[^)]+)\)/)?.[1] || '',
              };
            })
            .filter((item): item is NonNullable<typeof item> => Boolean(item))
        : [];
      this.emitFile({
        type: 'asset',
        fileName: 'native-reader.json',
        source: JSON.stringify({
          ...nativeReaderResources,
          covers,
          licenses,
          logos,
          media,
          sounds,
        }),
      });
      this.emitFile({
        type: 'asset',
        fileName: 'agent-presets.json',
        source: JSON.stringify(
          agentPersonalities.map((preset) => ({
            id: 'agent_' + preset.id.replace(/[^A-Za-z0-9_]/g, '_'),
            kind: preset.kind,
            presetId: preset.id,
            enabled: preset.defaultEnabled,
            nickname: preset.name,
            username: preset.name,
            avatar: preset.name.slice(0, 1),
            annotationColor: preset.defaultColor,
            annotationDensity: 'medium',
            temperature: preset.temperature,
            soul: preset.soul,
          })),
        ),
      });
    },
    closeBundle() {
      if (existsSync(pdfiumWasmSrc)) {
        const targetDir = resolve(mygoDistDir, 'pdfium');
        mkdirSync(targetDir, { recursive: true });
        copyFileSync(pdfiumWasmSrc, resolve(targetDir, 'pdfium.wasm'));
      }
      if (existsSync(fontsSrcDir)) {
        const fontTarget = resolve(mygoDistDir, 'styles/assets/fonts');
        mkdirSync(fontTarget, { recursive: true });
        cpSync(fontsSrcDir, fontTarget, { recursive: true });
      }
    },
  };
}

export default defineConfig({
  root: rendererRoot,
  base: '/',
  server: {
    fs: {
      allow: [resolve(root, '../..')],
    },
  },
  build: {
    outDir: mygoDistDir,
    assetsInlineLimit: (path) => (path.endsWith('.mp3') ? false : undefined),
    emptyOutDir: true,
    minify: true,
    rollupOptions: {
      input: {
        main: resolve(rendererRoot, 'index.html'),
        'article-extractor': resolve(rendererRoot, 'article-extractor.html'),
      },
    },
  },
  plugins: [
    mygoBridgeInjectionPlugin(),
    mygoAppRegionCssPlugin(),
    react(),
    dropEmbedPdfFallbackWasm(),
    runtimeAssetsPlugin(),
  ],
});
