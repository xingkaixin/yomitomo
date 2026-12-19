import { HugeiconsIcon } from '@hugeicons/react';
import {
  ArrowDown01Icon,
  ArrowRight01Icon,
  BookOpen01Icon,
  Bug01Icon,
  Cancel01Icon,
  Download01Icon,
  File01Icon,
  LinkSquare01Icon,
  Message01Icon,
  PackageIcon,
  PlayIcon,
  Refresh01Icon,
  Tag01Icon,
} from '@hugeicons/core-free-icons';
import React, { useMemo, useReducer } from 'react';
import { queryOptions, useQuery, useQueryClient } from '@tanstack/react-query';
import thirdPartyNoticesRaw from '../../../../../../THIRD_PARTY_NOTICES.md?raw';
import { Button } from '../components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogTitle,
} from '../components/ui/dialog';
import { IconButton } from '../components/ui/icon-button';
import { SearchInput } from '../components/ui/search-input';
import {
  SettingsGroup,
  SettingsPage,
  SettingsRow,
  SettingsRowCopy,
  SettingsRowDescriptionTooltip,
  SettingsToggle,
} from '../settings/app-settings-kit';
import { appToast } from './app-toast';
import { normalizeUiLanguage, type AppSettingsPatch, type DesktopStore } from '@yomitomo/shared';
import type { AppUpdateState } from '../../../app-update-types';
import { useTranslation } from 'react-i18next';
import { getDesktopApi } from './app-desktop-api';
import { appUpdateStateQuery, useAppUpdateState } from './use-app-update-state';

type LicensePackage = {
  name: string;
  versions: string;
  license: string;
  homepage: string;
};

const githubUrl = 'https://github.com/xingkaixin/yomitomo';
const homepageUrl = 'https://yomitomo.app';
const feedbackUrl = 'https://github.com/xingkaixin/yomitomo/issues';
const thirdPartyPackages = parseThirdPartyNotices(thirdPartyNoticesRaw);
type AppT = ReturnType<typeof useTranslation>['t'];

const appInfoQuery = queryOptions({
  queryKey: ['app', 'info'],
  queryFn: () => getDesktopApi().app.getInfo(),
});

type AboutSettingsState = {
  devResetDone: boolean;
  developerModeSaving: boolean;
  licensesOpen: boolean;
};

type AboutSettingsEvent =
  | { type: 'afterUpdateSimulated' }
  | { type: 'developerModeSaveFinished' }
  | { type: 'developerModeSaveStarted' }
  | { type: 'licensesClosed' }
  | { type: 'licensesOpened' };

function aboutSettingsReducer(
  state: AboutSettingsState,
  event: AboutSettingsEvent,
): AboutSettingsState {
  switch (event.type) {
    case 'afterUpdateSimulated':
      return { ...state, devResetDone: true };
    case 'developerModeSaveFinished':
      return { ...state, developerModeSaving: false };
    case 'developerModeSaveStarted':
      return { ...state, developerModeSaving: true };
    case 'licensesClosed':
      return { ...state, licensesOpen: false };
    case 'licensesOpened':
      return { ...state, licensesOpen: true };
  }
}

type LicensesDialogState = { expandedPackage: string; query: string };

type LicensesDialogEvent =
  | { type: 'packageToggled'; packageKey: string }
  | { type: 'queryChanged'; query: string };

function licensesDialogReducer(
  state: LicensesDialogState,
  event: LicensesDialogEvent,
): LicensesDialogState {
  switch (event.type) {
    case 'packageToggled':
      return {
        ...state,
        expandedPackage: state.expandedPackage === event.packageKey ? '' : event.packageKey,
      };
    case 'queryChanged':
      return { ...state, query: event.query };
  }
}

// 开发用：注入「发现新版本」状态，无需重启。
// manual 走更新前弹窗（A 场景）；auto 只点亮常驻入口、不弹窗（自动检查场景）。
async function handleSimulatePreUpdate() {
  await getDesktopApi().updates.simulateAvailable('manual');
}

async function handleSimulateAutoUpdate() {
  await getDesktopApi().updates.simulateAvailable('auto');
}

