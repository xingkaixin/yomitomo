import { HugeiconsIcon } from '@hugeicons/react';
import {
  BlocksIcon,
  Book01Icon,
  DatabaseIcon,
  Delete02Icon,
  Download01Icon,
  File01Icon,
  FolderOpenIcon,
  HardDriveIcon,
  InformationCircleIcon,
  Key02Icon,
  KeyboardIcon,
  Refresh01Icon,
  Route01Icon,
  Settings01Icon,
  Upload01Icon,
} from '@hugeicons/core-free-icons';
import React, { useReducer } from 'react';
import { useHotkeyRecorder } from '@tanstack/react-hotkeys';
import { useQuery } from '@tanstack/react-query';
import type {
  AppSettingsPatch,
  ResolvedAppSettings,
  DesktopStore,
  MessageSendShortcut,
  SelectionActionShortcuts,
} from '@yomitomo/shared';
import {
  canonicalizeSelectionActionShortcut,
  defaultSelectionActionShortcuts,
  isReservedSelectionActionShortcut,
  normalizeMessageSendShortcut,
  normalizeSelectionActionShortcutDraft,
  normalizeSelectionActionShortcutKey,
  selectionActionShortcutsConflict,
} from '@yomitomo/shared';
import {
  formatReaderShortcutForDisplay,
  getShortcutModifier,
  messageSendShortcutKeys,
} from '@yomitomo/reader-ui/reader-shortcuts';
import { useTranslation } from 'react-i18next';
import { messageSendShortcutOptions } from './app-settings';
import type { DataManagementPathKind } from '../../../preload';
import { CopyIconButton } from '../shell/app-ui';
import { appToast } from '../shell/app-toast';
import { playAppSoundEffect } from '../sound/app-sound-effects';
import { AutoSaveStatus } from './app-settings-save-status';
import { SettingsConfirmDialog } from './app-settings-confirm-dialog';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { Button } from '../components/ui/button';
import { Kbd } from '../components/ui/kbd';
import { MiddleEllipsisText } from '../components/ui/middle-ellipsis';
import {
  SettingsGroup,
  SettingsPage,
  SettingsRadioDot,
  SettingsRow,
  SettingsSegmented,
} from './app-settings-kit';
import type { SaveableDraft } from './settings-draft-saver';
import { useSaveStatus } from './use-save-status';
import { getDesktopApi } from '../shell/app-desktop-api';

export { GeneralSettings } from './app-settings-general-panel';
export { DataSourcesPanel, WeReadSettingsPanel } from './app-settings-weread-panel';
export { AgentForm, AgentSettings } from './app-settings-agent-panel';
export { ProviderForm } from './app-settings-provider-form';
export { ProviderSettings } from './app-settings-provider-panel';
export { UserProfileSettingsDialog } from './app-settings-profile-dialog';
export { AiTraceSettingsPanel } from '../shell/app-assistant-diagnostics';

export type SettingsSectionKey =
  | 'collection'
  | 'models'
  | 'dataSources'
  | 'shortcuts'
  | 'data'
  | 'aiTrace'
  | 'about';

function messageSendShortcutCopy(
  shortcut: MessageSendShortcut,
  t: ReturnType<typeof useTranslation>['t'],
) {
  if (shortcut === 'enter') {
    return {
      title: t('settings.shortcuts.enterTitle'),
      description: t('settings.shortcuts.enterDescription'),
    };
  }

  return {
    title: t('settings.shortcuts.modEnterTitle'),
    description: t('settings.shortcuts.modEnterDescription'),
  };
}

type SelectionShortcutAction = keyof SelectionActionShortcuts;
type ShortcutSaveSection = 'message' | 'selection';

type ShortcutSettingsState = {
  recordingAction: SelectionShortcutAction | null;
  rejection: { action: SelectionShortcutAction; message: string } | null;
  saveSection: ShortcutSaveSection | null;
};

type ShortcutSettingsEvent =
  | { type: 'recordingFinished' }
  | { type: 'recordingStarted'; action: SelectionShortcutAction }
  | { type: 'rejectionCleared' }
  | { type: 'rejectionReported'; action: SelectionShortcutAction; message: string }
  | { type: 'saveStarted'; section: ShortcutSaveSection };

function shortcutSettingsReducer(
  state: ShortcutSettingsState,
  event: ShortcutSettingsEvent,
): ShortcutSettingsState {
  switch (event.type) {
    case 'recordingFinished':
      return { ...state, recordingAction: null, rejection: null };
    case 'recordingStarted':
      return { ...state, recordingAction: event.action, rejection: null };
    case 'rejectionCleared':
      return { ...state, rejection: null };
    case 'rejectionReported':
      return { ...state, rejection: { action: event.action, message: event.message } };
    case 'saveStarted':
      return { ...state, saveSection: event.section };
  }
}

