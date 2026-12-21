import type {
  ArticleDeletePatch,
  ArticleReaderChatStatePatch,
  ArticleReadingProgressPatch,
  ArticleRecord,
  ArticleStatsRecord,
  ArticleSummaryRecord,
  ArticleTranslation,
  ArticleUpsertPatch,
  AssistantRunEvent,
  ChatGptAccountState,
  CollectionStorePatch,
  CollectionWithMembers,
  DesktopStore,
  LibraryPin,
  LibraryPinPatch,
  ProviderModel,
  ProviderThinkingCapabilities,
  ReadingStatsSnapshot,
  UserFacingReleaseNote,
  WeReadBookDetail,
  WeReadReadingStatsState,
  WeReadSettings,
  WeReadSyncResult,
} from '@yomitomo/shared';
import type { DesktopStoreGetResult } from '../app-store-errors';
import type { AppUpdateState } from '../app-update-types';
import { annotationAndMain, desktopIpcInvoke, mainOnly } from './desktop-ipc-descriptor';
import type { DesktopIpcSchemaArgs } from './desktop-ipc-schema-fragments';
import type {
  AgentRuntimeTraceEntry,
  AgentStorePatch,
  AnnotationDiscussionWindowOpenResult,
  AnnotationDiscussionWindowsCloseArticleResult,
  AnnotationSedimentationCommitResult,
  AnnotationSedimentationWindowOpenResult,
  AppInfo,
  AppLockStatus,
  CapturedRegion,
  AppLockVerifyPinResult,
  ArticleImportResult,
  ArticleLibraryListResult,
  ArticleRelinkSourceResult,
  AssistantExecutionRunDetail,
  AssistantExecutionRunListItem,
  AssistantExecutionSummary,
  CreateCollectionResult,
  DataManagementPaths,
  DatabaseBackupResult,
  DatabaseRestoreResult,
  DistillationLibraryListResult,
  TextImportPrepareResult,
  TextImportCommitResult,
  LibraryCatalogListResult,
  QuickSearchResult,
  MarkdownExportResult,
  ProviderTestResult,
  ProviderStorePatch,
  UserStorePatch,
  WeReadState,
} from './desktop-ipc-domain';

