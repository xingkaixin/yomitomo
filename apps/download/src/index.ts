const R2_RELEASES_ORIGIN = 'https://r2.xingkaixin.me/yomitomo';
const GITHUB_RELEASES_ORIGIN = 'https://github.com/xingkaixin/yomitomo';

const versionSegment = String.raw`\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?`;
const releaseAssetPathPattern = new RegExp(
  String.raw`^/(?<prefix>updates/)?releases/download/v(?<releaseVersion>${versionSegment})/(?<filename>Yomitomo-(?<assetVersion>${versionSegment})-(?<platform>mac|win)-(?<arch>arm64|x64)\.(?<extension>dmg|zip|exe)(?<blockmap>\.blockmap)?)$`,
);
const updateAssetPathPattern = new RegExp(
  String.raw`^/updates/(?<filename>Yomitomo-(?<assetVersion>${versionSegment})-(?<platform>mac|win)-(?<arch>arm64|x64)\.(?<extension>dmg|zip|exe)(?<blockmap>\.blockmap)?)$`,
);
const mygoManifestPathPattern = /^\/updates\/update-(darwin-arm64|windows-amd64)\.json$/;
const mygoAssetPathPattern = new RegExp(
  String.raw`^/updates/(?<filename>yomitomo-(?:(?<from>${versionSegment})-to-)?(?<assetVersion>${versionSegment})-(?<target>darwin-arm64|windows-amd64)\.(?<extension>tar\.gz|delta))$`,
);
const latestManifestPathPattern = /^\/latest(?:-mac)?\.yml$/;
const updateManifestPathPattern = /^\/updates\/latest(?:-mac)?\.yml$/;
const sparkleManifestPathPattern = /^\/updates\/appcast-mac-arm64\.xml$/;
const sparkleDeltaPathPattern = new RegExp(
  String.raw`^/updates/releases/download/v(?<releaseVersion>${versionSegment})/(?<filename>Yomitomo[0-9A-Za-z.+_-]+\.delta)$`,
);

type Env = {
  DOWNLOAD_ANALYTICS?: AnalyticsEngineDataset;
};

type AssetSource = 'website' | 'updater';
type AssetKind = 'manifest' | 'installer' | 'zip' | 'tar.gz' | 'blockmap' | 'delta';
type DownloadEventType =
  | 'manual_download_asset'
  | 'update_manifest_check'
  | 'update_asset_download'
  | 'update_blockmap_download'
  | 'update_delta_download';

type DownloadRequest = {
  upstreamUrl: URL;
  fallbackUrl: URL;
  event: {
    eventType: DownloadEventType;
    releaseVersion: string;
    assetVersion: string;
    platform: 'mac' | 'windows' | 'unknown';
    arch: 'arm64' | 'x64' | 'unknown';
    assetKind: AssetKind;
    source: AssetSource;
  };
};

const notFound = () =>
  new Response('Not found', { status: 404, headers: { 'Cache-Control': 'no-store' } });
const methodNotAllowed = () =>
  new Response('Method not allowed', {
    status: 405,
    headers: { Allow: 'GET, HEAD', 'Cache-Control': 'no-store' },
  });

export default {
  fetch(request: Request, env: Env) {
    return handleRequest(request, env);
  },
} satisfies ExportedHandler<Env>;

export async function handleRequest(request: Request, env: Env = {}) {
  if (request.method !== 'GET' && request.method !== 'HEAD') return methodNotAllowed();

  const requestUrl = new URL(request.url);
  const downloadRequest = parseDownloadRequest(requestUrl);
  if (!downloadRequest) return notFound();

  const response = await fetchUpstream(downloadRequest, request, requestUrl.pathname);
  recordDownloadEvent(env, request, requestUrl, response, downloadRequest.event);
  return response;
}