const selectionShortcutRows: Array<{
  action: SelectionShortcutAction;
  descriptionKey: string;
  labelKey: string;
}> = [
  {
    action: 'copy',
    descriptionKey: 'settings.shortcuts.copyDescription',
    labelKey: 'settings.shortcuts.copyLabel',
  },
  {
    action: 'annotate',
    descriptionKey: 'settings.shortcuts.annotateDescription',
    labelKey: 'settings.shortcuts.annotateLabel',
  },
  {
    action: 'ask',
    descriptionKey: 'settings.shortcuts.askDescription',
    labelKey: 'settings.shortcuts.askLabel',
  },
  {
    action: 'readerChat',
    descriptionKey: 'settings.shortcuts.readerChatDescription',
    labelKey: 'settings.shortcuts.readerChatLabel',
  },
];

const logRetentionOptions = [{ value: 90 }, { value: 30 }, { value: 15 }];

const settingsSections: Array<{
  key: SettingsSectionKey;
  titleKey: string;
  descriptionKey: string;
  icon: React.ReactNode;
}> = [
  {
    key: 'collection',
    titleKey: 'settings.sections.collection',
    descriptionKey: 'settings.descriptions.collection',
    icon: <HugeiconsIcon icon={Settings01Icon} size={17} />,
  },
  {
    key: 'models',
    titleKey: 'settings.sections.models',
    descriptionKey: 'settings.descriptions.models',
    icon: <HugeiconsIcon icon={Key02Icon} size={17} />,
  },
  {
    key: 'dataSources',
    titleKey: 'settings.sections.dataSources',
    descriptionKey: 'settings.descriptions.dataSources',
    icon: <HugeiconsIcon icon={BlocksIcon} size={17} />,
  },
  {
    key: 'shortcuts',
    titleKey: 'settings.sections.shortcuts',
    descriptionKey: 'settings.descriptions.shortcuts',
    icon: <HugeiconsIcon icon={KeyboardIcon} size={17} />,
  },
  {
    key: 'data',
    titleKey: 'settings.sections.data',
    descriptionKey: 'settings.descriptions.data',
    icon: <HugeiconsIcon icon={DatabaseIcon} size={17} />,
  },
  {
    key: 'about',
    titleKey: 'settings.sections.about',
    descriptionKey: 'settings.descriptions.about',
    icon: <HugeiconsIcon icon={InformationCircleIcon} size={17} />,
  },
];

export function SettingsSectionShell({
  activeSection,
  children,
  developerModeEnabled = false,
  onSectionChange,
}: {
  activeSection: SettingsSectionKey;
  children: React.ReactNode;
  developerModeEnabled?: boolean;
  onSectionChange: (section: SettingsSectionKey) => void;
}) {
  const { t } = useTranslation();
  const visibleSettingsSections = developerModeEnabled
    ? [
        ...settingsSections.slice(0, -1),
        {
          key: 'aiTrace' as const,
          titleKey: 'settings.sections.aiTrace',
          descriptionKey: 'settings.descriptions.aiTrace',
          icon: <HugeiconsIcon icon={Route01Icon} size={17} />,
        },
        settingsSections[settingsSections.length - 1],
      ]
    : settingsSections;

  return (
    <div className="settings-shell">
      <div className="settings-shell-layout">
        <nav className="settings-side-nav" aria-label={t('settings.navLabel')}>
          {visibleSettingsSections.map((section) => {
            const active = activeSection === section.key;
            const title = t(section.titleKey);
            return (
              <ReaderTooltip
                content={title}
                key={section.key}
                onlyWhenTruncated
                side="right"
                truncateSelector=".settings-side-nav-label"
              >
                <button
                  aria-current={active ? 'page' : undefined}
                  aria-label={title}
                  className={active ? 'settings-side-nav-item is-active' : 'settings-side-nav-item'}
                  type="button"
                  onClick={() => onSectionChange(section.key)}
                >
                  <span className="settings-side-nav-icon">{section.icon}</span>
                  <span className="settings-side-nav-label" data-label={title}>
                    {title}
                  </span>
                </button>
              </ReaderTooltip>
            );
          })}
        </nav>
        <section className="settings-shell-content">{children}</section>
      </div>
    </div>
  );
}

