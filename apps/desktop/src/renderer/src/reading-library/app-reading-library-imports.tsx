import { HugeiconsIcon } from '@hugeicons/react';
import {
  Add01Icon,
  AlertCircleIcon,
  Book02Icon,
  Cancel01Icon,
  Globe02Icon,
  LinkSquare01Icon,
  Pdf01Icon,
  Refresh01Icon,
  TextIcon,
} from '@hugeicons/core-free-icons';
import React, { Suspense, lazy, useReducer, useRef } from 'react';
import { useInterval } from '@yomitomo/reader-ui/use-interval';
import { useMountEffect } from '@yomitomo/reader-ui/use-mount-effect';
import type { ResolvedAppSettings, ArticleRecord } from '@yomitomo/shared';
import { clampNumber } from '@yomitomo/reader-ui/reader-settings';
import { useTranslation } from 'react-i18next';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { Button } from '../components/ui/button';
import { Dialog, DialogContent, DialogOverlay, DialogPortal } from '../components/ui/dialog';
import { MiddleEllipsisText } from '../components/ui/middle-ellipsis';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '../components/ui/dropdown-menu';
import type {
  EbookImportProgressCallback,
  PdfImportProgressCallback,
} from '../shell/app-reading-types';
import { useLibrarySession } from '../shell/app-session';
import { playAppSoundEffect } from '../sound/app-sound-effects';

const TextImportDialog = lazy(() =>
  import('./app-reading-library-text-import').then((module) => ({
    default: module.TextImportDialog,
  })),
);
import {
  LibraryImportCrate,
  LibraryImportShelf,
  emptyImportShelf,
  finishImportShelfTrip,
  isImportShelfSettled,
  queueImportShelfTrip,
  type ImportShelfState,
} from './app-reading-library-import-scenes';
import { CollectionAddIcon } from './collection-icon';
import { libraryMenuReducer } from './library-menu-state';
import rabbitWalkSprite from '../assets/reading-library/rabbit-walk.webp';
import {
  MAX_EBOOK_IMPORT_BYTES,
  MAX_PDF_IMPORT_BYTES,
  type ArticleImportResult,
  type TextImportCommitItem,
} from '../../../ipc-contract';
import {
  isSourceImportErrorCode,
  type SourceImportErrorCode,
} from '../../../ipc/article-import-boundary';
import { isDesktopIpcErrorLike } from '../../../ipc-errors';

const MAX_BATCH_IMPORT_FILES = 10;
const ARTICLE_IMPORT_CANCEL_DELAY_MS = 650;
const ARTICLE_IMPORT_CLOSE_DELAY_MS = 900;
const EBOOK_IMPORT_MAX_CONCURRENT = 3;
// PDF imports share one PDFium engine in the main process, so parallel requests only queue there.
const PDF_IMPORT_MAX_CONCURRENT = 1;
// Every in-flight file is held by the renderer, the IPC copy in main and the parser worker.
const FILE_IMPORT_MAX_IN_FLIGHT_BYTES = 100 * 1024 * 1024;
type ArticleImportState =
  | { type: 'idle'; message: string }
  | {
      type: 'submitting';
      message: string;
      progress: number;
      cancelAvailable: boolean;
      submittedUrl: string;
      interactive?: boolean;
    }
  | {
      type: 'imported' | 'duplicate';
      message: string;
      article: ArticleRecord;
      submittedUrl: string;
    }
  | {
      type: 'error';
      message: string;
      submittedUrl: string;
      errorCode: SourceImportErrorCode | '';
    };

type ArticleImportDialogState = {
  importUrl: string;
  importState: ArticleImportState;
  inputFocused: boolean;
};

type ArticleImportDialogEvent =
  | { type: 'urlEdited'; url: string }
  | { type: 'inputFocused' }
  | { type: 'inputBlurred' }
  | {
      type: 'invalidUrlSubmitted';
      message: string;
      url: string;
      errorCode: SourceImportErrorCode;
    }
  | { type: 'submitted'; message: string; url: string; interactive?: boolean }
  | { type: 'cancelBecameAvailable' }
  | { type: 'progressTicked' }
  | { type: 'canceled'; message: string }
  | {
      type: 'resolved';
      status: 'imported' | 'duplicate';
      message: string;
      article: ArticleRecord;
      url: string;
    }
  | { type: 'failed'; message: string; url: string; errorCode: SourceImportErrorCode | '' };

export type { ArticleImportResult } from '../../../ipc-contract';

type FileImportProgressCallback = (progress: number) => void;
type FileImportItemStatus = 'pending' | 'importing' | 'imported' | 'duplicate' | 'error';
type FileImportItem = {
  id: string;
  fileName: string;
  fileSize: number;
  progress: number;
  status: FileImportItemStatus;
  article?: ArticleRecord;
  message?: string;
};

type FileImportState =
  | { type: 'idle' }
  | {
      type: 'submitting' | 'imported' | 'duplicate' | 'error';
      message: string;
      items: FileImportItem[];
      progress: number;
    };

type FileImportDialogState = {
  importState: FileImportState;
  dragging: boolean;
  shelf: ImportShelfState;
};

type FileImportDialogEvent =
  | { type: 'batchRejected'; message: string; items: FileImportItem[] }
  | { type: 'batchStarted'; message: string; items: FileImportItem[] }
  | { type: 'batchProgressed'; message: string; items: FileImportItem[]; progress: number }
  | { type: 'batchFinished'; state: Exclude<FileImportState, { type: 'idle' }> }
  | { type: 'shelfTripFinished'; tripId: number }
  | { type: 'reset' }
  | { type: 'dragEntered' }
  | { type: 'dragEnded' };

type FileImportDialogConfig = {
  kind: 'ebook' | 'pdf';
  titleId: string;
  title: string;
  closeLabel: string;
  idleMessage: string;
  batchIdleMessage: string;
  accept: string;
  inputId: string;
  isValidFileName: (name: string) => boolean;
  maxBytes: number;
  maxFileCount: number;
  maxConcurrentImports: number;
  invalidFileMessage: string;
  oversizeMessage: string;
  tooManyFilesMessage: string;
  duplicateMessage: string;
  errorFallbackMessage: string;
  idleDropTitle: string;
  draggingDropTitle: string;
  importedDropTitle: string;
  dropHint: string;
  footerHint: string;
  progressLabel: string;
  openDuplicateLabel: string;
  onImportFile: (
    file: File,
    onProgress?: FileImportProgressCallback,
  ) => Promise<ArticleImportResult>;
};

function advanceImportProgress(current: number) {
  if (current >= 94) return current;
  return Math.min(94, current + Math.max(0.8, (94 - current) * 0.08));
}

