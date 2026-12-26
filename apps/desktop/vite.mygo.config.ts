import { copyFileSync, cpSync, existsSync, mkdirSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

const root = dirname(fileURLToPath(import.meta.url));
const rendererRoot = resolve(root, 'src/renderer');
const mygoDistDir = resolve(root, '../desktop-mygo/internal/frontend/dist');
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

function copyPdfiumWasmPlugin(): Plugin {
  return {
    name: 'copy-runtime-assets-for-mygo',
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
    emptyOutDir: true,
    minify: true,
    rollupOptions: {
      input: resolve(rendererRoot, 'index.html'),
    },
  },
  plugins: [
    mygoBridgeInjectionPlugin(),
    mygoAppRegionCssPlugin(),
    react(),
    dropEmbedPdfFallbackWasm(),
    copyPdfiumWasmPlugin(),
  ],
});
