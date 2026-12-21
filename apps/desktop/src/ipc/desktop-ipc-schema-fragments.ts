import { z } from 'zod';
import {
  MAX_EBOOK_IMPORT_BYTES,
  MAX_PDF_IMPORT_BYTES,
  MAX_TEXT_IMPORT_BATCH_BYTES,
  MAX_TEXT_IMPORT_BATCH_CHARS,
  MAX_TEXT_IMPORT_BODY_CHARS,
  MAX_TEXT_IMPORT_BYTES,
  MAX_TEXT_IMPORT_FILES,
  withinImportBudget,
} from './article-import-boundary';
import {
  agentDomainIpcInvokeSchemas,
  annotationWindowDomainIpcInvokeSchemas,
  appDomainIpcInvokeSchemas,
  articleDomainIpcInvokeSchemas,
  assistantDomainIpcInvokeSchemas,
  libraryDomainIpcInvokeSchemas,
  providerDomainIpcInvokeSchemas,
  updateDomainIpcInvokeSchemas,
} from './desktop-ipc-domain-schema-fragments';
import { libraryScopeSchema, readingMemoryIpcInvokeSchemas } from './reading-memory-schemas';

const idSchema = z.string().min(1).max(256);
const requestIdSchema = z.string().min(1).max(128);
const fileNameSchema = z.string().min(1).max(512);
const mimeTypeSchema = z.string().min(1).max(255).optional();
const httpUrlSchema = z.string().min(1).max(4096).refine(isHttpUrl);
const arrayBufferSchema = z.custom<ArrayBuffer>(isArrayBuffer);
const textFormatSchema = z.enum(['plain', 'markdown']);
const textBodySchema = z.string().max(MAX_TEXT_IMPORT_BODY_CHARS);
const textPrepareInputSchema = z.union([
  z.object({ kind: z.literal('paste'), content: textBodySchema, format: textFormatSchema }),
  z.object({
    kind: z.literal('files'),
    files: z
      .array(
        z.object({
          fileName: fileNameSchema,
          data: arrayBufferSchema.refine((value) => value.byteLength <= MAX_TEXT_IMPORT_BYTES),
        }),
      )
      .min(1)
      .max(MAX_TEXT_IMPORT_FILES)
      .refine((files) =>
        withinImportBudget(
          files.map((file) => file.data.byteLength),
          MAX_TEXT_IMPORT_BATCH_BYTES,
        ),
      ),
  }),
]);
const textCommitInputSchema = z.object({
  items: z
    .array(
      z.object({
        title: z.string().trim().min(1).max(1000),
        author: z.string().max(1000).optional(),
        format: textFormatSchema,
        body: textBodySchema,
        frontMatter: z.record(z.string().max(200), z.string().max(2000)).optional(),
      }),
    )
    .min(1)
    .max(MAX_TEXT_IMPORT_FILES)
    .refine((items) =>
      withinImportBudget(
        items.map((item) => item.body.length),
        MAX_TEXT_IMPORT_BATCH_CHARS,
      ),
    ),
});
const appLockPinSchema = z.string().regex(/^\d{4}$/);
const appLockShortcutSchema = z.string().trim().min(1).max(80).nullable();
const collectionNameSchema = z.string().trim().min(1).max(160);
const contentRefSchema = z.object({
  id: idSchema,
  kind: z.enum(['article', 'weread']),
});
const articleTranslationRequestSchema = z.object({
  articleId: idSchema,
  force: z.boolean().optional(),
  sourceId: idSchema.optional(),
  sourceBlocks: z
    .array(
      z.object({
        id: z.string().min(1).max(160),
        text: z.string().min(1).max(100_000),
      }),
    )
    .max(500)
    .optional(),
  sourceBlockIds: z.array(z.string().min(1).max(160)).optional(),
  targetLanguage: z.string().min(1).max(80).optional(),
});