export function ShortcutSettings({ draft }: { draft: SaveableDraft<ResolvedAppSettings> }) {
  const { value: settingsDraft, update: onSettingsChange, saveError, saveState } = draft;
  const onSave = (override?: ResolvedAppSettings) => {
    void draft.save(override);
  };
  const { t } = useTranslation();
  const [{ recordingAction, rejection, saveSection }, dispatch] = useReducer(
    shortcutSettingsReducer,
    {
      recordingAction: null,
      rejection: null,
      saveSection: null,
    },
  );
  const selectedShortcut = normalizeMessageSendShortcut(settingsDraft.messageSendShortcut);
  const shortcutModifier = getShortcutModifier();
  const selectionShortcuts = React.useMemo(
    () => normalizeSelectionActionShortcutDraft(settingsDraft.selectionActionShortcuts),
    [settingsDraft.selectionActionShortcuts],
  );

  function saveSelectionShortcuts(nextShortcuts: SelectionActionShortcuts) {
    const nextDraft = {
      ...settingsDraft,
      selectionActionShortcuts: nextShortcuts,
    };
    onSettingsChange(nextDraft);
    if (
      !selectionActionShortcutsConflict(
        normalizeSelectionActionShortcutDraft(nextDraft.selectionActionShortcuts),
      )
    ) {
      dispatch({ type: 'saveStarted', section: 'selection' });
      onSave(nextDraft);
    }
  }

  const recorder = useHotkeyRecorder({
    validate: (recorded) => {
      const key = normalizeSelectionActionShortcutKey(recorded, '');
      if (!key) return false;
      if (isReservedSelectionActionShortcut(key)) {
        return t('settings.shortcuts.reservedShortcut', {
          key: formatReaderShortcutForDisplay(key),
        });
      }
      return true;
    },
    onRecord: (recorded) => {
      if (!recordingAction) return;
      const key = normalizeSelectionActionShortcutKey(recorded, '');
      if (!key || isReservedSelectionActionShortcut(key)) return;

      saveSelectionShortcuts({
        ...selectionShortcuts,
        [recordingAction]: key,
      });
      finishRecording();
    },
    onReject: (recordedRejection) => {
      if (!recordingAction) return;
      if (recordedRejection.reason === 'validation' && recordedRejection.message) {
        dispatch({
          type: 'rejectionReported',
          action: recordingAction,
          message: recordedRejection.message,
        });
      } else {
        dispatch({ type: 'rejectionCleared' });
      }
    },
    onCancel: finishRecording,
    onClear: () => {
      if (!recordingAction) {
        finishRecording();
        return;
      }
      saveSelectionShortcuts({
        ...selectionShortcuts,
        [recordingAction]: '',
      });
      finishRecording();
    },
  });

  function startRecording(action: SelectionShortcutAction) {
    dispatch({ type: 'recordingStarted', action });
    recorder.startRecording();
  }

  function finishRecording() {
    dispatch({ type: 'recordingFinished' });
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
  }

  function clearSelectionShortcut(action: SelectionShortcutAction) {
    if (recordingAction) {
      recorder.stopRecording();
      finishRecording();
    } else if (rejection) {
      dispatch({ type: 'rejectionCleared' });
    }
    saveSelectionShortcuts({
      ...selectionShortcuts,
      [action]: '',
    });
  }

  function resetSelectionShortcut(action: SelectionShortcutAction) {
    if (recordingAction) {
      recorder.stopRecording();
      finishRecording();
    } else if (rejection) {
      dispatch({ type: 'rejectionCleared' });
    }
    saveSelectionShortcuts({
      ...selectionShortcuts,
      [action]: defaultSelectionActionShortcuts[action],
    });
  }

  function retrySave(section: ShortcutSaveSection) {
    dispatch({ type: 'saveStarted', section });
    onSave();
  }

  return (
    <SettingsPage
      trail={[t('settings.shortcuts.trailRoot'), t('settings.shortcuts.trailPage')]}
      description={t('settings.shortcuts.description')}
    >
      <SettingsGroup
        label={t('settings.shortcuts.messageGroup')}
        aside={
          <>
            <span className="settings-hint">{t('settings.shortcuts.messageHint')}</span>
            <AutoSaveStatus
              error={saveError}
              state={saveSection === 'message' ? saveState : 'idle'}
              onRetry={() => retrySave('message')}
            />
          </>
        }
        cardProps={{ role: 'radiogroup', 'aria-label': t('settings.shortcuts.messageAria') }}
      >
        {messageSendShortcutOptions.map((option) => {
          const active = selectedShortcut === option.value;
          const keys = messageSendShortcutKeys(option.value, shortcutModifier);
          const copy = messageSendShortcutCopy(option.value, t);

          return (
            <button
              aria-checked={active}
              aria-label={copy.title}
              className="settings-row settings-row-button"
              key={option.value}
              role="radio"
              type="button"
              onClick={() => {
                const nextDraft = { ...settingsDraft, messageSendShortcut: option.value };
                onSettingsChange(nextDraft);
                dispatch({ type: 'saveStarted', section: 'message' });
                onSave(nextDraft);
              }}
            >
              <span className="settings-row-leading">
                <SettingsRadioDot checked={active} />
              </span>
              <span className="settings-keyset" aria-hidden="true">
                {keys.map((key, index) => (
                  <React.Fragment key={key}>
                    {index > 0 ? <span className="settings-key-plus">+</span> : null}
                    <Kbd className="settings-keycap">{key}</Kbd>
                  </React.Fragment>
                ))}
              </span>
              <div className="settings-row-copy">
                <strong>{copy.title}</strong>
                <p>{copy.description}</p>
              </div>
            </button>
          );
        })}
      </SettingsGroup>

      <SettingsGroup
        label={t('settings.shortcuts.selectionGroup')}
        aside={
          <>
            <span className="settings-hint">{t('settings.shortcuts.selectionHint')}</span>
            <AutoSaveStatus
              error={saveError}
              state={saveSection === 'selection' ? saveState : 'idle'}
              onRetry={() => retrySave('selection')}
            />
          </>
        }
      >
        {selectionShortcutRows.map((row) => {
          const rowLabel = t(row.labelKey);
          const rowDescription = t(row.descriptionKey);
          const key = selectionShortcuts[row.action];
          const displayKey = key ? formatReaderShortcutForDisplay(key) : '';
          const defaultKey = defaultSelectionActionShortcuts[row.action];
          const displayDefaultKey = formatReaderShortcutForDisplay(defaultKey);
          const modified = key !== defaultKey;
          const recording = recordingAction === row.action;
          const rowRejection = rejection?.action === row.action ? rejection.message : null;
          const isSelectionContextAction = row.action !== 'readerChat';
          const canonicalKey = key ? canonicalizeSelectionActionShortcut(key) : '';
          const conflictingRow =
            isSelectionContextAction && canonicalKey
              ? selectionShortcutRows.find(
                  (item) =>
                    item.action !== 'readerChat' &&
                    item.action !== row.action &&
                    canonicalizeSelectionActionShortcut(selectionShortcuts[item.action]) ===
                      canonicalKey,
                )
              : undefined;
          const conflictingLabel = conflictingRow
            ? t(conflictingRow.labelKey)
            : t('settings.shortcuts.otherAction');
          const conflict = Boolean(conflictingRow);

          return (
            <SettingsRow
              className={conflict ? 'has-conflict' : recording ? 'is-recording' : undefined}
              key={row.action}
              title={rowLabel}
              description={rowDescription}
            >
              {conflict ? (
                <span className="shortcut-conflict-badge" role="alert">
                  {t('settings.shortcuts.conflict', { key: displayKey, label: conflictingLabel })}
                </span>
              ) : rowRejection ? (
                <span className="shortcut-conflict-badge" role="alert">
                  {rowRejection}
                </span>
              ) : null}
              <button
                className={recording ? 'settings-key-button is-recording' : 'settings-key-button'}
                type="button"
                aria-label={t('settings.shortcuts.setShortcut', { label: rowLabel })}
                onClick={() => startRecording(row.action)}
              >
                <Kbd
                  className={
                    !recording && !displayKey ? 'settings-keycap is-readonly' : 'settings-keycap'
                  }
                >
                  {recording ? '...' : displayKey || t('settings.shortcuts.disabled')}
                </Kbd>
                <span>
                  {recording ? t('settings.shortcuts.recording') : t('settings.shortcuts.edit')}
                </span>
              </button>
              {key && !recording ? (
                <button
                  className="settings-reset-button"
                  type="button"
                  aria-label={t('settings.shortcuts.disableShortcut', { label: rowLabel })}
                  onClick={() => clearSelectionShortcut(row.action)}
                >
                  {t('settings.shortcuts.disable')}
                </button>
              ) : null}
              {modified && !recording ? (
                <button
                  className="settings-reset-button"
                  type="button"
                  aria-label={t('settings.shortcuts.resetShortcut', {
                    key: displayDefaultKey,
                    label: rowLabel,
                  })}
                  onClick={() => resetSelectionShortcut(row.action)}
                >
                  <HugeiconsIcon icon={Refresh01Icon} size={13} />
                  {t('settings.shortcuts.reset')}
                </button>
              ) : null}
            </SettingsRow>
          );
        })}
      </SettingsGroup>

      <SettingsGroup label={t('settings.shortcuts.pageGroup')}>
        <SettingsRow
          leading={<HugeiconsIcon icon={Book01Icon} size={18} />}
          title={t('settings.shortcuts.pageTitle')}
          description={t('settings.shortcuts.pageDescription')}
        >
          <span className="settings-keyset" aria-label={t('settings.shortcuts.arrowKeys')}>
            <Kbd className="settings-keycap is-readonly">←</Kbd>
            <Kbd className="settings-keycap is-readonly">→</Kbd>
          </span>
        </SettingsRow>
      </SettingsGroup>
    </SettingsPage>
  );
}

