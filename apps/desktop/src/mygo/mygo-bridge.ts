import type {
  AgentDistillationReviewPayload,
  ArticleStorePatch,
  ArticleTranslationUpdateEvent,
  AssistantPassageRevealRequest,
  AssistantRunEvent,
  CollectionStorePatch,
  DesktopStore,
  LibraryPinPatch,
} from '@yomitomo/shared';
import type { AppMenuCommand } from '../app-menu-types';
import { DesktopStoreLoadError } from '../app-store-errors';
import type { AppUpdateState } from '../app-update-types';
import {
  desktopIpcInvokeRoutes,
  type AnnotationDiscussionWindowStateEvent,
  type AnnotationDiscussionWindowTransition,
  type AnnotationDistillationCommittedEvent,
  type DesktopIpcInvokeApi,
  type DesktopIpcInvokeChannel,
  type DesktopIpcStreamChannel,
  type DesktopIpcStreamEvent,
  type DesktopIpcStreamProgressEvent,
  type DesktopIpcStreamResponseChannel,
  type DesktopIpcToRendererEventArgs,
  type DesktopIpcToRendererEventChannel,
  type WeReadState,
} from '../ipc-contract';
import { desktopIpcErrorFromSerialized, type DesktopIpcInvokeEnvelope } from '../ipc-errors';
import {
  createDesktopIpcStreamClient,
  type DesktopIpcStreamTransport,
} from '../preload/ipc-stream-client';
import type { YomitomoDesktopApi } from '../preload';

interface MyGoRuntime {
  platform?: string;
  windowId?: number;
  call: (method: string, ...args: unknown[]) => Promise<unknown>;
  on: (event: string, listener: (payload: unknown) => void) => () => void;
}

declare global {
  interface Window {
    mygo?: MyGoRuntime;
  }
}

const bridgeLoadedAt = performance.now();

function normalizeNodePlatform(raw?: string): NodeJS.Platform {
  const v = (raw || '').toLowerCase();
  if (v === 'darwin' || v === 'macos' || v === 'mac') return 'darwin';
  if (v === 'win32' || v === 'windows' || v === 'win') return 'win32';
  if (v === 'linux') return 'linux';
  const ua = typeof navigator !== 'undefined' ? navigator.userAgent.toLowerCase() : '';
  if (ua.includes('mac')) return 'darwin';
  if (ua.includes('win')) return 'win32';
  return 'linux';
}

function arrayBufferToBase64(buf: ArrayBuffer): string {
  const bytes = new Uint8Array(buf);
  let binary = '';
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(binary);
}

function base64ToUint8Array(b64: string): Uint8Array {
  const binary = atob(b64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes;
}

function encodeArgForGo(value: unknown, preserveUnset = false): unknown {
  if (value instanceof ArrayBuffer) {
    return { __mygoBase64: arrayBufferToBase64(value) };
  }
  if (ArrayBuffer.isView(value)) {
    const view = new Uint8Array(value.buffer, value.byteOffset, value.byteLength);
    return { __mygoBase64: arrayBufferToBase64(view.slice().buffer) };
  }
  if (Array.isArray(value)) {
    return value.map((item) => encodeArgForGo(item));
  }
  if (value && typeof value === 'object') {
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(value)) {
      if (v !== undefined) out[k] = encodeArgForGo(v);
      else if (preserveUnset) out[k] = null;
    }
    return out;
  }
  return value;
}

function decodeResultFromGo(channel: DesktopIpcInvokeChannel, value: unknown): unknown {
  if (channel === 'app:capture-region' && value && typeof value === 'object') {
    const rec = value as Record<string, unknown>;
    if (typeof rec.pixels === 'string') {
      return { ...rec, pixels: base64ToUint8Array(rec.pixels) };
    }
  }
  if (value && typeof value === 'object') {
    const rec = value as Record<string, unknown>;
    const b64 = rec['__mygoBase64'];
    if (typeof b64 === 'string') {
      return base64ToUint8Array(b64).buffer;
    }
  }
  return value;
}

function isAppMenuCommand(value: unknown): value is AppMenuCommand {
  return (
    value === 'backup-database' ||
    value === 'check-updates' ||
    value === 'import-ebook' ||
    value === 'import-pdf' ||
    value === 'import-text' ||
    value === 'import-web' ||
    value === 'open-about' ||
    value === 'open-model-settings' ||
    value === 'open-release-notes' ||
    value === 'open-settings' ||
    value === 'open-help-docs' ||
    value === 'quick-search' ||
    value === 'report-issue' ||
    value === 'restore-database' ||
    value === 'sync-weread'
  );
}

