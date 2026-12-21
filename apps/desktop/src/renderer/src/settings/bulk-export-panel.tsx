import { HugeiconsIcon } from '@hugeicons/react';
import {
  Download01Icon,
  FolderOpenIcon,
  InformationCircleIcon,
  Refresh01Icon,
} from '@hugeicons/core-free-icons';
import { useMemo, useReducer } from 'react';
import {
  DEFAULT_MARKDOWN_EXPORT_TEMPLATE,
  MARKDOWN_EXPORT_TEMPLATE_TOKENS,
  formatSampleExportPreview,
} from '@yomitomo/core';
import type { AppSettingsPatch, Collection, DesktopStore } from '@yomitomo/shared';
import { useTranslation } from 'react-i18next';
import type {
  BulkExportFormat,
  BulkExportProgressEvent,
  BulkExportResult,
} from '../../../ipc-contract';
import { Button } from '../components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogTitle,
} from '../components/ui/dialog';
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../components/ui/select';
import { Textarea } from '../components/ui/textarea';
import { getDesktopApi } from '../shell/app-desktop-api';
import { bulkExportLabels, markdownExportLabels } from '../shell/app-markdown-export';
import { appToast } from '../shell/app-toast';
import { useDesktopEvent } from '../shell/use-desktop-event';
import { playAppSoundEffect } from '../sound/app-sound-effects';
import { SettingsGroup, SettingsRow, SettingsSegmented, SettingsToggle } from './app-settings-kit';
import { AutoSaveStatus } from './app-settings-save-status';
import { useSaveStatus } from './use-save-status';

type CompletedBulkExportReceipt = Extract<BulkExportResult, { canceled: false }>;

const ALL_SCOPE_VALUE = '__all__';

export function BulkExportSettingsGroup({
  collections,
  disabled = false,
}: {
  collections: Collection[];
  disabled?: boolean;
}) {
  const { t } = useTranslation();

  return (
    <SettingsGroup label={t('settings.data.bulkExport.group')} padded>
      <div className="settings-callout">
        <HugeiconsIcon icon={InformationCircleIcon} size={16} />
        <span>{t('settings.data.bulkExport.note')}</span>
      </div>
      <BulkExportControls collections={collections} disabled={disabled} />
    </SettingsGroup>
  );
}

type BulkExportControlState = {
  format: BulkExportFormat;
  selectedScope: string | null;
  busy: boolean;
  progress: BulkExportProgressEvent | null;
  receipt: CompletedBulkExportReceipt | null;
  errorMessage: string;
};

type BulkExportControlAction =
  | { type: 'formatChanged'; format: BulkExportFormat }
  | { type: 'scopeChanged'; scope: string }
  | { type: 'exportStarted' }
  | { type: 'progressUpdated'; event: BulkExportProgressEvent }
  | { type: 'exportSucceeded'; receipt: CompletedBulkExportReceipt }
  | { type: 'exportFailed'; message: string }
  | { type: 'exportFinished' }
  | { type: 'errorOccurred'; message: string };

function bulkExportControlReducer(
  state: BulkExportControlState,
  action: BulkExportControlAction,
): BulkExportControlState {
  switch (action.type) {
    case 'formatChanged':
      return { ...state, format: action.format };
    case 'scopeChanged':
      return { ...state, selectedScope: action.scope };
    case 'exportStarted':
      return { ...state, busy: true, progress: null, errorMessage: '' };
    case 'progressUpdated':
      return state.busy ? { ...state, progress: action.event } : state;
    case 'exportSucceeded':
      return { ...state, receipt: action.receipt };
    case 'exportFailed':
      return { ...state, errorMessage: action.message };
    case 'exportFinished':
      return { ...state, busy: false };
    case 'errorOccurred':
      return { ...state, errorMessage: action.message };
  }
}