type DataConfirmAction = 'clear-browser-capture' | 'clear-log' | 'restore-db' | 'restore-full';

type FullBackupReceipt = {
  completedAt: number;
  filePath: string;
  sweepId: number;
};

type DataManagementState = {
  busyAction: string;
  confirmAction: DataConfirmAction | null;
  fullBackupReceipt: FullBackupReceipt | null;
  lastRetentionDays: number;
  status: string;
};

type DataManagementEvent =
  | { type: 'actionFinished' }
  | { type: 'actionStarted'; action: string }
  | { type: 'confirmDismissed' }
  | { type: 'confirmRequested'; action: DataConfirmAction }
  | { type: 'fullBackupCompleted'; completedAt: number; filePath: string }
  | { type: 'retentionChosen'; days: number }
  | { type: 'statusReported'; message: string };

const initialDataManagementState: DataManagementState = {
  busyAction: '',
  confirmAction: null,
  fullBackupReceipt: null,
  lastRetentionDays: 90,
  status: '',
};

function dataManagementReducer(
  state: DataManagementState,
  event: DataManagementEvent,
): DataManagementState {
  switch (event.type) {
    case 'actionFinished':
      return { ...state, busyAction: '' };
    case 'actionStarted':
      return {
        ...state,
        busyAction: event.action,
        fullBackupReceipt: event.action === 'backup-full' ? null : state.fullBackupReceipt,
        status: '',
      };
    case 'confirmDismissed':
      return { ...state, confirmAction: null };
    case 'confirmRequested':
      return { ...state, confirmAction: event.action };
    case 'fullBackupCompleted':
      return {
        ...state,
        fullBackupReceipt: {
          completedAt: event.completedAt,
          filePath: event.filePath,
          sweepId: (state.fullBackupReceipt?.sweepId ?? 0) + 1,
        },
      };
    case 'retentionChosen':
      return { ...state, lastRetentionDays: event.days };
    case 'statusReported':
      return { ...state, status: event.message };
  }
}