export function AboutSettings({
  onStartOnboarding = () => undefined,
  settings = {},
  onStoreUpdated = () => undefined,
}: {
  onStartOnboarding?: () => void;
  settings?: AppSettingsPatch;
  onStoreUpdated?: (store: DesktopStore) => void;
}) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const desktopVersion = useQuery(appInfoQuery).data?.desktopVersion ?? '';
  const updateState = useAppUpdateState();
  const [{ devResetDone, developerModeSaving, licensesOpen }, dispatch] = useReducer(
    aboutSettingsReducer,
    { devResetDone: false, developerModeSaving: false, licensesOpen: false },
  );

  async function handleUpdateAction() {
    const action = updateAction(updateState, t);
    const nextState = await getDesktopApi().updates[action.method]();
    queryClient.setQueryData(appUpdateStateQuery.queryKey, nextState);
    if (action.method === 'check' && nextState.status === 'not-available') {
      appToast.success(t('about.updateToast.notAvailableTitle'), {
        description: t('about.updateToast.notAvailableDescription'),
      });
    }
  }

  async function toggleDeveloperMode() {
    dispatch({ type: 'developerModeSaveStarted' });
    try {
      const nextStore = await getDesktopApi().store.saveSettings({
        ...settings,
        developerModeEnabled: !settings.developerModeEnabled,
      });
      onStoreUpdated(nextStore);
    } finally {
      dispatch({ type: 'developerModeSaveFinished' });
    }
  }

  // 开发用：开发环境没有真实更新链路，把 lastSeenVersion 重置为旧值，
  // 重启后即可命中「更新后弹窗」判定，预览 B 场景效果。
  async function handleSimulateUpdate() {
    const nextStore = await getDesktopApi().store.saveSettings({
      ...settings,
      lastSeenVersion: '0.0.0',
    });
    onStoreUpdated(nextStore);
    dispatch({ type: 'afterUpdateSimulated' });
  }

  const updateCopy = updateStateCopy(updateState, t);
  const updateButton = updateAction(updateState, t);
  const developerModeEnabled = Boolean(settings.developerModeEnabled);
  const resourceUrls = localizedResourceUrls(settings.uiLanguage);

  const resourceRows: Array<{
    icon: React.ReactNode;
    title: string;
    description: string;
    label: string;
    actionIcon: React.ReactNode;
    onAction: () => void;
  }> = [
    {
      icon: <HugeiconsIcon icon={File01Icon} size={18} />,
      title: t('about.releaseNotes.title'),
      description: t('about.releaseNotes.description'),
      label: t('about.releaseNotes.label'),
      actionIcon: <HugeiconsIcon icon={LinkSquare01Icon} size={16} />,
      onAction: () => openExternal(resourceUrls.releaseNotes),
    },
    {
      icon: <HugeiconsIcon icon={BookOpen01Icon} size={18} />,
      title: t('about.docs.title'),
      description: t('about.docs.description'),
      label: t('about.docs.label'),
      actionIcon: <HugeiconsIcon icon={LinkSquare01Icon} size={16} />,
      onAction: () => openExternal(resourceUrls.docs),
    },
    {
      icon: <HugeiconsIcon icon={LinkSquare01Icon} size={18} />,
      title: t('about.github.title'),
      description: t('about.github.description'),
      label: t('about.github.label'),
      actionIcon: <HugeiconsIcon icon={LinkSquare01Icon} size={16} />,
      onAction: () => openExternal(githubUrl),
    },
    {
      icon: <HugeiconsIcon icon={LinkSquare01Icon} size={18} />,
      title: t('about.website.title'),
      description: t('about.website.description'),
      label: t('about.website.label'),
      actionIcon: <HugeiconsIcon icon={LinkSquare01Icon} size={16} />,
      onAction: () => openExternal(resourceUrls.homepage),
    },
    {
      icon: <HugeiconsIcon icon={Message01Icon} size={18} />,
      title: t('about.feedback.title'),
      description: t('about.feedback.description'),
      label: t('about.feedback.label'),
      actionIcon: <HugeiconsIcon icon={LinkSquare01Icon} size={16} />,
      onAction: () => openExternal(feedbackUrl),
    },
    {
      icon: <HugeiconsIcon icon={PackageIcon} size={18} />,
      title: t('about.licenses.title'),
      description: t('about.licenses.description', { count: thirdPartyPackages.length }),
      label: t('about.licenses.label'),
      actionIcon: <HugeiconsIcon icon={ArrowRight01Icon} size={16} />,
      onAction: () => dispatch({ type: 'licensesOpened' }),
    },
  ];

  return (
    <SettingsPage
      trail={[t('about.trailSettings'), t('about.trailAbout')]}
      description={t('about.description')}
    >
      <SettingsGroup label={t('about.versionGroup')}>
        <SettingsRow
          leading={<HugeiconsIcon icon={Tag01Icon} size={18} />}
          title={
            <>
              {t('about.desktop')}{' '}
              <span className="settings-version-tag">{formatVersion(desktopVersion, t)}</span>
            </>
          }
          description={updateCopy}
        >
          <Button
            className={
              updateButton.busy
                ? 'action-button about-update-action is-loading'
                : 'action-button about-update-action'
            }
            disabled={updateButton.disabled}
            type="button"
            onClick={handleUpdateAction}
          >
            {updateButton.icon}
            {updateButton.label}
          </Button>
        </SettingsRow>
        {import.meta.env.DEV ? (
          <div className="settings-row about-update-dev">
            <Button className="action-button" type="button" onClick={handleSimulateUpdate}>
              {t('about.dev.simulateAfter')}
            </Button>
            <Button className="action-button" type="button" onClick={handleSimulatePreUpdate}>
              {t('about.dev.simulateBefore')}
            </Button>
            <Button className="action-button" type="button" onClick={handleSimulateAutoUpdate}>
              {t('about.dev.simulateAuto')}
            </Button>
            <p className="about-update-status">
              {devResetDone ? t('about.dev.resetDone') : t('about.dev.hint')}
            </p>
          </div>
        ) : null}
      </SettingsGroup>

      <SettingsGroup label={t('about.resourcesGroup')}>
        {resourceRows.map((row) => (
          <SettingsRowDescriptionTooltip description={row.description} key={row.title}>
            <button
              aria-label={`${row.label}. ${row.description}`}
              className="settings-row settings-row-button about-resource-row"
              type="button"
              onClick={row.onAction}
            >
              <span className="settings-row-leading">{row.icon}</span>
              <SettingsRowCopy
                title={row.title}
                description={row.description}
                infoMode="decorative"
              />
              <div className="settings-row-control">{row.actionIcon}</div>
            </button>
          </SettingsRowDescriptionTooltip>
        ))}
      </SettingsGroup>

      <SettingsGroup label={t('about.advancedGroup')}>
        <SettingsRow
          leading={<HugeiconsIcon icon={PlayIcon} size={18} />}
          title={t('about.onboarding.title')}
          description={t('about.onboarding.description')}
        >
          <Button
            className="action-button about-link-action"
            type="button"
            onClick={onStartOnboarding}
          >
            {t('about.onboarding.action')}
            <HugeiconsIcon icon={PlayIcon} size={15} />
          </Button>
        </SettingsRow>
        <SettingsRow
          leading={<HugeiconsIcon icon={Bug01Icon} size={18} />}
          title={t('about.developerMode.title')}
          description={t('about.developerMode.description')}
        >
          <SettingsToggle
            checked={developerModeEnabled}
            disabled={developerModeSaving}
            label={t('about.developerMode.label')}
            onChange={toggleDeveloperMode}
          />
        </SettingsRow>
      </SettingsGroup>

      {licensesOpen ? (
        <OpenSourceLicensesDialog onClose={() => dispatch({ type: 'licensesClosed' })} />
      ) : null}
    </SettingsPage>
  );
}

function OpenSourceLicensesDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  const [{ expandedPackage, query }, dispatch] = useReducer(licensesDialogReducer, {
    expandedPackage: '',
    query: '',
  });
  const visiblePackages = useMemo(() => {
    const needle = query.trim().toLowerCase();
    if (!needle) return thirdPartyPackages;
    return thirdPartyPackages.filter((item) =>
      [item.name, item.versions, item.license].some((value) =>
        value.toLowerCase().includes(needle),
      ),
    );
  }, [query]);

  return (
    <Dialog open onOpenChange={(nextOpen) => !nextOpen && onClose()}>
      <DialogPortal>
        <DialogOverlay className="license-dialog-overlay">
          <DialogContent className="license-dialog">
            <header>
              <div>
                <DialogTitle id="license-dialog-title">{t('about.licenses.title')}</DialogTitle>
                <DialogDescription>
                  {t('about.licenses.dialogDescription', { count: thirdPartyPackages.length })}
                </DialogDescription>
              </div>
              <IconButton
                aria-label={t('about.licenses.close')}
                className="license-dialog-close"
                onClick={onClose}
              >
                <HugeiconsIcon icon={Cancel01Icon} size={20} />
              </IconButton>
            </header>

            <SearchInput
              containerClassName="license-search"
              iconSize={17}
              label={t('about.licenses.searchLabel')}
              labelHidden
              placeholder={t('about.licenses.searchPlaceholder')}
              value={query}
              onChange={(event) => dispatch({ type: 'queryChanged', query: event.target.value })}
            />

            <div className="license-list" role="list">
              <article className="license-package is-source" role="listitem">
                <div className="license-package-row">
                  <HugeiconsIcon icon={PackageIcon} size={16} />
                  <strong>Yomitomo</strong>
                  <em>{t('about.licenses.source')}</em>
                  <span>MIT</span>
                </div>
              </article>
              {visiblePackages.map((item) => {
                const packageKey = licensePackageKey(item);
                const expanded = expandedPackage === packageKey;
                return (
                  <article className="license-package" key={packageKey} role="listitem">
                    <button
                      aria-expanded={expanded}
                      className="license-package-row"
                      type="button"
                      onClick={() => dispatch({ type: 'packageToggled', packageKey })}
                    >
                      {expanded ? (
                        <HugeiconsIcon icon={ArrowDown01Icon} size={16} />
                      ) : (
                        <HugeiconsIcon icon={ArrowRight01Icon} size={16} />
                      )}
                      <strong>{item.name}</strong>
                      <em>{item.versions}</em>
                      <span>{item.license}</span>
                    </button>
                    {expanded ? (
                      <div className="license-package-detail">
                        <dl>
                          <div>
                            <dt>{t('about.licenses.package')}</dt>
                            <dd>{item.name}</dd>
                          </div>
                          <div>
                            <dt>{t('about.licenses.version')}</dt>
                            <dd>{item.versions}</dd>
                          </div>
                          <div>
                            <dt>{t('about.licenses.license')}</dt>
                            <dd>{item.license}</dd>
                          </div>
                        </dl>
                        {item.homepage ? (
                          <Button
                            className="action-button about-link-action"
                            type="button"
                            variant="secondary"
                            onClick={() => openExternal(item.homepage)}
                          >
                            Homepage
                            <HugeiconsIcon icon={LinkSquare01Icon} size={15} />
                          </Button>
                        ) : null}
                      </div>
                    ) : null}
                  </article>
                );
              })}
            </div>
          </DialogContent>
        </DialogOverlay>
      </DialogPortal>
    </Dialog>
  );
}

