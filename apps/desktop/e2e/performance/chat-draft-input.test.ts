import { writeFile } from 'node:fs/promises';
import { cpus } from 'node:os';
import { join } from 'node:path';
import SQLiteDatabase from 'better-sqlite3';
import type { Page } from 'playwright-core';
import { expect, it, vi } from 'vitest';
import { writeArticleRows } from '../../src/main/articles/article-row-writes';
import { closeDatabase, getDatabase, getSqliteExecutor } from '../../src/main/store/store-db';
import { createReaderChatState } from '../../src/reader-chat-state';
import { cleanupE2eData, createE2eRunData } from '../helpers/e2e-data';
import { withDesktopE2eApp } from '../ui/helpers/electron-app';

const counts = [20, 200, 1000];
let userDataDir: string;
vi.mock('electron', () => ({ app: { getPath: () => userDataDir } }));
vi.mock('../../src/main/native/sqlite', () => ({ loadSQLiteDatabase: () => SQLiteDatabase }));

type Sample = {
  dispatchMs: number;
  secondFrameMs: number;
  trusted: boolean;
  value: string;
  connected: boolean;
};
type ProbeWindow = Window & { chatInput?: Promise<Sample> };

it('measures draft input in the built reader with short and long chat histories', async () => {
  const runData = await createE2eRunData('chat-draft');
  userDataDir = runData.userDataDir;
  try {
    seedChats();
    closeDatabase();
    // Keep the app from importing a legacy log into the temporary profile.
    await writeFile(join(userDataDir, 'yomitomo-agent.log'), '');
    await withDesktopE2eApp(
      'chat-draft',
      async ({ app, page, artifactsDir }) => {
        const cdp = await page.context().newCDPSession(page);
        const results = [];
        for (const count of counts) {
          if (count !== counts[0]) await page.reload({ waitUntil: 'domcontentloaded' });
          const scrollTop = await openChat(page, count);
          expect(scrollTop).toBeGreaterThan(0);
          let draft = '';
          for (const rate of [1, 4]) {
            await cdp.send('Emulation.setCPUThrottlingRate', { rate });
            const samples = [];
            for (const text of '思考作者使用了怎样的视角') {
              draft += text;
              await cdp.send('Input.insertText', { text });
              const sample = await page.evaluate(() => (window as ProbeWindow).chatInput);
              if (!sample) throw new Error('No input event reached the chat composer');
              expect(sample.trusted).toBe(true);
              expect(sample.connected).toBe(true);
              expect(sample.value).toBe(draft);
              expect(sample.dispatchMs).toBeGreaterThanOrEqual(0);
              expect(sample.secondFrameMs).toBeGreaterThanOrEqual(sample.dispatchMs);
              samples.push(sample);
            }
            const measured = samples.slice(2);
            results.push({
              count,
              rate,
              dispatchMs: median(measured.map((s) => s.dispatchMs)),
              secondFrameMs: median(measured.map((s) => s.secondFrameMs)),
              samples: measured,
            });
          }
          await cdp.send('Emulation.setCPUThrottlingRate', { rate: 1 });
          expect(await page.locator('.reader-chat-messages').evaluate((box) => box.scrollTop)).toBe(
            scrollTop,
          );
          expect(await page.locator('.reader-chat-message').count()).toBe(count);
          expect(await page.locator('.reader-chat-message').last().textContent()).toContain(
            `#${count - 1}`,
          );
        }
        await cdp.detach();
        console.table(results, ['count', 'rate', 'dispatchMs', 'secondFrameMs']);
        const versions = await app.evaluate(() => ({
          electron: process.versions.electron,
          chrome: process.versions.chrome,
        }));
        await writeFile(
          join(artifactsDir, 'chat-draft-input-performance.json'),
          JSON.stringify(
            { measuredAt: new Date().toISOString(), cpu: cpus()[0]?.model, versions, results },
            null,
            2,
          ),
        );
      },
      { runData, cleanupOnClose: false },
    );
  } finally {
    closeDatabase();
    await cleanupE2eData(runData);
  }
});