export function DataManagementSettings({
  settings,
  onStoreUpdated,
}: {
  settings: AppSettingsPatch;
  onStoreUpdated: (store: DesktopStore) => void;
}) {
  const { t, i18n } = useTranslation();
  const pathsQuery = useQuery({
    queryKey: ['data', 'paths'],
    queryFn: () => getDesktopApi().data.getPaths(),
  });
  const paths = pathsQuery.data;
  const [
    { busyAction, confirmAction, fullBackupReceipt, lastRetentionDays, status: actionStatus },
    dispatch,
  ] = useReducer(dataManagementReducer, initialDataManagementState);
  const status =
    actionStatus || (pathsQuery.error ? dataManagementErrorMessage(pathsQuery.error, t) : '');
  const retentionSave = useSaveStatus({
    errorMessage: (error) => dataManagementErrorMessage(error, t),
  });

  async function openPath(kind: DataManagementPathKind) {
    await runDataAction(`open:${kind}`, async () => {
      await getDesktopApi().data.openPath(kind);
    });
  }

  async function saveLogRetention(days: number) {
    dispatch({ type: 'retentionChosen', days });
    await runDataAction(`retention:${days}`, async () => {
      await retentionSave.run(
        () => getDesktopApi().store.saveSettings({ logRetentionDays: days }),
        {
          onError: (_error, message) => dispatch({ type: 'statusReported', message }),
          onSaved: (nextStore) => {
            onStoreUpdated(nextStore);
            dispatch({
              type: 'statusReported',
              message: t('settings.data.retentionSavedDays', { count: days }),
            });
          },
        },
      );
    });
  }

  async function clearLog() {
    dispatch({ type: 'confirmDismissed' });
    await runDataAction('clear-log', async () => {
      await getDesktopApi().diagnostics.log.clear();
      appToast.success(t('settings.data.toast.logClearedTitle'), {
        description: t('settings.data.toast.logClearedDescription'),
      });
    });
  }

  async function clearBrowserCaptureSession() {
    dispatch({ type: 'confirmDismissed' });
    await runDataAction('clear-browser-capture', async () => {
      await getDesktopApi().article.clearImportBrowserSession();
      appToast.success(t('settings.data.toast.browserCaptureClearedTitle'), {
        description: t('settings.data.toast.browserCaptureClearedDescription'),
      });
    });
  }

  async function backupDatabase(complete = false) {
    await runDataAction(complete ? 'backup-full' : 'backup-db', async () => {
      const result = await (complete
        ? getDesktopApi().data.backupFullData()
        : getDesktopApi().data.backupDatabase());
      if (result.canceled) {
        if (complete) return;
        appToast.warning(t('settings.data.toast.backupCanceledTitle'), {
          description: t('settings.data.toast.backupCanceledDescription'),
        });
        return;
      }
      if (complete && result.filePath) {
        dispatch({
          type: 'fullBackupCompleted',
          completedAt: Date.now(),
          filePath: result.filePath,
        });
      }
      playAppSoundEffect('sync.complete');
      appToast.success(
        t(complete ? 'settings.data.fullBackupDone' : 'settings.data.toast.backupDoneTitle'),
        {
          description: t('settings.data.toast.backupDoneDescription', { path: result.filePath }),
        },
      );
    });
  }

  async function restoreDatabase(complete = false) {
    dispatch({ type: 'confirmDismissed' });
    await runDataAction(complete ? 'restore-full' : 'restore-db', async () => {
      const result = await (complete
        ? getDesktopApi().data.restoreFullData()
        : getDesktopApi().data.restoreDatabase());
      if (result.canceled) {
        if (complete) return;
        appToast.warning(t('settings.data.toast.restoreCanceledTitle'), {
          description: t('settings.data.toast.restoreCanceledDescription'),
        });
        return;
      }

      onStoreUpdated(result.store);
      playAppSoundEffect('sync.complete');
      appToast.success(
        t(complete ? 'settings.data.fullRestoreDone' : 'settings.data.toast.restoreDoneTitle'),
        {
          description: t(
            complete
              ? 'settings.data.fullRestoreDoneDescription'
              : 'settings.data.toast.restoreDoneDescription',
            { path: result.backupPath },
          ),
        },
      );
    });
  }

  async function runDataAction(action: string, task: () => Promise<void>) {
    dispatch({ type: 'actionStarted', action });
    try {
      await task();
    } catch (error) {
      const message = dataManagementErrorMessage(error, t);
      if (isToastDataAction(action)) {
        appToast.error(t(dataActionErrorToastTitleKey(action)), { description: message });
      } else {
        dispatch({ type: 'statusReported', message });
      }
    } finally {
      dispatch({ type: 'actionFinished' });
    }
  }

  const retentionValue = settings.logRetentionDays ?? 90;
  const confirmDialog =
    confirmAction === 'clear-log'
      ? {
          title: t('settings.data.clearLogConfirmTitle'),
          description: t('settings.data.clearLogConfirmDescription'),
          confirmLabel: t('settings.data.clearLogConfirm'),
        }
      : confirmAction === 'clear-browser-capture'
        ? {
            title: t('settings.data.clearBrowserCaptureConfirmTitle'),
            description: t('settings.data.clearBrowserCaptureConfirmDescription'),
            confirmLabel: t('settings.data.clearBrowserCaptureConfirm'),
          }
        : confirmAction === 'restore-full'
          ? {
              title: t('settings.data.fullRestoreConfirmTitle'),
              description: t('settings.data.fullRestoreConfirmDescription'),
              confirmLabel: t('settings.data.restoreDatabaseConfirm'),
            }
          : confirmAction === 'restore-db'
            ? {
                title: t('settings.data.restoreDatabaseConfirmTitle'),
                description: t('settings.data.restoreDatabaseConfirmDescription'),
                confirmLabel: t('settings.data.restoreDatabaseConfirm'),
              }
            : null;

  return (
    <SettingsPage
      trail={[t('settings.data.trailRoot'), t('settings.data.trailPage')]}
      description={t('settings.data.description')}
    >
      <SettingsGroup label={t('settings.data.fullBackupGroup')} padded>
        <div className="settings-callout">
          <HugeiconsIcon icon={InformationCircleIcon} size={16} />
          <span>{t('settings.data.fullBackupNote')}</span>
        </div>
        <div className="settings-card-actions">
          <Button
            className="action-button data-primary-action"
            busy={busyAction === 'backup-full'}
            busyLabel={t('settings.data.fullBackupBusy')}
            disabled={Boolean(busyAction)}
            type="button"
            onClick={() => void backupDatabase(true)}
          >
            <HugeiconsIcon icon={Download01Icon} size={15} />
            {t('settings.data.fullBackup')}
          </Button>
          <Button
            className="action-button data-restore-action"
            busy={busyAction === 'restore-full'}
            busyLabel={t('settings.data.fullRestoreBusy')}
            disabled={Boolean(busyAction)}
            type="button"
            variant="secondary"
            onClick={() => dispatch({ type: 'confirmRequested', action: 'restore-full' })}
          >
            <HugeiconsIcon icon={Upload01Icon} size={15} />
            {t('settings.data.fullRestore')}
          </Button>
        </div>
        {busyAction === 'backup-full' || fullBackupReceipt ? (
          <FullBackupReceiptCard
            busy={busyAction === 'backup-full'}
            language={i18n.language}
            receipt={fullBackupReceipt}
          />
        ) : null}
      </SettingsGroup>

      <SettingsGroup label={t('settings.data.localGroup')}>
        <DataPathRow
          icon={<HugeiconsIcon icon={HardDriveIcon} size={18} />}
          label={t('settings.data.dataDir')}
          path={paths?.dataDir || ''}
          onOpen={() => openPath('dataDir')}
        />
        <DataPathRow
          icon={<HugeiconsIcon icon={File01Icon} size={18} />}
          label={t('settings.data.logFile')}
          path={paths?.logFile || ''}
          onOpen={() => openPath('logFile')}
        />
        <DataPathRow
          icon={<HugeiconsIcon icon={DatabaseIcon} size={18} />}
          label={t('settings.data.databaseFile')}
          path={paths?.databaseFile || ''}
          onOpen={() => openPath('databaseFile')}
        />
      </SettingsGroup>

      <SettingsGroup
        label={t('settings.data.retentionGroup')}
        padded
        aside={
          <AutoSaveStatus
            error={retentionSave.saveError}
            state={retentionSave.saveState}
            onRetry={() => void saveLogRetention(lastRetentionDays)}
          />
        }
      >
        <SettingsSegmented
          ariaLabel={t('settings.data.retentionAria')}
          block
          value={retentionValue}
          options={logRetentionOptions.map((option) => ({
            label: t('settings.data.retentionDays', { count: option.value }),
            value: option.value,
            disabled: Boolean(busyAction),
          }))}
          onChange={(value) => void saveLogRetention(value)}
        />
        <div className="settings-card-actions">
          <Button
            className={
              busyAction === 'clear-log'
                ? 'action-button data-danger-action is-loading'
                : 'action-button data-danger-action'
            }
            disabled={Boolean(busyAction)}
            type="button"
            variant="secondary"
            onClick={() => dispatch({ type: 'confirmRequested', action: 'clear-log' })}
          >
            <HugeiconsIcon icon={Delete02Icon} size={15} />
            {t('settings.data.clearLog')}
          </Button>
        </div>
      </SettingsGroup>

      <SettingsGroup label={t('settings.data.browserCaptureGroup')}>
        <SettingsRow
          title={t('settings.data.browserCaptureTitle')}
          description={t('settings.data.browserCaptureDescription')}
        >
          <Button
            className="action-button data-danger-action"
            busy={busyAction === 'clear-browser-capture'}
            disabled={Boolean(busyAction)}
            type="button"
            variant="secondary"
            onClick={() => dispatch({ type: 'confirmRequested', action: 'clear-browser-capture' })}
          >
            <HugeiconsIcon icon={Delete02Icon} size={15} />
            {t('settings.data.clearBrowserCapture')}
          </Button>
        </SettingsRow>
      </SettingsGroup>

      <SettingsGroup label={t('settings.data.databaseGroup')} padded>
        <div className="settings-callout">
          <HugeiconsIcon icon={InformationCircleIcon} size={16} />
          <span>{t('settings.data.backupNote')}</span>
        </div>
        <div className="settings-card-actions">
          <Button
            className={
              busyAction === 'backup-db'
                ? 'action-button data-primary-action is-loading'
                : 'action-button data-primary-action'
            }
            disabled={Boolean(busyAction)}
            type="button"
            onClick={() => void backupDatabase()}
          >
            <HugeiconsIcon icon={Download01Icon} size={15} />
            {t('settings.data.backupDatabase')}
          </Button>
          <Button
            className={
              busyAction === 'restore-db'
                ? 'action-button data-restore-action is-loading'
                : 'action-button data-restore-action'
            }
            disabled={Boolean(busyAction)}
            type="button"
            variant="secondary"
            onClick={() => dispatch({ type: 'confirmRequested', action: 'restore-db' })}
          >
            <HugeiconsIcon icon={Upload01Icon} size={15} />
            {t('settings.data.restoreDatabase')}
          </Button>
        </div>
      </SettingsGroup>

      {status ? <p className="data-management-status">{status}</p> : null}
      {confirmDialog ? (
        <SettingsConfirmDialog
          cancelLabel={t('settings.confirm.cancel')}
          confirmLabel={confirmDialog.confirmLabel}
          description={confirmDialog.description}
          open
          title={confirmDialog.title}
          onCancel={() => dispatch({ type: 'confirmDismissed' })}
          onConfirm={() => {
            if (confirmAction === 'clear-browser-capture') void clearBrowserCaptureSession();
            if (confirmAction === 'clear-log') void clearLog();
            if (confirmAction === 'restore-db') void restoreDatabase();
            if (confirmAction === 'restore-full') void restoreDatabase(true);
          }}
        />
      ) : null}
    </SettingsPage>
  );
}

