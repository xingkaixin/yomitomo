import { constants as fsConstants } from 'node:fs';
import { access, stat, writeFile } from 'node:fs/promises';
import { join, resolve } from 'node:path';
import { app, dialog, shell, type BrowserWindow, type OpenDialogOptions } from 'electron';
import {
  disambiguateMarkdownFileName,
  extractArticleCsvRows,
  extractWeReadBookCsvRows,
  formatArticleNotesMarkdown,
  formatHighlightsCsv,
  formatWeReadBookMarkdown,
  sanitizeMarkdownFileName,
  type HighlightCsvRow,
  type MarkdownExportLabels,
} from '@yomitomo/core';
import { resolveAgentPublicIdentity, type PublicAgent, type UserProfile } from '@yomitomo/shared';
import type { BulkExportInput, BulkExportProgressEvent, BulkExportResult } from '../ipc-contract';
import { readCollectionMemberRows, readCollectionRows } from './collections/collection-repository';
import * as schema from './db/schema';
import { listAnnotatedArticleIds, readArticleForExport } from './store/store-articles';
import { getDatabase, withDatabaseLease } from './store/store-db';
import { normalizeUser, rowToAgent, rowToSettings, rowToUser } from './store/store-normalizers';
import { readWeReadBookDetail, readWeReadBooks } from './weread/weread-repository';

export type BulkExportProgressCallback = (progress: BulkExportProgressEvent) => void;

type BulkExportDirectoryInput = BulkExportInput & {
  targetDir: string;
  exportedAt?: string;
};

const authorizedExportDirectories = new Set<string>();

export function resetAuthorizedExportDirectoriesForTest(): void {
  authorizedExportDirectories.clear();
}

export async function bulkExportNotesWithDialog(
  parentWindow: BrowserWindow | null,
  input: BulkExportInput,
  onProgress?: BulkExportProgressCallback,
): Promise<BulkExportResult> {
  const options: OpenDialogOptions = {
    title: 'Choose export folder',
    defaultPath: app.getPath('documents'),
    properties: ['openDirectory', 'createDirectory'],
  };
  const result = parentWindow
    ? await dialog.showOpenDialog(parentWindow, options)
    : await dialog.showOpenDialog(options);
  const targetDir = result.filePaths[0];
  if (result.canceled || !targetDir) return { canceled: true };

  const resolvedTargetDir = resolve(targetDir);
  const exportResult = await withDatabaseLease(() =>
    bulkExportNotesToDirectory({ ...input, targetDir: resolvedTargetDir }, onProgress),
  );
  authorizedExportDirectories.add(resolvedTargetDir);
  return exportResult;
}

export async function openExportDirectory(directoryPath: string): Promise<void> {
  const resolvedPath = resolve(directoryPath);
  if (!authorizedExportDirectories.has(resolvedPath)) {
    throw new Error('DATA_MANAGEMENT_EXPORT_DIR_NOT_AUTHORIZED');
  }
  const info = await stat(resolvedPath).catch(() => null);
  if (!info || !info.isDirectory()) {
    throw new Error('DATA_MANAGEMENT_EXPORT_DIR_NOT_FOUND');
  }
  const error = await shell.openPath(resolvedPath);
  if (error) throw new Error(error);
}

