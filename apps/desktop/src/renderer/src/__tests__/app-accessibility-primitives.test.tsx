// @vitest-environment jsdom

import React, { useState } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LlmProvider, ThemePreference } from '@yomitomo/shared';
import { ReaderTooltipProvider } from '@yomitomo/reader-ui/reader-component-primitives';
import { initializeAppI18n } from '../i18n/app-i18n';
import { TextImportDialog } from '../reading-library/app-reading-library-text-import';
import type { ProviderDraft } from '../settings/app-settings';
import { ProviderList } from '../settings/app-settings-provider-list';
import { ProviderModelFields } from '../settings/app-settings-provider-model-fields';
import { ThemeSelector } from '../theme/app-theme-selector';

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