function FullBackupReceiptCard({
  busy,
  language,
  receipt,
}: {
  busy: boolean;
  language: string;
  receipt: FullBackupReceipt | null;
}) {
  const { t } = useTranslation();
  const folderName = receipt ? backupFolderName(receipt.filePath) : '';
  const completedLabel = receipt
    ? new Intl.DateTimeFormat(language, {
        dateStyle: 'medium',
        timeStyle: 'short',
      }).format(receipt.completedAt)
    : '';
  const ready = !busy && receipt !== null;

  return (
    <div
      key={ready ? `ready-${receipt.sweepId}` : 'busy'}
      className={`data-backup-receipt${ready ? ' is-ready' : ' is-busy'}`}
      role="status"
      aria-live="polite"
    >
      {ready ? <span className="data-backup-receipt-sweep" aria-hidden="true" /> : null}
      <div className="data-backup-receipt-head">
        <strong>
          {busy ? t('settings.data.fullBackupBusy') : t('settings.data.fullBackupDone')}
        </strong>
        {ready ? <span className="data-backup-receipt-time">{completedLabel}</span> : null}
      </div>
      <dl className="data-backup-receipt-rows">
        <div className="data-backup-receipt-row" data-reveal-order="3">
          <dt>{t('settings.data.fullBackupReceipt.scope')}</dt>
          <dd>{t('settings.data.fullBackupReceipt.scopeValue')}</dd>
        </div>
        {receipt ? (
          <>
            <div className="data-backup-receipt-row" data-reveal-order="2">
              <dt>{t('settings.data.fullBackupReceipt.folder')}</dt>
              <dd className="is-mono">{folderName}</dd>
            </div>
            <div className="data-backup-receipt-row" data-reveal-order="1">
              <dt>{t('settings.data.fullBackupReceipt.path')}</dt>
              <dd className="is-mono">{receipt.filePath}</dd>
            </div>
          </>
        ) : null}
      </dl>
    </div>
  );
}

