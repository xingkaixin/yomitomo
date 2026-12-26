import type {
  AgentDistillationReviewPayload,
  AnnotationDistillationReviewMessage,
  ArticleStorePatch,
  ArticleTranslationUpdateEvent,
  AssistantPassageRevealRequest,
  AssistantRunEvent,
  CollectionStorePatch,
  DesktopStore,
  LibraryPinPatch,
} from '@yomitomo/shared';
import type { ReaderSettings } from '@yomitomo/reader-ui/reader-types';
import type { AppMenuCommand } from '../app-menu-types';
import type { AppUpdateState } from '../app-update-types';
import type {
  AnnotationDiscussionWindowStateEvent,
  AnnotationDiscussionWindowTransition,
  AnnotationDistillationCommittedEvent,
  DesktopIpcInvokeApi,
  DesktopIpcStreamProgressEvent,
  WeReadState,
} from '../ipc-contract';

export type {
  AppInfo,
  AgentRuntimeTraceEntry,
  AgentRuntimeTraceListInput,
  AnnotationRetentionDecision,
  AppLockSetEnabledInput,
  AppLockSetLockedInput,
  AppLockSetPinInput,
  AppLockSetShortcutInput,
  AppLockStatus,
  AppLockUnlockInput,
  AppLockVerifyPinInput,
  AppLockVerifyPinResult,
  AddCollectionMembersInput,
  AnnotationDiscussionWindowOpenInput,
  AnnotationDiscussionWindowOpenResult,
  AnnotationDiscussionWindowState,
  AnnotationDiscussionWindowStateEvent,
  AnnotationDiscussionWindowsCloseArticleInput,
  AnnotationDiscussionWindowsCloseArticleResult,
  AnnotationSedimentationWindowOpenInput,
  AnnotationSedimentationWindowOpenResult,
  AnnotationSedimentationCommitInput,
  AnnotationSedimentationCommitResult,
  AnnotationDistillationCommitTransition,
  AnnotationDistillationCommittedEvent,
  AssistantExecutionQueryInput,
  AssistantExecutionRunDetail,
  AssistantExecutionRunListItem,
  AssistantExecutionRun,
  AssistantExecutionStatus,
  AssistantExecutionTaskType,
  AssistantExecutionSummary,
  AssistantExecutionSummaryGroup,
  AssistantExecutionTotals,
  AssistantExecutionUsage,
  AssistantRuntimeResultStatus,
  AssistantRuntimeTaskType,
  ArticleAnnotationDeleteInput,
  ArticleAnnotationDistillationSaveInput,
  ArticleAnnotationUpsertInput,
  ArticleCommentDeleteInput,
  ArticleCommentUpsertInput,
  ArticleImportResult,
  ArticleImportUrlInput,
  ArticleLibraryListInput,
  ArticleLibraryListResult,
  ArticleLibrarySource,
  ArticleLibrarySourceCounts,
  ArticleReaderChatStateSaveInput,
  LibraryCatalogEntity,
  LibraryCatalogItem,
  LibraryCatalogItemCounts,
  LibraryCatalogItemType,
  LibraryCatalogListInput,
  LibraryCatalogListResult,
  LibraryCatalogScope,
  LibraryCatalogType,
  CreateCollectionInput,
  CreateCollectionResult,
  DataManagementPathKind,
  DataManagementPaths,
  DatabaseBackupResult,
  DatabaseRestoreResult,
  EbookImportFileInput,
  PerformanceTimingInput,
  PdfImportFileInput,
  RemoveCollectionMemberInput,
  RenameCollectionInput,
  SetLibraryPinInput,
  WeReadOpenTarget,
  WeReadReadingStatsQueryInput,
  WeReadSaveSettingsInput,
} from '../ipc-contract';

type Unsubscribe = () => void;

export type YomitomoDesktopApi = Omit<
  DesktopIpcInvokeApi,
  | 'agent'
  | 'annotations'
  | 'app'
  | 'article'
  | 'assistant'
  | 'library'
  | 'store'
  | 'updates'
  | 'weRead'
> & {
  platform: NodeJS.Platform;
  startupTiming: {
    preloadLoadedAt: number;
  };
  app: DesktopIpcInvokeApi['app'] & {
    showMainWindow: () => void;
    returnToNativeLibrary?: (
      appearance: ReaderSettings & {
        pdfEyeCare: boolean;
        backgrounds: Record<'light' | 'dark', string>;
      },
    ) => void;
    onMenuCommand: (callback: (command: AppMenuCommand) => void) => Unsubscribe;
  };
  store: DesktopIpcInvokeApi['store'] & {
    getState: () => Promise<DesktopStore>;
    onUpdated: (callback: (store: DesktopStore) => void) => Unsubscribe;
  };
  annotations: Omit<DesktopIpcInvokeApi['annotations'], 'discussion'> & {
    discussion: DesktopIpcInvokeApi['annotations']['discussion'] & {
      onTransition: (
        callback: (event: AnnotationDiscussionWindowTransition) => void,
      ) => Unsubscribe;
      onFindRelated: (
        callback: (target: { articleId: string; annotationId: string }) => void,
      ) => Unsubscribe;
      onThoughtDraftAvailable: (callback: () => void) => Unsubscribe;
    };
    onDiscussionWindowState: (
      callback: (event: AnnotationDiscussionWindowStateEvent) => void,
    ) => Unsubscribe;
    onDistillationCommitted: (
      callback: (event: AnnotationDistillationCommittedEvent) => void,
    ) => Unsubscribe;
    onWindowClosing: (callback: () => void) => Unsubscribe;
  };
  updates: DesktopIpcInvokeApi['updates'] & {
    onStatus: (callback: (state: AppUpdateState) => void) => Unsubscribe;
  };
  article: Omit<DesktopIpcInvokeApi['article'], 'translation'> & {
    onPatched: (callback: (patch: ArticleStorePatch) => void) => Unsubscribe;
    translation: DesktopIpcInvokeApi['article']['translation'] & {
      onUpdated: (callback: (event: ArticleTranslationUpdateEvent) => void) => Unsubscribe;
    };
  };
  library: Omit<DesktopIpcInvokeApi['library'], 'collections' | 'pins'> & {
    collections: DesktopIpcInvokeApi['library']['collections'] & {
      onPatched: (callback: (patch: CollectionStorePatch) => void) => Unsubscribe;
    };
    pins: DesktopIpcInvokeApi['library']['pins'] & {
      onPatched: (callback: (patch: LibraryPinPatch) => void) => Unsubscribe;
    };
  };
  assistant: DesktopIpcInvokeApi['assistant'] & {
    onRun: (callback: (event: AssistantRunEvent) => void) => Unsubscribe;
    onRevealPassage: (callback: (request: AssistantPassageRevealRequest) => void) => Unsubscribe;
  };
  weRead: DesktopIpcInvokeApi['weRead'] & {
    onStateUpdated: (callback: (state: WeReadState) => void) => Unsubscribe;
  };
  agent: DesktopIpcInvokeApi['agent'] & {
    requestDistillationReviewStream: (
      payload: AgentDistillationReviewPayload,
      onEvent: (event: DesktopIpcStreamProgressEvent<'agent:distillation-review:stream'>) => void,
      signal?: AbortSignal,
    ) => Promise<AnnotationDistillationReviewMessage>;
  };
};