function articleImportDialogReducer(
  state: ArticleImportDialogState,
  event: ArticleImportDialogEvent,
): ArticleImportDialogState {
  const { importState } = state;
  switch (event.type) {
    case 'urlEdited':
      return {
        ...state,
        importUrl: event.url,
        importState:
          importState.type === 'submitting' ? importState : { type: 'idle', message: '' },
      };
    case 'inputFocused':
      return { ...state, inputFocused: true };
    case 'inputBlurred':
      return { ...state, inputFocused: false };
    case 'invalidUrlSubmitted':
      return {
        ...state,
        importState: {
          type: 'error',
          message: event.message,
          submittedUrl: event.url,
          errorCode: event.errorCode,
        },
      };
    case 'submitted':
      return {
        ...state,
        importState: {
          type: 'submitting',
          message: event.message,
          progress: 8,
          cancelAvailable: false,
          submittedUrl: event.url,
          interactive: event.interactive,
        },
      };
    case 'cancelBecameAvailable':
      return importState.type === 'submitting'
        ? { ...state, importState: { ...importState, cancelAvailable: true } }
        : state;
    case 'progressTicked':
      return importState.type === 'submitting'
        ? {
            ...state,
            importState: { ...importState, progress: advanceImportProgress(importState.progress) },
          }
        : state;
    case 'canceled':
      return { ...state, importState: { type: 'idle', message: event.message } };
    case 'resolved':
      return {
        ...state,
        importState: {
          type: event.status,
          message: event.message,
          article: event.article,
          submittedUrl: event.url,
        },
        inputFocused: event.status === 'imported' ? false : state.inputFocused,
      };
    case 'failed':
      return {
        ...state,
        importState: {
          type: 'error',
          message: event.message,
          submittedUrl: event.url,
          errorCode: event.errorCode,
        },
      };
  }
}

function fileImportDialogReducer(
  state: FileImportDialogState,
  event: FileImportDialogEvent,
): FileImportDialogState {
  const { importState } = state;
  switch (event.type) {
    case 'batchRejected':
      return {
        ...state,
        importState: { type: 'error', message: event.message, items: event.items, progress: 0 },
        shelf: emptyImportShelf,
      };
    case 'batchStarted':
      return {
        ...state,
        importState: {
          type: 'submitting',
          message: event.message,
          items: event.items,
          progress: 0,
        },
        shelf: emptyImportShelf,
      };
    case 'batchProgressed':
      return importState.type === 'submitting'
        ? {
            ...state,
            importState: {
              ...importState,
              message: event.message,
              items: event.items,
              progress: event.progress,
            },
            shelf: queueImportShelfTrip(state.shelf, event.items),
          }
        : state;
    case 'batchFinished':
      return {
        ...state,
        importState: event.state,
        shelf: queueImportShelfTrip(state.shelf, event.state.items),
      };
    case 'shelfTripFinished':
      return importState.type === 'idle'
        ? state
        : {
            ...state,
            shelf: finishImportShelfTrip(state.shelf, event.tripId, importState.items),
          };
    case 'reset':
      return { importState: { type: 'idle' }, dragging: false, shelf: emptyImportShelf };
    case 'dragEntered':
      return state.dragging ? state : { ...state, dragging: true };
    case 'dragEnded':
      return state.dragging ? { ...state, dragging: false } : state;
  }
}

function LibraryImportProgressBar({ percent, ariaLabel }: { percent: number; ariaLabel: string }) {
  return (
    <span
      className="library-import-progress"
      role="progressbar"
      aria-label={ariaLabel}
      aria-valuemax={100}
      aria-valuemin={0}
      aria-valuenow={percent}
      style={
        {
          '--library-import-progress': `${percent}%`,
          '--library-import-walker-sprite': `url(${rabbitWalkSprite})`,
        } as React.CSSProperties
      }
    >
      <span className="library-import-progress-track">
        <span />
      </span>
      <i
        className={`library-import-progress-walker${percent >= 100 ? ' is-done' : ''}`}
        aria-hidden="true"
      />
      <em>{percent}%</em>
    </span>
  );
}

function LibraryImportSuccessCheck({ className, size }: { className: string; size: number }) {
  return (
    <svg
      aria-hidden="true"
      className={className}
      fill="none"
      focusable="false"
      height={size}
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="2"
      viewBox="0 0 24 24"
      width={size}
    >
      <path d="M20 6 9 17l-5-5" pathLength={1} />
    </svg>
  );
}

type AppT = ReturnType<typeof useTranslation>['t'];

export function articleImportErrorMessage(error: unknown, t: AppT) {
  const key = articleImportErrorKey(sourceImportErrorCode(error));
  return t(key || 'library.import.article.errorTitle');
}

export function articleImportErrorKey(code: string) {
  if (code === 'ARTICLE_IMPORT_INVALID_URL') return 'library.import.article.invalidUrl';
  if (code === 'ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL')
    return 'library.import.article.unsupportedProtocol';
  if (code === 'ARTICLE_IMPORT_REQUEST_FAILED') return 'library.import.article.requestFailed';
  if (code === 'ARTICLE_IMPORT_UNSUPPORTED_CONTENT_TYPE')
    return 'library.import.article.unsupportedContentType';
  if (code === 'ARTICLE_IMPORT_RESPONSE_TOO_LARGE')
    return 'library.import.article.responseTooLarge';
  if (code === 'ARTICLE_IMPORT_TIMEOUT') return 'library.import.article.timeout';
  if (code === 'ARTICLE_IMPORT_CHALLENGE_BLOCKED') return 'library.import.article.challengeBlocked';
  if (code === 'ARTICLE_IMPORT_RENDER_EMPTY') return 'library.import.article.renderEmpty';
  return '';
}

function isValidArticleImportUrl(value: string) {
  try {
    const url = new URL(value);
    return url.protocol === 'http:' || url.protocol === 'https:';
  } catch {
    return false;
  }
}

function validateArticleImportUrl(value: string): SourceImportErrorCode | null {
  if (!value) return 'ARTICLE_IMPORT_INVALID_URL';
  try {
    const url = new URL(value);
    return url.protocol === 'http:' || url.protocol === 'https:'
      ? null
      : 'ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL';
  } catch {
    return 'ARTICLE_IMPORT_INVALID_URL';
  }
}

export function canRecoverArticleImportInBrowser(errorCode: string, submittedUrl: string) {
  if (!submittedUrl || !isValidArticleImportUrl(submittedUrl)) return false;
  return (
    errorCode !== 'ARTICLE_IMPORT_INVALID_URL' &&
    errorCode !== 'ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL'
  );
}

function fileImportItemId(file: File, index: number) {
  return `${file.name}-${file.size}-${file.lastModified || 0}-${index}`;
}

export function fileImportBatchProgress(
  items: Pick<FileImportItem, 'progress'>[],
  importableCount: number,
) {
  // Files rejected before the batch started stay at 0, so only importable files add progress.
  return items.reduce((total, item) => total + item.progress, 0) / importableCount;
}

