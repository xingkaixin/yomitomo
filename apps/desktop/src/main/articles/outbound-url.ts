import type { LookupAddress } from 'node:dns';
import { lookup } from 'node:dns/promises';
import { isIP } from 'node:net';
import { Agent, fetch as undiciFetch, type HeadersInit as UndiciHeadersInit } from 'undici';
import { SourceImportError } from '../../ipc/article-import-boundary';

export type ValidatedOutboundUrl = {
  addresses: readonly LookupAddress[];
  url: URL;
};

export type FetchValidatedOutboundUrlOptions = {
  headers?: HeadersInit;
  signal?: AbortSignal;
};

export function isGlobalIpAddress(rawIp: string): boolean {
  const ip = stripIpv6Brackets(rawIp.trim());
  if (!ip || ip.includes('%')) return false;

  const version = isIP(ip);
  if (version === 4) return isGlobalIpv4(ip);
  if (version === 6) return isGlobalIpv6(ip);
  return false;
}

export function validateOutboundUrlSyntax(rawUrl: string): URL {
  let url: URL;
  try {
    url = new URL(rawUrl);
  } catch {
    throw new SourceImportError('ARTICLE_IMPORT_INVALID_URL');
  }

  if (url.protocol !== 'http:' && url.protocol !== 'https:') {
    throw new SourceImportError('ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL');
  }

  const unbracketed = stripIpv6Brackets(url.hostname);
  const normalized = normalizeHostname(unbracketed);
  if (!normalized) {
    throw new SourceImportError('ARTICLE_IMPORT_INVALID_URL');
  }

  if (normalized === 'localhost' || normalized.endsWith('.localhost')) {
    throw new SourceImportError('ARTICLE_IMPORT_BLOCKED_HOST');
  }

  if (isIP(unbracketed) !== 0 || unbracketed.includes(':') || unbracketed.includes('%')) {
    if (!isGlobalIpAddress(unbracketed)) {
      throw new SourceImportError('ARTICLE_IMPORT_BLOCKED_HOST');
    }
  }

  return url;
}

export async function validateOutboundUrl(
  rawUrl: string,
  signal?: AbortSignal,
): Promise<ValidatedOutboundUrl> {
  throwIfAborted(signal);
  const url = validateOutboundUrlSyntax(rawUrl);
  const unbracketed = stripIpv6Brackets(url.hostname);
  const ipVersion = isIP(unbracketed);

  if (ipVersion === 4 || ipVersion === 6) {
    return {
      addresses: [{ address: unbracketed, family: ipVersion }],
      url,
    };
  }

  let addresses: LookupAddress[];
  try {
    addresses = await lookup(url.hostname, { all: true, verbatim: true });
  } catch (error) {
    throw new SourceImportError('ARTICLE_IMPORT_REQUEST_FAILED', { cause: error });
  }

  throwIfAborted(signal);
  if (addresses.length === 0) {
    throw new SourceImportError('ARTICLE_IMPORT_REQUEST_FAILED');
  }

  for (const entry of addresses) {
    if (!isGlobalIpAddress(entry.address)) {
      throw new SourceImportError('ARTICLE_IMPORT_BLOCKED_HOST');
    }
  }

  return { addresses, url };
}

export function createPinnedDispatcher(
  expectedHostname: string,
  addresses: readonly LookupAddress[],
): Agent {
  const expected = normalizeHostname(stripIpv6Brackets(expectedHostname));
  return new Agent({
    connect: {
      lookup(hostname, options, callback) {
        if (normalizeHostname(stripIpv6Brackets(hostname)) !== expected) {
          callback(new SourceImportError('ARTICLE_IMPORT_BLOCKED_HOST'), '', 4);
          return;
        }

        const filtered =
          options.family === 4 || options.family === 6
            ? addresses.filter((entry) => entry.family === options.family)
            : addresses;
        const selected = filtered.length > 0 ? filtered : addresses;
        if (selected.length === 0) {
          callback(new SourceImportError('ARTICLE_IMPORT_BLOCKED_HOST'), '', 4);
          return;
        }

        if (options.all) {
          callback(
            null,
            selected.map((entry) => ({ address: entry.address, family: entry.family })),
          );
          return;
        }

        const first = selected[0];
        callback(null, first.address, first.family);
      },
    },
  });
}

export async function fetchValidatedOutboundUrl(
  rawUrl: string,
  options: FetchValidatedOutboundUrlOptions = {},
): Promise<Response> {
  const validated = await validateOutboundUrl(rawUrl, options.signal);
  const dispatcher = createPinnedDispatcher(validated.url.hostname, validated.addresses);

  try {
    const response = await undiciFetch(validated.url.href, {
      dispatcher,
      headers: options.headers as UndiciHeadersInit | undefined,
      redirect: 'manual',
      signal: options.signal,
    });
    void dispatcher.close().catch(() => undefined);
    return response as unknown as Response;
  } catch (error) {
    void dispatcher.destroy().catch(() => undefined);
    throw error;
  }
}

function stripIpv6Brackets(hostname: string) {
  return hostname.startsWith('[') && hostname.endsWith(']') ? hostname.slice(1, -1) : hostname;
}

