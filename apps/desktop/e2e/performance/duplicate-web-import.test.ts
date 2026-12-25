import { once } from 'node:events';
import { writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import SQLiteDatabase from 'better-sqlite3';
import type { Page } from 'playwright-core';
import { expect, it } from 'vitest';
import type { YomitomoDesktopApi } from '../../src/preload';
import { withDesktopE2eApp } from '../ui/helpers/electron-app';
import { openLibraryHome } from '../ui/helpers/library';

it('measures first and repeated web imports on a slow loopback origin', async () => {
  const icon = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=',
    'base64',
  );
  const requests: { path: string; bytes: number }[] = [];
  const server = createServer(async (req, res) => {
    const path = req.url || '/';
    const isIcon = path.endsWith('.png');
    const body = isIcon ? icon : webPage(path.slice(1));
    requests.push({ path, bytes: body.length });
    await delay(isIcon ? 250 : 350);
    res.writeHead(200, { 'content-type': isIcon ? 'image/png' : 'text/html' });
    res.end(body);
  });
  server.listen(0, '127.0.0.1');
  try {
    await once(server, 'listening');
    const address = server.address();
    if (!address || typeof address === 'string') throw new Error('Missing loopback port');
    const origin = `http://127.0.0.1:${address.port}`;
    await withDesktopE2eApp('duplicate-web-import', async ({ page, userDataDir, artifactsDir }) => {
      const db = new SQLiteDatabase(join(userDataDir, 'yomitomo.sqlite'));
      try {
        // Keep the unrelated startup pricing refresh offline.
        const now = new Date().toISOString();
        db.prepare(`INSERT INTO model_price_records
          (id, provider_id, model_id, currency, source, fetched_at, updated_at)
          VALUES ('price', 'performance', 'fixture', 'USD', 'models.dev', ?, ?)`).run(now, now);
      } finally {
        db.close();
      }
      await openLibraryHome(page);

      const measure = async (source: string) => {
        const start = requests.length;
        const sample = await page.evaluate(async (url) => {
          const api = (window as typeof window & { yomitomoDesktop: YomitomoDesktopApi })
            .yomitomoDesktop;
          const started = performance.now();
          const result = await api.article.importUrl({ url });
          const ms = performance.now() - started;
          if (result.status === 'canceled') throw new Error('Unexpected cancellation');
          const { id, contentHash } = result.article;
          return { ms, status: result.status, id, contentHash };
        }, source);
        return { ...sample, requests: requests.slice(start) };
      };

      await measure(origin + '/warmup');
      const samples = [];
      for (let i = 0; i < 5; i++) {
        const url = origin + '/slow-' + i;
        const first = await measure(url);
        const duplicate = await measure(url);
        expect(first.status).toBe('imported');
        expect(first.requests).toHaveLength(2);
        expect(duplicate).toMatchObject({
          status: 'duplicate',
          id: first.id,
          contentHash: first.contentHash,
        });
        const start = requests.length;
        const ms = await submitDuplicate(page, url);
        samples.push({ first, duplicate, ui: { ms, requests: requests.slice(start) } });
      }
      await writeFile(
        join(artifactsDir, 'duplicate-web-import.json'),
        JSON.stringify(samples, null, 2),
      );
    });
  } finally {
    server.close();
    server.closeAllConnections();
  }
});

function webPage(id: string) {
  const paragraphs = Array.from(
    { length: 24 },
    (_, i) =>
      `<p>Reading performance sample ${id} marker #${i}. This is a paragraph dedicated to checking that every requested article was extracted and the last line was written correctly. The remaining part keeps this intact through the reader and article parser.</p>`,
  ).join('');
  return Buffer.from(
    `<!doctype html><html><head><meta charset="utf-8"><title>Probe ${id}</title><link rel="icon" href="/icon-${id}.png"></head><body><article><h1>Probe ${id}</h1>${paragraphs}</article></body></html>`,
  );
}

async function submitDuplicate(page: Page, url: string) {
  await page.getByRole('button', { name: 'Add content', exact: true }).click();
  await page.getByText('Add web article', { exact: true }).click();
  await page.getByRole('textbox', { name: 'Web address' }).fill(url);
  await page.evaluate(() => {
    performance.clearMeasures('duplicate');
    document.addEventListener(
      'submit',
      () => {
        const start = performance.now();
        const check = () => {
          if (document.querySelector('.library-article-duplicate-callout')) {
            requestAnimationFrame(() => performance.measure('duplicate', { start }));
          } else {
            requestAnimationFrame(check);
          }
        };
        requestAnimationFrame(check);
      },
      { capture: true, once: true },
    );
  });
  await page.getByRole('button', { name: 'Parse and add' }).click();
  const result = await page.waitForFunction(
    () => performance.getEntriesByName('duplicate')[0]?.duration,
  );
  const dialog = page.locator('.library-article-import-dialog');
  await dialog.getByRole('button', { name: 'Close web article import' }).click();
  await dialog.waitFor({ state: 'detached' });
  return result.jsonValue();
}
