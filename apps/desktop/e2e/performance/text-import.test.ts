import { mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { JSDOM } from 'jsdom';
import { expect, it } from 'vitest';
import { buildTextArticleRecord } from '../../src/main/articles/text-source-import';

it('measures plain text article construction before persistence', async () => {
  const english =
    'The river wound its way through a quiet valley. I stopped to examine a map and noted the position of a narrow bridge.';
  const chinese =
    '起初，河面还浮着一层薄雾。太阳越过东边的山头，照亮了对岸的石阶。出门前我又把那张地图铺在桌上，仔细找了找通往渡口的小路。';
  const { window } = new JSDOM('');
  try {
    const results = [100, 6_000, 40_000].map((paragraphs) => {
      const lines = Array.from(
        { length: paragraphs },
        (_, index) => `Stage-${index} ${index % 2 ? english : chinese}`,
      );
      const body = lines.join('\n\n');
      const expected = lines.map((line) => `<p>${line}</p>`).join('');
      const item = { title: 'Stage', format: 'plain' as const, body };
      const samples = [];
      for (let run = 0; run <= 5; run++) {
        const start = performance.now();
        const article = buildTextArticleRecord(item, window.document);
        const elapsed = performance.now() - start;
        expect(article.contentHtml === expected).toBe(true);
        if (run > 0) samples.push(elapsed);
      }
      const [minMs, , medianMs, , maxMs] = samples.toSorted((a, b) => a - b);
      return { paragraphs, bytes: Buffer.byteLength(body), minMs, medianMs, maxMs, samples };
    });
    const dir =
      process.env.YOMITOMO_E2E_ARTIFACTS_DIR ?? join(import.meta.dirname, '../ui/artifacts');
    await mkdir(dir, { recursive: true });
    await writeFile(join(dir, 'text-import-performance.json'), JSON.stringify(results, null, 2));
    console.table(results);
  } finally {
    window.close();
  }
});