export async function runFileImportQueue<Entry extends { file: Pick<File, 'size'> }>(
  entries: Entry[],
  limits: { maxConcurrent: number; maxInFlightBytes: number },
  importEntry: (entry: Entry) => Promise<void>,
) {
  await new Promise<void>((resolve) => {
    let nextIndex = 0;
    let activeCount = 0;
    let activeBytes = 0;

    function startReadyEntries() {
      while (nextIndex < entries.length && activeCount < limits.maxConcurrent) {
        const entry = entries[nextIndex];
        const { size } = entry.file;
        if (activeCount > 0 && activeBytes + size > limits.maxInFlightBytes) return;
        nextIndex += 1;
        activeCount += 1;
        activeBytes += size;
        void importEntry(entry).finally(() => {
          activeCount -= 1;
          activeBytes -= size;
          if (activeCount === 0 && nextIndex === entries.length) resolve();
          else startReadyEntries();
        });
      }
    }

    startReadyEntries();
  });
}

export function fileImportErrorMessage(error: unknown, fallback: string, t: AppT) {
  const key = fileImportErrorKey(sourceImportErrorCode(error));
  return key ? t(key) : fallback;
}

export function fileImportErrorKey(code: string) {
  if (code === 'EBOOK_IMPORT_INVALID_FILE') return 'library.import.ebook.invalidFile';
  if (code === 'EBOOK_IMPORT_FILE_TOO_LARGE') return 'library.import.ebook.oversize';
  if (code === 'EBOOK_IMPORT_ENTRY_TOO_LARGE') return 'library.import.ebook.entryTooLarge';
  if (code === 'EBOOK_IMPORT_NO_READABLE_CHAPTERS')
    return 'library.import.ebook.noReadableChapters';
  if (code === 'EBOOK_IMPORT_MISSING_CONTAINER') return 'library.import.ebook.missingContainer';
  if (code === 'EBOOK_IMPORT_MISSING_OPF') return 'library.import.ebook.missingOpf';
  if (code === 'EBOOK_IMPORT_OPF_UNREADABLE') return 'library.import.ebook.opfUnreadable';
  if (code === 'EBOOK_IMPORT_DRM_PROTECTED') return 'library.import.ebook.drmProtected';
  if (code === 'EBOOK_IMPORT_UNSUPPORTED_COMPRESSION')
    return 'library.import.ebook.unsupportedCompression';
  if (code === 'EBOOK_IMPORT_TIMEOUT') return 'library.import.ebook.timeout';
  if (code === 'EBOOK_IMPORT_INVALID_HUFF' || code === 'EBOOK_IMPORT_INVALID_CDIC')
    return 'library.import.ebook.corruptedFile';
  if (code === 'PDF_IMPORT_INVALID_FILE') return 'library.import.pdf.invalidFile';
  if (code === 'PDF_IMPORT_FILE_TOO_LARGE') return 'library.import.pdf.oversize';
  return '';
}

function sourceImportErrorCode(error: unknown): SourceImportErrorCode | '' {
  if (!isDesktopIpcErrorLike(error) || !isSourceImportErrorCode(error.code)) return '';
  return error.code;
}

function articleImportMeta(article: ArticleRecord, t: AppT) {
  if (article.byline) return article.byline;
  if (article.sourceType === 'pdf') {
    const pageCount = article.pdf?.metadata.pageCount;
    return pageCount
      ? t('library.import.meta.pages', { count: pageCount })
      : article.pdf?.metadata.fileName;
  }
  return article.ebook?.metadata.fileName || article.siteName || '';
}

function articleImportRequestId(requestId: number) {
  return `article-import-${requestId}`;
}

function fileImportItemStateLabel(item: FileImportItem, t: AppT) {
  if (item.status === 'pending') return t('library.import.itemState.pending');
  if (item.status === 'importing') return `${Math.round(item.progress)}%`;
  if (item.status === 'duplicate') return t('library.import.itemState.duplicate');
  if (item.status === 'error') return t('library.import.itemState.error');
  return t('library.import.itemState.imported');
}

function playImportSuccessSound(importedCount: number, settings: ResolvedAppSettings) {
  if (importedCount <= 0) return;
  playAppSoundEffect(
    importedCount > 1 ? 'library.import_success_multiple' : 'library.import_success_single',
    settings,
  );
}

export type LibraryImportDialogs = {
  active: boolean;
  openArticleImport: () => void;
  openEbookImport: () => void;
  openPdfImport: () => void;
  openTextImport: () => void;
  dialogs: React.ReactNode;
};

export function useLibraryImportDialogs({
  settings,
  onImportArticleUrl,
  onImportEbookFile,
  onImportPdfFile,
  onCancelArticleImport,
  onCommitTextImport,
  onOpenArticle,
}: {
  settings: ResolvedAppSettings;
  onImportArticleUrl: (
    url: string,
    requestId?: string,
    options?: { interactive?: boolean },
  ) => Promise<ArticleImportResult>;
  onImportEbookFile: (
    file: File,
    onProgress?: EbookImportProgressCallback,
  ) => Promise<ArticleImportResult>;
  onImportPdfFile: (
    file: File,
    onProgress?: PdfImportProgressCallback,
  ) => Promise<ArticleImportResult>;
  onCancelArticleImport?: (requestId: string) => Promise<boolean> | boolean;
  onCommitTextImport: (input: { items: TextImportCommitItem[] }) => Promise<unknown>;
  onOpenArticle: (article: ArticleRecord) => void;
}): LibraryImportDialogs {
  const { actions, importDialog: activeDialog } = useLibrarySession();
  const {
    closeLibraryImport: closeDialog,
    openLibraryImport: openDialog,
    setLibraryImportBusy: setImportBusy,
  } = actions;
  const [textImportInitialSourceUrl, setTextImportInitialSourceUrl] = useReducer(
    (_state: string | undefined, next: string | undefined) => next,
    undefined,
  );

  function closeImportDialog() {
    setTextImportInitialSourceUrl(undefined);
    closeDialog();
  }

  function openFreshDialog(kind: 'article' | 'ebook' | 'pdf' | 'text') {
    setTextImportInitialSourceUrl(undefined);
    openDialog(kind);
  }

  function switchToTextImport(sourceUrl: string) {
    setTextImportInitialSourceUrl(sourceUrl.trim() || undefined);
    openDialog('text');
  }

  const dialogs = (
    <>
      {activeDialog === 'article' ? (
        <ArticleImportDialog
          settings={settings}
          onBusyChange={setImportBusy}
          onClose={closeImportDialog}
          onImportArticleUrl={onImportArticleUrl}
          onCancelArticleImport={onCancelArticleImport}
          onOpenArticle={onOpenArticle}
          onSwitchToTextImport={switchToTextImport}
        />
      ) : null}
      {activeDialog === 'ebook' ? (
        <EbookImportDialog
          settings={settings}
          onBusyChange={setImportBusy}
          onClose={closeImportDialog}
          onImportEbookFile={onImportEbookFile}
          onOpenArticle={onOpenArticle}
        />
      ) : null}
      {activeDialog === 'pdf' ? (
        <PdfImportDialog
          settings={settings}
          onBusyChange={setImportBusy}
          onClose={closeImportDialog}
          onImportPdfFile={onImportPdfFile}
          onOpenArticle={onOpenArticle}
        />
      ) : null}
      {activeDialog === 'text' ? (
        <Suspense fallback={null}>
          <TextImportDialog
            initialSourceUrl={textImportInitialSourceUrl}
            onBusyChange={setImportBusy}
            onClose={closeImportDialog}
            onCommit={onCommitTextImport}
          />
        </Suspense>
      ) : null}
    </>
  );

  return {
    active: activeDialog !== null,
    openArticleImport: () => openFreshDialog('article'),
    openEbookImport: () => openFreshDialog('ebook'),
    openPdfImport: () => openFreshDialog('pdf'),
    openTextImport: () => openFreshDialog('text'),
    dialogs,
  };
}

