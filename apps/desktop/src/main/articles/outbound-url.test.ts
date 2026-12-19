import { createServer } from 'node:http';
import type { AddressInfo } from 'node:net';
import { afterEach, describe, expect, it, vi } from 'vitest';

const dnsMocks = vi.hoisted(() => ({
  lookup: vi.fn(),
}));

vi.mock('node:dns/promises', () => ({
  lookup: dnsMocks.lookup,
}));

import { fetch as undiciFetch } from 'undici';
import {
  createPinnedDispatcher,
  isGlobalIpAddress,
  validateOutboundUrl,
  validateOutboundUrlSyntax,
} from './outbound-url';

describe('outbound url validator', () => {
  afterEach(() => {
    dnsMocks.lookup.mockReset();
  });

  it('rejects non-global IPv4 and IPv6 addresses and allows public unicast addresses', () => {
    const blocked = [
      '0.0.0.0',
      '0.1.2.3',
      '10.0.0.1',
      '100.64.0.1',
      '100.127.255.254',
      '127.0.0.1',
      '127.255.255.254',
      '169.254.169.254',
      '172.16.0.1',
      '172.31.255.255',
      '192.0.2.1',
      '192.168.1.1',
      '198.18.0.1',
      '224.0.0.1',
      '240.0.0.1',
      '255.255.255.255',
      '::',
      '::1',
      'fe80::1',
      'fe80::1%eth0',
      'fc00::1',
      'fd12:3456:789a::1',
      'ff02::1',
      '::ffff:127.0.0.1',
      '::ffff:7f00:1',
      '::ffff:93.184.216.34',
      '64:ff9b::127.0.0.1',
      '2001:db8::1',
      '2002:7f00:0001::1',
    ];
    for (const ip of blocked) {
      expect(isGlobalIpAddress(ip), `expected ${ip} to be blocked`).toBe(false);
    }

    const allowed = [
      '1.1.1.1',
      '8.8.8.8',
      '93.184.216.34',
      '100.63.255.255',
      '100.128.0.1',
      '172.15.255.255',
      '172.32.0.1',
      '2606:2800:220:1:248:1893:25c8:1946',
      '2001:4860:4860::8888',
    ];
    for (const ip of allowed) {
      expect(isGlobalIpAddress(ip), `expected ${ip} to be allowed`).toBe(true);
    }
  });

  it('rejects non-HTTP(S) schemes, localhost, and encoded private IP literals synchronously', () => {
    const unsupportedProtocols = [
      'file:///etc/passwd',
      'ftp://example.com/file',
      'data:text/html,<h1>hi</h1>',
      'javascript:alert(1)',
    ];
    for (const url of unsupportedProtocols) {
      expect(() => validateOutboundUrlSyntax(url)).toThrow('ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL');
    }

    const blockedHosts = [
      'http://localhost/admin',
      'http://localhost./admin',
      'http://sub.localhost/admin',
      'http://127.0.0.1/',
      'http://2130706433/',
      'http://0x7f000001/',
      'http://127.1/',
      'http://0177.0.0.1/',
      'http://169.254.169.254/latest/meta-data/',
      'http://100.64.0.1/',
      'http://[::1]/',
      'http://[::ffff:127.0.0.1]/',
      'http://[fe80::1]/',
      'http://[fc00::1]/',
      'http://0.0.0.0/',
    ];
    for (const url of blockedHosts) {
      expect(() => validateOutboundUrlSyntax(url), `expected ${url} to be blocked`).toThrow(
        'ARTICLE_IMPORT_BLOCKED_HOST',
      );
    }
  });

  it('rejects DNS answers containing any private or loopback address', async () => {
    dnsMocks.lookup.mockResolvedValueOnce([
      { address: '93.184.216.34', family: 4 },
      { address: '127.0.0.1', family: 4 },
    ]);

    await expect(validateOutboundUrl('https://rebind.example/article')).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_BLOCKED_HOST',
    });

    dnsMocks.lookup.mockResolvedValueOnce([{ address: '::ffff:127.0.0.1', family: 6 }]);
    await expect(validateOutboundUrl('https://mapped.example/article')).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_BLOCKED_HOST',
    });
  });

  it('pins the validated IP address on outbound connections via undici Agent', async () => {
    const server = createServer((req, res) => {
      res.writeHead(200, { 'content-type': 'text/plain' });
      res.end(req.headers.host || '');
    });
    await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
    const { port } = server.address() as AddressInfo;

    const dispatcher = createPinnedDispatcher('pinned.invalid', [
      { address: '127.0.0.1', family: 4 },
    ]);
    try {
      const response = await undiciFetch(`http://pinned.invalid:${port}/article`, {
        dispatcher,
        redirect: 'manual',
      });
      expect(response.status).toBe(200);
      await expect(response.text()).resolves.toBe(`pinned.invalid:${port}`);
    } finally {
      await dispatcher.close();
      await new Promise<void>((resolve) => server.close(() => resolve()));
    }
  });
});
