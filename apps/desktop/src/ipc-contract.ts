import type {
  AgentDistillationReviewPayload,
  AnnotationDistillationReviewItem,
  AnnotationDistillationReviewMessage,
  ArticleStorePatch,
  ArticleTranslationUpdateEvent,
  AssistantPassageRevealRequest,
  AssistantRunEvent,
  AssistantRuntimeProgressEvent,
  CollectionStorePatch,
  DesktopStore,
  LibraryPinPatch,
} from '@yomitomo/shared';
import type { AppMenuCommand } from './app-menu-types';
import type { AppUpdateState } from './app-update-types';
import type { SerializedDesktopIpcError } from './ipc-errors';
import type {
  AnnotationDiscussionWindowStateEvent,
  AnnotationDiscussionWindowTransition,
  AnnotationDistillationCommittedEvent,
  ArticleBatchImportProgressEvent,
  ArticleProtocolImportStatusEvent,
  WeReadState,
} from './ipc/desktop-ipc-domain';
export {
  MAX_BULK_URL_IMPORT_BATCH_BYTES,
  MAX_BULK_URL_IMPORT_COUNT,
  MAX_BULK_URL_IMPORT_FILE_BYTES,
  MAX_BULK_URL_IMPORT_FILES,
  MAX_EBOOK_IMPORT_BYTES,
  MAX_PDF_IMPORT_BYTES,
  MAX_TEXT_IMPORT_BYTES,
} from './ipc/article-import-boundary';
export * from './ipc/desktop-ipc-domain';
export * from './ipc/desktop-ipc-invoke-contract';
export * from './ipc/reading-memory-domain';

export type DesktopIpcStreamErrorEvent = {
  type: 'error';
  message: string;
  error?: SerializedDesktopIpcError;
};

type AgentDistillationReviewStreamEvent =
  | { type: 'start'; message: AnnotationDistillationReviewMessage }
  | { type: 'delta'; delta: string }
  | { type: 'item'; item: AnnotationDistillationReviewItem }
  | { type: 'progress'; progress: AssistantRuntimeProgressEvent }
  | { type: 'done'; message: AnnotationDistillationReviewMessage }
  | DesktopIpcStreamErrorEvent;

export type DesktopIpcStreamMap = {
  'agent:distillation-review:stream': {
    payload: AgentDistillationReviewPayload;
    event: AgentDistillationReviewStreamEvent;
    result: AnnotationDistillationReviewMessage;
  };
};

export type DesktopIpcStreamChannel = keyof DesktopIpcStreamMap;

export type DesktopIpcStreamPayload<Channel extends DesktopIpcStreamChannel> =
  DesktopIpcStreamMap[Channel]['payload'];

export type DesktopIpcStreamEvent<Channel extends DesktopIpcStreamChannel> =
  DesktopIpcStreamMap[Channel]['event'];

export type DesktopIpcStreamProgressEvent<Channel extends DesktopIpcStreamChannel> = Exclude<
  DesktopIpcStreamEvent<Channel>,
  { type: 'done' | 'error' }
>;

export type DesktopIpcStreamDoneEvent<Channel extends DesktopIpcStreamChannel> = Extract<
  DesktopIpcStreamEvent<Channel>,
  { type: 'done' }
>;

export type DesktopIpcStreamResult<Channel extends DesktopIpcStreamChannel> =
  DesktopIpcStreamMap[Channel]['result'];

export type DesktopIpcStreamRequest<Channel extends DesktopIpcStreamChannel> = {
  requestId: string;
  payload: DesktopIpcStreamPayload<Channel>;
};

export type DesktopIpcStreamResponseChannel<Channel extends DesktopIpcStreamChannel> =
  `${Channel}:${string}`;

type DesktopIpcStreamRequestMap = {
  [Channel in DesktopIpcStreamChannel]: DesktopIpcStreamRequest<Channel>;
};

export type DesktopIpcStreamCancelRequest = {
  channel: DesktopIpcStreamChannel;
  requestId: string;
};

export type DesktopIpcToMainEventMap = DesktopIpcStreamRequestMap & {
  'app:renderer-ready': undefined;
  'agent:stream-cancel': DesktopIpcStreamCancelRequest;
};

export type DesktopIpcToRendererEventMap = {
  'app-menu:command': AppMenuCommand;
  'store:updated': DesktopStore;
  'annotation-discussion:window-state': AnnotationDiscussionWindowStateEvent;
  'annotation-discussion:transition': AnnotationDiscussionWindowTransition;
  'annotation-discussion:find-related': { articleId: string; annotationId: string };
  'annotation-discussion:thought-draft-available': undefined;
  'annotation-distillation:committed': AnnotationDistillationCommittedEvent;
  'annotation-window:closing': undefined;
  'updates:status': AppUpdateState;
  'article:patched': ArticleStorePatch;
  'article:batch-import-progress': ArticleBatchImportProgressEvent;
  'article:protocol-import-status': ArticleProtocolImportStatusEvent;
  'article-translation:updated': ArticleTranslationUpdateEvent;
  'assistant:run': AssistantRunEvent;
  'assistant:reveal-passage': AssistantPassageRevealRequest;
  'collection:patched': CollectionStorePatch;
  'library-pin:patched': LibraryPinPatch;
  'weread:state-updated': WeReadState;
};
export type DesktopIpcToMainEventChannel = keyof DesktopIpcToMainEventMap;
export type DesktopIpcToRendererEventChannel = keyof DesktopIpcToRendererEventMap;

type DesktopIpcEventArgs<Payload> = [Payload] extends [undefined] ? [] : [payload: Payload];

export type DesktopIpcToMainEventArgs<Channel extends DesktopIpcToMainEventChannel> =
  DesktopIpcEventArgs<DesktopIpcToMainEventMap[Channel]>;

export type DesktopIpcToRendererEventArgs<Channel extends DesktopIpcToRendererEventChannel> =
  DesktopIpcEventArgs<DesktopIpcToRendererEventMap[Channel]>;