function formatVersion(version: string, t: AppT) {
  return version ? `v${version}` : t('about.loading');
}

function localizedResourceUrls(language: unknown) {
  const normalized = normalizeUiLanguage(language);
  const prefix = normalized === 'zh-CN' ? '' : `/${normalized}`;

  return {
    homepage: `${homepageUrl}${prefix}/?utm_source=desktop-app`,
    docs: `${homepageUrl}${prefix}/docs/?utm_source=desktop-app`,
    releaseNotes: `${homepageUrl}${prefix}/changelogs/?utm_source=desktop-app`,
  };
}

function updateAction(
  state: AppUpdateState | null,
  t: AppT,
): {
  label: string;
  method: 'check' | 'download' | 'install';
  disabled: boolean;
  busy: boolean;
  icon: React.ReactNode;
} {
  if (!state) {
    return {
      label: t('about.updateAction.check'),
      method: 'check',
      disabled: true,
      busy: false,
      icon: <HugeiconsIcon icon={Refresh01Icon} size={15} />,
    };
  }

  if (state.status === 'available') {
    return {
      label: t('about.updateAction.download'),
      method: 'download',
      disabled: false,
      busy: false,
      icon: <HugeiconsIcon icon={Download01Icon} size={15} />,
    };
  }

  if (state.status === 'download-error') {
    return {
      label: t('about.updateAction.retryDownload'),
      method: 'download',
      disabled: false,
      busy: false,
      icon: <HugeiconsIcon icon={Download01Icon} size={15} />,
    };
  }

  if (state.status === 'downloaded') {
    return {
      label: t('about.updateAction.install'),
      method: 'install',
      disabled: false,
      busy: false,
      icon: <HugeiconsIcon icon={Refresh01Icon} size={15} />,
    };
  }

  const busy = state.status === 'checking' || state.status === 'downloading';
  return {
    label:
      state.status === 'downloading'
        ? `${Math.round(state.progress?.percent || 0)}%`
        : t('about.updateAction.check'),
    method: 'check',
    disabled: busy || state.status === 'unsupported',
    busy,
    icon: <HugeiconsIcon icon={Refresh01Icon} size={15} />,
  };
}