export function LibraryImportControls({
  defaultImportType,
  onAddWebArticle,
  onAddEbook,
  onAddPdf,
  onAddText,
  onCreateCollection,
  onOpenCollectionPicker,
  onSyncWeRead,
  weReadSyncDisabled = false,
  weReadSyncVisible = false,
  weReadSyncing = false,
}: {
  defaultImportType?: 'web' | 'ebook' | 'pdf';
  onAddWebArticle: () => void;
  onAddEbook: () => void;
  onAddPdf: () => void;
  onAddText: () => void;
  onCreateCollection?: () => void;
  onOpenCollectionPicker?: () => void;
  onSyncWeRead?: () => void;
  weReadSyncDisabled?: boolean;
  weReadSyncVisible?: boolean;
  weReadSyncing?: boolean;
}) {
  const { t } = useTranslation();
  const [addMenuOpen, dispatchAddMenu] = useReducer(libraryMenuReducer, false);

  function openArticleImportDialog() {
    dispatchAddMenu({ type: 'itemChosen' });
    onAddWebArticle();
  }

  function openEbookImportDialog() {
    dispatchAddMenu({ type: 'itemChosen' });
    onAddEbook();
  }

  function openPdfImportDialog() {
    dispatchAddMenu({ type: 'itemChosen' });
    onAddPdf();
  }

  function openTextImportDialog() {
    dispatchAddMenu({ type: 'itemChosen' });
    onAddText();
  }

  function syncWeRead() {
    dispatchAddMenu({ type: 'itemChosen' });
    onSyncWeRead?.();
  }

  function createCollection() {
    dispatchAddMenu({ type: 'itemChosen' });
    onCreateCollection?.();
  }

  function openCollectionPicker() {
    dispatchAddMenu({ type: 'itemChosen' });
    onOpenCollectionPicker?.();
  }

  return (
    <DropdownMenu
      open={addMenuOpen}
      onOpenChange={(open) => dispatchAddMenu({ type: 'openChanged', open })}
    >
      <div className="library-add-control">
        {defaultImportType ? (
          <Button
            aria-label={
              defaultImportType === 'ebook'
                ? t('library.import.addEbook')
                : defaultImportType === 'pdf'
                  ? t('library.import.addPdf')
                  : t('library.import.addWebArticle')
            }
            className="library-add-trigger"
            type="button"
            onClick={() => {
              if (defaultImportType === 'web') {
                openArticleImportDialog();
                return;
              }
              if (defaultImportType === 'ebook') {
                openEbookImportDialog();
                return;
              }
              openPdfImportDialog();
            }}
          >
            <HugeiconsIcon icon={Add01Icon} size={16} />
            {defaultImportType === 'web' ? (
              <span>{t('library.import.addWebArticle')}</span>
            ) : defaultImportType === 'ebook' ? (
              <span>{t('library.import.addEbook')}</span>
            ) : (
              <span>{t('library.import.addPdf')}</span>
            )}
          </Button>
        ) : (
          <>
            <DropdownMenuTrigger asChild>
              <Button
                aria-label={t('library.import.addContent')}
                className="library-add-trigger"
                type="button"
              >
                <HugeiconsIcon icon={Add01Icon} size={16} />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent className="library-add-menu-popover">
              <DropdownMenuItem asChild>
                <button type="button" onClick={openArticleImportDialog}>
                  <HugeiconsIcon icon={Globe02Icon} size={15} />
                  {t('library.import.addWebArticle')}
                </button>
              </DropdownMenuItem>
              <DropdownMenuItem asChild>
                <button type="button" onClick={openEbookImportDialog}>
                  <HugeiconsIcon icon={Book02Icon} size={15} />
                  {t('library.import.epubEbook')}
                </button>
              </DropdownMenuItem>
              <DropdownMenuItem asChild>
                <button type="button" onClick={openPdfImportDialog}>
                  <HugeiconsIcon icon={Pdf01Icon} size={15} />
                  {t('library.import.pdfDocument')}
                </button>
              </DropdownMenuItem>
              <DropdownMenuItem asChild>
                <button type="button" onClick={openTextImportDialog}>
                  <HugeiconsIcon icon={TextIcon} size={15} />
                  {t('library.import.text.menuEntry')}
                </button>
              </DropdownMenuItem>
              {onOpenCollectionPicker ? (
                <DropdownMenuItem asChild>
                  <button type="button" onClick={openCollectionPicker}>
                    <HugeiconsIcon icon={CollectionAddIcon} size={15} />
                    {t('library.collection.addExisting')}
                  </button>
                </DropdownMenuItem>
              ) : null}
              {onCreateCollection ? (
                <DropdownMenuItem asChild>
                  <button type="button" onClick={createCollection}>
                    <HugeiconsIcon icon={CollectionAddIcon} size={15} />
                    {t('library.collection.create')}
                  </button>
                </DropdownMenuItem>
              ) : null}
              {weReadSyncVisible ? (
                <DropdownMenuItem asChild>
                  <button type="button" disabled={weReadSyncDisabled} onClick={syncWeRead}>
                    <HugeiconsIcon icon={Refresh01Icon} size={15} />
                    {weReadSyncing ? t('library.syncing') : t('library.sync')}
                  </button>
                </DropdownMenuItem>
              ) : null}
            </DropdownMenuContent>
          </>
        )}
      </div>
    </DropdownMenu>
  );
}

