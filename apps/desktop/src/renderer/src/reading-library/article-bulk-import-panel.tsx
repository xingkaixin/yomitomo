import { HugeiconsIcon } from '@hugeicons/react';
import {
  AlertCircleIcon,
  Cancel01Icon,
  FileImportIcon,
  Globe02Icon,
  Refresh01Icon,
  Tick01Icon,
} from '@hugeicons/core-free-icons';
import React, { useMemo, useReducer, useRef } from 'react';
import { useMountEffect } from '@yomitomo/reader-ui/use-mount-effect';
import type { ResolvedAppSettings } from '@yomitomo/shared';
import { useTranslation } from 'react-i18next';
import { Button } from '../components/ui/button';
import { MiddleEllipsisText } from '../components/ui/middle-ellipsis';
import { getDesktopApi } from '../shell/app-desktop-api';
import { playAppSoundEffect } from '../sound/app-sound-effects';
import {
  MAX_BULK_URL_IMPORT_BATCH_BYTES,
  MAX_BULK_URL_IMPORT_COUNT,
  MAX_BULK_URL_IMPORT_FILE_BYTES,
  MAX_BULK_URL_IMPORT_FILES,
  type ArticleBatchImportItemStatus,
  type ArticleBatchImportProgressEvent,
} from '../../../ipc-contract';
import { withinImportBudget } from '../../../ipc/article-import-boundary';
import {
  parseReadingListContent,
  type ParsedReadingListEntry,
  type ParsedReadingListInvalidLine,
} from '../../../ipc/reading-list-parser';

export const BULK_URL_IMPORT_ACCEPT = '.csv,.opml,.xml,.html,.htm';

type UploadedReadingList = {
  fileName: string;
  entries: ParsedReadingListEntry[];
  duplicateCount: number;
  invalidCount: number;
};

type BulkPanelState = {
  pastedText: string;
  uploadedLists: UploadedReadingList[];
  fileError: string;
  submitError: string;
  dragging: boolean;
  batch: ArticleBatchImportProgressEvent | null;
};

type BulkPanelAction =
  | { type: 'pastedTextChanged'; value: string }
  | { type: 'filesAdded'; lists: UploadedReadingList[] }
  | { type: 'fileRemoved'; index: number }
  | { type: 'fileErrorSet'; message: string }
  | { type: 'submitErrorSet'; message: string }
  | { type: 'draggingSet'; dragging: boolean }
  | { type: 'batchUpdated'; batch: ArticleBatchImportProgressEvent }
  | { type: 'reset' };

function bulkPanelReducer(state: BulkPanelState, action: BulkPanelAction): BulkPanelState {
  switch (action.type) {
    case 'pastedTextChanged':
      return { ...state, pastedText: action.value, submitError: '' };
    case 'filesAdded':
      return {
        ...state,
        uploadedLists: [...state.uploadedLists, ...action.lists],
        fileError: '',
        submitError: '',
      };
    case 'fileRemoved':
      return {
        ...state,
        uploadedLists: state.uploadedLists.filter((_, idx) => idx !== action.index),
      };
    case 'fileErrorSet':
      return { ...state, fileError: action.message, submitError: '' };
    case 'submitErrorSet':
      return { ...state, submitError: action.message };
    case 'draggingSet':
      return { ...state, dragging: action.dragging };
    case 'batchUpdated':
      return { ...state, batch: action.batch, submitError: '' };
    case 'reset':
      return {
        pastedText: '',
        uploadedLists: [],
        fileError: '',
        submitError: '',
        dragging: false,
        batch: null,
      };
  }
}