async function openChat(page: Page, count: number) {
  await page.getByRole('button', { name: `Open article: Q and A ${count}`, exact: true }).click();
  await page.locator('.reader-chat-fab').click();
  await page.locator('.reader-chat-panel[data-state="open"] textarea').focus();
  expect(await page.locator('.reader-chat-message').count()).toBe(count);
  return page.locator('.reader-chat-messages').evaluate(async (box) => {
    const secondFrame = () =>
      new Promise<number>((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(() => resolve(performance.now()))),
      );
    await document.fonts.ready;
    const panel = box.closest('.reader-chat-panel')!;
    await Promise.all(panel.getAnimations().map((animation) => animation.finished));
    // Stop the opening scroll and type while reading an earlier turn.
    box.scrollTo({ top: (box.scrollHeight - box.clientHeight) / 2, behavior: 'instant' });
    await secondFrame();
    document.addEventListener('input', measureInput, true);
    return box.scrollTop;

    function measureInput(event: Event) {
      const start = performance.now();
      const textarea = event.target;
      if (!(textarea instanceof HTMLTextAreaElement)) return;
      let dispatchMs = NaN;
      // Window bubbling includes React's synchronous update and excludes the CDP round trip.
      const afterDispatch = () => {
        dispatchMs = performance.now() - start;
      };
      window.addEventListener('input', afterDispatch, { once: true });
      (window as ProbeWindow).chatInput = secondFrame().then((end) => ({
        dispatchMs,
        secondFrameMs: end - start,
        trusted: event.isTrusted,
        value: textarea.value,
        connected: textarea.isConnected,
      }));
    }
  });
}

function median(values: number[]) {
  const sorted = values.toSorted((a, b) => a - b);
  return (sorted[Math.floor((sorted.length - 1) / 2)] + sorted[Math.floor(sorted.length / 2)]) / 2;
}

function seedChats() {
  const db = getDatabase();
  const sqlite = getSqliteExecutor();
  const now = new Date().toISOString();
  sqlite
    .prepare(
      "UPDATE app_settings SET onboarding_completed_at=?, ui_language='en', telemetry_enabled=0, default_provider_id='local'",
    )
    .run(now);
  // A fresh cached price keeps the startup refresh offline.
  sqlite
    .prepare(`INSERT INTO model_price_records (id,provider_id,model_id,currency,source,fetched_at,updated_at)
    VALUES ('chat-price','local','fixture','USD','models.dev',?,?)`)
    .run(now, now);
  sqlite
    .prepare(`INSERT INTO providers (id,name,type,base_url,api_key,model_name,created_at,updated_at)
    VALUES ('local','local','openai-chat','https://e2e.invalid/yomitomo-ai','','fixture',?,?)`)
    .run(now, now);
  sqlite
    .prepare(`INSERT INTO agents (id,provider_id,nickname,username,avatar,annotation_color,soul,created_at,updated_at)
    VALUES ('helper','local','Helper','Helper','','blue','',?,?)`)
    .run(now, now);
  for (const count of counts) {
    const id = `chat_${count}`;
    const url = `https://article.invalid/${id}`;
    const readerChatState = createReaderChatState(id, `session_${count}`, 'helper', now);
    for (let i = 0; i < count; i++) {
      const answer = i % 2 === 1;
      readerChatState.sessions[0].messages.push({
        id: `msg_${i}`,
        role: answer ? 'assistant' : 'user',
        assistantId: answer ? 'helper' : undefined,
        content:
          (answer
            ? '**叙述者与人物**\n\n读者可从当前段落的叙述角度分析人物性格。'.repeat(3)
            : '上一段的人物有什么特点？') + ` #${i}`,
        createdAt: new Date(Date.UTC(2026, 0, 1, 0, 0, i + 1)).toISOString(),
      });
    }
    writeArticleRows(db, {
      id,
      url,
      canonicalUrl: url,
      title: `Q and A ${count}`,
      sourceType: 'web',
      contentHash: id,
      contentHtml: '<article><p>这篇文章使用了有限叙述视角。</p></article>',
      annotations: [],
      readerChatState,
      createdAt: now,
      updatedAt: now,
    });
  }
}