export const appLockIpcInvokeSchemas = {
  'appLock:setEnabled': z.tuple([
    z.object({
      enabled: z.boolean(),
      pin: appLockPinSchema.optional(),
    }),
  ]),
  'appLock:setLocked': z.tuple([
    z.object({
      locked: z.boolean(),
    }),
  ]),
  'appLock:setPin': z.tuple([
    z.object({
      confirmPin: appLockPinSchema,
      currentPin: appLockPinSchema.optional(),
      pin: appLockPinSchema,
    }),
  ]),
  'appLock:setShortcut': z.tuple([
    z.object({
      shortcut: appLockShortcutSchema,
    }),
  ]),
  'appLock:verifyPin': z.tuple([
    z.object({
      pin: appLockPinSchema,
    }),
  ]),
  'appLock:unlock': z.tuple([
    z.object({
      pin: appLockPinSchema,
    }),
  ]),
};

export const articleIpcInvokeSchemas = {
  'article-translation:get-current': z.tuple([articleTranslationRequestSchema]),
  'article-translation:translate': z.tuple([articleTranslationRequestSchema]),
  'article-translation:delete-current': z.tuple([
    articleTranslationRequestSchema.pick({ articleId: true, sourceId: true, targetLanguage: true }),
  ]),
  'article:import-url': z.tuple([
    z.object({
      requestId: requestIdSchema.optional(),
      url: httpUrlSchema,
    }),
  ]),
  'article:import-url-cancel': z.tuple([requestIdSchema]),
  'ebook:import-file': z.tuple([
    z.object({
      data: arrayBufferSchema.refine((value) => value.byteLength <= MAX_EBOOK_IMPORT_BYTES),
      fileName: fileNameSchema,
      mimeType: mimeTypeSchema,
    }),
  ]),
  'ebook:read-file': z.tuple([idSchema]),
  'pdf:get-thumbnail': z.tuple([idSchema]),
  'pdf:import-file': z.tuple([
    z.object({
      data: arrayBufferSchema.refine((value) => value.byteLength <= MAX_PDF_IMPORT_BYTES),
      fileName: fileNameSchema,
      mimeType: mimeTypeSchema,
    }),
  ]),
  'pdf:read-file': z.tuple([idSchema]),
  'text:import-prepare': z.tuple([textPrepareInputSchema]),
  'text:import-commit': z.tuple([textCommitInputSchema]),
};

export const dataIpcInvokeSchemas = {
  'data:open-path': z.tuple([z.enum(['dataDir', 'logFile', 'databaseFile'])]),
};

export const libraryCollectionIpcInvokeSchemas = {
  'distillation-library:list': z.tuple([
    z.object({
      scope: libraryScopeSchema.optional(),
      page: z.number().int().positive().max(10_000).optional(),
      pageSize: z.number().int().positive().max(100).optional(),
      query: z.string().max(500).optional(),
    }),
  ]),
  'library-collection:add-members': z.tuple([
    z.object({
      collectionId: idSchema,
      members: z.array(contentRefSchema).max(500),
    }),
  ]),
  'library-collection:create': z.tuple([
    z.object({
      name: collectionNameSchema,
    }),
  ]),
  'library-collection:delete': z.tuple([idSchema]),
  'library-collection:remove-member': z.tuple([
    z.object({
      collectionId: idSchema,
      member: contentRefSchema,
    }),
  ]),
  'library-collection:rename': z.tuple([
    z.object({
      collectionId: idSchema,
      name: collectionNameSchema,
    }),
  ]),
  'library-pin:set': z.tuple([
    z.object({
      pinned: z.boolean(),
      target: z.object({
        id: idSchema,
        kind: z.enum(['article', 'weread', 'collection']),
      }),
    }),
  ]),
};

export const wereadIpcInvokeSchemas = {
  'weread:get-book': z.tuple([idSchema]),
  'weread:open': z.tuple([
    z.object({
      bookId: idSchema,
      chapterUid: z.number().int().nonnegative().optional(),
      range: z.string().min(1).max(256).optional(),
      text: z.string().min(1).max(4000).optional(),
      userVid: z.number().int().nonnegative().optional(),
    }),
  ]),
  'weread:query-reading-stats': z.tuple([
    z.object({
      baseTime: z.number().int().nonnegative().optional(),
      mode: z.enum(['weekly', 'monthly', 'annually', 'overall']),
    }),
  ]),
  'weread:save-settings': z.tuple([
    z.object({
      apiKey: z.string().max(4096).optional(),
      openMethod: z.enum(['deeplink', 'web', 'in-app']).optional(),
      removeApiKey: z.boolean().optional(),
      syncMode: z.enum(['manual', 'auto']).optional(),
    }),
  ]),
  'weread:set-reader-bounds': z.tuple([
    z
      .object({
        x: z.number().finite(),
        y: z.number().finite(),
        width: z.number().finite().nonnegative(),
        height: z.number().finite().nonnegative(),
        compact: z.boolean(),
      })
      .nullable(),
  ]),
  'weread:turn-reader-page': z.tuple([z.enum(['left', 'right'])]),
  'weread:sync-book': z.tuple([idSchema]),
  'weread:test': z.tuple([z.string().max(4096).optional()]),
};

