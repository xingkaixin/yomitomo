// @vitest-environment jsdom

import i18next from 'i18next';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

async function loadFreshAppI18n() {
  vi.resetModules();
  vi.doMock('i18next', () => ({ default: i18next.createInstance() }));
  return import('./app-i18n');
}

async function waitForCondition(predicate: () => boolean) {
  await vi.waitFor(() => {
    expect(predicate()).toBe(true);
  });
}

describe('app-i18n document language sync', () => {
  beforeEach(() => {
    document.documentElement.removeAttribute('lang');
    document.title = '';
  });

  afterEach(() => {
    vi.doUnmock('i18next');
    vi.doUnmock('./locales/en');
    vi.doUnmock('./locales/ja');
    vi.restoreAllMocks();
  });

  it('sets document.documentElement.lang to zh-CN when initialized with zh-CN', async () => {
    const { initializeAppI18n } = await loadFreshAppI18n();

    initializeAppI18n('zh-CN');

    expect(document.documentElement.lang).toBe('zh-CN');
  });

  it('updates document.documentElement.lang when initialized with a lazy-loaded locale', async () => {
    const { initializeAppI18n } = await loadFreshAppI18n();

    initializeAppI18n('en');
    expect(document.documentElement.lang).toBe('zh-CN');

    await waitForCondition(() => document.documentElement.lang === 'en');
    expect(document.documentElement.lang).toBe('en');
  });

  it('updates document.documentElement.lang across async and cached changeAppI18nLanguage transitions', async () => {
    const { initializeAppI18n, changeAppI18nLanguage } = await loadFreshAppI18n();

    initializeAppI18n('zh-CN');
    expect(document.documentElement.lang).toBe('zh-CN');

    changeAppI18nLanguage('en');
    await waitForCondition(() => document.documentElement.lang === 'en');

    changeAppI18nLanguage('ja');
    await waitForCondition(() => document.documentElement.lang === 'ja');

    // Already-loaded locales update synchronously.
    changeAppI18nLanguage('zh-CN');
    expect(document.documentElement.lang).toBe('zh-CN');

    changeAppI18nLanguage('en');
    expect(document.documentElement.lang).toBe('en');
  });

  it('falls back to zh-CN for invalid locale values', async () => {
    const { initializeAppI18n, changeAppI18nLanguage } = await loadFreshAppI18n();

    initializeAppI18n('fr-FR');
    expect(document.documentElement.lang).toBe('zh-CN');

    changeAppI18nLanguage('en');
    await waitForCondition(() => document.documentElement.lang === 'en');

    changeAppI18nLanguage('invalid-locale');
    expect(document.documentElement.lang).toBe('zh-CN');

    changeAppI18nLanguage(undefined);
    expect(document.documentElement.lang).toBe('zh-CN');
  });

  it('does not let a slower earlier locale load overwrite a newer selection during rapid switches', async () => {
    const actualEn = await import('./locales/en');
    const actualJa = await import('./locales/ja');

    let resolveEn!: () => void;
    const enDeferred = new Promise<void>((resolve) => {
      resolveEn = resolve;
    });

    vi.resetModules();
    vi.doMock('i18next', () => ({ default: i18next.createInstance() }));
    vi.doMock('./locales/en', async () => {
      await enDeferred;
      return actualEn;
    });
    vi.doMock('./locales/ja', () => actualJa);

    const { initializeAppI18n, changeAppI18nLanguage } = await import('./app-i18n');

    initializeAppI18n('zh-CN');
    expect(document.documentElement.lang).toBe('zh-CN');

    // Trigger slow 'en' load, then immediately switch to 'ja'.
    changeAppI18nLanguage('en');
    changeAppI18nLanguage('ja');

    await waitForCondition(() => document.documentElement.lang === 'ja');

    // Now let the earlier 'en' load finish; it must not overwrite 'ja'.
    resolveEn();
    await enDeferred;
    await Promise.resolve();
    await Promise.resolve();

    expect(document.documentElement.lang).toBe('ja');
  });

  it('guards cleanly when document.documentElement is unavailable', async () => {
    const { initializeAppI18n, syncAppDocumentLanguage } = await loadFreshAppI18n();

    initializeAppI18n('zh-CN');
    const spy = vi.spyOn(document, 'documentElement', 'get').mockReturnValue(null as never);

    expect(() => syncAppDocumentLanguage()).not.toThrow();
    spy.mockRestore();
  });
});
