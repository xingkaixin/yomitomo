// @vitest-environment jsdom

import React from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ResolvedAppSettings } from '@yomitomo/shared';
import {
  ArticleImportDialog,
  articleImportErrorKey,
  canRecoverArticleImportInBrowser,
  fileImportErrorKey,
  fileImportErrorMessage,
  runFileImportQueue,
} from '../reading-library/app-reading-library-imports';
import { TextImportDialog } from '../reading-library/app-reading-library-text-import';
import { initializeAppI18n } from '../i18n/app-i18n';
import { enResources } from '../i18n/locales/en';
import { jaResources } from '../i18n/locales/ja';
import { zhCNResources } from '../i18n/locales/zh-CN';
import { DesktopIpcError } from '../../../ipc-errors';

beforeEach(() => {
  initializeAppI18n('zh-CN');
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('file import errors', () => {
  it('does not expose unknown internal error messages', () => {
    expect(fileImportErrorMessage(new Error('database path leaked'), 'fallback', fileKeyT)).toBe(
      'fallback',
    );
  });

  it('maps backend article and ebook import error codes to localized messages in all locales', () => {
    const articleCodes = [
      'ARTICLE_IMPORT_INVALID_URL',
      'ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL',
      'ARTICLE_IMPORT_REQUEST_FAILED',
      'ARTICLE_IMPORT_UNSUPPORTED_CONTENT_TYPE',
      'ARTICLE_IMPORT_RESPONSE_TOO_LARGE',
      'ARTICLE_IMPORT_TIMEOUT',
      'ARTICLE_IMPORT_CHALLENGE_BLOCKED',
      'ARTICLE_IMPORT_RENDER_EMPTY',
    ];
    const fileCodes = [
      'EBOOK_IMPORT_INVALID_FILE',
      'EBOOK_IMPORT_FILE_TOO_LARGE',
      'EBOOK_IMPORT_ENTRY_TOO_LARGE',
      'EBOOK_IMPORT_NO_READABLE_CHAPTERS',
      'EBOOK_IMPORT_MISSING_CONTAINER',
      'EBOOK_IMPORT_MISSING_OPF',
      'EBOOK_IMPORT_OPF_UNREADABLE',
      'EBOOK_IMPORT_DRM_PROTECTED',
      'EBOOK_IMPORT_UNSUPPORTED_COMPRESSION',
      'EBOOK_IMPORT_TIMEOUT',
      'EBOOK_IMPORT_INVALID_HUFF',
      'EBOOK_IMPORT_INVALID_CDIC',
      'PDF_IMPORT_INVALID_FILE',
      'PDF_IMPORT_FILE_TOO_LARGE',
    ];

    for (const code of articleCodes) {
      const key = articleImportErrorKey(code);
      expect(key).not.toBe('');
      expect(lookupLocaleValue(zhCNResources.app, key)).toBeTruthy();
      expect(lookupLocaleValue(enResources.app, key)).toBeTruthy();
      expect(lookupLocaleValue(jaResources.app, key)).toBeTruthy();
    }

    for (const code of fileCodes) {
      const key = fileImportErrorKey(code);
      expect(key).not.toBe('');
      expect(lookupLocaleValue(zhCNResources.app, key)).toBeTruthy();
      expect(lookupLocaleValue(enResources.app, key)).toBeTruthy();
      expect(lookupLocaleValue(jaResources.app, key)).toBeTruthy();
    }
  });

  it('defines all URL import recovery and source URL locale keys in en, zh-CN, and ja', () => {
    const recoveryKeys = [
      'library.import.article.retry',
      'library.import.article.openInBrowser',
      'library.import.article.pasteText',
      'library.import.article.interactiveCapturing',
      'library.import.article.interactiveHint',
      'library.import.text.sourceUrlLabel',
      'settings.data.browserCaptureGroup',
      'settings.data.clearBrowserCapture',
      'settings.data.toast.browserCaptureClearedTitle',
    ];

    for (const key of recoveryKeys) {
      expect(lookupLocaleValue(zhCNResources.app, key)).toBeTruthy();
      expect(lookupLocaleValue(enResources.app, key)).toBeTruthy();
      expect(lookupLocaleValue(jaResources.app, key)).toBeTruthy();
    }
  });
});

describe('article import recovery', () => {
  it('shows browser capture only for recoverable http(s) errors and hides it for invalid URL or protocol', () => {
    const validUrl = 'https://example.com/paywalled';
    expect(canRecoverArticleImportInBrowser('ARTICLE_IMPORT_CHALLENGE_BLOCKED', validUrl)).toBe(
      true,
    );
    expect(canRecoverArticleImportInBrowser('ARTICLE_IMPORT_TIMEOUT', validUrl)).toBe(true);
    expect(canRecoverArticleImportInBrowser('ARTICLE_IMPORT_RENDER_EMPTY', validUrl)).toBe(true);
    expect(canRecoverArticleImportInBrowser('ARTICLE_IMPORT_REQUEST_FAILED', validUrl)).toBe(true);
    expect(canRecoverArticleImportInBrowser('ARTICLE_IMPORT_INVALID_URL', validUrl)).toBe(false);
    expect(canRecoverArticleImportInBrowser('ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL', validUrl)).toBe(
      false,
    );
    expect(canRecoverArticleImportInBrowser('ARTICLE_IMPORT_CHALLENGE_BLOCKED', '')).toBe(false);
    expect(
      canRecoverArticleImportInBrowser('ARTICLE_IMPORT_CHALLENGE_BLOCKED', 'ftp://example.com/a'),
    ).toBe(false);
  });

  it('offers Retry, Open in Browser, and Paste Text on challenge failure and hides Open in Browser for unsupported protocol', async () => {
    const failedUrl = 'https://example.com/blocked';
    const onImportArticleUrl = vi
      .fn()
      .mockRejectedValue(new DesktopIpcError('ARTICLE_IMPORT_CHALLENGE_BLOCKED', 'blocked'));
    const onSwitchToTextImport = vi.fn();

    render(
      React.createElement(ArticleImportDialog, {
        settings: testSettings(),
        onBusyChange: vi.fn(),
        onClose: vi.fn(),
        onImportArticleUrl,
        onOpenArticle: vi.fn(),
        onSwitchToTextImport,
      }),
    );

    const input = screen.getByRole('textbox');
    fireEvent.change(input, { target: { value: failedUrl } });
    fireEvent.submit(input.closest('form')!);

    const retryButton = await screen.findByRole('button', {
      name: zhCNResources.app.library.import.article.retry,
    });
    expect(
      screen.getByRole('button', {
        name: zhCNResources.app.library.import.article.openInBrowser,
      }),
    ).toBeTruthy();

    fireEvent.click(retryButton);
    await waitFor(() => expect(onImportArticleUrl).toHaveBeenCalledTimes(2));
    expect(onImportArticleUrl).toHaveBeenNthCalledWith(2, failedUrl, 'article-import-2');

    const browserButton = await screen.findByRole('button', {
      name: zhCNResources.app.library.import.article.openInBrowser,
    });
    fireEvent.click(browserButton);
    await waitFor(() => expect(onImportArticleUrl).toHaveBeenCalledTimes(3));
    expect(onImportArticleUrl).toHaveBeenNthCalledWith(3, failedUrl, 'article-import-3', {
      interactive: true,
    });

    const pasteButton = await screen.findByRole('button', {
      name: zhCNResources.app.library.import.article.pasteText,
    });
    fireEvent.click(pasteButton);
    expect(onSwitchToTextImport).toHaveBeenCalledWith(failedUrl);

    fireEvent.change(input, { target: { value: 'ftp://example.com/file' } });
    fireEvent.submit(input.closest('form')!);

    await waitFor(() =>
      expect(
        screen.queryByRole('button', {
          name: zhCNResources.app.library.import.article.openInBrowser,
        }),
      ).toBeNull(),
    );
    expect(
      screen.queryByRole('button', {
        name: zhCNResources.app.library.import.article.retry,
      }),
    ).toBeNull();
    const invalidPasteButton = screen.getByRole('button', {
      name: zhCNResources.app.library.import.article.pasteText,
    });
    onSwitchToTextImport.mockClear();
    fireEvent.click(invalidPasteButton);
    expect(onSwitchToTextImport).toHaveBeenCalledWith('');
  });

  it('preserves initialSourceUrl in TextImportDialog paste mode and attaches it to frontMatter on commit', async () => {
    const sourceUrl = 'https://example.com/member-post';
    const prepareImport = vi.fn().mockResolvedValue({
      items: [
        {
          ok: true,
          format: 'plain',
          suggestedTitle: 'Member Post',
          body: 'Full pasted body',
        },
      ],
    });
    const previousDesktop = (window as unknown as { yomitomoDesktop?: unknown }).yomitomoDesktop;
    (window as unknown as { yomitomoDesktop?: unknown }).yomitomoDesktop = {
      article: {
        text: {
          prepareImport,
        },
      },
    };
    const onCommit = vi.fn().mockResolvedValue(undefined);

    try {
      render(
        React.createElement(TextImportDialog, {
          initialSourceUrl: sourceUrl,
          onBusyChange: vi.fn(),
          onClose: vi.fn(),
          onCommit,
        }),
      );

      expect(screen.getByText(sourceUrl)).toBeTruthy();

      fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Full pasted body' } });
      fireEvent.click(
        screen.getByRole('button', { name: zhCNResources.app.library.import.text.next }),
      );

      const importButton = await screen.findByRole('button', {
        name: zhCNResources.app.library.import.text.import,
      });
      fireEvent.click(importButton);

      await waitFor(() => expect(onCommit).toHaveBeenCalledOnce());
      expect(onCommit).toHaveBeenCalledWith({
        items: [
          {
            title: 'Member Post',
            author: undefined,
            format: 'plain',
            body: 'Full pasted body',
            frontMatter: { source: sourceUrl },
          },
        ],
      });

      cleanup();
      onCommit.mockClear();

      render(
        React.createElement(TextImportDialog, {
          onBusyChange: vi.fn(),
          onClose: vi.fn(),
          onCommit,
        }),
      );

      expect(screen.queryByText(sourceUrl)).toBeNull();
      fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Plain body' } });
      fireEvent.click(
        screen.getByRole('button', { name: zhCNResources.app.library.import.text.next }),
      );
      fireEvent.click(
        await screen.findByRole('button', { name: zhCNResources.app.library.import.text.import }),
      );
      await waitFor(() => expect(onCommit).toHaveBeenCalledOnce());
      expect(onCommit).toHaveBeenCalledWith({
        items: [
          {
            title: 'Member Post',
            author: undefined,
            format: 'plain',
            body: 'Full pasted body',
            frontMatter: undefined,
          },
        ],
      });
    } finally {
      (window as unknown as { yomitomoDesktop?: unknown }).yomitomoDesktop = previousDesktop;
    }
  });
});

describe('file import queue', () => {
  it('keeps selection order and runs an oversized file alone', async () => {
    const limits = { maxConcurrent: 3, maxInFlightBytes: 100 };
    const { finish, started, queue } = startQueue([10, 20, 80, 30, 200], limits);

    expect(started).toEqual([10, 20]);
    finish(20);
    await settle();
    expect(started).toEqual([10, 20, 80]);
    finish(10);
    await settle();
    expect(started).toEqual([10, 20, 80]);
    finish(80);
    await settle();
    expect(started).toEqual([10, 20, 80, 30]);
    finish(30);
    await settle();
    expect(started).toEqual([10, 20, 80, 30, 200]);
    finish(200);
    await queue;
  });
});

function startQueue(sizes: number[], limits: Parameters<typeof runFileImportQueue>[1]) {
  const started: number[] = [];
  const pending = new Map<number, () => void>();
  const queue = runFileImportQueue(
    sizes.map((size) => ({ file: { size } })),
    limits,
    ({ file }) => {
      started.push(file.size);
      return new Promise<void>((resolve) => pending.set(file.size, resolve));
    },
  );
  return { finish: (size: number) => pending.get(size)?.(), started, queue };
}

function settle() {
  return new Promise((resolve) => setTimeout(resolve));
}

const fileKeyT = ((key: string) => key) as Parameters<typeof fileImportErrorMessage>[2];

function lookupLocaleValue(root: Record<string, unknown>, key: string) {
  let current: unknown = root;
  for (const part of key.split('.')) {
    if (!current || typeof current !== 'object') return undefined;
    current = (current as Record<string, unknown>)[part];
  }
  return typeof current === 'string' ? current : undefined;
}

function testSettings(): ResolvedAppSettings {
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
    selectionActionShortcuts: { copy: '', annotate: '', ask: '', readerChat: '' },
    saveArticleImages: false,
    readingMemoryRemoteConsent: false,
    telemetryEnabled: false,
    developerModeEnabled: false,
    logRetentionDays: 14,
    onboardingCompletedAt: undefined,
    lastSeenVersion: undefined,
  };
}