function backupFolderName(filePath: string) {
  const parts = filePath.split(/[/\\]+/).filter(Boolean);
  return parts.at(-1) || filePath;
}

function DataPathRow({
  icon,
  label,
  path,
  onOpen,
}: {
  icon: React.ReactNode;
  label: string;
  path: string;
  onOpen: () => void;
}) {
  const { t } = useTranslation();
  const openLabel = t('settings.data.openPath', { label });
  return (
    <SettingsRow
      leading={icon}
      title={label}
      description={
        path ? (
          <MiddleEllipsisText as="code" className="settings-path" mode="path" value={path} />
        ) : (
          <code className="settings-path">{t('settings.data.loading')}</code>
        )
      }
    >
      {path ? <CopyIconButton label={t('settings.data.copyPath', { label })} value={path} /> : null}
      <ReaderTooltip content={openLabel} disabled={!path}>
        <button
          aria-label={openLabel}
          className="settings-icon-button"
          disabled={!path}
          type="button"
          onClick={onOpen}
        >
          <HugeiconsIcon icon={FolderOpenIcon} size={16} />
        </button>
      </ReaderTooltip>
    </SettingsRow>
  );
}

function dataManagementErrorMessage(error: unknown, t: ReturnType<typeof useTranslation>['t']) {
  const message = error instanceof Error ? error.message : '';
  const errorKey = dataManagementErrorKey(message);
  return errorKey ? t(errorKey) : message || t('settings.data.errorFallback');
}

function dataManagementErrorKey(message: string) {
  if (!/^DATA_MANAGEMENT_[A-Z_]+$/.test(message)) return '';
  return `settings.data.errors.${message
    .replace(/^DATA_MANAGEMENT_/, '')
    .toLowerCase()
    .replace(/_([a-z])/g, (_, letter: string) => letter.toUpperCase())}`;
}

function isToastDataAction(action: string) {
  return [
    'clear-browser-capture',
    'clear-log',
    'backup-db',
    'restore-db',
    'backup-full',
    'restore-full',
  ].includes(action);
}

function dataActionErrorToastTitleKey(action: string) {
  if (action === 'clear-browser-capture')
    return 'settings.data.toast.clearBrowserCaptureFailedTitle';
  if (action === 'clear-log') return 'settings.data.toast.clearLogFailedTitle';
  if (action === 'backup-full') return 'settings.data.fullBackupFailed';
  if (action === 'restore-full') return 'settings.data.fullRestoreFailed';
  if (action === 'backup-db') return 'settings.data.toast.backupFailedTitle';
  return 'settings.data.toast.restoreFailedTitle';
}