async function fetchBinaryMedia(kind: 'ebook' | 'pdf', id: string): Promise<ArrayBuffer> {
  const response = await fetch(`/__yomitomo__/${kind}/${encodeURIComponent(id)}`);
  if (response.status === 404) throw new Error(`${kind.toUpperCase()}_SOURCE_FILE_MISSING`);
  if (!response.ok) {
    throw new Error(`Failed to read binary resource (${response.status})`);
  }
  return response.arrayBuffer();
}

async function migrateElectronReaderStorage(runtime: MyGoRuntime) {
  const marker = 'yomitomo.desktop.electronReaderStorageMigrated';
  try {
    if (localStorage.getItem(marker)) return;
    const entries = await runtime.call('DesktopIPC.ElectronReaderStorage');
    if (!entries || typeof entries !== 'object') return;
    for (const [key, value] of Object.entries(entries)) {
      if (typeof value === 'string' && localStorage.getItem(key) === null) {
        localStorage.setItem(key, value);
      }
    }
    localStorage.setItem(marker, '1');
  } catch {
    // Retry on the next startup if the Electron profile is still in use.
  }
}

async function restoreNativeReaderAppearance(runtime: MyGoRuntime) {
  try {
    const saved = await runtime.call('DesktopIPC.NativeReaderAppearance');
    if (!saved || typeof saved !== 'object') return;
    const { backgrounds, pdfEyeCare, ...settings } = saved as Record<string, unknown>;
    localStorage.setItem('yomitomo.desktop.readerSettings', JSON.stringify(settings));
    localStorage.setItem('yomitomo.desktop.readerBackgroundsByTone', JSON.stringify(backgrounds));
    localStorage.setItem('yomitomo.desktop.pdfEyeCareMode', pdfEyeCare ? '1' : '0');
  } catch {
    // Keep the WebView's own preferences when local storage is unavailable.
  }
}