export function ArticleBulkImportPanel({
  settings,
  initialText = '',
  onBusyChange,
  onClose,
}: {
  settings: ResolvedAppSettings;
  initialText?: string;
  onBusyChange: (busy: boolean) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [state, dispatch] = useReducer(bulkPanelReducer, {
    pastedText: initialText,
    uploadedLists: [],
    fileError: '',
    submitError: '',
    dragging: false,
    batch: null,
  });
  const { pastedText, uploadedLists, fileError, submitError, dragging, batch } = state;
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const activeBatchIdRef = useRef<string | null>(null);
  const playedSuccessForBatchRef = useRef<string | null>(null);
  const settingsRef = useRef(settings);
  settingsRef.current = settings;
  const onBusyChangeRef = useRef(onBusyChange);
  onBusyChangeRef.current = onBusyChange;

  const combinedPreview = useMemo(() => {
    const pastedParsed = pastedText.trim()
      ? parseReadingListContent(pastedText, {
          format: 'lines',
          maxUrls: Number.MAX_SAFE_INTEGER,
        })
      : null;

    const seen = new Set<string>();
    const entries: ParsedReadingListEntry[] = [];
    let duplicateCount = pastedParsed?.duplicateCount ?? 0;

    for (const list of uploadedLists) {
      duplicateCount += list.duplicateCount;
      for (const entry of list.entries) {
        if (seen.has(entry.url)) {
          duplicateCount += 1;
          continue;
        }
        seen.add(entry.url);
        entries.push(entry);
      }
    }

    if (pastedParsed) {
      for (const entry of pastedParsed.entries) {
        if (seen.has(entry.url)) {
          duplicateCount += 1;
          continue;
        }
        seen.add(entry.url);
        entries.push(entry);
      }
    }

    const totalValidBeforeLimit = entries.length;
    const truncated = totalValidBeforeLimit > MAX_BULK_URL_IMPORT_COUNT;
    const boundedEntries = truncated ? entries.slice(0, MAX_BULK_URL_IMPORT_COUNT) : entries;
    const invalidLines: ParsedReadingListInvalidLine[] = pastedParsed?.invalidLines ?? [];

    return {
      entries: boundedEntries,
      duplicateCount,
      invalidLines,
      truncated,
      totalValidBeforeLimit,
    };
  }, [pastedText, uploadedLists]);

  useMountEffect(() => {
    const unsubscribe = getDesktopApi().article.onBatchImportProgress?.((event) => {
      if (event.batchId !== activeBatchIdRef.current) return;
      dispatch({ type: 'batchUpdated', batch: event });
      onBusyChangeRef.current(event.status === 'running');
      if (
        event.status === 'completed' &&
        event.imported > 0 &&
        playedSuccessForBatchRef.current !== event.batchId
      ) {
        playedSuccessForBatchRef.current = event.batchId;
        playAppSoundEffect(
          event.imported > 1 ? 'library.import_success_multiple' : 'library.import_success_single',
          settingsRef.current,
        );
      }
    });
    return () => {
      unsubscribe?.();
      onBusyChangeRef.current(false);
    };
  });

  async function handleFiles(fileList: FileList | null | undefined) {
    if (!fileList || fileList.length === 0) return;
    dispatch({ type: 'fileErrorSet', message: '' });

    const files = Array.from(fileList);
    if (files.length > MAX_BULK_URL_IMPORT_FILES) {
      dispatch({
        type: 'fileErrorSet',
        message: t('library.import.bulk.tooManyFiles', { count: MAX_BULK_URL_IMPORT_FILES }),
      });
      return;
    }

    const oversized = files.find((file) => file.size > MAX_BULK_URL_IMPORT_FILE_BYTES);
    if (oversized) {
      dispatch({
        type: 'fileErrorSet',
        message: t('library.import.bulk.fileTooLarge', {
          fileName: oversized.name,
          megabytes: Math.round(MAX_BULK_URL_IMPORT_FILE_BYTES / (1024 * 1024)),
        }),
      });
      return;
    }

    if (
      !withinImportBudget(
        files.map((file) => file.size),
        MAX_BULK_URL_IMPORT_BATCH_BYTES,
      )
    ) {
      dispatch({
        type: 'fileErrorSet',
        message: t('library.import.bulk.batchTooLarge', {
          megabytes: Math.round(MAX_BULK_URL_IMPORT_BATCH_BYTES / (1024 * 1024)),
        }),
      });
      return;
    }

    const parsedFiles: UploadedReadingList[] = [];
    for (const file of files) {
      try {
        const text = await file.text();
        const parsed = parseReadingListContent(text, {
          fileName: file.name,
          maxUrls: Number.MAX_SAFE_INTEGER,
        });
        parsedFiles.push({
          fileName: file.name,
          entries: parsed.entries,
          duplicateCount: parsed.duplicateCount,
          invalidCount: parsed.invalidLines.length,
        });
      } catch {
        dispatch({
          type: 'fileErrorSet',
          message: t('library.import.bulk.readFailed', { fileName: file.name }),
        });
        return;
      }
    }

    dispatch({ type: 'filesAdded', lists: parsedFiles });
    if (fileInputRef.current) fileInputRef.current.value = '';
  }

  async function startBatchImport() {
    if (combinedPreview.entries.length === 0 || batch?.status === 'running') return;
    dispatch({ type: 'submitErrorSet', message: '' });
    try {
      const initial = await getDesktopApi().article.startBatchUrlImport({
        items: combinedPreview.entries,
      });
      activeBatchIdRef.current = initial.batchId;
      playedSuccessForBatchRef.current = null;
      dispatch({ type: 'batchUpdated', batch: initial });
      onBusyChange(initial.status === 'running');
    } catch {
      dispatch({ type: 'submitErrorSet', message: t('library.import.bulk.startFailed') });
    }
  }

  async function cancelBatchImport() {
    if (!batch || batch.status !== 'running') return;
    await getDesktopApi().article.cancelBatchUrlImport(batch.batchId);
  }

  async function retryFailedItems() {
    if (!batch || batch.status === 'running' || batch.failed === 0) return;
    dispatch({ type: 'submitErrorSet', message: '' });
    try {
      const next = await getDesktopApi().article.retryBatchUrlImport(batch.batchId);
      if (next) {
        activeBatchIdRef.current = next.batchId;
        playedSuccessForBatchRef.current = null;
        dispatch({ type: 'batchUpdated', batch: next });
        onBusyChange(next.status === 'running');
      }
    } catch {
      dispatch({ type: 'submitErrorSet', message: t('library.import.bulk.startFailed') });
    }
  }

  function resetBulkImport() {
    activeBatchIdRef.current = null;
    playedSuccessForBatchRef.current = null;
    onBusyChange(false);
    dispatch({ type: 'reset' });
  }

  if (batch) {
    const percent = batch.total > 0 ? Math.round((batch.completed / batch.total) * 100) : 0;
    return (
      <div className="library-bulk-import-panel">
        <div className="library-bulk-progress-header">
          <strong>
            {batch.status === 'running'
              ? t('library.import.bulk.runningSummary', {
                  completed: batch.completed,
                  total: batch.total,
                })
              : batch.status === 'canceled'
                ? t('library.import.bulk.canceledSummary', {
                    imported: batch.imported,
                    canceled: batch.canceled,
                  })
                : t('library.import.bulk.completedSummary', {
                    imported: batch.imported,
                    duplicate: batch.duplicate,
                    failed: batch.failed,
                  })}
          </strong>
          <span className="library-bulk-progress-counts">
            {t('library.import.bulk.counts', {
              imported: batch.imported,
              duplicate: batch.duplicate,
              failed: batch.failed,
            })}
          </span>
        </div>

        <div
          aria-label={t('library.import.bulk.progressLabel')}
          aria-valuemax={100}
          aria-valuemin={0}
          aria-valuenow={percent}
          className="library-bulk-progress-track"
          role="progressbar"
        >
          <span className="library-bulk-progress-fill" style={{ width: `${percent}%` }} />
        </div>

        <div className="library-bulk-item-list" role="status">
          {batch.items.map((item) => (
            <div className={`library-bulk-item-row is-${item.status}`} key={item.id}>
              <span className="library-bulk-item-copy">
                <MiddleEllipsisText
                  as="strong"
                  mode="filename"
                  value={item.articleTitle || item.title || item.url}
                />
                <em>{item.url}</em>
              </span>
              <span className={`library-bulk-item-badge is-${item.status}`}>
                {item.status === 'imported' ? <HugeiconsIcon icon={Tick01Icon} size={12} /> : null}
                {batchItemStatusLabel(item.status, t)}
              </span>
            </div>
          ))}
        </div>

        {submitError ? (
          <p className="library-bulk-inline-error" role="alert">
            <HugeiconsIcon icon={AlertCircleIcon} size={14} />
            <span>{submitError}</span>
          </p>
        ) : null}

        <div className="library-bulk-actions">
          {batch.status === 'running' ? (
            <Button
              size="sm"
              type="button"
              variant="secondary"
              onClick={() => void cancelBatchImport()}
            >
              <HugeiconsIcon icon={Cancel01Icon} size={15} />
              {t('library.import.bulk.cancel')}
            </Button>
          ) : (
            <>
              {batch.failed > 0 ? (
                <Button
                  size="sm"
                  type="button"
                  variant="secondary"
                  onClick={() => void retryFailedItems()}
                >
                  <HugeiconsIcon icon={Refresh01Icon} size={15} />
                  {t('library.import.bulk.retryFailed', { count: batch.failed })}
                </Button>
              ) : null}
              <Button size="sm" type="button" variant="secondary" onClick={resetBulkImport}>
                {t('library.import.addMore')}
              </Button>
              <Button size="sm" type="button" onClick={onClose}>
                {t('library.import.done')}
              </Button>
            </>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="library-bulk-import-panel">
      <label
        className={dragging ? 'library-bulk-dropzone is-dragging' : 'library-bulk-dropzone'}
        htmlFor="library-bulk-url-file-input"
        onDragLeave={(event) => {
          event.preventDefault();
          dispatch({ type: 'draggingSet', dragging: false });
        }}
        onDragOver={(event) => {
          event.preventDefault();
          dispatch({ type: 'draggingSet', dragging: true });
        }}
        onDrop={(event) => {
          event.preventDefault();
          dispatch({ type: 'draggingSet', dragging: false });
          void handleFiles(event.dataTransfer.files);
        }}
      >
        <input
          accept={BULK_URL_IMPORT_ACCEPT}
          id="library-bulk-url-file-input"
          multiple
          ref={fileInputRef}
          type="file"
          onChange={(event) => void handleFiles(event.target.files)}
        />
        <HugeiconsIcon icon={FileImportIcon} size={18} />
        <span className="library-bulk-dropzone-copy">
          <strong>{t('library.import.bulk.dropTitle')}</strong>
          <em>{t('library.import.bulk.dropHint')}</em>
        </span>
      </label>

      {uploadedLists.length > 0 ? (
        <div className="library-bulk-files-row">
          {uploadedLists.map((list, idx) => (
            <span className="library-bulk-file-chip" key={`${list.fileName}-${idx}`}>
              <span>
                {list.fileName} ({list.entries.length})
              </span>
              <button
                aria-label={t('library.import.bulk.removeFile', { fileName: list.fileName })}
                type="button"
                onClick={() => dispatch({ type: 'fileRemoved', index: idx })}
              >
                <HugeiconsIcon icon={Cancel01Icon} size={12} />
              </button>
            </span>
          ))}
        </div>
      ) : null}

      <label className="library-bulk-textarea-field">
        <span>{t('library.import.bulk.pasteLabel')}</span>
        <textarea
          aria-label={t('library.import.bulk.pasteLabel')}
          placeholder={t('library.import.bulk.pastePlaceholder')}
          rows={4}
          value={pastedText}
          onChange={(event) => dispatch({ type: 'pastedTextChanged', value: event.target.value })}
        />
      </label>

      {fileError ? (
        <p className="library-bulk-inline-error" role="alert">
          <HugeiconsIcon icon={AlertCircleIcon} size={14} />
          <span>{fileError}</span>
        </p>
      ) : null}

      {combinedPreview.invalidLines.length > 0 ? (
        <div className="library-bulk-invalid-box" role="alert">
          <div className="library-bulk-invalid-header">
            <HugeiconsIcon icon={AlertCircleIcon} size={14} />
            <strong>
              {t('library.import.bulk.invalidLinesTitle', {
                count: combinedPreview.invalidLines.length,
              })}
            </strong>
          </div>
          <ul>
            {combinedPreview.invalidLines.slice(0, 5).map((invalid) => (
              <li key={`${invalid.lineNumber}-${invalid.raw}`}>
                {t('library.import.bulk.invalidLineItem', {
                  line: invalid.lineNumber,
                  value: invalid.raw,
                })}
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {combinedPreview.entries.length > 0 ? (
        <div className="library-bulk-preview-summary">
          <span>
            {t('library.import.bulk.readyCount', { count: combinedPreview.entries.length })}
            {combinedPreview.duplicateCount > 0
              ? ` · ${t('library.import.bulk.duplicatesSkipped', { count: combinedPreview.duplicateCount })}`
              : ''}
            {combinedPreview.truncated
              ? ` · ${t('library.import.bulk.truncatedNotice', { max: MAX_BULK_URL_IMPORT_COUNT })}`
              : ''}
          </span>
        </div>
      ) : null}

      {submitError ? (
        <p className="library-bulk-inline-error" role="alert">
          <HugeiconsIcon icon={AlertCircleIcon} size={14} />
          <span>{submitError}</span>
        </p>
      ) : null}

      <div className="library-bulk-actions">
        <Button
          disabled={combinedPreview.entries.length === 0}
          type="button"
          onClick={() => void startBatchImport()}
        >
          <HugeiconsIcon icon={Globe02Icon} size={16} />
          {t('library.import.bulk.startImport', { count: combinedPreview.entries.length })}
        </Button>
      </div>
    </div>
  );
}

function batchItemStatusLabel(
  status: ArticleBatchImportItemStatus,
  t: ReturnType<typeof useTranslation>['t'],
) {
  switch (status) {
    case 'queued':
      return t('library.import.bulk.status.queued');
    case 'importing':
      return t('library.import.bulk.status.importing');
    case 'imported':
      return t('library.import.bulk.status.imported');
    case 'duplicate':
      return t('library.import.bulk.status.duplicate');
    case 'failed':
      return t('library.import.bulk.status.failed');
    case 'canceled':
      return t('library.import.bulk.status.canceled');
  }
}
