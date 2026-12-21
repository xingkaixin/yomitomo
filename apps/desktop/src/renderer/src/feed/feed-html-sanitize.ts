const ALLOWED_PREVIEW_TAGS = new Set([
  'a',
  'abbr',
  'b',
  'blockquote',
  'br',
  'code',
  'dd',
  'del',
  'dl',
  'dt',
  'em',
  'figcaption',
  'figure',
  'h1',
  'h2',
  'h3',
  'h4',
  'h5',
  'h6',
  'hr',
  'i',
  'ins',
  'kbd',
  'li',
  'mark',
  'ol',
  'p',
  'pre',
  'q',
  's',
  'small',
  'span',
  'strong',
  'sub',
  'sup',
  'table',
  'tbody',
  'td',
  'tfoot',
  'th',
  'thead',
  'tr',
  'u',
  'ul',
]);

const DROP_SUBTREE_TAGS = new Set([
  'audio',
  'base',
  'button',
  'canvas',
  'embed',
  'form',
  'head',
  'iframe',
  'img',
  'input',
  'link',
  'math',
  'meta',
  'noembed',
  'noscript',
  'object',
  'picture',
  'script',
  'select',
  'source',
  'style',
  'svg',
  'template',
  'textarea',
  'title',
  'track',
  'video',
]);

export function isSafePublicFeedResourceUrl(rawUrl: string, baseUrl?: string): string | null {
  const trimmed = rawUrl.trim();
  if (!trimmed) return null;
  let parsed: URL;
  try {
    parsed = baseUrl ? new URL(trimmed, baseUrl) : new URL(trimmed);
  } catch {
    return null;
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return null;
  if (parsed.username || parsed.password) return null;

  const host = normalizeHost(parsed.hostname);
  if (!host || host === 'localhost' || host.endsWith('.localhost')) return null;

  const ipv4 = parseIpv4Octets(host);
  if (ipv4) {
    return isBlockedIpv4Octets(ipv4) ? null : parsed.href;
  }

  if (host.includes(':')) {
    const ipv6 = parseIpv6Hextets(host);
    if (!ipv6 || isBlockedIpv6Hextets(ipv6)) return null;
  }

  return parsed.href;
}

export function sanitizeFeedPreviewHtml(html: string, baseUrl?: string): string {
  if (!html.trim()) return '';
  if (typeof document === 'undefined') return '';

  // Parse into an inert HTMLDocument (no browsing context -> no script execution or
  // speculative image/media network preloads) and rebuild into a fresh tree containing
  // only allowlisted HTML elements and attributes.
  const inertDoc = document.implementation.createHTMLDocument('');
  const sourceContainer = inertDoc.createElement('div');
  sourceContainer.innerHTML = html;

  const outputContainer = inertDoc.createElement('div');
  appendSanitizedChildren(inertDoc, sourceContainer, outputContainer, baseUrl);
  return outputContainer.innerHTML;
}

function appendSanitizedChildren(
  inertDoc: Document,
  source: Node,
  target: Node,
  baseUrl?: string,
): void {
  for (const child of Array.from(source.childNodes)) {
    if (child.nodeType === 3) {
      target.appendChild(inertDoc.createTextNode(child.textContent ?? ''));
      continue;
    }
    if (child.nodeType !== 1) continue;

    const element = child as Element;
    const tag = element.tagName.toLowerCase();
    if (DROP_SUBTREE_TAGS.has(tag)) continue;

    if (!ALLOWED_PREVIEW_TAGS.has(tag)) {
      appendSanitizedChildren(inertDoc, element, target, baseUrl);
      continue;
    }

    const cleanEl = inertDoc.createElement(tag);
    copySafeAttributes(element, cleanEl, tag, baseUrl);
    appendSanitizedChildren(inertDoc, element, cleanEl, baseUrl);
    target.appendChild(cleanEl);
  }
}

function copySafeAttributes(source: Element, target: Element, tag: string, baseUrl?: string): void {
  const title = source.getAttribute('title')?.trim();
  if (title) target.setAttribute('title', title);

  if (tag === 'td' || tag === 'th') {
    for (const attr of ['colspan', 'rowspan'] as const) {
      const value = source.getAttribute(attr)?.trim();
      if (value && /^\d+$/.test(value)) {
        target.setAttribute(attr, value);
      }
    }
  }

  if (tag === 'a') {
    const href = source.getAttribute('href');
    const safe = href ? isSafePublicFeedResourceUrl(href, baseUrl) : null;
    if (safe) {
      target.setAttribute('href', safe);
      target.setAttribute('rel', 'noopener noreferrer');
      target.setAttribute('target', '_blank');
    }
  }
}

function normalizeHost(hostname: string): string {
  const lowered = hostname.trim().toLowerCase();
  const unwrapped =
    lowered.startsWith('[') && lowered.endsWith(']') ? lowered.slice(1, -1) : lowered;
  const zoneIndex = unwrapped.indexOf('%');
  const withoutZone = zoneIndex === -1 ? unwrapped : unwrapped.slice(0, zoneIndex);
  return withoutZone.replace(/\.+$/, '');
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
  if (a === 0) return true; // 0.0.0.0/8
  if (a === 10) return true; // 10.0.0.0/8
  if (a === 127) return true; // 127.0.0.0/8
  if (a === 169 && b === 254) return true; // 169.254.0.0/16
  if (a === 172 && b >= 16 && b <= 31) return true; // 172.16.0.0/12
  if (a === 192 && b === 168) return true; // 192.168.0.0/16
  if (a >= 224) return true; // 224.0.0.0/4 multicast + 240.0.0.0/4 reserved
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
  if (groups.every((group) => group === 0)) return true; // ::
  if (groups.slice(0, 7).every((group) => group === 0) && groups[7] === 1) return true; // ::1
  if ((groups[0] & 0xfe00) === 0xfc00) return true; // fc00::/7
  if ((groups[0] & 0xffc0) === 0xfe80) return true; // fe80::/10
  if ((groups[0] & 0xff00) === 0xff00) return true; // ff00::/8

  const leadingZeroes = groups.slice(0, 5).every((group) => group === 0);
  if (leadingZeroes && (groups[5] === 0xffff || groups[5] === 0)) {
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