export async function bulkExportNotesToDirectory(
  input: BulkExportDirectoryInput,
  onProgress?: BulkExportProgressCallback,
): Promise<Extract<BulkExportResult, { canceled: false }>> {
  await assertDirectoryWritable(input.targetDir);

  const database = getDatabase();
  const settings = rowToSettings(database.select().from(schema.appSettings).limit(1).get());
  const userProfile: UserProfile = normalizeUser(
    rowToUser(database.select().from(schema.userProfiles).limit(1).get()),
  );
  const agents: PublicAgent[] = database
    .select()
    .from(schema.agents)
    .all()
    .map((row) => resolveAgentPublicIdentity(rowToAgent(row), settings.uiLanguage));
  const collections = readCollectionRows(database);
  const collectionMembers = readCollectionMemberRows(database);

  const collectionNamesById = new Map(
    collections.map((collection) => [collection.id, collection.name]),
  );
  const articleCollections = new Map<string, string[]>();
  const bookCollections = new Map<string, string[]>();
  for (const member of collectionMembers) {
    const name = collectionNamesById.get(member.collectionId);
    if (!name) continue;
    const map = member.member.kind === 'article' ? articleCollections : bookCollections;
    const list = map.get(member.member.id) ?? [];
    list.push(name);
    map.set(member.member.id, list);
  }

  const annotatedArticleIds = new Set(listAnnotatedArticleIds());
  const allWeReadBooks = readWeReadBooks();

  let targetArticleIds: string[];
  let targetWeReadBookIds: string[];
  let skippedCount = 0;

  if (input.scope.kind === 'collection') {
    const scopeCollectionId = input.scope.collectionId;
    const scopeMembers = collectionMembers.filter(
      (member) => member.collectionId === scopeCollectionId,
    );
    targetArticleIds = [];
    targetWeReadBookIds = [];
    const weReadBookById = new Map(allWeReadBooks.map((book) => [book.bookId, book]));

    for (const member of scopeMembers) {
      if (member.member.kind === 'article') {
        if (annotatedArticleIds.has(member.member.id)) {
          targetArticleIds.push(member.member.id);
        } else {
          skippedCount += 1;
        }
      } else {
        const book = weReadBookById.get(member.member.id);
        if (book && book.bookmarkCount + book.noteCount + book.reviewCount > 0) {
          targetWeReadBookIds.push(book.bookId);
        } else {
          skippedCount += 1;
        }
      }
    }
  } else {
    targetArticleIds = Array.from(annotatedArticleIds);
    targetWeReadBookIds = allWeReadBooks
      .filter((book) => book.bookmarkCount + book.noteCount + book.reviewCount > 0)
      .map((book) => book.bookId);
  }

  const total = targetArticleIds.length + targetWeReadBookIds.length;
  const exportedAt = input.exportedAt || new Date().toISOString();
  const labels: Partial<MarkdownExportLabels> | undefined = input.labels;
  const includeFrontmatter = settings.markdownExportFrontmatter;
  const template = settings.markdownExportTemplate;

  const usedFileNames = new Set<string>();
  const csvRows: HighlightCsvRow[] = [];
  let processed = 0;
  let exportedCount = 0;
  let fileCount = 0;

  for (const articleId of targetArticleIds) {
    processed += 1;
    const article = readArticleForExport(articleId);
    if (!article || article.annotations.length === 0) {
      skippedCount += 1;
      onProgress?.({ current: processed, total, title: '' });
      continue;
    }

    onProgress?.({ current: processed, total, title: article.title });
    if (input.format === 'markdown') {
      const markdown = formatArticleNotesMarkdown({
        article,
        userProfile,
        agents,
        labels,
        includeFrontmatter,
        template,
        collections: articleCollections.get(article.id),
        exportedAt,
      });
      const fileName = disambiguateMarkdownFileName(article.title, article.id, usedFileNames);
      await writeExportFile(join(input.targetDir, fileName), markdown);
      fileCount += 1;
    } else {
      csvRows.push(
        ...extractArticleCsvRows({
          article,
          userProfile,
          agents,
          labels,
        }),
      );
    }
    exportedCount += 1;
  }

  for (const bookId of targetWeReadBookIds) {
    processed += 1;
    const detail = readWeReadBookDetail(bookId);
    if (!detail || (detail.highlights.length === 0 && detail.thoughts.length === 0)) {
      skippedCount += 1;
      onProgress?.({ current: processed, total, title: '' });
      continue;
    }

    onProgress?.({ current: processed, total, title: detail.book.title });
    if (input.format === 'markdown') {
      const markdown = formatWeReadBookMarkdown({
        detail,
        labels,
        includeFrontmatter,
        template,
        collections: bookCollections.get(detail.book.bookId),
        exportedAt,
      });
      const fileName = disambiguateMarkdownFileName(
        detail.book.title,
        detail.book.bookId,
        usedFileNames,
      );
      await writeExportFile(join(input.targetDir, fileName), markdown);
      fileCount += 1;
    } else {
      csvRows.push(
        ...extractWeReadBookCsvRows({
          detail,
          labels,
        }),
      );
    }
    exportedCount += 1;
  }

  if (input.format === 'csv') {
    const scopeName =
      input.scope.kind === 'collection'
        ? collectionNamesById.get(input.scope.collectionId) || input.scope.collectionId
        : 'library';
    const csvStem = sanitizeMarkdownFileName(
      `yomitomo-notes-${scopeName}`,
      'yomitomo-notes',
    ).replace(/\.md$/i, '');
    const csvFileName = `${csvStem}.csv`;
    await writeExportFile(join(input.targetDir, csvFileName), formatHighlightsCsv(csvRows));
    fileCount = 1;
  }

  return {
    canceled: false,
    targetDir: input.targetDir,
    format: input.format,
    exportedCount,
    skippedCount,
    fileCount,
    exportedAt,
  };
}

async function assertDirectoryWritable(directoryPath: string): Promise<void> {
  let info;
  try {
    info = await stat(directoryPath);
  } catch {
    throw new Error('DATA_MANAGEMENT_EXPORT_DIR_NOT_WRITABLE');
  }
  if (!info.isDirectory()) {
    throw new Error('DATA_MANAGEMENT_EXPORT_DIR_NOT_WRITABLE');
  }
  try {
    await access(directoryPath, fsConstants.W_OK);
  } catch {
    throw new Error('DATA_MANAGEMENT_EXPORT_DIR_NOT_WRITABLE');
  }
}

async function writeExportFile(filePath: string, content: string): Promise<void> {
  try {
    await writeFile(filePath, content, 'utf8');
  } catch (error) {
    const code = (error as NodeJS.ErrnoException | null)?.code;
    if (code === 'EACCES' || code === 'EPERM' || code === 'EROFS') {
      throw new Error('DATA_MANAGEMENT_EXPORT_DIR_NOT_WRITABLE', { cause: error });
    }
    throw error;
  }
}