export function parseDownloadRequest(url: URL): DownloadRequest | null {
  if (mygoManifestPathPattern.test(url.pathname)) {
    return manifestRequest(url.pathname.slice('/updates'.length));
  }
  const asset = mygoAssetPathPattern.exec(url.pathname)?.groups;
  if (asset) {
    const delta = asset.extension === 'delta';
    if (delta !== Boolean(asset.from)) return null;
    const mac = asset.target === 'darwin-arm64';
    return flatUpdateAssetRequest(
      { ...asset, platform: mac ? 'mac' : 'win', arch: mac ? 'arm64' : 'x64' },
      delta ? 'delta' : 'tar.gz',
    );
  }
  if (sparkleManifestPathPattern.test(url.pathname)) {
    return manifestRequest('/appcast-mac-arm64.xml');
  }
  const delta = sparkleDeltaPathPattern.exec(url.pathname);
  if (delta?.groups) {
    const { releaseVersion, filename } = delta.groups;
    return {
      upstreamUrl: new URL(`${R2_RELEASES_ORIGIN}/releases/v${releaseVersion}/${filename}`),
      fallbackUrl: new URL(
        `${GITHUB_RELEASES_ORIGIN}/releases/download/v${releaseVersion}/${filename}`,
      ),
      event: {
        eventType: 'update_delta_download',
        releaseVersion,
        assetVersion: releaseVersion,
        platform: 'mac',
        arch: 'arm64',
        assetKind: 'delta',
        source: 'updater',
      },
    };
  }
  const releaseAsset = releaseAssetPathPattern.exec(url.pathname);
  if (releaseAsset?.groups) return releaseAssetRequest(releaseAsset.groups);

  const updateAsset = updateAssetPathPattern.exec(url.pathname);
  if (updateAsset?.groups) return flatUpdateAssetRequest(updateAsset.groups);

  if (latestManifestPathPattern.test(url.pathname)) {
    return manifestRequest(url.pathname);
  }

  if (updateManifestPathPattern.test(url.pathname)) {
    return manifestRequest(url.pathname.replace('/updates', ''));
  }

  return null;
}

async function fetchUpstream(downloadRequest: DownloadRequest, request: Request, pathname: string) {
  const cache = cachePolicy(pathname);
  try {
    const response = await fetch(upstreamRequest(downloadRequest.upstreamUrl, request), {
      redirect: 'follow',
      cf: cache,
    });
    if (response.status !== 404 && response.status < 500) return response;
    await response.body?.cancel();
  } catch {
    // Fall back to GitHub Releases when R2 is temporarily unreachable.
  }

  return fetch(upstreamRequest(downloadRequest.fallbackUrl, request), {
    redirect: 'follow',
    cf: cache,
  });
}

function upstreamRequest(url: URL, request: Request) {
  const headers = new Headers(request.headers);
  headers.delete('authorization');
  headers.delete('cookie');
  headers.delete('host');

  return new Request(url, {
    method: request.method,
    headers,
  });
}

function cachePolicy(pathname: string): RequestInitCfProperties {
  if (
    latestManifestPathPattern.test(pathname) ||
    updateManifestPathPattern.test(pathname) ||
    sparkleManifestPathPattern.test(pathname) ||
    mygoManifestPathPattern.test(pathname)
  ) {
    return {
      cacheEverything: true,
      cacheTtlByStatus: {
        '200-299': 60,
        '300-399': 60,
        '400-499': 10,
        '500-599': 0,
      },
    };
  }

  return {
    cacheEverything: true,
    cacheTtlByStatus: {
      '200-299': 31536000,
      '300-399': 3600,
      '400-499': 10,
      '500-599': 0,
    },
  };
}

