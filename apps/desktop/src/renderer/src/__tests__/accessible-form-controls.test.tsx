// @vitest-environment jsdom

import React from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ResolvedAppSettings, UserProfile } from '@yomitomo/shared';
import { SedimentationShell } from '../annotation-discussion/app-annotation-sedimentation-window';
import { Field } from '../components/ui/field';
import { SearchInput } from '../components/ui/search-input';
import { initializeAppI18n } from '../i18n/app-i18n';
import { ItemCollectionsDialog } from '../reading-library/app-reading-library-item-dialogs';
import { TextImportDialog } from '../reading-library/app-reading-library-text-import';
import { ProviderModelFields } from '../settings/app-settings-provider-model-fields';
import { ProviderSettings } from '../settings/app-settings-provider-panel';
import { AboutSettings } from '../shell/app-log-viewer';
import { annotationFixture, webArticleRecord } from './article-actions-test-utils';
import { renderWithQueryClient } from './query-test-utils';

function installAboutDesktopApi() {
  Object.defineProperty(window, 'yomitomoDesktop', {
    configurable: true,
    value: {
      app: {
        info: vi.fn().mockResolvedValue({ desktopVersion: '0.18.6', platform: 'darwin' }),
      },
      updates: {
        getState: vi.fn().mockResolvedValue({ status: 'idle' }),
        onStateChanged: vi.fn().mockReturnValue(() => undefined),
      },
      store: {
        saveSettings: vi.fn(),
      },
    },
  });
}

function createRoutesDraft(): ResolvedAppSettings {
  return {
    uiLanguage: 'zh-CN',
    themeId: 'system',
    soundEffectsEnabled: false,
    soundEffectsVolume: 0.5,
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
    bilingualTranslationStyle: 'blockquote',
    bilingualTranslationAiContextAware: false,
    messageSendShortcut: 'enter',
    selectionActionShortcuts: {
      copy: 'c',
      annotate: 'n',
      ask: 'a',
    },
    saveArticleImages: false,
    markdownExportFrontmatter: true,
    markdownExportTemplate: undefined,
    readingMemoryRemoteConsent: false,
    telemetryEnabled: false,
    developerModeEnabled: false,
    logRetentionDays: 7,
    onboardingCompletedAt: undefined,
    lastSeenVersion: undefined,
  };
}

const sampleUser: UserProfile = {
  id: 'user_1',
  nickname: 'Reader',
  username: 'reader',
  avatar: '',
  annotationColor: '#f4c95d',
  updatedAt: '2026-05-31T06:00:00.000Z',
};

beforeEach(() => {
  initializeAppI18n('zh-CN');
});

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  Reflect.deleteProperty(window, 'yomitomoDesktop');
  vi.clearAllMocks();
});

describe('SearchInput and Field primitives', () => {
  it('links label htmlFor to the input, forwards ref, and supports labelHidden', () => {
    const inputRef = React.createRef<HTMLInputElement>();
    const { container } = render(
      <>
        <SearchInput ref={inputRef} label="Search items" placeholder="Filter..." />
        <SearchInput label="Compact search" labelHidden />
        <Field label="Notes" labelHidden>
          <textarea />
        </Field>
      </>,
    );

    const visibleInput = screen.getByLabelText('Search items');
    expect(inputRef.current).toBe(visibleInput);
    expect(screen.getByLabelText('Compact search')).toBe(
      screen.getByRole('textbox', { name: 'Compact search' }),
    );
    expect(screen.getByLabelText('Notes')).toBe(screen.getByRole('textbox', { name: 'Notes' }));

    for (const icon of container.querySelectorAll('svg')) {
      expect(icon.getAttribute('aria-hidden')).toBe('true');
    }
  });
});

describe('accessible form controls', () => {
  it('exposes programmatic accessible names for search and text inputs', async () => {
    // 1. Model search in ProviderModelFields
    render(
      <ProviderModelFields
        draft={{
          name: 'OpenAI',
          type: 'openai-responses',
          baseUrl: 'https://api.openai.com/v1',
          apiKey: '',
          modelName: 'gpt-4.1',
          modelNames: ['gpt-4.1', 'gpt-4o'],
          modelInputMode: 'list',
        }}
        modelError=""
        modelLoading={false}
        modelNotice=""
        presetModels={['gpt-4.1', 'gpt-4o']}
        visibleModels={['gpt-4.1', 'gpt-4o']}
        onChange={vi.fn()}
        onFetchModels={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: '模型' }));
    expect(await screen.findByLabelText('搜索模型')).toBeTruthy();
    cleanup();

    // 2. Provider preset search in ProviderSettings
    renderWithQueryClient(
      <ProviderSettings
        providers={[]}
        providerDraft={{
          value: {
            name: '',
            type: 'openai-responses',
            baseUrl: '',
            apiKey: '',
            modelName: '',
            modelNames: [],
            modelInputMode: 'list',
          },
          update: vi.fn(),
          reset: vi.fn(),
          canSave: false,
          saveState: 'idle',
          saveError: '',
          save: vi.fn().mockResolvedValue(undefined),
          clone: vi.fn(),
          create: vi.fn(),
          deleteProvider: vi.fn(),
          select: vi.fn(),
          selectedProviderId: null,
          test: vi.fn(),
          testState: { status: 'idle' },
        }}
        routesDraft={{
          value: createRoutesDraft(),
          update: vi.fn(),
          reset: vi.fn(),
          canSave: false,
          saveState: 'idle',
          saveError: '',
          save: vi.fn().mockResolvedValue(undefined),
        }}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: '新增模型供应商' }));
    expect(await screen.findByLabelText('搜索服务商名称')).toBeTruthy();
    cleanup();

    // 3. License search in AboutSettings -> OpenSourceLicensesDialog
    installAboutDesktopApi();
    renderWithQueryClient(<AboutSettings />);
    fireEvent.click(screen.getByRole('button', { name: /查看许可证/ }));
    expect(await screen.findByLabelText('搜索开源许可证')).toBeTruthy();
    cleanup();

    // 4. Text import paste textarea
    render(<TextImportDialog onBusyChange={vi.fn()} onClose={vi.fn()} onCommit={vi.fn()} />);
    expect(screen.getByLabelText('文本内容')).toBeTruthy();
    cleanup();

    // 5. Quick-create collection input
    render(
      <ItemCollectionsDialog
        collections={[]}
        collectionMembers={[]}
        itemTitle="Sample article"
        memberRef={{ kind: 'article', id: 'article_1' }}
        onAddMember={vi.fn()}
        onClose={vi.fn()}
        onCreateCollection={vi.fn()}
        onRemoveMember={vi.fn()}
      />,
    );
    expect(screen.getByLabelText('新建合集名称')).toBeTruthy();
    cleanup();

    // 6. Sedimentation draft textarea
    Object.defineProperty(window, 'yomitomoDesktop', {
      configurable: true,
      value: { platform: 'darwin' },
    });
    render(
      <SedimentationShell
        className=""
        style={{}}
        user={sampleUser}
        status={{
          type: 'ready',
          article: webArticleRecord('article_1'),
          annotation: annotationFixture('annotation_1'),
          agents: [],
          uiLanguage: 'zh-CN',
        }}
        onStatusChange={vi.fn()}
      />,
    );
    expect(screen.getByLabelText('沉淀稿正文')).toBeTruthy();
  });
});
