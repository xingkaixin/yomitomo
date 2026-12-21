import { normalizeImportUrl } from '../articles/article-import';

export const YOMITOMO_PROTOCOL_SCHEME = 'yomitomo';

export function parseYomitomoImportProtocolUrl(rawProtocolUrl: string): string | null {
  const trimmed = rawProtocolUrl.trim();
  if (!trimmed) return null;

  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    return null;
  }

  if (parsed.protocol.toLowerCase() !== `${YOMITOMO_PROTOCOL_SCHEME}:`) {
    return null;
  }

  const action = (parsed.hostname || parsed.pathname.replace(/^\/+/, '')).toLowerCase();
  if (action !== 'import') {
    return null;
  }

  const rawTarget = parsed.searchParams.get('url')?.trim();
  if (!rawTarget) {
    return null;
  }

  try {
    return normalizeImportUrl(rawTarget);
  } catch {
    return null;
  }
}

export function extractProtocolImportUrlFromArgv(argv: readonly string[]): string | null {
  for (const arg of argv) {
    if (typeof arg !== 'string') continue;
    if (!arg.toLowerCase().startsWith(`${YOMITOMO_PROTOCOL_SCHEME}:`)) continue;
    const normalized = parseYomitomoImportProtocolUrl(arg);
    if (normalized) return normalized;
  }
  return null;
}

export type ProtocolImportCoordinatorOptions = {
  isReady: () => boolean;
  isLocked: () => boolean;
  focusWindow: () => void;
  onImportUrl: (url: string) => void | Promise<void>;
  logInfo?: (event: string, data?: Record<string, unknown>) => void;
  logError?: (event: string, error: unknown, data?: Record<string, unknown>) => void;
};

export type ProtocolImportCoordinator = {
  handleProtocolUrl: (rawProtocolUrl: string) => boolean;
  handleArgv: (argv: readonly string[]) => boolean;
  flushPending: () => void;
  getPendingUrls: () => readonly string[];
};

export function createProtocolImportCoordinator(
  options: ProtocolImportCoordinatorOptions,
): ProtocolImportCoordinator {
  const pendingUrls: string[] = [];

  function enqueueOrDispatch(normalizedUrl: string) {
    options.focusWindow();
    if (!options.isReady() || options.isLocked()) {
      if (!pendingUrls.includes(normalizedUrl)) {
        pendingUrls.push(normalizedUrl);
      }
      options.logInfo?.('protocol_import.deferred', {
        locked: options.isLocked(),
        ready: options.isReady(),
        pendingCount: pendingUrls.length,
      });
      return true;
    }

    dispatchUrl(normalizedUrl);
    return true;
  }

  function dispatchUrl(normalizedUrl: string) {
    Promise.resolve(options.onImportUrl(normalizedUrl)).catch((error: unknown) => {
      options.logError?.('protocol_import.dispatch_failed', error, { url: normalizedUrl });
    });
  }

  function handleProtocolUrl(rawProtocolUrl: string) {
    const normalizedUrl = parseYomitomoImportProtocolUrl(rawProtocolUrl);
    if (!normalizedUrl) {
      options.logInfo?.('protocol_import.ignored', { reason: 'invalid_url' });
      return false;
    }
    return enqueueOrDispatch(normalizedUrl);
  }

  function handleArgv(argv: readonly string[]) {
    const normalizedUrl = extractProtocolImportUrlFromArgv(argv);
    if (!normalizedUrl) return false;
    return enqueueOrDispatch(normalizedUrl);
  }

  function flushPending() {
    if (!options.isReady() || options.isLocked() || pendingUrls.length === 0) {
      return;
    }
    const drained = pendingUrls.splice(0, pendingUrls.length);
    for (const url of drained) {
      dispatchUrl(url);
    }
  }

  return {
    handleProtocolUrl,
    handleArgv,
    flushPending,
    getPendingUrls: () => [...pendingUrls],
  };
}
