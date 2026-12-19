import { lookup } from 'node:dns/promises';
import { isIP } from 'node:net';

export function isAllowedRenderedImportUrlSync(rawUrl: string): boolean {
  const url = parseRenderedImportUrl(rawUrl);
  if (!url) return false;
  if (url.protocol !== 'http:' && url.protocol !== 'https:') return false;

  const hostname = normalizeHostname(url.hostname);
  if (!hostname || isLocalhostHostname(hostname)) return false;

  if (isIP(hostname) !== 0) {
    return !isBlockedRenderedImportIp(hostname);
  }
  return true;
}

export async function isAllowedRenderedImportUrl(rawUrl: string): Promise<boolean> {
  if (!isAllowedRenderedImportUrlSync(rawUrl)) return false;

  const url = parseRenderedImportUrl(rawUrl);
  if (!url) return false;

  const hostname = normalizeHostname(url.hostname);
  if (isIP(hostname) !== 0) return true;

  try {
    const addresses = await lookup(hostname, { all: true, verbatim: true });
    if (addresses.length === 0) return false;
    return addresses.every((entry) => !isBlockedRenderedImportIp(entry.address));
  } catch {
    return false;
  }
}

export function isBlockedRenderedImportIp(rawAddress: string): boolean {
  const address = normalizeIpAddress(rawAddress);
  const family = isIP(address);
  if (family === 4) {
    const octets = parseIpv4Octets(address);
    return !octets || isBlockedIpv4Octets(octets);
  }
  if (family === 6) {
    const hextets = parseIpv6Hextets(address);
    return !hextets || isBlockedIpv6Hextets(hextets);
  }
  return true;
}

function parseRenderedImportUrl(rawUrl: string): URL | null {
  try {
    return new URL(rawUrl);
  } catch {
    return null;
  }
}

function normalizeHostname(hostname: string): string {
  return normalizeIpAddress(hostname).replace(/\.+$/, '');
}

function normalizeIpAddress(address: string): string {
  const lowered = address.trim().toLowerCase();
  const unwrapped =
    lowered.startsWith('[') && lowered.endsWith(']') ? lowered.slice(1, -1) : lowered;
  const zoneIndex = unwrapped.indexOf('%');
  return zoneIndex === -1 ? unwrapped : unwrapped.slice(0, zoneIndex);
}

function isLocalhostHostname(hostname: string): boolean {
  return hostname === 'localhost' || hostname.endsWith('.localhost');
}

function parseIpv4Octets(address: string): [number, number, number, number] | null {
  const parts = address.split('.');
  if (parts.length !== 4) return null;
  const octets: number[] = [];
  for (const part of parts) {
    if (!/^\d+$/.test(part)) return null;
    const value = Number.parseInt(part, 10);
    if (!Number.isInteger(value) || value < 0 || value > 255) return null;
    octets.push(value);
  }
  return [octets[0], octets[1], octets[2], octets[3]];
}

function isBlockedIpv4Octets([a, b]: [number, number, number, number]): boolean {
  if (a === 0) return true; // 0.0.0.0/8 (unspecified / this network)
  if (a === 10) return true; // 10.0.0.0/8 (RFC 1918)
  if (a === 100 && b >= 64 && b <= 127) return true; // 100.64.0.0/10 (RFC 6598 CGNAT)
  if (a === 127) return true; // 127.0.0.0/8 (loopback)
  if (a === 169 && b === 254) return true; // 169.254.0.0/16 (link-local / cloud metadata)
  if (a === 172 && b >= 16 && b <= 31) return true; // 172.16.0.0/12 (RFC 1918)
  if (a === 192 && b === 168) return true; // 192.168.0.0/16 (RFC 1918)
  if (a >= 224) return true; // 224.0.0.0/4 multicast, 240.0.0.0/4 reserved / broadcast
  return false;
}

function parseIpv6Hextets(address: string): number[] | null {
  let normalized = address;
  const lastColon = normalized.lastIndexOf(':');
  if (lastColon !== -1 && normalized.slice(lastColon + 1).includes('.')) {
    const ipv4 = parseIpv4Octets(normalized.slice(lastColon + 1));
    if (!ipv4) return null;
    const high = ((ipv4[0] << 8) | ipv4[1]).toString(16);
    const low = ((ipv4[2] << 8) | ipv4[3]).toString(16);
    normalized = `${normalized.slice(0, lastColon + 1)}${high}:${low}`;
  }

  const doubleColonParts = normalized.split('::');
  if (doubleColonParts.length > 2) return null;

  const parseSegment = (segment: string): number[] | null => {
    if (!segment) return [];
    const parts = segment.split(':');
    const values: number[] = [];
    for (const part of parts) {
      if (!/^[0-9a-f]{1,4}$/i.test(part)) return null;
      values.push(Number.parseInt(part, 16));
    }
    return values;
  };

  const left = parseSegment(doubleColonParts[0]);
  if (!left) return null;

  if (doubleColonParts.length === 1) {
    return left.length === 8 ? left : null;
  }

  const right = parseSegment(doubleColonParts[1]);
  if (!right) return null;
  const missing = 8 - (left.length + right.length);
  if (missing < 1) return null;

  return [...left, ...Array<number>(missing).fill(0), ...right];
}

function isBlockedIpv6Hextets(groups: number[]): boolean {
  if (groups.every((group) => group === 0)) return true; // :: (unspecified)
  if (groups.slice(0, 7).every((group) => group === 0) && groups[7] === 1) return true; // ::1 (loopback)
  if ((groups[0] & 0xfe00) === 0xfc00) return true; // fc00::/7 (unique-local)
  if ((groups[0] & 0xffc0) === 0xfe80) return true; // fe80::/10 (link-local)
  if ((groups[0] & 0xff00) === 0xff00) return true; // ff00::/8 (multicast)

  const leadingZeroes = groups.slice(0, 5).every((group) => group === 0);
  if (leadingZeroes && (groups[5] === 0xffff || groups[5] === 0)) {
    // ::ffff:0:0/96 (IPv4-mapped) and ::/96 (IPv4-compatible)
    const octets: [number, number, number, number] = [
      (groups[6] >> 8) & 0xff,
      groups[6] & 0xff,
      (groups[7] >> 8) & 0xff,
      groups[7] & 0xff,
    ];
    return isBlockedIpv4Octets(octets);
  }
  return false;
}