function updateStateCopy(state: AppUpdateState | null, t: AppT) {
  if (!state) return t('about.updateState.loading');

  if (state.status === 'checking') return t('about.updateState.checking');
  if (state.status === 'available') {
    return t('about.updateState.available', {
      version: formatVersion(state.availableVersion || '', t),
    });
  }
  if (state.status === 'not-available') return t('about.updateState.notAvailable');
  if (state.status === 'downloading') {
    return t('about.updateState.downloading', {
      percent: Math.round(state.progress?.percent || 0),
    });
  }
  if (state.status === 'download-error') return t('about.updateState.downloadError');
  if (state.status === 'downloaded') return t('about.updateState.downloaded');
  if (state.status === 'error') {
    return updateStateMessage(state.message, t) || t('about.updateState.error');
  }
  if (state.status === 'unsupported') {
    return updateStateMessage(state.message, t) || t('about.updateState.unsupported');
  }
  return t('about.updateState.idle');
}

function updateStateMessage(message: string | undefined, t: AppT) {
  if (!message) return '';
  if (!/^UPDATE_[A-Z_]+$/.test(message)) return message;
  return t(`about.updateState.errors.${updateStateErrorKey(message)}`, { defaultValue: '' });
}

function updateStateErrorKey(message: string) {
  return message
    .replace(/^UPDATE_/, '')
    .toLowerCase()
    .replace(/_([a-z])/g, (_, char: string) => char.toUpperCase());
}

function licensePackageKey(item: LicensePackage) {
  return [item.name, item.versions, item.license].join('::');
}

function openExternal(url: string) {
  void getDesktopApi().app.openUrl(url);
}

function parseThirdPartyNotices(raw: string): LicensePackage[] {
  return raw
    .split('\n')
    .map((line) => line.trim())
    .filter(
      (line) => line.startsWith('| ') && !line.includes('| Package |') && !line.includes('| --- |'),
    )
    .map(parsePackageRow)
    .filter((item): item is LicensePackage => Boolean(item));
}

function parsePackageRow(line: string): LicensePackage | null {
  const cells = line
    .slice(1, -1)
    .split('|')
    .map((cell) => cell.trim());
  if (cells.length !== 4) return null;
  return {
    name: cells[0] || '',
    versions: cells[1] || '',
    license: cells[2] || '',
    homepage: markdownLinkUrl(cells[3]),
  };
}

function markdownLinkUrl(value: string) {
  return value.match(/\((https?:\/\/[^)]+)\)/)?.[1] || '';
}
