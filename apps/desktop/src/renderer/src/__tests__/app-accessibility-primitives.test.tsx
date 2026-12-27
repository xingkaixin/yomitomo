// @vitest-environment jsdom

import React, { useState } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  LlmProvider,
  PublicAgent,
  ResolvedAppSettings,
  ThemePreference,
} from '@yomitomo/shared';
import { ReaderTooltipProvider } from '@yomitomo/reader-ui/reader-component-primitives';
import { AddThoughtDialog } from '../annotation-discussion/app-annotation-discussion-add-dialog';
import { initializeAppI18n } from '../i18n/app-i18n';
import {
  LibraryImportControls,
  useLibraryImportDialogs,
} from '../reading-library/app-reading-library-imports';
import { TextImportDialog } from '../reading-library/app-reading-library-text-import';
import { createDesktopStore } from '../shell/app-desktop-store';
import { AppSessionStoreProvider, createAppSessionStore } from '../shell/app-session';
import { ReadingStatsPanel } from '../reading-stats/app-reading-stats';
import type { ProviderDraft } from '../settings/app-settings';
import { GeneralSettings } from '../settings/app-settings-general-panel';
import { ProviderList } from '../settings/app-settings-provider-list';
import { ProviderModelFields } from '../settings/app-settings-provider-model-fields';
import type { SaveableDraft } from '../settings/settings-draft-saver';
import { ThemeSelector } from '../theme/app-theme-selector';
import { renderWithQueryClient } from './query-test-utils';

