// @vitest-environment jsdom

import React from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ResolvedAppSettings } from '@yomitomo/shared';
import { formatReaderShortcutForDisplay } from '@yomitomo/reader-ui/reader-shortcuts';
import { normalizeAppSettings } from '../../../settings/app-settings-normalization';
import { ensureAppI18nLanguage, initializeAppI18n } from '../i18n/app-i18n';
import { ShortcutSettings } from './app-settings-panels';
import type { SaveableDraft } from './settings-draft-saver';

function renderShortcutSettings(initial?: Partial<ResolvedAppSettings>) {
  const onSave = vi.fn<(override?: ResolvedAppSettings) => Promise<void>>().mockResolvedValue();

  function Wrapper() {
    const [value, setValue] = React.useState<ResolvedAppSettings>(() =>
      normalizeAppSettings(initial),
    );
    const draft: SaveableDraft<ResolvedAppSettings> = {
      value,
      canSave: true,
      saveState: 'idle',
      saveError: '',
      update: setValue,
      reset: () => setValue(normalizeAppSettings(initial)),
      save: async (override) => {
        await onSave(override);
      },
    };
    return <ShortcutSettings draft={draft} />;
  }

  return { ...render(<Wrapper />), onSave };
}

beforeEach(async () => {
  initializeAppI18n('zh-CN');
  await ensureAppI18nLanguage('en');
  initializeAppI18n('en');
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('ShortcutSettings', () => {
  it('records a modifier chord for Reader Q&A and persists it', () => {
    const { onSave } = renderShortcutSettings();

    fireEvent.click(screen.getByRole('button', { name: 'Set Reader Q&A shortcut' }));
    fireEvent.keyDown(window, { key: 'q', code: 'KeyQ', altKey: true });

    expect(onSave).toHaveBeenCalledTimes(1);
    expect(onSave.mock.calls[0]?.[0]?.selectionActionShortcuts).toEqual({
      copy: 'C',
      annotate: 'A',
      ask: 'Q',
      readerChat: 'Alt+Q',
    });
    expect(screen.getByText(formatReaderShortcutForDisplay('Alt+Q'))).toBeTruthy();
  });

  it('clears a shortcut via Backspace while recording and disables multiple shortcuts without conflict', () => {
    const { onSave } = renderShortcutSettings();

    fireEvent.click(screen.getByRole('button', { name: 'Set Copy shortcut' }));
    fireEvent.keyDown(window, { key: 'Backspace', code: 'Backspace' });

    expect(onSave).toHaveBeenCalledTimes(1);
    expect(onSave.mock.calls[0]?.[0]?.selectionActionShortcuts.copy).toBe('');

    fireEvent.click(screen.getByRole('button', { name: 'Disable Record thought shortcut' }));
    expect(onSave).toHaveBeenCalledTimes(2);
    expect(onSave.mock.calls[1]?.[0]?.selectionActionShortcuts).toEqual({
      copy: '',
      annotate: '',
      ask: 'Q',
      readerChat: 'Q',
    });
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getAllByText('Off')).toHaveLength(2);

    fireEvent.click(screen.getByRole('button', { name: 'Reset Copy to default C' }));
    expect(onSave).toHaveBeenCalledTimes(3);
    expect(onSave.mock.calls[2]?.[0]?.selectionActionShortcuts.copy).toBe('C');
  });

  it('blocks reserved OS chords and clears stale alerts on subsequent unsupported keys', () => {
    const { onSave } = renderShortcutSettings();

    fireEvent.click(screen.getByRole('button', { name: 'Set Reader Q&A shortcut' }));
    fireEvent.keyDown(window, { key: 'q', code: 'KeyQ', ctrlKey: true });

    expect(onSave).not.toHaveBeenCalled();
    expect(screen.getByRole('alert').textContent).toContain('reserved by the system');

    fireEvent.keyDown(window, { key: '1', code: 'Digit1' });
    expect(screen.queryByRole('alert')).toBeNull();
  });
});
