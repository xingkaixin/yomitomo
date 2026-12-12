import { join } from 'node:path';
import SQLiteDatabase from 'better-sqlite3';
import { it } from 'vitest';
import { withDesktopE2eApp } from '../helpers/electron-app';
import { openLibraryHome } from '../helpers/library';

it('opens a matching synced thought in its chapter from Settings with only the keyboard', async () => {
  await withDesktopE2eApp('quick-search', async ({ page, userDataDir }) => {
    await openLibraryHome(page);
    const database = new SQLiteDatabase(join(userDataDir, 'yomitomo.sqlite'), {
      fileMustExist: true,
    });
    database.exec(`
      insert into weread_books (book_id, title, updated_at)
        values ('1234', 'Tidal waters', '2026-01-01');
      insert into weread_highlights (bookmark_id, book_id, chapter_uid, range, mark_text) values
        ('first', '1234', 1, '1-5', 'Start of the book'),
        ('second', '1234', 2, '5-9', 'Currents along the coast');
      insert into weread_thoughts (review_id, book_id, chapter_uid, range, content)
        values ('note', '1234', 2, '5-9', 'Consider tidal movements.');
    `);
    database.close();

    await page.getByRole('button', { name: 'Settings', exact: true }).click();
    await page.keyboard.press('ControlOrMeta+k');
    const search = page.getByRole('combobox', { name: 'Quick search' });
    await search.fill('tidal');
    await page.getByRole('option', { name: /Consider tidal movements/ }).waitFor();
    await search.press('ArrowDown');
    await search.press('Enter');
    await page.getByText('Currents along the coast', { exact: true }).waitFor();
  });
});