const feedEntryStatusSchema = z.enum(['unread', 'saved', 'dismissed']);

export const feedIpcInvokeSchemas = {
  'feed:list-entries': z.tuple([
    z.object({
      status: feedEntryStatusSchema,
      subscriptionId: idSchema.optional(),
      folder: z.string().trim().min(1).max(200).optional(),
      search: z.string().max(400).optional(),
      limit: z.number().int().min(1).max(500).optional(),
      offset: z.number().int().min(0).optional(),
    }),
  ]),
  'feed:discover': z.tuple([
    z.object({
      url: z.string().trim().min(1).max(4096),
    }),
  ]),
  'feed:subscribe': z.tuple([
    z.object({
      url: z.string().trim().min(1).max(4096),
      title: z.string().trim().max(500).optional(),
      folder: z.string().trim().max(200).optional(),
      pollIntervalMinutes: z.number().int().min(5).max(1440).optional(),
    }),
  ]),
  'feed:update-subscription': z.tuple([
    z.object({
      id: idSchema,
      title: z.string().trim().min(1).max(500).optional(),
      folder: z.string().trim().max(200).nullable().optional(),
      enabled: z.boolean().optional(),
      pollIntervalMinutes: z.number().int().min(5).max(1440).optional(),
    }),
  ]),
  'feed:delete-subscription': z.tuple([idSchema]),
  'feed:refresh': z.tuple([
    z
      .object({
        subscriptionId: idSchema.optional(),
      })
      .optional(),
  ]),
  'feed:update-entry-status': z.tuple([
    z.object({
      entryId: idSchema,
      status: feedEntryStatusSchema,
    }),
  ]),
  'feed:mark-all-read': z.tuple([
    z
      .object({
        subscriptionId: idSchema.optional(),
        folder: z.string().trim().min(1).max(200).optional(),
      })
      .optional(),
  ]),
  'feed:save-to-library': z.tuple([
    z.object({
      entryId: idSchema,
    }),
  ]),
  'feed:import-opml': z.tuple([
    z
      .object({
        xml: z.string().max(5_000_000).optional(),
      })
      .optional(),
  ]),
  'feed:export-opml': z.tuple([
    z
      .object({
        saveToFile: z.boolean().optional(),
      })
      .optional(),
  ]),
};

export const desktopIpcRawInvokeSchemas = {
  ...agentDomainIpcInvokeSchemas,
  ...annotationWindowDomainIpcInvokeSchemas,
  ...appDomainIpcInvokeSchemas,
  ...appLockIpcInvokeSchemas,
  ...articleDomainIpcInvokeSchemas,
  ...articleIpcInvokeSchemas,
  ...assistantDomainIpcInvokeSchemas,
  ...dataIpcInvokeSchemas,
  ...feedIpcInvokeSchemas,
  ...libraryDomainIpcInvokeSchemas,
  ...libraryCollectionIpcInvokeSchemas,
  ...providerDomainIpcInvokeSchemas,
  ...readingMemoryIpcInvokeSchemas,
  ...updateDomainIpcInvokeSchemas,
  ...wereadIpcInvokeSchemas,
};

export type DesktopIpcSchemaChannel = keyof typeof desktopIpcRawInvokeSchemas;

export type DesktopIpcSchemaArgs<Channel extends DesktopIpcSchemaChannel> = z.output<
  (typeof desktopIpcRawInvokeSchemas)[Channel]
>;

function isHttpUrl(value: string) {
  try {
    const url = new URL(value);
    return url.protocol === 'http:' || url.protocol === 'https:';
  } catch {
    return false;
  }
}

function isArrayBuffer(value: unknown): value is ArrayBuffer {
  return value instanceof ArrayBuffer;
}