function installMyGoDesktopBridge() {
  if ((globalThis as { yomitomoDesktop?: unknown }).yomitomoDesktop) return;
  const runtime = window.mygo;
  if (!runtime) return;
  const params = new URLSearchParams(window.location.search);
  const nativeReader = params.has('native-article');
  let restoredAppearance = false;

  function onRendererEvent<Channel extends DesktopIpcToRendererEventChannel>(
    channel: Channel,
    callback: (...args: DesktopIpcToRendererEventArgs<Channel>) => void,
  ) {
    return runtime!.on(channel, (payload) => {
      Reflect.apply(
        callback,
        undefined,
        payload === undefined || payload === null ? [] : [payload],
      );
    });
  }

  async function invokeChannel(
    channel: DesktopIpcInvokeChannel,
    args: unknown[],
  ): Promise<unknown> {
    if (channel === 'ebook:read-file' && typeof args[0] === 'string') {
      return fetchBinaryMedia('ebook', args[0]);
    }
    if (channel === 'pdf:read-file' && typeof args[0] === 'string') {
      return fetchBinaryMedia('pdf', args[0]);
    }
    // A present but unset settings field clears an override. Omitted fields keep their value.
    const encodedArgs = args.map((arg) => encodeArgForGo(arg, channel === 'settings:save'));
    const raw = await runtime!.call('DesktopIPC.Invoke', channel, encodedArgs);
    const envelope = raw as DesktopIpcInvokeEnvelope<unknown>;
    if (envelope && typeof envelope === 'object' && 'ok' in envelope) {
      if (envelope.ok) {
        if (channel === 'store:get' || channel === 'appLock:unlock') {
          await migrateElectronReaderStorage(runtime!);
          if (!params.has('window') && (!restoredAppearance || channel === 'appLock:unlock')) {
            restoredAppearance = true;
            await restoreNativeReaderAppearance(runtime!);
          }
        }
        if (channel === 'pdf:get-thumbnail' && !envelope.value && typeof args[0] === 'string') {
          const id = args[0];
          const { renderPdfThumbnail } = await import('./pdf-thumbnail');
          const jpeg = await renderPdfThumbnail(() => fetchBinaryMedia('pdf', id));
          if (!jpeg) return '';
          const data = arrayBufferToBase64(jpeg);
          await runtime!.call('DesktopIPC.Invoke', 'pdf:cache-thumbnail', [id, data]);
          return `data:image/jpeg;base64,${data}`;
        }
        return decodeResultFromGo(channel, envelope.value);
      }
      throw desktopIpcErrorFromSerialized(envelope.error);
    }
    return decodeResultFromGo(channel, raw);
  }

  const streamListeners = new Map<string, Set<(event: unknown) => void>>();
  let unsubscribeStreamMux: (() => void) | null = null;

  function ensureStreamMux() {
    if (unsubscribeStreamMux) return;
    unsubscribeStreamMux = runtime!.on('ipc:stream', (payload) => {
      if (!payload || typeof payload !== 'object') return;
      const envelope = payload as { channel?: unknown; requestId?: unknown; event?: unknown };
      if (typeof envelope.channel !== 'string' || typeof envelope.requestId !== 'string') return;
      const listeners = streamListeners.get(`${envelope.channel}:${envelope.requestId}`);
      if (!listeners) return;
      for (const listener of listeners) {
        listener(envelope.event);
      }
    });
  }

  const streamTransport: DesktopIpcStreamTransport = {
    subscribe<Channel extends DesktopIpcStreamChannel>(
      channel: DesktopIpcStreamResponseChannel<Channel>,
      callback: (event: DesktopIpcStreamEvent<Channel>) => void,
    ) {
      ensureStreamMux();
      let listeners = streamListeners.get(channel);
      if (!listeners) {
        listeners = new Set();
        streamListeners.set(channel, listeners);
      }
      const wrapped = (event: unknown) => {
        callback(event as DesktopIpcStreamEvent<Channel>);
      };
      listeners.add(wrapped);
      return () => {
        const current = streamListeners.get(channel);
        if (!current) return;
        current.delete(wrapped);
        if (current.size === 0) {
          streamListeners.delete(channel);
        }
        if (streamListeners.size === 0 && unsubscribeStreamMux) {
          unsubscribeStreamMux();
          unsubscribeStreamMux = null;
        }
      };
    },
    send(channel, request) {
      void runtime.call('DesktopIPC.StartStream', channel, request.requestId, request.payload);
    },
    cancel(request) {
      void runtime.call('DesktopIPC.CancelStream', request.channel, request.requestId);
    },
  };
  const streamClient = createDesktopIpcStreamClient(streamTransport);

  const invokeApiRecord: Record<string, unknown> = {};
  for (const channel of Object.keys(desktopIpcInvokeRoutes) as DesktopIpcInvokeChannel[]) {
    const route = desktopIpcInvokeRoutes[channel] as readonly string[];
    let target = invokeApiRecord;
    for (const segment of route.slice(0, -1)) {
      const child = target[segment];
      if (child && typeof child === 'object') {
        target = child as Record<string, unknown>;
      } else {
        const next: Record<string, unknown> = {};
        target[segment] = next;
        target = next;
      }
    }
    const operation = route.at(-1);
    if (operation) {
      target[operation] = (...args: unknown[]) => invokeChannel(channel, args);
    }
  }
  const invokeApi = invokeApiRecord as DesktopIpcInvokeApi;

  const api: YomitomoDesktopApi = {
    platform: normalizeNodePlatform(runtime.platform),
    startupTiming: {
      preloadLoadedAt: bridgeLoadedAt,
    },
    ...invokeApi,
    app: {
      ...invokeApi.app,
      showMainWindow: () => {
        void runtime.call('DesktopIPC.RendererReady');
      },
      returnToNativeLibrary: nativeReader
        ? () => void runtime.call('DesktopIPC.ReturnToNativeLibrary')
        : undefined,
      onMenuCommand: (callback: (command: AppMenuCommand) => void) =>
        onRendererEvent('app-menu:command', (command) => {
          if (isAppMenuCommand(command)) callback(command);
        }),
    },
    store: {
      ...invokeApi.store,
      getState: async () => {
        const result = await invokeApi.store.getStateResult();
        if (result.ok) return result.store;
        throw new DesktopStoreLoadError(result.error);
      },
      onUpdated: (callback: (store: DesktopStore) => void) =>
        onRendererEvent('store:updated', callback),
    },
    annotations: {
      ...invokeApi.annotations,
      discussion: {
        ...invokeApi.annotations.discussion,
        onTransition: (callback: (event: AnnotationDiscussionWindowTransition) => void) =>
          onRendererEvent('annotation-discussion:transition', callback),
        onFindRelated: (callback: (target: { articleId: string; annotationId: string }) => void) =>
          onRendererEvent('annotation-discussion:find-related', callback),
        onThoughtDraftAvailable: (callback: () => void) =>
          onRendererEvent('annotation-discussion:thought-draft-available', callback),
      },
      onDiscussionWindowState: (callback: (event: AnnotationDiscussionWindowStateEvent) => void) =>
        onRendererEvent('annotation-discussion:window-state', callback),
      onDistillationCommitted: (callback: (event: AnnotationDistillationCommittedEvent) => void) =>
        onRendererEvent('annotation-distillation:committed', callback),
      onWindowClosing: (callback: () => void) =>
        onRendererEvent('annotation-window:closing', callback),
    },
    updates: {
      ...invokeApi.updates,
      onStatus: (callback: (state: AppUpdateState) => void) =>
        onRendererEvent('updates:status', callback),
    },
    article: {
      ...invokeApi.article,
      onPatched: (callback: (patch: ArticleStorePatch) => void) =>
        onRendererEvent('article:patched', callback),
      translation: {
        ...invokeApi.article.translation,
        onUpdated: (callback: (event: ArticleTranslationUpdateEvent) => void) =>
          onRendererEvent('article-translation:updated', callback),
      },
    },
    library: {
      ...invokeApi.library,
      collections: {
        ...invokeApi.library.collections,
        onPatched: (callback: (patch: CollectionStorePatch) => void) =>
          onRendererEvent('collection:patched', callback),
      },
      pins: {
        ...invokeApi.library.pins,
        onPatched: (callback: (patch: LibraryPinPatch) => void) =>
          onRendererEvent('library-pin:patched', callback),
      },
    },
    assistant: {
      ...invokeApi.assistant,
      onRun: (callback: (event: AssistantRunEvent) => void) =>
        onRendererEvent('assistant:run', callback),
      onRevealPassage: (callback: (request: AssistantPassageRevealRequest) => void) =>
        onRendererEvent('assistant:reveal-passage', callback),
    },
    weRead: {
      ...invokeApi.weRead,
      onStateUpdated: (callback: (state: WeReadState) => void) =>
        onRendererEvent('weread:state-updated', callback),
    },
    agent: {
      ...invokeApi.agent,
      requestDistillationReviewStream: (
        payload: AgentDistillationReviewPayload,
        onEvent: (event: DesktopIpcStreamProgressEvent<'agent:distillation-review:stream'>) => void,
        signal?: AbortSignal,
      ) =>
        streamClient.request(
          'agent:distillation-review:stream',
          payload,
          onEvent,
          (event) => event.message,
          signal,
        ),
    },
  };

  Object.defineProperty(globalThis, 'yomitomoDesktop', {
    value: api,
    configurable: false,
    writable: false,
  });

  installMyGoWindowDragStrip();
}

