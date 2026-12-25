import { mkdir, writeFile } from 'node:fs/promises';
import { cpus } from 'node:os';
import { join } from 'node:path';
import { createReaderSearch } from '@yomitomo/core';
import { expect, it } from 'vitest';

const paragraph =
  'Reading evidence carefully while  studying  matters. \n\n' +
  '人们习惯于根据一件事情的结果来判断它当时是否值得做，但实际决策面对的是不确定的世界。' +
  'When comparing evidence, inspect sources, dates, and contradictory findings. 不能只凭一个印象。\n';

it('measures first and subsequent searches in a long article', async () => {
  const results = [];
  for (const size of [100_000, 500_000, 2_000_000]) {
    const text =
      paragraph.repeat(Math.ceil(size / paragraph.length)).slice(0, size) +
      ' UniqueMarkerİ  \r\n Research END';
    const samples = [];
    for (let round = -1; round < 7; round++) {
      const start = performance.now();
      const search = createReaderSearch(text);
      const hit = search('uniquemarkerİ research');
      const first = performance.now();
      const miss = search('notinbook');
      const second = performance.now();
      const common = search('while studying');
      const end = performance.now();

      expect(hit.matches).toHaveLength(1);
      const match = hit.matches[0];
      expect(text.slice(match.start, match.end)).toBe('UniqueMarkerİ  \r\n Research');
      expect(miss.matches).toHaveLength(0);
      expect(common.matches).toHaveLength(500);
      expect(common.limited).toBe(true);
      if (round >= 0) {
        samples.push({ firstMs: first - start, missMs: second - first, commonMs: end - second });
      }
    }
    results.push({ characters: text.length, samples });
  }

  const dir = process.env.YOMITOMO_E2E_ARTIFACTS_DIR || 'e2e/ui/artifacts';
  await mkdir(dir, { recursive: true });
  const path = join(dir, 'reader-search-performance.json');
  const report = { node: process.version, cpu: cpus()[0]?.model, warmups: 1, results };
  await writeFile(path, JSON.stringify(report, null, 2) + '\n');
  console.info('Reader search measurements', path);
});