export function BulkExportControls({
  collections,
  defaultCollectionId,
  disabled = false,
}: {
  collections: Collection[];
  defaultCollectionId?: string | null;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const [state, dispatch] = useReducer(bulkExportControlReducer, {
    format: 'markdown',
    selectedScope: null,
    busy: false,
    progress: null,
    receipt: null,
    errorMessage: '',
  });
  const { format, selectedScope, busy, progress, receipt, errorMessage } = state;

  useDesktopEvent(getDesktopApi().data.onBulkExportProgress, (event) => {
    dispatch({ type: 'progressUpdated', event });
  });

  const rawScopeValue = selectedScope ?? (defaultCollectionId || ALL_SCOPE_VALUE);
  const effectiveScopeValue =
    rawScopeValue !== ALL_SCOPE_VALUE &&
    collections.some((collection) => collection.id === rawScopeValue)
      ? rawScopeValue
      : ALL_SCOPE_VALUE;

  async function handleExport() {
    if (disabled || busy) return;
    dispatch({ type: 'exportStarted' });
    try {
      const result = await getDesktopApi().data.bulkExport({
        format,
        scope:
          effectiveScopeValue === ALL_SCOPE_VALUE
            ? { kind: 'all' }
            : { kind: 'collection', collectionId: effectiveScopeValue },
        labels: bulkExportLabels(),
      });
      if (result.canceled) return;
      dispatch({ type: 'exportSucceeded', receipt: result });
      playAppSoundEffect('sync.complete');
      appToast.success(t('settings.data.bulkExport.toastDoneTitle'), {
        description: t('settings.data.bulkExport.toastDoneDescription', {
          count: result.exportedCount,
          files: result.fileCount,
        }),
      });
    } catch (error) {
      const message = bulkExportErrorMessage(error, t);
      dispatch({ type: 'exportFailed', message });
      appToast.error(t('settings.data.bulkExport.toastFailedTitle'), {
        description: message,
      });
    } finally {
      dispatch({ type: 'exportFinished' });
    }
  }

  async function handleOpenTargetDir(targetDir: string) {
    try {
      await getDesktopApi().data.openDirectory(targetDir);
    } catch (error) {
      const message = bulkExportErrorMessage(error, t);
      dispatch({ type: 'errorOccurred', message });
      appToast.error(t('settings.data.bulkExport.openFolderFailed'), {
        description: message,
      });
    }
  }

  return (
    <div className="bulk-export-controls">
      <div className="bulk-export-options">
        <div className="bulk-export-option-field">
          <span className="bulk-export-option-label">
            {t('settings.data.bulkExport.formatLabel')}
          </span>
          <SettingsSegmented
            ariaLabel={t('settings.data.bulkExport.formatLabel')}
            value={format}
            options={[
              {
                label: t('settings.data.bulkExport.formatMarkdown'),
                value: 'markdown' as const,
                disabled: disabled || busy,
              },
              {
                label: t('settings.data.bulkExport.formatCsv'),
                value: 'csv' as const,
                disabled: disabled || busy,
              },
            ]}
            onChange={(nextFormat) => dispatch({ type: 'formatChanged', format: nextFormat })}
          />
        </div>
        <div className="bulk-export-option-field">
          <span className="bulk-export-option-label">
            {t('settings.data.bulkExport.scopeLabel')}
          </span>
          <Select
            value={effectiveScopeValue}
            disabled={disabled || busy}
            onValueChange={(nextScope) => dispatch({ type: 'scopeChanged', scope: nextScope })}
          >
            <SelectTrigger
              className="bulk-export-scope-select"
              aria-label={t('settings.data.bulkExport.scopeLabel')}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent className="theme-select-content">
              <SelectGroup>
                <SelectItem value={ALL_SCOPE_VALUE}>
                  {t('settings.data.bulkExport.scopeAll')}
                </SelectItem>
                {collections.map((collection) => (
                  <SelectItem key={collection.id} value={collection.id}>
                    {collection.name}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        </div>
      </div>

      <div className="settings-card-actions">
        <Button
          className="action-button data-primary-action"
          busy={busy}
          busyLabel={t('settings.data.bulkExport.exporting')}
          disabled={disabled || busy}
          type="button"
          onClick={() => void handleExport()}
        >
          <HugeiconsIcon icon={Download01Icon} size={15} />
          {t('settings.data.bulkExport.exportAction')}
        </Button>
      </div>

      {busy && progress ? (
        <div className="data-backup-receipt is-busy" role="status" aria-live="polite">
          <div className="data-backup-receipt-head">
            <strong>{t('settings.data.bulkExport.progressTitle')}</strong>
            <span className="data-backup-receipt-time">
              {progress.current}/{progress.total}
            </span>
          </div>
          {progress.title ? <p className="bulk-export-progress-item">{progress.title}</p> : null}
        </div>
      ) : null}

      {!busy && receipt ? (
        <div className="data-backup-receipt is-ready" role="status" aria-live="polite">
          <div className="data-backup-receipt-head">
            <strong>{t('settings.data.bulkExport.receiptTitle')}</strong>
            <Button
              size="sm"
              type="button"
              variant="secondary"
              onClick={() => void handleOpenTargetDir(receipt.targetDir)}
            >
              <HugeiconsIcon icon={FolderOpenIcon} size={14} />
              {t('settings.data.bulkExport.openFolder')}
            </Button>
          </div>
          <dl className="data-backup-receipt-rows">
            <div className="data-backup-receipt-row">
              <dt>{t('settings.data.bulkExport.receiptExported')}</dt>
              <dd>{receipt.exportedCount}</dd>
            </div>
            <div className="data-backup-receipt-row">
              <dt>{t('settings.data.bulkExport.receiptSkipped')}</dt>
              <dd>{receipt.skippedCount}</dd>
            </div>
            <div className="data-backup-receipt-row">
              <dt>{t('settings.data.bulkExport.receiptFiles')}</dt>
              <dd>{receipt.fileCount}</dd>
            </div>
            <div className="data-backup-receipt-row">
              <dt>{t('settings.data.bulkExport.receiptFolder')}</dt>
              <dd className="is-mono">{receipt.targetDir}</dd>
            </div>
          </dl>
        </div>
      ) : null}

      {errorMessage ? (
        <p className="data-management-status bulk-export-error" role="alert">
          {errorMessage}
        </p>
      ) : null}
    </div>
  );
}

type TemplateDraftAction = { type: 'changed'; value: string } | { type: 'cleared' };

function templateDraftReducer(_state: string | null, action: TemplateDraftAction): string | null {
  switch (action.type) {
    case 'changed':
      return action.value;
    case 'cleared':
      return null;
  }
}

export function MarkdownTemplateSettingsGroup({
  settings,
  onStoreUpdated,
  disabled = false,
}: {
  settings: AppSettingsPatch;
  onStoreUpdated: (store: DesktopStore) => void;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const frontmatterEnabled = settings.markdownExportFrontmatter ?? true;
  const savedTemplate = settings.markdownExportTemplate || DEFAULT_MARKDOWN_EXPORT_TEMPLATE;
  const [editedDraft, dispatchDraft] = useReducer(templateDraftReducer, null);
  const draftTemplate = editedDraft ?? savedTemplate;
  const templateSave = useSaveStatus({
    errorMessage: (error) => bulkExportErrorMessage(error, t),
  });

  const previewMarkdown = useMemo(
    () =>
      formatSampleExportPreview({
        includeFrontmatter: frontmatterEnabled,
        template: draftTemplate,
        labels: markdownExportLabels(),
      }),
    [draftTemplate, frontmatterEnabled],
  );

  const isDirty = draftTemplate !== savedTemplate;
  const isCustomTemplate = Boolean(settings.markdownExportTemplate);

  async function saveFrontmatterToggle(nextEnabled: boolean) {
    await templateSave.run(
      () => getDesktopApi().store.saveSettings({ markdownExportFrontmatter: nextEnabled }),
      {
        onSaved: (nextStore) => onStoreUpdated(nextStore),
      },
    );
  }

  async function saveTemplate() {
    const normalized =
      draftTemplate.trim() === DEFAULT_MARKDOWN_EXPORT_TEMPLATE.trim() ? '' : draftTemplate;
    await templateSave.run(
      () => getDesktopApi().store.saveSettings({ markdownExportTemplate: normalized }),
      {
        onSaved: (nextStore) => {
          dispatchDraft({ type: 'cleared' });
          onStoreUpdated(nextStore);
          appToast.success(t('settings.data.bulkExport.templateSaved'));
        },
      },
    );
  }

  async function resetTemplate() {
    dispatchDraft({ type: 'cleared' });
    await templateSave.run(
      () => getDesktopApi().store.saveSettings({ markdownExportTemplate: '' }),
      {
        onSaved: (nextStore) => {
          onStoreUpdated(nextStore);
          appToast.success(t('settings.data.bulkExport.templateResetDone'));
        },
      },
    );
  }

  function appendToken(token: string) {
    dispatchDraft({
      type: 'changed',
      value: draftTemplate ? `${draftTemplate}\n${token}` : token,
    });
  }

  return (
    <SettingsGroup
      label={t('settings.data.bulkExport.templateGroup')}
      aside={
        <AutoSaveStatus
          error={templateSave.saveError}
          state={templateSave.saveState}
          onRetry={() => void saveTemplate()}
        />
      }
    >
      <SettingsRow
        title={t('settings.data.bulkExport.frontmatterTitle')}
        description={t('settings.data.bulkExport.frontmatterDescription')}
      >
        <SettingsToggle
          checked={frontmatterEnabled}
          disabled={disabled}
          label={t('settings.data.bulkExport.frontmatterTitle')}
          onChange={(checked) => void saveFrontmatterToggle(checked)}
        />
      </SettingsRow>
      <div className="bulk-export-template-editor">
        <div className="bulk-export-template-header">
          <label className="bulk-export-option-label" htmlFor="markdown-export-template-input">
            {t('settings.data.bulkExport.templateLabel')}
          </label>
          <span className="bulk-export-template-hint">
            {t('settings.data.bulkExport.templateHint')}
          </span>
        </div>
        <div
          className="bulk-export-token-list"
          aria-label={t('settings.data.bulkExport.tokensAria')}
        >
          {MARKDOWN_EXPORT_TEMPLATE_TOKENS.map((token) => (
            <button
              key={token}
              className="bulk-export-token-chip"
              disabled={disabled}
              type="button"
              onClick={() => appendToken(token)}
            >
              {token}
            </button>
          ))}
        </div>
        <Textarea
          id="markdown-export-template-input"
          className="bulk-export-template-textarea"
          disabled={disabled}
          rows={7}
          value={draftTemplate}
          onChange={(event) => dispatchDraft({ type: 'changed', value: event.currentTarget.value })}
        />
        <div className="settings-card-actions">
          <Button disabled={disabled || !isDirty} type="button" onClick={() => void saveTemplate()}>
            {t('settings.data.bulkExport.saveTemplate')}
          </Button>
          <Button
            disabled={disabled || (!isCustomTemplate && !isDirty)}
            type="button"
            variant="secondary"
            onClick={() => void resetTemplate()}
          >
            <HugeiconsIcon icon={Refresh01Icon} size={14} />
            {t('settings.data.bulkExport.resetTemplate')}
          </Button>
        </div>
        <div className="bulk-export-preview-section">
          <span className="bulk-export-option-label">
            {t('settings.data.bulkExport.previewLabel')}
          </span>
          <pre className="bulk-export-preview">{previewMarkdown}</pre>
        </div>
      </div>
    </SettingsGroup>
  );
}

export function BulkExportDialog({
  collections,
  defaultCollectionId,
  open,
  onOpenChange,
}: {
  collections: Collection[];
  defaultCollectionId?: string | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation();

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogPortal>
        <DialogOverlay className="theme-dialog-overlay" />
        <DialogContent className="theme-dialog-content bulk-export-dialog">
          <div className="bulk-export-dialog-header">
            <DialogTitle>{t('settings.data.bulkExport.dialogTitle')}</DialogTitle>
            <DialogDescription>{t('settings.data.bulkExport.note')}</DialogDescription>
          </div>
          <BulkExportControls collections={collections} defaultCollectionId={defaultCollectionId} />
        </DialogContent>
      </DialogPortal>
    </Dialog>
  );
}

function bulkExportErrorMessage(error: unknown, t: ReturnType<typeof useTranslation>['t']) {
  const message = error instanceof Error ? error.message : '';
  if (message === 'DATA_MANAGEMENT_EXPORT_DIR_NOT_WRITABLE') {
    return t('settings.data.errors.exportDirNotWritable');
  }
  if (message === 'DATA_MANAGEMENT_EXPORT_DIR_NOT_FOUND') {
    return t('settings.data.errors.exportDirNotFound');
  }
  return message || t('settings.data.errorFallback');
}