export function ArticleImportDialog({
  settings,
  onBusyChange,
  onClose,
  onImportArticleUrl,
  onCancelArticleImport,
  onOpenArticle,
  onSwitchToTextImport,
}: {
  settings: ResolvedAppSettings;
  onBusyChange: (busy: boolean) => void;
  onClose: () => void;
  onImportArticleUrl: (
    url: string,
    requestId?: string,
    options?: { interactive?: boolean },
  ) => Promise<ArticleImportResult>;
  onCancelArticleImport?: (requestId: string) => Promise<boolean> | boolean;
  onOpenArticle: (article: ArticleRecord) => void;
  onSwitchToTextImport?: (sourceUrl: string) => void;
}) {
  const { t } = useTranslation();
  const [{ importUrl, importState, inputFocused }, dispatch] = useReducer(
    articleImportDialogReducer,
    { importUrl: '', importState: { type: 'idle', message: '' }, inputFocused: false },
  );
  const cancelDelayTimerRef = useRef<number | null>(null);
  const importCloseTimerRef = useRef<number | null>(null);
  const importRequestIdRef = useRef(0);

  useMountEffect(() => () => {
    clearImportCloseTimer();
    clearCancelDelayTimer();
    onBusyChange(false);
  });

  useInterval(
    () => dispatch({ type: 'progressTicked' }),
    importState.type === 'submitting' ? 180 : null,
  );

  async function startImport(rawUrl: string, interactive = false) {
    clearImportCloseTimer();
    clearCancelDelayTimer();
    const url = rawUrl.trim();
    const invalidErrorCode = validateArticleImportUrl(url);
    if (invalidErrorCode) {
      dispatch({
        type: 'invalidUrlSubmitted',
        message: t(articleImportErrorKey(invalidErrorCode) || 'library.import.article.invalidUrl'),
        url,
        errorCode: invalidErrorCode,
      });
      return;
    }

    const requestId = importRequestIdRef.current + 1;
    importRequestIdRef.current = requestId;
    try {
      dispatch({
        type: 'submitted',
        message: interactive
          ? t('library.import.article.interactiveCapturing')
          : t('library.import.article.parsing'),
        url,
        interactive,
      });
      onBusyChange(true);
      cancelDelayTimerRef.current = window.setTimeout(() => {
        cancelDelayTimerRef.current = null;
        if (importRequestIdRef.current !== requestId) return;
        dispatch({ type: 'cancelBecameAvailable' });
      }, ARTICLE_IMPORT_CANCEL_DELAY_MS);
      const result = interactive
        ? await onImportArticleUrl(url, articleImportRequestId(requestId), { interactive: true })
        : await onImportArticleUrl(url, articleImportRequestId(requestId));
      if (importRequestIdRef.current !== requestId) return;
      clearCancelDelayTimer();
      onBusyChange(false);
      if (result.status === 'canceled') {
        dispatch({ type: 'canceled', message: t('library.import.article.canceled') });
        return;
      }
      if (result.status === 'duplicate') {
        dispatch({
          type: 'resolved',
          status: 'duplicate',
          message: t('library.import.article.duplicate'),
          article: result.article,
          url,
        });
        return;
      }

      dispatch({
        type: 'resolved',
        status: 'imported',
        message: t('library.import.article.imported'),
        article: result.article,
        url,
      });
      playImportSuccessSound(1, settings);
      importCloseTimerRef.current = window.setTimeout(() => {
        importCloseTimerRef.current = null;
        onClose();
      }, ARTICLE_IMPORT_CLOSE_DELAY_MS);
    } catch (error) {
      if (importRequestIdRef.current !== requestId) return;
      clearCancelDelayTimer();
      onBusyChange(false);
      dispatch({
        type: 'failed',
        message: articleImportErrorMessage(error, t),
        url,
        errorCode: sourceImportErrorCode(error),
      });
    }
  }

  function submitImport(event: React.SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    void startImport(importUrl, false);
  }

  function clearCancelDelayTimer() {
    if (cancelDelayTimerRef.current === null) return;
    window.clearTimeout(cancelDelayTimerRef.current);
    cancelDelayTimerRef.current = null;
  }

  function clearImportCloseTimer() {
    if (importCloseTimerRef.current === null) return;
    window.clearTimeout(importCloseTimerRef.current);
    importCloseTimerRef.current = null;
  }

  async function cancelImport() {
    if (importState.type !== 'submitting') return;
    const requestId = importRequestIdRef.current;
    // Main refuses once the parsed article is handed to persistence; the pending result then reports the real outcome.
    if (!(await onCancelArticleImport?.(articleImportRequestId(requestId)))) return;
    if (importRequestIdRef.current !== requestId) return;
    importRequestIdRef.current += 1;
    clearCancelDelayTimer();
    clearImportCloseTimer();
    onBusyChange(false);
    dispatch({ type: 'canceled', message: t('library.import.article.canceled') });
  }

  function closeImportDialog() {
    if (importState.type === 'submitting') return;
    clearImportCloseTimer();
    clearCancelDelayTimer();
    onClose();
  }

  const importArticle =
    importState.type === 'imported' || importState.type === 'duplicate'
      ? importState.article
      : null;
  const importProgress =
    importState.type === 'submitting'
      ? importState.progress
      : importState.type === 'imported' || importState.type === 'duplicate'
        ? 100
        : 0;
  const importProgressPercent = Math.round(importProgress);
  const parsedTitle = importArticle?.title.trim() || '';
  const showParsedTitle =
    Boolean(parsedTitle) &&
    !inputFocused &&
    (importState.type === 'imported' || importState.type === 'duplicate');
  const articleInputValue = showParsedTitle ? parsedTitle : importUrl;
  const articleInputTitle = showParsedTitle
    ? parsedTitle
    : 'submittedUrl' in importState
      ? importState.submittedUrl || importUrl
      : importUrl;
  const importHeaderMessage =
    importState.type === 'error'
      ? t('library.import.article.errorTitle')
      : importState.message || t('library.import.article.idleHeader');
  const importFooterMessage =
    importState.type === 'submitting' && importState.interactive
      ? t('library.import.article.interactiveHint')
      : importState.message || t('library.import.article.idleFooter');
  const showBrowserRecovery =
    importState.type === 'error' &&
    canRecoverArticleImportInBrowser(importState.errorCode, importState.submittedUrl);

  return (
    <Dialog open onOpenChange={(nextOpen) => !nextOpen && closeImportDialog()}>
      <DialogPortal>
        <DialogOverlay className="library-import-modal">
          <button
            className="library-import-modal-scrim"
            type="button"
            aria-label={t('library.import.article.close')}
            onClick={closeImportDialog}
          />
          <DialogContent
            aria-labelledby="library-article-import-title"
            render={(props) => (
              <form
                {...props}
                className={`library-import-dialog library-article-import-dialog is-${importState.type}`}
                onSubmit={submitImport}
              />
            )}
          >
            <header>
              <div>
                <strong id="library-article-import-title">
                  {t('library.import.article.title')}
                </strong>
                <span>{importHeaderMessage}</span>
              </div>
              <button
                type="button"
                aria-label={t('library.import.article.close')}
                onClick={closeImportDialog}
              >
                <HugeiconsIcon icon={Cancel01Icon} size={17} />
              </button>
            </header>
            <div
              className={[
                'library-article-import-box',
                importState.type === 'submitting' ? 'is-submitting' : '',
                importState.type === 'imported' ? 'is-imported' : '',
                importState.type === 'duplicate' ? 'is-duplicate' : '',
                importState.type === 'error' ? 'is-error' : '',
                showParsedTitle ? 'has-parsed-title' : '',
              ]
                .filter(Boolean)
                .join(' ')}
            >
              <label className="library-article-import-url">
                <span>{t('library.import.article.urlLabel')}</span>
                <span className="library-article-import-input">
                  {showParsedTitle && importState.type === 'imported' ? (
                    <span className="library-article-import-result-check" aria-hidden="true">
                      <LibraryImportSuccessCheck
                        className="library-article-import-result-icon"
                        size={16}
                      />
                    </span>
                  ) : (
                    <HugeiconsIcon icon={Globe02Icon} size={16} />
                  )}
                  <input
                    aria-label={t('library.import.article.urlLabel')}
                    disabled={importState.type === 'submitting' || importState.type === 'imported'}
                    inputMode="url"
                    placeholder={t('library.import.article.placeholder')}
                    title={articleInputTitle}
                    type="text"
                    value={articleInputValue}
                    onBlur={() => dispatch({ type: 'inputBlurred' })}
                    onChange={(event) => {
                      if (importState.type !== 'submitting') {
                        clearImportCloseTimer();
                        clearCancelDelayTimer();
                      }
                      dispatch({ type: 'urlEdited', url: event.target.value });
                    }}
                    onFocus={() => dispatch({ type: 'inputFocused' })}
                  />
                </span>
              </label>
              <span className="library-article-import-actions">
                <Button
                  className="library-article-import-submit"
                  busy={importState.type === 'submitting'}
                  busyLabel={t('library.import.article.parsingButton')}
                  disabled={importState.type === 'submitting'}
                  type="submit"
                >
                  <HugeiconsIcon icon={Globe02Icon} size={16} />
                  {t('library.import.article.parse')}
                </Button>
                {importState.type === 'submitting' && importState.cancelAvailable ? (
                  <Button
                    className="library-article-import-cancel"
                    type="button"
                    variant="secondary"
                    onClick={cancelImport}
                  >
                    <HugeiconsIcon icon={Cancel01Icon} size={16} />
                    {t('library.import.article.cancel')}
                  </Button>
                ) : null}
              </span>
              {importState.type === 'idle' ? null : (
                <LibraryImportProgressBar
                  percent={importProgressPercent}
                  ariaLabel={t('library.import.article.progress')}
                />
              )}
              {importState.type === 'duplicate' ? (
                <span className="library-article-duplicate-callout" role="status">
                  <HugeiconsIcon icon={AlertCircleIcon} size={16} />
                  <span>
                    <strong>{t('library.import.article.duplicateTitle')}</strong>
                    <em>{t('library.import.article.duplicateDescription')}</em>
                  </span>
                </span>
              ) : null}
              {importState.type === 'error' ? (
                <div className="library-article-import-recovery" role="group">
                  {importState.submittedUrl ? (
                    <Button
                      size="sm"
                      type="button"
                      variant="secondary"
                      onClick={() => {
                        void startImport(importState.submittedUrl, false);
                      }}
                    >
                      <HugeiconsIcon icon={Refresh01Icon} size={14} />
                      {t('library.import.article.retry')}
                    </Button>
                  ) : null}
                  {showBrowserRecovery ? (
                    <Button
                      size="sm"
                      type="button"
                      variant="secondary"
                      onClick={() => {
                        void startImport(importState.submittedUrl, true);
                      }}
                    >
                      <HugeiconsIcon icon={Globe02Icon} size={14} />
                      {t('library.import.article.openInBrowser')}
                    </Button>
                  ) : null}
                  {onSwitchToTextImport ? (
                    <Button
                      size="sm"
                      type="button"
                      variant="secondary"
                      onClick={() => {
                        clearImportCloseTimer();
                        clearCancelDelayTimer();
                        onSwitchToTextImport(importState.submittedUrl || importUrl.trim());
                      }}
                    >
                      <HugeiconsIcon icon={TextIcon} size={14} />
                      {t('library.import.article.pasteText')}
                    </Button>
                  ) : null}
                </div>
              ) : null}
            </div>
            <footer>
              <span>{importFooterMessage}</span>
              {importArticle && importState.type === 'duplicate' ? (
                <button
                  type="button"
                  onClick={() => {
                    clearImportCloseTimer();
                    onClose();
                    onOpenArticle(importArticle);
                  }}
                >
                  <HugeiconsIcon icon={LinkSquare01Icon} size={14} />
                  {t('library.import.article.openDuplicate')}
                </button>
              ) : null}
            </footer>
          </DialogContent>
        </DialogOverlay>
      </DialogPortal>
    </Dialog>
  );
}