export const agentIpcInvokeDescriptors = {
  'agent:delete': desktopIpcInvoke<DesktopIpcSchemaArgs<'agent:delete'>, AgentStorePatch>()({
    route: ['agent', 'delete'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'agent:save': desktopIpcInvoke<DesktopIpcSchemaArgs<'agent:save'>, AgentStorePatch>()({
    route: ['agent', 'save'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'agent-trace:clear': desktopIpcInvoke<[], void>()({
    route: ['diagnostics', 'agentTraces', 'clear'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'agent-trace:list': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'agent-trace:list'>,
    AgentRuntimeTraceEntry[]
  >()({
    route: ['diagnostics', 'agentTraces', 'list'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'agent-trace:path': desktopIpcInvoke<[], string>()({
    route: ['diagnostics', 'agentTraces', 'getPath'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'assistant-executions:list': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'assistant-executions:list'>,
    AssistantExecutionRunListItem[]
  >()({
    route: ['diagnostics', 'assistantExecutions', 'list'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'assistant-executions:detail': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'assistant-executions:detail'>,
    AssistantExecutionRunDetail | null
  >()({
    route: ['diagnostics', 'assistantExecutions', 'getDetail'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'assistant-executions:summary': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'assistant-executions:summary'>,
    AssistantExecutionSummary
  >()({
    route: ['diagnostics', 'assistantExecutions', 'summarize'],
    roles: mainOnly,
    validation: 'schema',
  }),
} as const;

export const annotationWindowIpcInvokeDescriptors = {
  'annotation-discussion:transition-response': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'annotation-discussion:transition-response'>,
    void
  >()({
    route: ['annotations', 'discussion', 'transitionResponse'],
    roles: annotationAndMain,
    validation: 'schema',
  }),
  'annotation-discussion:open': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'annotation-discussion:open'>,
    AnnotationDiscussionWindowOpenResult
  >()({
    route: ['annotations', 'discussion', 'open'],
    roles: annotationAndMain,
    validation: 'schema',
  }),
  'annotation-discussion:close-article': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'annotation-discussion:close-article'>,
    AnnotationDiscussionWindowsCloseArticleResult
  >()({
    route: ['annotations', 'discussion', 'closeArticle'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'annotation-discussion:find-related': desktopIpcInvoke<[], void>()({
    route: ['annotations', 'discussion', 'findRelated'],
    roles: ['annotation'],
    validation: { exempt: 'no-args' },
  }),
  'annotation-discussion:consume-thought-draft': desktopIpcInvoke<[], string | null>()({
    route: ['annotations', 'discussion', 'consumeThoughtDraft'],
    roles: ['annotation'],
    validation: { exempt: 'no-args' },
  }),
  'annotation-sedimentation:open': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'annotation-sedimentation:open'>,
    AnnotationSedimentationWindowOpenResult
  >()({
    route: ['annotations', 'sedimentation', 'open'],
    roles: annotationAndMain,
    validation: 'schema',
  }),
  'annotation-sedimentation:commit': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'annotation-sedimentation:commit'>,
    AnnotationSedimentationCommitResult
  >()({
    route: ['annotations', 'sedimentation', 'commit'],
    roles: annotationAndMain,
    validation: 'schema',
  }),
} as const;

export const appIpcInvokeDescriptors = {
  'app:info': desktopIpcInvoke<[], AppInfo>()({
    route: ['app', 'getInfo'],
    roles: annotationAndMain,
    validation: { exempt: 'no-args' },
    appLockBypass: true,
    databaseIndependent: true,
  }),
  'app:capture-region': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'app:capture-region'>,
    CapturedRegion | null
  >()({
    route: ['app', 'captureRegion'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'app:pdfium-wasm-url': desktopIpcInvoke<[], string>()({
    route: ['app', 'readPdfiumWasmUrl'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'app:save-markdown-file': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'app:save-markdown-file'>,
    MarkdownExportResult
  >()({
    route: ['app', 'saveMarkdownFile'],
    roles: annotationAndMain,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'performance:timing': desktopIpcInvoke<DesktopIpcSchemaArgs<'performance:timing'>, void>()({
    route: ['diagnostics', 'recordPerformanceTiming'],
    roles: annotationAndMain,
    validation: 'schema',
    appLockBypass: true,
    databaseIndependent: true,
  }),
  'url:open': desktopIpcInvoke<DesktopIpcSchemaArgs<'url:open'>, void>()({
    route: ['app', 'openUrl'],
    roles: annotationAndMain,
    validation: 'schema',
    databaseIndependent: true,
  }),
} as const;

export const appLockIpcInvokeDescriptors = {
  'appLock:getStatus': desktopIpcInvoke<[], AppLockStatus>()({
    route: ['appLock', 'getStatus'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    appLockBypass: true,
  }),
  'appLock:setEnabled': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'appLock:setEnabled'>,
    DesktopStore
  >()({
    route: ['appLock', 'setEnabled'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'appLock:setLocked': desktopIpcInvoke<DesktopIpcSchemaArgs<'appLock:setLocked'>, DesktopStore>()({
    route: ['appLock', 'setLocked'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'appLock:setPin': desktopIpcInvoke<DesktopIpcSchemaArgs<'appLock:setPin'>, AppLockStatus>()({
    route: ['appLock', 'setPin'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'appLock:setShortcut': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'appLock:setShortcut'>,
    DesktopStore
  >()({
    route: ['appLock', 'setShortcut'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'appLock:verifyPin': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'appLock:verifyPin'>,
    AppLockVerifyPinResult
  >()({
    route: ['appLock', 'verifyPin'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'appLock:unlock': desktopIpcInvoke<DesktopIpcSchemaArgs<'appLock:unlock'>, DesktopStore>()({
    route: ['appLock', 'unlock'],
    roles: mainOnly,
    validation: 'schema',
    appLockBypass: true,
  }),
} as const;

export const articleIpcInvokeDescriptors = {
  'article:delete': desktopIpcInvoke<DesktopIpcSchemaArgs<'article:delete'>, ArticleDeletePatch>()({
    route: ['article', 'delete'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'article:delete-annotation': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:delete-annotation'>,
    ArticleUpsertPatch | null
  >()({
    route: ['article', 'deleteAnnotation'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'article:delete-comment': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:delete-comment'>,
    ArticleUpsertPatch | null
  >()({
    route: ['article', 'deleteComment'],
    roles: annotationAndMain,
    validation: 'schema',
  }),
  'article:save-annotation': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:save-annotation'>,
    ArticleUpsertPatch | null
  >()({
    route: ['article', 'saveAnnotation'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'article:save-annotation-color': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:save-annotation-color'>,
    ArticleUpsertPatch | null
  >()({
    route: ['article', 'saveAnnotationColor'],
    roles: annotationAndMain,
    validation: 'schema',
  }),
  'article:save-annotation-distillation': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:save-annotation-distillation'>,
    ArticleUpsertPatch | null
  >()({
    route: ['article', 'saveAnnotationDistillation'],
    roles: annotationAndMain,
    validation: 'schema',
  }),
  'article:save-comment': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:save-comment'>,
    ArticleUpsertPatch | null
  >()({
    route: ['article', 'saveComment'],
    roles: annotationAndMain,
    validation: 'schema',
  }),
  'article:get': desktopIpcInvoke<DesktopIpcSchemaArgs<'article:get'>, ArticleRecord | null>()({
    route: ['article', 'get'],
    roles: annotationAndMain,
    validation: 'schema',
  }),
  'article:get-cover': desktopIpcInvoke<DesktopIpcSchemaArgs<'article:get-cover'>, string>()({
    route: ['article', 'getCover'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'article:get-site-icon': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:get-site-icon'>,
    string
  >()({
    route: ['article', 'getSiteIcon'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'article:import-url': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:import-url'>,
    ArticleImportResult
  >()({
    route: ['article', 'importUrl'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'article:import-url-cancel': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:import-url-cancel'>,
    boolean
  >()({
    route: ['article', 'cancelUrlImport'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'article:list-library': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:list-library'>,
    ArticleLibraryListResult
  >()({
    route: ['article', 'listLibrary'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'article:stats-summaries': desktopIpcInvoke<[], ArticleStatsRecord[]>()({
    route: ['article', 'readStatsSummaries'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'article:stats-snapshot': desktopIpcInvoke<[], ReadingStatsSnapshot>()({
    route: ['article', 'readStatsSnapshot'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'article:reading-progress': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:reading-progress'>,
    ArticleReadingProgressPatch
  >()({
    route: ['article', 'saveReadingProgress'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'article:reader-chat-state': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:reader-chat-state'>,
    ArticleReaderChatStatePatch
  >()({
    route: ['article', 'saveReaderChatState'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'article:update-metadata': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:update-metadata'>,
    ArticleUpsertPatch | null
  >()({
    route: ['article', 'updateMetadata'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'article:relink-source-file': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article:relink-source-file'>,
    ArticleRelinkSourceResult
  >()({
    route: ['article', 'relinkSourceFile'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'article-translation:get-current': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article-translation:get-current'>,
    ArticleTranslation | null
  >()({
    route: ['article', 'translation', 'getCurrent'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'article-translation:translate': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article-translation:translate'>,
    ArticleTranslation
  >()({
    route: ['article', 'translation', 'translate'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'article-translation:delete-current': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'article-translation:delete-current'>,
    ArticleTranslation | null
  >()({
    route: ['article', 'translation', 'deleteCurrent'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'ebook:import-file': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'ebook:import-file'>,
    ArticleImportResult
  >()({
    route: ['article', 'ebook', 'importFile'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'ebook:read-file': desktopIpcInvoke<DesktopIpcSchemaArgs<'ebook:read-file'>, ArrayBuffer>()({
    route: ['article', 'ebook', 'readFile'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'pdf:import-file': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'pdf:import-file'>,
    ArticleImportResult
  >()({
    route: ['article', 'pdf', 'importFile'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'pdf:read-file': desktopIpcInvoke<DesktopIpcSchemaArgs<'pdf:read-file'>, ArrayBuffer>()({
    route: ['article', 'pdf', 'readFile'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'pdf:get-thumbnail': desktopIpcInvoke<DesktopIpcSchemaArgs<'pdf:get-thumbnail'>, string>()({
    route: ['article', 'pdf', 'getThumbnail'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'text:import-prepare': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'text:import-prepare'>,
    TextImportPrepareResult
  >()({
    route: ['article', 'text', 'prepareImport'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'text:import-commit': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'text:import-commit'>,
    TextImportCommitResult
  >()({
    route: ['article', 'text', 'commitImport'],
    roles: mainOnly,
    validation: 'schema',
  }),
} as const;

export const assistantIpcInvokeDescriptors = {
  'assistant:save-article-text': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'assistant:save-article-text'>,
    void
  >()({
    route: ['assistant', 'saveArticleText'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'assistant:has-article-text': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'assistant:has-article-text'>,
    boolean
  >()({
    route: ['assistant', 'hasArticleText'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'assistant:deliver': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'assistant:deliver'>,
    { runKey: string | null; deliveryId?: string }
  >()({
    route: ['assistant', 'deliver'],
    roles: annotationAndMain,
    validation: 'schema',
  }),
  'assistant:cancel': desktopIpcInvoke<DesktopIpcSchemaArgs<'assistant:cancel'>, boolean>()({
    route: ['assistant', 'cancel'],
    roles: annotationAndMain,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'assistant:runs': desktopIpcInvoke<DesktopIpcSchemaArgs<'assistant:runs'>, AssistantRunEvent[]>()(
    {
      route: ['assistant', 'runs'],
      roles: annotationAndMain,
      validation: 'schema',
      databaseIndependent: true,
    },
  ),
  'assistant:reveal-passage': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'assistant:reveal-passage'>,
    void
  >()({
    route: ['assistant', 'revealPassage'],
    roles: annotationAndMain,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'assistant:open-model-settings': desktopIpcInvoke<[], void>()({
    route: ['assistant', 'openModelSettings'],
    roles: annotationAndMain,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
} as const;

export const dataIpcInvokeDescriptors = {
  'data:full-backup': desktopIpcInvoke<[], DatabaseBackupResult>()({
    route: ['data', 'backupFullData'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseLifecycle: true,
  }),
  'data:full-restore': desktopIpcInvoke<[], DatabaseRestoreResult>()({
    route: ['data', 'restoreFullData'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseLifecycle: true,
  }),
  'data:database-backup': desktopIpcInvoke<[], DatabaseBackupResult>()({
    route: ['data', 'backupDatabase'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'data:database-restore': desktopIpcInvoke<[], DatabaseRestoreResult>()({
    route: ['data', 'restoreDatabase'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    // Restore owns the lifecycle, so acquiring a lease would deadlock the drain.
    databaseLifecycle: true,
  }),
  'data:open-path': desktopIpcInvoke<DesktopIpcSchemaArgs<'data:open-path'>, void>()({
    route: ['data', 'openPath'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'data:paths': desktopIpcInvoke<[], DataManagementPaths>()({
    route: ['data', 'getPaths'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'log:clear': desktopIpcInvoke<[], void>()({
    route: ['diagnostics', 'log', 'clear'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'log:path': desktopIpcInvoke<[], string>()({
    route: ['diagnostics', 'log', 'getPath'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'log:read': desktopIpcInvoke<[], string>()({
    route: ['diagnostics', 'log', 'read'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
} as const;

export const libraryCollectionIpcInvokeDescriptors = {
  'distillation-library:list': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'distillation-library:list'>,
    DistillationLibraryListResult
  >()({
    route: ['library', 'distillations', 'list'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'library-catalog:recent-reading': desktopIpcInvoke<[], ArticleSummaryRecord | null>()({
    route: ['library', 'catalog', 'recentReading'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'library:quick-search': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'library:quick-search'>,
    QuickSearchResult[]
  >()({
    route: ['library', 'quickSearch'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'library-catalog:list': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'library-catalog:list'>,
    LibraryCatalogListResult
  >()({
    route: ['library', 'catalog', 'list'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'library-collection:list': desktopIpcInvoke<[], CollectionWithMembers[]>()({
    route: ['library', 'collections', 'list'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'library-collection:create': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'library-collection:create'>,
    CreateCollectionResult
  >()({
    route: ['library', 'collections', 'create'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'library-collection:rename': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'library-collection:rename'>,
    CollectionStorePatch
  >()({
    route: ['library', 'collections', 'rename'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'library-collection:delete': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'library-collection:delete'>,
    CollectionStorePatch
  >()({
    route: ['library', 'collections', 'delete'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'library-collection:add-members': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'library-collection:add-members'>,
    CollectionStorePatch
  >()({
    route: ['library', 'collections', 'addMembers'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'library-collection:remove-member': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'library-collection:remove-member'>,
    CollectionStorePatch
  >()({
    route: ['library', 'collections', 'removeMember'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'library-pin:list': desktopIpcInvoke<[], LibraryPin[]>()({
    route: ['library', 'pins', 'list'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'library-pin:set': desktopIpcInvoke<DesktopIpcSchemaArgs<'library-pin:set'>, LibraryPinPatch>()({
    route: ['library', 'pins', 'set'],
    roles: mainOnly,
    validation: 'schema',
  }),
} as const;

export const providerIpcInvokeDescriptors = {
  'provider:chatgpt-auth-status': desktopIpcInvoke<[], ChatGptAccountState>()({
    route: ['provider', 'getChatGptAuthStatus'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'provider:chatgpt-sign-in': desktopIpcInvoke<[], ChatGptAccountState>()({
    route: ['provider', 'signInChatGpt'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'provider:chatgpt-cancel-sign-in': desktopIpcInvoke<[], void>()({
    route: ['provider', 'cancelChatGptSignIn'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'provider:chatgpt-disconnect': desktopIpcInvoke<[], ChatGptAccountState>()({
    route: ['provider', 'disconnectChatGpt'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'provider:delete': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'provider:delete'>,
    ProviderStorePatch
  >()({
    route: ['provider', 'delete'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'provider:list-models': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'provider:list-models'>,
    ProviderModel[]
  >()({
    route: ['provider', 'listModels'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'provider:read-api-key': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'provider:read-api-key'>,
    string
  >()({
    route: ['provider', 'readApiKey'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'provider:save': desktopIpcInvoke<DesktopIpcSchemaArgs<'provider:save'>, ProviderStorePatch>()({
    route: ['provider', 'save'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'provider:test': desktopIpcInvoke<DesktopIpcSchemaArgs<'provider:test'>, ProviderTestResult>()({
    route: ['provider', 'test'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'provider:thinking-levels': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'provider:thinking-levels'>,
    ProviderThinkingCapabilities
  >()({
    route: ['provider', 'getThinkingLevels'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'settings:save': desktopIpcInvoke<DesktopIpcSchemaArgs<'settings:save'>, DesktopStore>()({
    route: ['store', 'saveSettings'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'user:save': desktopIpcInvoke<DesktopIpcSchemaArgs<'user:save'>, UserStorePatch>()({
    route: ['store', 'saveUser'],
    roles: mainOnly,
    validation: 'schema',
  }),
} as const;

export const storeIpcInvokeDescriptors = {
  'store:get': desktopIpcInvoke<[], DesktopStoreGetResult>()({
    route: ['store', 'getStateResult'],
    roles: annotationAndMain,
    validation: { exempt: 'no-args' },
    appLockBypass: true,
  }),
} as const;

export const updateIpcInvokeDescriptors = {
  'updates:check': desktopIpcInvoke<[], AppUpdateState>()({
    route: ['updates', 'check'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'updates:download': desktopIpcInvoke<[], AppUpdateState>()({
    route: ['updates', 'download'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'updates:get-status': desktopIpcInvoke<[], AppUpdateState>()({
    route: ['updates', 'getStatus'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'updates:install': desktopIpcInvoke<[], AppUpdateState>()({
    route: ['updates', 'install'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'updates:simulate-available': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'updates:simulate-available'>,
    AppUpdateState
  >()({
    route: ['updates', 'simulateAvailable'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'release-notes:get': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'release-notes:get'>,
    UserFacingReleaseNote | null
  >()({
    route: ['updates', 'getReleaseNote'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
} as const;

export const weReadIpcInvokeDescriptors = {
  'weread:get-settings': desktopIpcInvoke<[], WeReadSettings>()({
    route: ['weRead', 'getSettings'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'weread:get-state': desktopIpcInvoke<[], WeReadState>()({
    route: ['weRead', 'getState'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'weread:read-api-key': desktopIpcInvoke<[], string>()({
    route: ['weRead', 'readApiKey'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'weread:save-settings': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'weread:save-settings'>,
    WeReadState
  >()({
    route: ['weRead', 'saveSettings'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'weread:test': desktopIpcInvoke<DesktopIpcSchemaArgs<'weread:test'>, ProviderTestResult>()({
    route: ['weRead', 'test'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'weread:sync': desktopIpcInvoke<[], WeReadSyncResult>()({
    route: ['weRead', 'sync'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
    databaseIndependent: true,
  }),
  'weread:sync-book': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'weread:sync-book'>,
    WeReadBookDetail | null
  >()({
    route: ['weRead', 'syncBook'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'weread:get-book': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'weread:get-book'>,
    WeReadBookDetail | null
  >()({
    route: ['weRead', 'getBook'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'weread:open': desktopIpcInvoke<DesktopIpcSchemaArgs<'weread:open'>, void>()({
    route: ['weRead', 'open'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'weread:set-reader-bounds': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'weread:set-reader-bounds'>,
    void
  >()({
    route: ['weRead', 'setReaderBounds'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'weread:turn-reader-page': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'weread:turn-reader-page'>,
    void
  >()({
    route: ['weRead', 'turnReaderPage'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'weread:close-reader': desktopIpcInvoke<[], void>()({
    route: ['weRead', 'closeReader'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'weread:get-web-login': desktopIpcInvoke<[], boolean>()({
    route: ['weRead', 'getWebLogin'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'weread:clear-web-login': desktopIpcInvoke<[], void>()({
    route: ['weRead', 'clearWebLogin'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'weread:get-reading-stats': desktopIpcInvoke<[], WeReadReadingStatsState>()({
    route: ['weRead', 'getReadingStats'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'weread:query-reading-stats': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'weread:query-reading-stats'>,
    WeReadReadingStatsState
  >()({
    route: ['weRead', 'queryReadingStats'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
} as const;

export const feedIpcInvokeDescriptors = {
  'feed:list-subscriptions': desktopIpcInvoke<[], import('@yomitomo/shared').FeedSubscription[]>()({
    route: ['feed', 'listSubscriptions'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'feed:counts': desktopIpcInvoke<[], import('@yomitomo/shared').FeedSummaryCounts>()({
    route: ['feed', 'getCounts'],
    roles: mainOnly,
    validation: { exempt: 'no-args' },
  }),
  'feed:list-entries': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'feed:list-entries'>,
    import('@yomitomo/shared').FeedEntryListResult
  >()({
    route: ['feed', 'listEntries'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'feed:discover': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'feed:discover'>,
    import('@yomitomo/shared').FeedDiscoveryResult
  >()({
    route: ['feed', 'discover'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'feed:subscribe': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'feed:subscribe'>,
    import('./desktop-ipc-domain').FeedSubscribeResult
  >()({
    route: ['feed', 'subscribe'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'feed:update-subscription': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'feed:update-subscription'>,
    import('@yomitomo/shared').FeedSubscription
  >()({
    route: ['feed', 'updateSubscription'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'feed:delete-subscription': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'feed:delete-subscription'>,
    { id: string }
  >()({
    route: ['feed', 'deleteSubscription'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'feed:refresh': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'feed:refresh'>,
    import('@yomitomo/shared').FeedRefreshResult
  >()({
    route: ['feed', 'refresh'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'feed:update-entry-status': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'feed:update-entry-status'>,
    import('./desktop-ipc-domain').FeedUpdateEntryStatusResult
  >()({
    route: ['feed', 'updateEntryStatus'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'feed:mark-all-read': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'feed:mark-all-read'>,
    import('./desktop-ipc-domain').FeedMarkAllReadResult
  >()({
    route: ['feed', 'markAllRead'],
    roles: mainOnly,
    validation: 'schema',
  }),
  'feed:save-to-library': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'feed:save-to-library'>,
    import('./desktop-ipc-domain').FeedSaveToLibraryResult
  >()({
    route: ['feed', 'saveToLibrary'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'feed:import-opml': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'feed:import-opml'>,
    import('@yomitomo/shared').FeedOpmlImportResult
  >()({
    route: ['feed', 'importOpml'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
  'feed:export-opml': desktopIpcInvoke<
    DesktopIpcSchemaArgs<'feed:export-opml'>,
    import('@yomitomo/shared').FeedOpmlExportResult
  >()({
    route: ['feed', 'exportOpml'],
    roles: mainOnly,
    validation: 'schema',
    databaseIndependent: true,
  }),
} as const;
