import { describe, expect, it } from 'vitest';
import { createTinyEpubFixture } from '../../helpers/e2e-data';
import { withDesktopE2eApp } from '../helpers/electron-app';
import {
  importEbookFileThroughLibraryUi,
  libraryDocumentButton,
  openLibraryHome,
  waitForLibraryDocument,
} from '../helpers/library';

const ebookTitle = 'Translation Confirm EPUB';

describe('reader translation confirmation dialog', () => {
  it('opens above the reader surface so the user can interact with its actions', async () => {
    await withDesktopE2eApp('reader-translation-confirm', async ({ fixtureDir, page }) => {
      const fixture = await createTinyEpubFixture(fixtureDir, {
        chapterText: 'Bilingual translation confirmation opens above the reader content.',
        creator: 'Yomitomo E2E',
        fileName: 'reader-translation-confirm.epub',
        title: ebookTitle,
      });

      await openLibraryHome(page);
      await importEbookFileThroughLibraryUi(page, fixture.path);
      await waitForLibraryDocument(page, ebookTitle, 'Ebook');
      await libraryDocumentButton(page, ebookTitle, 'Ebook').click();
      await page.locator('.source-ebook-reader-shell .ebook-page-stage.is-ready').waitFor({
        timeout: 15_000,
      });
      await page.getByText('1 / 1', { exact: true }).waitFor({ timeout: 15_000 });

      await page.getByRole('button', { name: 'Translate current chapter' }).click();

      const dialog = page.getByRole('dialog', { name: 'Translate this chapter?' });
      await dialog.waitFor({ timeout: 5_000 });

      const confirmButton = dialog.getByRole('button', { name: 'Start translation', exact: true });
      const confirmBackground = await confirmButton.evaluate(
        (node) => window.getComputedStyle(node).backgroundColor,
      );
      expect(confirmBackground).not.toBe('rgba(0, 0, 0, 0)');

      await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
      await dialog.waitFor({ state: 'detached', timeout: 5_000 });
    });
  });
});