function EbookImportDialog({
  settings,
  onBusyChange,
  onClose,
  onImportEbookFile,
  onOpenArticle,
}: {
  settings: ResolvedAppSettings;
  onBusyChange: (busy: boolean) => void;
  onClose: () => void;
  onImportEbookFile: (
    file: File,
    onProgress?: EbookImportProgressCallback,
  ) => Promise<ArticleImportResult>;
  onOpenArticle: (article: ArticleRecord) => void;
}) {
  const { t } = useTranslation();
  return (
    <FileImportDialog
      config={{
        kind: 'ebook',
        titleId: 'library-ebook-import-title',
        title: t('library.import.ebook.title'),
        closeLabel: t('library.import.ebook.close'),
        idleMessage: t('library.import.ebook.idle', { count: MAX_BATCH_IMPORT_FILES }),
        batchIdleMessage: t('library.import.ebook.idle', { count: MAX_BATCH_IMPORT_FILES }),
        accept:
          '.epub,.azw3,.mobi,application/epub+zip,application/vnd.amazon.ebook,application/x-mobipocket-ebook',
        inputId: 'library-ebook-file',
        isValidFileName: (name) => /\.(?:epub|azw3|mobi)$/i.test(name),
        maxBytes: MAX_EBOOK_IMPORT_BYTES,
        maxFileCount: MAX_BATCH_IMPORT_FILES,
        maxConcurrentImports: EBOOK_IMPORT_MAX_CONCURRENT,
        invalidFileMessage: t('library.import.ebook.invalidFile'),
        oversizeMessage: t('library.import.ebook.oversize'),
        tooManyFilesMessage: t('library.import.ebook.tooManyFiles', {
          count: MAX_BATCH_IMPORT_FILES,
        }),
        duplicateMessage: t('library.import.ebook.duplicate'),
        errorFallbackMessage: t('library.import.ebook.errorFallback'),
        idleDropTitle: t('library.import.ebook.idleDropTitle'),
        draggingDropTitle: t('library.import.ebook.draggingDropTitle'),
        importedDropTitle: t('library.import.ebook.importedDropTitle'),
        dropHint: t('library.import.ebook.dropHint'),
        footerHint: t('library.import.ebook.footerHint'),
        progressLabel: t('library.import.ebook.progress'),
        openDuplicateLabel: t('library.import.ebook.openDuplicate'),
        onImportFile: onImportEbookFile,
      }}
      settings={settings}
      onBusyChange={onBusyChange}
      onClose={onClose}
      onOpenArticle={onOpenArticle}
    />
  );
}