beforeEach(() => {
  initializeAppI18n('zh-CN');
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function createProvider(overrides: Partial<LlmProvider> = {}): LlmProvider {
  const now = '2026-05-12T08:00:00.000Z';
  return {
    id: 'provider_1',
    name: 'OpenAI',
    type: 'openai-chat',
    baseUrl: 'https://api.openai.com/v1',
    apiKey: 'sk-test',
    modelName: 'gpt-4.1',
    modelNames: ['gpt-4.1', 'custom-model'],
    logo: 'openai.png',
    createdAt: now,
    updatedAt: now,
    ...overrides,
  };
}

function createProviderDraft(overrides: Partial<ProviderDraft> = {}): ProviderDraft {
  return {
    id: 'provider_1',
    name: 'OpenAI',
    type: 'openai-chat',
    baseUrl: 'https://api.openai.com/v1',
    apiKey: 'sk-test',
    modelName: 'gpt-4.1',
    modelNames: ['gpt-4.1', 'custom-model'],
    modelInputMode: 'list',
    logo: 'openai.png',
    ...overrides,
  };
}

function ProviderModelFieldsHarness() {
  const [draft, setDraft] = useState<ProviderDraft>(() => createProviderDraft());

  return (
    <ProviderModelFields
      draft={draft}
      modelError=""
      modelLoading={false}
      modelNotice=""
      presetModels={['gpt-4.1']}
      visibleModels={draft.modelNames ?? []}
      onChange={setDraft}
      onFetchModels={vi.fn()}
    />
  );
}

describe('ProviderList accessibility', () => {
  it('renders CreateProviderCard as a native button and avoids nested interactive controls inside ProviderCard', async () => {
    const provider = createProvider();
    const onClone = vi.fn();
    const onCreate = vi.fn();
    const onDelete = vi.fn();
    const onEdit = vi.fn();

    const { container } = render(
      <ProviderList
        providers={[provider]}
        usedProviderIds={new Set([provider.id])}
        onClone={onClone}
        onCreate={onCreate}
        onDelete={onDelete}
        onEdit={onEdit}
      />,
    );

    expect(container.querySelector('[role="button"]')).toBeNull();
    expect(container.querySelector('button button')).toBeNull();

    const createButton = screen.getByRole('button', { name: '新增模型供应商' });
    expect(createButton.tagName).toBe('BUTTON');
    fireEvent.click(createButton);
    expect(onCreate).toHaveBeenCalledTimes(1);

    const editButton = screen.getByRole('button', { name: 'OpenAI' });
    const menuButton = screen.getByRole('button', { name: '打开OpenAI设置菜单' });
    expect(editButton.tagName).toBe('BUTTON');
    expect(menuButton.tagName).toBe('BUTTON');
    expect(editButton.contains(menuButton)).toBe(false);
    expect(menuButton.contains(editButton)).toBe(false);

    fireEvent.click(editButton);
    expect(onEdit).toHaveBeenCalledWith(provider);

    fireEvent.click(menuButton);
    const deleteMenuItem = await screen.findByRole('menuitem', { name: '删除模型供应商：OpenAI' });
    fireEvent.click(deleteMenuItem);

    const confirmDialog = await screen.findByRole('dialog');
    expect(confirmDialog.closest('button')).toBeNull();
    fireEvent.click(within(confirmDialog).getByRole('button', { name: '删除供应商' }));
    expect(onDelete).toHaveBeenCalledWith(provider.id);
  });
});

describe('ProviderModelFields accessibility', () => {
  it('uses a popover semantic list of sibling buttons and restores focus to trigger on Escape', async () => {
    render(<ProviderModelFieldsHarness />);

    const trigger = screen.getByRole('button', { name: '模型' });
    expect(trigger.getAttribute('role')).toBeNull();
    expect(trigger.getAttribute('aria-haspopup')).not.toBe('listbox');

    fireEvent.click(trigger);

    const list = await screen.findByRole('list', { name: '模型' });
    expect(document.querySelector('[role="listbox"]')).toBeNull();
    expect(document.querySelector('[role="option"]')).toBeNull();

    const items = within(list).getAllByRole('listitem');
    expect(items).toHaveLength(2);

    const presetRowButtons = within(items[0]).getAllByRole('button');
    expect(presetRowButtons).toHaveLength(2);
    expect(presetRowButtons[0].getAttribute('aria-pressed')).toBe('true');
    expect(presetRowButtons[1].getAttribute('aria-label')).toContain('gpt-4.1');
    expect(presetRowButtons[0].contains(presetRowButtons[1])).toBe(false);

    const customRowButtons = within(items[1]).getAllByRole('button');
    expect(customRowButtons).toHaveLength(3);
    expect(customRowButtons[0].getAttribute('aria-pressed')).toBe('false');
    expect(customRowButtons[1].getAttribute('aria-label')).toContain('custom-model');
    expect(customRowButtons[2].getAttribute('aria-label')).toContain('custom-model');
    expect(customRowButtons[0].contains(customRowButtons[1])).toBe(false);
    expect(customRowButtons[0].contains(customRowButtons[2])).toBe(false);

    fireEvent.click(customRowButtons[1]);
    const customInput = screen.getByLabelText('自定义模型名称');
    expect((customInput as HTMLInputElement).value).toBe('custom-model');
    fireEvent.keyDown(customInput, { key: 'Escape' });
    expect((customInput as HTMLInputElement).value).toBe('');
    expect(screen.getByRole('list', { name: '模型' })).toBeTruthy();

    fireEvent.keyDown(customInput, { key: 'Escape' });
    await waitFor(() => {
      expect(screen.queryByRole('list', { name: '模型' })).toBeNull();
    });
    expect(document.activeElement).toBe(trigger);
  });
});

describe('TextImportDialog tabs accessibility', () => {
  it('exposes ARIA tablist/tabpanel linkages, roving tabIndex, and arrow/Home/End navigation', async () => {
    render(
      <TextImportDialog
        onBusyChange={vi.fn()}
        onClose={vi.fn()}
        onCommit={vi.fn(async () => {})}
      />,
    );

    const tablist = screen.getByRole('tablist');
    const [pasteTab, uploadTab] = within(tablist).getAllByRole('tab');

    expect(pasteTab.getAttribute('aria-selected')).toBe('true');
    expect(pasteTab.tabIndex).toBe(0);
    expect(uploadTab.getAttribute('aria-selected')).toBe('false');
    expect(uploadTab.tabIndex).toBe(-1);

    const initialPanel = screen.getByRole('tabpanel');
    expect(pasteTab.getAttribute('aria-controls')).toBe(initialPanel.id);
    expect(initialPanel.getAttribute('aria-labelledby')).toBe(pasteTab.id);

    pasteTab.focus();
    fireEvent.keyDown(pasteTab, { key: 'ArrowRight' });
    await waitFor(() => {
      expect(uploadTab.getAttribute('aria-selected')).toBe('true');
      expect(uploadTab.tabIndex).toBe(0);
      expect(pasteTab.getAttribute('aria-selected')).toBe('false');
      expect(pasteTab.tabIndex).toBe(-1);
      expect(document.activeElement).toBe(uploadTab);
    });

    const uploadPanel = screen.getByRole('tabpanel');
    expect(uploadTab.getAttribute('aria-controls')).toBe(uploadPanel.id);
    expect(uploadPanel.getAttribute('aria-labelledby')).toBe(uploadTab.id);
    expect(document.getElementById('library-text-import-file')).not.toBeNull();

    fireEvent.keyDown(uploadTab, { key: 'Home' });
    await waitFor(() => {
      expect(pasteTab.getAttribute('aria-selected')).toBe('true');
      expect(document.activeElement).toBe(pasteTab);
    });

    fireEvent.keyDown(pasteTab, { key: 'End' });
    await waitFor(() => {
      expect(uploadTab.getAttribute('aria-selected')).toBe('true');
      expect(document.activeElement).toBe(uploadTab);
    });

    fireEvent.keyDown(uploadTab, { key: 'ArrowLeft' });
    await waitFor(() => {
      expect(pasteTab.getAttribute('aria-selected')).toBe('true');
      expect(document.activeElement).toBe(pasteTab);
    });
  });

  it('focuses the URL input and paste textarea when opening import dialogs from the add menu', async () => {
    const store = createAppSessionStore(createDesktopStore());
    function ImportMenuHarness() {
      const importDialogs = useLibraryImportDialogs({
        settings: createResolvedAppSettings(),
        onImportArticleUrl: vi.fn(),
        onImportEbookFile: vi.fn(),
        onImportPdfFile: vi.fn(),
        onCommitTextImport: vi.fn(),
        onOpenArticle: vi.fn(),
      });
      return (
        <>
          <LibraryImportControls
            onAddWebArticle={importDialogs.openArticleImport}
            onAddEbook={importDialogs.openEbookImport}
            onAddPdf={importDialogs.openPdfImport}
            onAddText={importDialogs.openTextImport}
          />
          {importDialogs.dialogs}
        </>
      );
    }

    render(
      <AppSessionStoreProvider store={store}>
        <ImportMenuHarness />
      </AppSessionStoreProvider>,
    );

    const addTrigger = screen.getByRole('button', { name: '添加内容' });
    fireEvent.click(addTrigger);
    fireEvent.click(await screen.findByRole('menuitem', { name: '添加网页文章' }));

    const urlInput = await screen.findByRole('textbox', { name: '网页地址' });
    await waitFor(() => expect(document.activeElement).toBe(urlInput));

    fireEvent.click(screen.getByRole('button', { name: '关闭网页文章导入' }));
    await waitFor(() => expect(screen.queryByRole('textbox', { name: '网页地址' })).toBeNull());

    fireEvent.click(addTrigger);
    fireEvent.click(await screen.findByRole('menuitem', { name: '文本文件' }));

    const pasteTextarea = await screen.findByRole('textbox', { name: '文本内容' });
    await waitFor(() => expect(document.activeElement).toBe(pasteTextarea));
  });
});

function ThemeSelectorHarness() {
  const [preference, setPreference] = useState<ThemePreference>('system');
  return (
    <ReaderTooltipProvider>
      <ThemeSelector themePreference={preference} onSelectThemePreference={setPreference} />
    </ReaderTooltipProvider>
  );
}

describe('ThemeSelector tooltip and keyboard accessibility', () => {
  it('opens a dismissible ReaderTooltip on focus and preserves arrow-key radio navigation', async () => {
    render(<ThemeSelectorHarness />);

    const radiogroup = screen.getByRole('radiogroup', { name: '主题' });
    const [systemRadio, lightRadio, darkRadio] = within(radiogroup).getAllByRole('radio');

    systemRadio.focus();
    fireEvent.focus(systemRadio);
    await waitFor(() => {
      const popup = document.querySelector('.reader-tooltip-content');
      expect(popup?.textContent).toBe('跟随系统');
    });

    fireEvent.keyDown(document, { key: 'Escape' });
    await waitFor(() => {
      expect(document.querySelector('.reader-tooltip-content')).toBeNull();
    });
    expect(document.activeElement).toBe(systemRadio);

    fireEvent.keyDown(systemRadio, { key: 'ArrowRight' });
    expect(lightRadio.getAttribute('aria-checked')).toBe('true');
    expect(document.activeElement).toBe(lightRadio);

    fireEvent.keyDown(lightRadio, { key: 'ArrowDown' });
    expect(darkRadio.getAttribute('aria-checked')).toBe('true');
    expect(document.activeElement).toBe(darkRadio);

    fireEvent.keyDown(darkRadio, { key: 'ArrowLeft' });
    expect(lightRadio.getAttribute('aria-checked')).toBe('true');
    expect(document.activeElement).toBe(lightRadio);

    fireEvent.keyDown(lightRadio, { key: 'ArrowUp' });
    expect(systemRadio.getAttribute('aria-checked')).toBe('true');
    expect(document.activeElement).toBe(systemRadio);
  });
});

function createResolvedAppSettings(
  overrides: Partial<ResolvedAppSettings> = {},
): ResolvedAppSettings {
  return {
    uiLanguage: 'zh-CN',
    themeId: 'system',
    soundEffectsEnabled: true,
    soundEffectsVolume: 0.7,
    appLockEnabled: false,
    appLockLocked: false,
    appLockLockOnStartup: false,
    appLockShortcut: undefined,
    libraryPageSize: undefined,
    libraryContentSources: [],
    defaultProviderId: undefined,
    readingAssistantProviderId: undefined,
    reviewAssistantProviderId: undefined,
    bilingualTranslationProviderId: undefined,
    bilingualTranslationTargetLanguage: 'zh-CN',
    bilingualTranslationStyle: 'dashedLine',
    bilingualTranslationAiContextAware: true,
    messageSendShortcut: 'enter',
    selectionActionShortcuts: {
      copy: 'c',
      annotate: 'n',
      ask: 'a',
      readerChat: 'q',
    },
    saveArticleImages: true,
    readingMemoryRemoteConsent: false,
    telemetryEnabled: true,
    developerModeEnabled: false,
    logRetentionDays: 14,
    onboardingCompletedAt: undefined,
    lastSeenVersion: undefined,
    ...overrides,
  };
}

function GeneralSettingsHarness({
  onSave = vi.fn(),
}: {
  onSave?: (next: ResolvedAppSettings) => void;
}) {
  const [value, setValue] = useState<ResolvedAppSettings>(() => createResolvedAppSettings());
  const draft: SaveableDraft<ResolvedAppSettings> = {
    canSave: true,
    reset: setValue,
    save: async (override) => {
      const next = override ?? value;
      onSave(next);
      return next;
    },
    saveError: '',
    saveState: 'idle',
    update: setValue,
    value,
  };

  return <GeneralSettings draft={draft} />;
}

describe('GeneralSettings translation selects accessibility', () => {
  it('supports Base UI Select combobox semantics, Arrow/Home/End/Enter selection, and Escape focus return', async () => {
    const onSave = vi.fn();
    const { container } = render(<GeneralSettingsHarness onSave={onSave} />);

    const languageTrigger = screen.getByRole('combobox', { name: '双语翻译目标语言' });
    expect(languageTrigger.getAttribute('aria-expanded')).toBe('false');
    expect(languageTrigger.textContent).toContain('中文');

    languageTrigger.focus();
    fireEvent.keyDown(languageTrigger, { key: 'ArrowDown' });

    const languageListbox = await screen.findByRole('listbox');
    expect(languageTrigger.getAttribute('aria-expanded')).toBe('true');
    const languageControls = languageTrigger.getAttribute('aria-controls');
    expect(languageControls).toBeTruthy();
    expect(
      languageControls === languageListbox.id ||
        Boolean(
          languageControls && document.getElementById(languageControls)?.contains(languageListbox),
        ),
    ).toBe(true);

    const languageOptions = within(languageListbox).getAllByRole('option');
    expect(languageOptions).toHaveLength(3);

    fireEvent.keyDown(languageListbox, { key: 'End' });
    await waitFor(() => {
      expect(languageOptions[2].hasAttribute('data-highlighted')).toBe(true);
    });

    fireEvent.keyDown(languageListbox, { key: 'Home' });
    await waitFor(() => {
      expect(languageOptions[0].hasAttribute('data-highlighted')).toBe(true);
    });

    fireEvent.keyDown(languageListbox, { key: 'ArrowDown' });
    await waitFor(() => {
      expect(languageOptions[1].hasAttribute('data-highlighted')).toBe(true);
    });

    fireEvent.keyDown(languageOptions[1], { key: 'Enter' });
    await waitFor(() => {
      expect(screen.queryByRole('listbox')).toBeNull();
      expect(languageTrigger.getAttribute('aria-expanded')).toBe('false');
      expect(languageTrigger.textContent).toContain('英文');
      expect(document.activeElement).toBe(languageTrigger);
    });
    expect(onSave).toHaveBeenCalledWith(
      expect.objectContaining({ bilingualTranslationTargetLanguage: 'en' }),
    );

    const styleTrigger = screen.getByRole('combobox', { name: '译文样式' });
    expect(styleTrigger.getAttribute('aria-expanded')).toBe('false');
    expect(
      container.querySelector('.settings-translation-style-preview')?.getAttribute('data-style'),
    ).toBe('dashedLine');

    styleTrigger.focus();
    fireEvent.keyDown(styleTrigger, { key: 'ArrowDown' });

    const styleListbox = await screen.findByRole('listbox');
    expect(styleTrigger.getAttribute('aria-expanded')).toBe('true');

    fireEvent.keyDown(styleListbox, { key: 'Escape' });
    await waitFor(() => {
      expect(screen.queryByRole('listbox')).toBeNull();
      expect(styleTrigger.getAttribute('aria-expanded')).toBe('false');
      expect(document.activeElement).toBe(styleTrigger);
    });

    fireEvent.keyDown(styleTrigger, { key: 'ArrowDown' });
    const reopenedStyleListbox = await screen.findByRole('listbox');
    const styleOptions = within(reopenedStyleListbox).getAllByRole('option');
    expect(styleOptions).toHaveLength(5);

    fireEvent.keyDown(reopenedStyleListbox, { key: 'End' });
    await waitFor(() => {
      expect(styleOptions[4].hasAttribute('data-highlighted')).toBe(true);
    });

    fireEvent.keyDown(reopenedStyleListbox, { key: 'ArrowUp' });
    await waitFor(() => {
      expect(styleOptions[3].hasAttribute('data-highlighted')).toBe(true);
    });

    fireEvent.keyDown(styleOptions[3], { key: 'Enter' });
    await waitFor(() => {
      expect(screen.queryByRole('listbox')).toBeNull();
      expect(
        container.querySelector('.settings-translation-style-preview')?.getAttribute('data-style'),
      ).toBe('weakened');
      expect(document.activeElement).toBe(styleTrigger);
    });
    expect(onSave).toHaveBeenCalledWith(
      expect.objectContaining({ bilingualTranslationStyle: 'weakened' }),
    );
  });
});

describe('ReadingStatsPanel view tabs accessibility', () => {
  it('exposes ARIA tablist/tabpanel linkages, roving tabIndex, and Arrow/Home/End navigation while keeping SegmentedControl intact', async () => {
    renderWithQueryClient(<ReadingStatsPanel articles={[]} onRefresh={vi.fn()} />);

    const viewTablist = screen.getByRole('tablist', { name: '统计视图' });
    const [readingTab, usageTab] = within(viewTablist).getAllByRole('tab');

    expect(readingTab.getAttribute('aria-selected')).toBe('true');
    expect(readingTab.tabIndex).toBe(0);
    expect(usageTab.getAttribute('aria-selected')).toBe('false');
    expect(usageTab.tabIndex).toBe(-1);

    const readingPanel = screen.getByRole('tabpanel');
    expect(readingTab.getAttribute('aria-controls')).toBe(readingPanel.id);
    expect(readingPanel.getAttribute('aria-labelledby')).toBe(readingTab.id);
    expect(within(readingPanel).getByRole('tablist', { name: '统计来源' })).toBeTruthy();

    readingTab.focus();
    fireEvent.keyDown(readingTab, { key: 'ArrowRight' });
    await waitFor(() => {
      expect(usageTab.getAttribute('aria-selected')).toBe('true');
      expect(usageTab.tabIndex).toBe(0);
      expect(readingTab.getAttribute('aria-selected')).toBe('false');
      expect(readingTab.tabIndex).toBe(-1);
      expect(document.activeElement).toBe(usageTab);
    });

    const usagePanel = screen.getByRole('tabpanel');
    expect(usageTab.getAttribute('aria-controls')).toBe(usagePanel.id);
    expect(usagePanel.getAttribute('aria-labelledby')).toBe(usageTab.id);

    fireEvent.keyDown(usageTab, { key: 'Home' });
    await waitFor(() => {
      expect(readingTab.getAttribute('aria-selected')).toBe('true');
      expect(document.activeElement).toBe(readingTab);
    });

    fireEvent.keyDown(readingTab, { key: 'End' });
    await waitFor(() => {
      expect(usageTab.getAttribute('aria-selected')).toBe('true');
      expect(document.activeElement).toBe(usageTab);
    });

    fireEvent.keyDown(usageTab, { key: 'ArrowLeft' });
    await waitFor(() => {
      expect(readingTab.getAttribute('aria-selected')).toBe('true');
      expect(document.activeElement).toBe(readingTab);
    });
  });
});

const discussionAgents: PublicAgent[] = [
  {
    id: 'agent_1',
    kind: 'annotation',
    nickname: '周现',
    username: 'zhou',
    avatar: '',
    annotationColor: '#54a0ff',
    annotationDensity: 'medium',
    temperature: 0.5,
    enabled: true,
    personalityName: '周现',
  },
];

function AddThoughtDialogHarness() {
  const [mode, setMode] = useState<'self' | 'assistant'>('self');
  const [draft, setDraft] = useState('保留草稿内容');
  const [caretIndex, setCaretIndex] = useState(draft.length);

  return (
    <AddThoughtDialog
      agents={discussionAgents}
      caretIndex={caretIndex}
      celebrating={false}
      draft={draft}
      messageSendShortcut="enter"
      mode={mode}
      runningAgents={[]}
      submitting={false}
      onCancel={vi.fn()}
      onCaretChange={setCaretIndex}
      onDraftChange={setDraft}
      onModeChange={setMode}
      onRetry={vi.fn()}
      onRetryAll={vi.fn()}
      onSubmit={vi.fn()}
    />
  );
}

describe('AddThoughtDialog mode switcher accessibility', () => {
  it('supports radiogroup semantics, roving tabIndex, arrow-key switching, and preserves the shared composer draft', async () => {
    render(<AddThoughtDialogHarness />);

    const modeGroup = screen.getByRole('radiogroup', { name: '添加方式' });
    const [selfRadio, assistantRadio] = within(modeGroup).getAllByRole('radio');

    expect(selfRadio.getAttribute('aria-checked')).toBe('true');
    expect(selfRadio.tabIndex).toBe(0);
    expect(assistantRadio.getAttribute('aria-checked')).toBe('false');
    expect(assistantRadio.tabIndex).toBe(-1);

    const textarea = screen.getByRole<HTMLTextAreaElement>('textbox', { name: '想法内容' });
    expect(textarea.value).toBe('保留草稿内容');

    selfRadio.focus();
    fireEvent.keyDown(selfRadio, { key: 'ArrowRight' });
    await waitFor(() => {
      expect(assistantRadio.getAttribute('aria-checked')).toBe('true');
      expect(assistantRadio.tabIndex).toBe(0);
      expect(selfRadio.getAttribute('aria-checked')).toBe('false');
      expect(selfRadio.tabIndex).toBe(-1);
      expect(document.activeElement).toBe(assistantRadio);
    });

    const assistantTextarea = screen.getByRole<HTMLTextAreaElement>('textbox', {
      name: '给助手的指令',
    });
    expect(assistantTextarea.value).toBe('保留草稿内容');

    fireEvent.keyDown(assistantRadio, { key: 'ArrowLeft' });
    await waitFor(() => {
      expect(selfRadio.getAttribute('aria-checked')).toBe('true');
      expect(selfRadio.tabIndex).toBe(0);
      expect(assistantRadio.getAttribute('aria-checked')).toBe('false');
      expect(assistantRadio.tabIndex).toBe(-1);
      expect(document.activeElement).toBe(selfRadio);
    });

    fireEvent.keyDown(selfRadio, { key: 'ArrowDown' });
    await waitFor(() => {
      expect(assistantRadio.getAttribute('aria-checked')).toBe('true');
      expect(document.activeElement).toBe(assistantRadio);
    });

    fireEvent.keyDown(assistantRadio, { key: 'ArrowUp' });
    await waitFor(() => {
      expect(selfRadio.getAttribute('aria-checked')).toBe('true');
      expect(document.activeElement).toBe(selfRadio);
    });
    expect(screen.getByRole<HTMLTextAreaElement>('textbox', { name: '想法内容' }).value).toBe(
      '保留草稿内容',
    );
  });
});