function normalizeHostname(hostname: string) {
  return hostname.toLowerCase().replace(/\.+$/, '');
}

function throwIfAborted(signal: AbortSignal | undefined) {
  if (!signal?.aborted) return;
  const error = new Error('aborted');
  error.name = 'AbortError';
  throw error;
}

function isGlobalIpv4(ip: string): boolean {
  const octets = parseIpv4(ip);
  if (!octets) return false;
  const [a, b, c] = octets;

  if (a === 0) return false; // 0.0.0.0/8 (unspecified / this network)
  if (a === 10) return false; // 10.0.0.0/8 (RFC 1918)
  if (a === 100 && b >= 64 && b <= 127) return false; // 100.64.0.0/10 (CGNAT)
  if (a === 127) return false; // 127.0.0.0/8 (loopback)
  if (a === 169 && b === 254) return false; // 169.254.0.0/16 (link-local / cloud metadata)
  if (a === 172 && b >= 16 && b <= 31) return false; // 172.16.0.0/12 (RFC 1918)
  if (a === 192 && b === 0 && c === 0) return false; // 192.0.0.0/24 (IETF protocol assignments)
  if (a === 192 && b === 0 && c === 2) return false; // 192.0.2.0/24 (TEST-NET-1)
  if (a === 192 && b === 168) return false; // 192.168.0.0/16 (RFC 1918)
  if (a === 198 && (b === 18 || b === 19)) return false; // 198.18.0.0/15 (benchmarking)
  if (a === 198 && b === 51 && c === 100) return false; // 198.51.100.0/24 (TEST-NET-2)
  if (a === 203 && b === 0 && c === 113) return false; // 203.0.113.0/24 (TEST-NET-3)
  if (a >= 224) return false; // 224.0.0.0/4 (multicast) & 240.0.0.0/4 (reserved / broadcast)

  return true;
}

function parseIpv4(ip: string): [number, number, number, number] | null {
  const parts = ip.split('.');
  if (parts.length !== 4) return null;

  const octets: number[] = [];
  for (const part of parts) {
    if (!/^\d{1,3}$/.test(part)) return null;
    const value = Number.parseInt(part, 10);
    if (value < 0 || value > 255) return null;
    octets.push(value);
  }
  return [octets[0], octets[1], octets[2], octets[3]];
}

function isGlobalIpv6(ip: string): boolean {
  const hextets = parseIpv6(ip);
  if (!hextets) return false;

  // Only Global Unicast (2000::/3) is globally routable; this rejects ::, ::1,
  // ::ffff:0:0/96 (IPv4-mapped), ::/96, 64:ff9b::/96, 100::/64, fc00::/7 (ULA),
  // fe80::/10 (link-local), fec0::/10, and ff00::/8 (multicast).
  if ((hextets[0] & 0xe000) !== 0x2000) return false;

  // Reject special-purpose sub-blocks inside 2000::/3.
  if (hextets[0] === 0x2001 && hextets[1] === 0x0000) return false; // 2001::/32 (Teredo)
  if (hextets[0] === 0x2001 && hextets[1] === 0x0002 && hextets[2] === 0x0000) return false; // 2001:2::/48 (benchmarking)
  if (hextets[0] === 0x2001 && (hextets[1] & 0xfff0) === 0x0010) return false; // 2001:10::/28 (ORCHID)
  if (hextets[0] === 0x2001 && (hextets[1] & 0xfff0) === 0x0020) return false; // 2001:20::/28 (ORCHIDv2)
  if (hextets[0] === 0x2001 && hextets[1] === 0x0db8) return false; // 2001:db8::/32 (documentation)
  if (hextets[0] === 0x2002) return false; // 2002::/16 (6to4)

  return true;
}

function parseIpv6(ip: string): number[] | null {
  const lower = ip.toLowerCase();
  if (lower.includes('%')) return null;

  const halves = lower.split('::');
  if (halves.length > 2) return null;

  const left = parseIpv6Half(halves[0], halves.length === 1);
  if (!left) return null;

  if (halves.length === 1) {
    return left.length === 8 ? left : null;
  }

  const right = parseIpv6Half(halves[1], true);
  if (!right) return null;

  const missing = 8 - left.length - right.length;
  if (missing < 1) return null;

  return [...left, ...Array.from({ length: missing }, () => 0), ...right];
}

function parseIpv6Half(half: string, allowEmbeddedIpv4: boolean): number[] | null {
  if (!half) return [];
  const parts = half.split(':');
  const hextets: number[] = [];

  for (let index = 0; index < parts.length; index += 1) {
    const part = parts[index];
    if (allowEmbeddedIpv4 && index === parts.length - 1 && part.includes('.')) {
      const octets = parseIpv4(part);
      if (!octets) return null;
      hextets.push((octets[0] << 8) | octets[1], (octets[2] << 8) | octets[3]);
      continue;
    }

    if (!/^[0-9a-f]{1,4}$/.test(part)) return null;
    hextets.push(Number.parseInt(part, 16));
  }

  return hextets;
}