function PdfImportDialog({
  settings,
  onBusyChange,
  onClose,
  onImportPdfFile,
  onOpenArticle,
}: {
  settings: ResolvedAppSettings;
  onBusyChange: (busy: boolean) => void;
  onClose: () => void;
  onImportPdfFile: (
    file: File,
    onProgress?: PdfImportProgressCallback,
  ) => Promise<ArticleImportResult>;
  onOpenArticle: (article: ArticleRecord) => void;
}) {
  const { t } = useTranslation();
  return (
    <FileImportDialog
      config={{
        kind: 'pdf',
        titleId: 'library-pdf-import-title',
        title: t('library.import.pdf.title'),
        closeLabel: t('library.import.pdf.close'),
        idleMessage: t('library.import.pdf.idle', { count: MAX_BATCH_IMPORT_FILES }),
        batchIdleMessage: t('library.import.pdf.idle', { count: MAX_BATCH_IMPORT_FILES }),
        accept: '.pdf,application/pdf',
        inputId: 'library-pdf-file',
        isValidFileName: (name) => name.toLowerCase().endsWith('.pdf'),
        maxBytes: MAX_PDF_IMPORT_BYTES,
        maxFileCount: MAX_BATCH_IMPORT_FILES,
        maxConcurrentImports: PDF_IMPORT_MAX_CONCURRENT,
        invalidFileMessage: t('library.import.pdf.invalidFile'),
        oversizeMessage: t('library.import.pdf.oversize'),
        tooManyFilesMessage: t('library.import.pdf.tooManyFiles', {
          count: MAX_BATCH_IMPORT_FILES,
        }),
        duplicateMessage: t('library.import.pdf.duplicate'),
        errorFallbackMessage: t('library.import.pdf.errorFallback'),
        idleDropTitle: t('library.import.pdf.idleDropTitle'),
        draggingDropTitle: t('library.import.pdf.draggingDropTitle'),
        importedDropTitle: t('library.import.pdf.importedDropTitle'),
        dropHint: t('library.import.pdf.dropHint'),
        footerHint: t('library.import.pdf.footerHint'),
        progressLabel: t('library.import.pdf.progress'),
        openDuplicateLabel: t('library.import.pdf.openDuplicate'),
        onImportFile: onImportPdfFile,
      }}
      settings={settings}
      onBusyChange={onBusyChange}
      onClose={onClose}
      onOpenArticle={onOpenArticle}
    />
  );
}