// MyGo detects --app-region: drag on mousedown event targets, which never match CSS
// ::before pseudo-elements (like .app-shell::before). Mirror .app-shell::before as a real
// DOM strip placed right before .app-sidebar-toggle so the top bar drags and double-clicks
// identically to Electron without blocking buttons, reader toolbars, popovers, or modals.
function installMyGoWindowDragStrip() {
  if (typeof document === 'undefined') return;
  const styleId = 'yomitomo-mygo-drag-strip-style';
  const ensureStyle = () => {
    if (document.getElementById(styleId) || !document.head) return;
    const style = document.createElement('style');
    style.id = styleId;
    style.textContent = `
      .app-shell > .mygo-window-drag-strip {
        position: fixed;
        top: 0;
        left: 0;
        right: 0;
        height: 28px;
        z-index: 1;
        --app-region: drag;
        -webkit-app-region: drag;
      }
      .app-shell.is-win32 > .mygo-window-drag-strip {
        height: 36px;
      }
      .app-shell.is-sidebar-collapsed:not(.is-win32) > .mygo-window-drag-strip {
        right: auto;
        width: calc(var(--app-sidebar-toggle-left, 78px) + 36px);
        height: 36px;
      }
      .app-shell.is-reader-open:not(.is-win32):not(.is-sidebar-collapsed) > .mygo-window-drag-strip {
        height: 8px;
      }
    `;
    document.head.append(style);
  };

  const ensureStrip = () => {
    ensureStyle();
    const shell = document.querySelector<HTMLElement>('.app-shell');
    if (!shell) return;
    const existing = shell.querySelector(':scope > .mygo-window-drag-strip');
    if (existing) return;
    const strip = document.createElement('div');
    strip.className = 'mygo-window-drag-strip';
    strip.setAttribute('aria-hidden', 'true');
    const toggle = shell.querySelector(':scope > .app-sidebar-toggle');
    if (toggle) {
      shell.insertBefore(strip, toggle);
    } else {
      shell.append(strip);
    }
  };

  const startObserver = () => {
    ensureStrip();
    const target = document.getElementById('root') ?? document.body;
    if (!target) return;
    const observer = new MutationObserver(() => ensureStrip());
    observer.observe(target, { childList: true, subtree: true });
  };

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', startObserver, { once: true });
  } else {
    startObserver();
  }
}

installMyGoDesktopBridge();