function releaseAssetRequest(groups: Record<string, string | undefined>) {
  const source: AssetSource = groups.prefix ? 'updater' : 'website';
  const releaseVersion = groups.releaseVersion || 'unknown';
  const filename = groups.filename || '';
  const extension = groups.extension || '';
  const isBlockmap = groups.blockmap === '.blockmap';
  const assetKind = isBlockmap ? 'blockmap' : extension === 'zip' ? 'zip' : 'installer';

  return {
    upstreamUrl: new URL(`${R2_RELEASES_ORIGIN}/releases/v${releaseVersion}/${filename}`),
    fallbackUrl: new URL(
      `${GITHUB_RELEASES_ORIGIN}/releases/download/v${releaseVersion}/${filename}`,
    ),
    event: {
      eventType: releaseAssetEventType(source, assetKind),
      releaseVersion,
      assetVersion: groups.assetVersion || 'unknown',
      platform: platformName(groups.platform),
      arch: archName(groups.arch),
      assetKind,
      source,
    },
  } satisfies DownloadRequest;
}

function flatUpdateAssetRequest(groups: Record<string, string | undefined>, kind?: AssetKind) {
  const assetVersion = groups.assetVersion || 'unknown';
  const filename = groups.filename || '';
  const extension = groups.extension || '';
  const isBlockmap = groups.blockmap === '.blockmap';
  const assetKind = kind ?? (isBlockmap ? 'blockmap' : extension === 'zip' ? 'zip' : 'installer');

  return {
    upstreamUrl: new URL(`${R2_RELEASES_ORIGIN}/releases/v${assetVersion}/${filename}`),
    fallbackUrl: new URL(
      `${GITHUB_RELEASES_ORIGIN}/releases/download/v${assetVersion}/${filename}`,
    ),
    event: {
      eventType: releaseAssetEventType('updater', assetKind),
      releaseVersion: assetVersion,
      assetVersion,
      platform: platformName(groups.platform),
      arch: archName(groups.arch),
      assetKind,
      source: 'updater',
    },
  } satisfies DownloadRequest;
}

function manifestRequest(pathname: string) {
  const macArm = pathname === '/appcast-mac-arm64.xml' || pathname === '/update-darwin-arm64.json';
  return {
    upstreamUrl: new URL(`${R2_RELEASES_ORIGIN}/latest${pathname}`),
    fallbackUrl: new URL(
      `/xingkaixin/yomitomo/releases/latest/download${pathname}`,
      'https://github.com',
    ),
    event: {
      eventType: 'update_manifest_check',
      releaseVersion: 'latest',
      assetVersion: 'latest',
      platform: pathname === '/latest-mac.yml' || macArm ? 'mac' : 'windows',
      arch: macArm ? 'arm64' : pathname === '/update-windows-amd64.json' ? 'x64' : 'unknown',
      assetKind: 'manifest',
      source: 'updater',
    },
  } satisfies DownloadRequest;
}

function releaseAssetEventType(source: AssetSource, assetKind: AssetKind): DownloadEventType {
  if (source === 'website') return 'manual_download_asset';
  if (assetKind === 'delta') return 'update_delta_download';
  return assetKind === 'blockmap' ? 'update_blockmap_download' : 'update_asset_download';
}

function platformName(platform: string | undefined) {
  if (platform === 'mac') return 'mac';
  if (platform === 'win') return 'windows';
  return 'unknown';
}

function archName(arch: string | undefined) {
  if (arch === 'arm64' || arch === 'x64') return arch;
  return 'unknown';
}

function recordDownloadEvent(
  env: Env,
  request: Request,
  url: URL,
  response: Response,
  event: DownloadRequest['event'],
) {
  env.DOWNLOAD_ANALYTICS?.writeDataPoint({
    blobs: [
      event.eventType,
      request.method,
      url.pathname,
      event.releaseVersion,
      event.assetVersion,
      event.platform,
      event.arch,
      event.assetKind,
      event.source,
      cfString(request.cf?.country),
      cfString(request.cf?.colo),
    ],
    doubles: [response.status],
    indexes: [`${event.source}:${event.platform}:${event.assetKind}`],
  });
}

function cfString(value: unknown) {
  return typeof value === 'string' && value ? value : 'unknown';
}