function FileImportDialog({
  config,
  settings,
  onBusyChange,
  onClose,
  onOpenArticle,
}: {
  config: FileImportDialogConfig;
  settings: ResolvedAppSettings;
  onBusyChange: (busy: boolean) => void;
  onClose: () => void;
  onOpenArticle: (article: ArticleRecord) => void;
}) {
  const { t } = useTranslation();
  const [{ importState, dragging, shelf }, dispatch] = useReducer(fileImportDialogReducer, {
    importState: { type: 'idle' },
    dragging: false,
    shelf: emptyImportShelf,
  });
  const inputRef = useRef<HTMLInputElement | null>(null);

  useMountEffect(() => () => onBusyChange(false));

  async function importFiles(fileList: FileList | File[] | undefined) {
    const files = Array.from(fileList || []);
    if (files.length === 0) return;

    if (files.length > config.maxFileCount) {
      dispatch({ type: 'batchRejected', message: config.tooManyFilesMessage, items: [] });
      resetInput();
      return;
    }

    const initialItems = files.map((file, index): FileImportItem => {
      if (!config.isValidFileName(file.name)) {
        return {
          id: fileImportItemId(file, index),
          fileName: file.name,
          fileSize: file.size,
          progress: 0,
          status: 'error',
          message: config.invalidFileMessage,
        };
      }
      if (file.size > config.maxBytes) {
        return {
          id: fileImportItemId(file, index),
          fileName: file.name,
          fileSize: file.size,
          progress: 0,
          status: 'error',
          message: config.oversizeMessage,
        };
      }
      return {
        id: fileImportItemId(file, index),
        fileName: file.name,
        fileSize: file.size,
        progress: 0,
        status: 'pending',
      };
    });

    const validEntries = initialItems
      .map((item, index) => ({ item, file: files[index] }))
      .filter((entry) => entry.item.status === 'pending');

    if (validEntries.length === 0) {
      dispatch({
        type: 'batchRejected',
        message: t('library.import.noFiles'),
        items: initialItems,
      });
      resetInput();
      return;
    }

    dispatch({
      type: 'batchStarted',
      message: t('library.import.importing', { current: 1, total: validEntries.length }),
      items: initialItems,
    });
    onBusyChange(true);

    let currentItems = initialItems;
    let completedCount = 0;
    function patchImportItem(itemId: string, patch: Partial<FileImportItem>) {
      currentItems = currentItems.map((item) =>
        item.id === itemId ? { ...item, ...patch } : item,
      );
      dispatch({
        type: 'batchProgressed',
        message: t('library.import.importing', {
          current: Math.min(completedCount + 1, validEntries.length),
          total: validEntries.length,
        }),
        items: currentItems,
        progress: fileImportBatchProgress(currentItems, validEntries.length),
      });
    }

    async function importedItemPatch(entry: (typeof validEntries)[number]) {
      try {
        const result = await config.onImportFile(entry.file, (nextProgress) => {
          patchImportItem(entry.item.id, { progress: clampNumber(nextProgress, 0, 100, 4) });
        });
        if (result.status === 'canceled') {
          return { message: t('library.import.canceled'), status: 'error' } as const;
        }
        return {
          article: result.article,
          message:
            result.status === 'duplicate'
              ? config.duplicateMessage
              : articleImportMeta(result.article, t),
          status: result.status,
        };
      } catch (error) {
        return {
          message: fileImportErrorMessage(error, config.errorFallbackMessage, t),
          status: 'error',
        } as const;
      }
    }

    await runFileImportQueue(
      validEntries,
      {
        maxConcurrent: config.maxConcurrentImports,
        maxInFlightBytes: FILE_IMPORT_MAX_IN_FLIGHT_BYTES,
      },
      async (entry) => {
        patchImportItem(entry.item.id, { status: 'importing', progress: 4, message: undefined });
        const patch = await importedItemPatch(entry);
        completedCount += 1;
        patchImportItem(entry.item.id, { ...patch, progress: 100 });
      },
    );

    resetInput();
    onBusyChange(false);
    finishImportBatch(currentItems);
  }

  function closeImportDialog() {
    if (importState.type === 'submitting') return;
    dispatch({ type: 'dragEnded' });
    onClose();
  }

  function resetInput() {
    if (inputRef.current) inputRef.current.value = '';
  }

  function resetImport() {
    dispatch({ type: 'reset' });
    resetInput();
  }

  function finishImportBatch(items: FileImportItem[]) {
    const importedCount = items.filter((item) => item.status === 'imported').length;
    const duplicateCount = items.filter((item) => item.status === 'duplicate').length;
    const successCount = importedCount + duplicateCount;
    const failedCount = items.filter((item) => item.status === 'error').length;

    if (successCount === 0) {
      dispatch({
        type: 'batchFinished',
        state: { type: 'error', message: t('library.import.failed'), items, progress: 100 },
      });
      return;
    }

    if (importedCount === 0) {
      dispatch({
        type: 'batchFinished',
        state: {
          type: failedCount > 0 ? 'error' : 'duplicate',
          message:
            failedCount > 0
              ? t('library.import.duplicateAndFailed', {
                  duplicates: duplicateCount,
                  failed: failedCount,
                })
              : duplicateCount === 1
                ? config.duplicateMessage
                : t('library.import.duplicateFiles', { count: duplicateCount }),
          items,
          progress: 100,
        },
      });
      return;
    }

    dispatch({
      type: 'batchFinished',
      state: {
        type: failedCount > 0 ? 'error' : 'imported',
        message:
          failedCount > 0
            ? t('library.import.importedAndFailed', {
                failed: failedCount,
                imported: successCount,
              })
            : t('library.import.importedFiles', { count: successCount }),
        items,
        progress: 100,
      },
    });
    playImportSuccessSound(importedCount, settings);
  }

  function openImportedArticle(article: ArticleRecord) {
    onClose();
    onOpenArticle(article);
  }

  const importItems = importState.type === 'idle' ? [] : importState.items;
  const importMessage = importState.type === 'idle' ? '' : importState.message;
  const batchProgress = importState.type === 'idle' ? 0 : importState.progress;
  const finished = importState.type !== 'idle' && importState.type !== 'submitting';
  const settled = finished && isImportShelfSettled(shelf, importItems);
  const succeeded =
    settled &&
    importItems.some((item) => item.status === 'imported' || item.status === 'duplicate');
  const listedItems = importItems.filter((item) => item.status !== 'imported');

  return (
    <Dialog open onOpenChange={(nextOpen) => !nextOpen && closeImportDialog()}>
      <DialogPortal>
        <DialogOverlay className="library-import-modal">
          <button
            className="library-import-modal-scrim"
            type="button"
            aria-label={config.closeLabel}
            onClick={closeImportDialog}
          />
          <DialogContent
            aria-labelledby={config.titleId}
            render={(props) => (
              <section {...props} className={`library-import-dialog is-${importState.type}`} />
            )}
          >
            <header>
              <div>
                <strong id={config.titleId}>
                  {succeeded ? config.importedDropTitle : config.title}
                </strong>
                <span>{importMessage || config.batchIdleMessage}</span>
                {importState.type === 'idle' ? (
                  <span>{t('library.import.localOnlyNotice')}</span>
                ) : null}
              </div>
              <button type="button" aria-label={config.closeLabel} onClick={closeImportDialog}>
                <HugeiconsIcon icon={Cancel01Icon} size={17} />
              </button>
            </header>
            {importItems.length > 0 ? (
              <LibraryImportShelf
                ariaLabel={config.progressLabel}
                items={importItems}
                openLabel={(title) => t('library.import.openBook', { title })}
                progress={clampNumber(batchProgress, 0, 100, 0)}
                settled={settled}
                shelf={shelf}
                onOpenArticle={openImportedArticle}
                onTripFinished={(tripId) => dispatch({ type: 'shelfTripFinished', tripId })}
              />
            ) : (
              <label
                className={[
                  'library-ebook-dropzone',
                  'library-import-crate-zone',
                  dragging ? 'is-dragging' : '',
                  importState.type === 'error' ? 'is-error' : '',
                ]
                  .filter(Boolean)
                  .join(' ')}
                htmlFor={config.inputId}
                onDragLeave={(event) => {
                  event.preventDefault();
                  dispatch({ type: 'dragEnded' });
                }}
                onDragOver={(event) => {
                  event.preventDefault();
                  dispatch({ type: 'dragEntered' });
                }}
                onDrop={(event) => {
                  event.preventDefault();
                  dispatch({ type: 'dragEnded' });
                  void importFiles(event.dataTransfer.files);
                }}
              >
                <input
                  accept={config.accept}
                  id={config.inputId}
                  multiple
                  ref={inputRef}
                  type="file"
                  onChange={(event) => void importFiles(event.target.files || undefined)}
                />
                <LibraryImportCrate
                  dragging={dragging}
                  fileLabel={config.kind === 'pdf' ? 'PDF' : 'EPUB'}
                />
                <span className="library-ebook-dropzone-copy">
                  <strong>{dragging ? config.draggingDropTitle : config.idleDropTitle}</strong>
                  <em>{config.dropHint}</em>
                </span>
              </label>
            )}
            {listedItems.length > 0 ? (
              <div className="library-file-import-results" role="status">
                {listedItems.map((item) => {
                  const duplicateArticle = item.status === 'duplicate' ? item.article : undefined;
                  return (
                    <article
                      className={`library-file-import-result is-${item.status}`}
                      key={item.id}
                    >
                      <span className="library-file-import-result-copy">
                        <MiddleEllipsisText
                          as="strong"
                          mode="filename"
                          value={item.article?.title || item.fileName}
                        />
                        {item.message ? (
                          <ReaderTooltip align="start" content={item.message} onlyWhenTruncated>
                            <em>{item.message}</em>
                          </ReaderTooltip>
                        ) : null}
                      </span>
                      {settled && duplicateArticle ? (
                        <Button
                          size="sm"
                          type="button"
                          variant="ghost"
                          onClick={() => openImportedArticle(duplicateArticle)}
                        >
                          {config.openDuplicateLabel}
                        </Button>
                      ) : (
                        <span className="library-file-import-result-state">
                          {fileImportItemStateLabel(item, t)}
                        </span>
                      )}
                    </article>
                  );
                })}
              </div>
            ) : null}
            <footer>
              <span>{finished ? '' : config.footerHint}</span>
              {succeeded ? (
                <span className="library-import-dialog-actions">
                  <Button size="sm" type="button" variant="secondary" onClick={resetImport}>
                    {t('library.import.addMore')}
                  </Button>
                  <Button size="sm" type="button" onClick={closeImportDialog}>
                    {t('library.import.done')}
                  </Button>
                </span>
              ) : settled ? (
                <button type="button" onClick={resetImport}>
                  {config.kind === 'pdf'
                    ? t('library.import.pdf.reselect')
                    : t('library.import.ebook.reselect')}
                </button>
              ) : null}
            </footer>
          </DialogContent>
        </DialogOverlay>
      </DialogPortal>
    </Dialog>
  );
}
