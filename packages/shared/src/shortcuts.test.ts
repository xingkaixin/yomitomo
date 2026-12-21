import { describe, expect, it } from 'vitest';
import {
  defaultSelectionActionShortcuts,
  isReservedSelectionActionShortcut,
  normalizeSelectionActionShortcutDraft,
  normalizeSelectionActionShortcutKey,
  normalizeSelectionActionShortcuts,
  selectionActionShortcutsConflict,
} from './shortcuts';

describe('selection action shortcut normalization', () => {
  it('accepts single letters, modifier chords, and empty disabled values', () => {
    expect(normalizeSelectionActionShortcutKey('c', 'X')).toBe('C');
    expect(normalizeSelectionActionShortcutKey('alt+q', 'X')).toBe('Alt+Q');
    expect(normalizeSelectionActionShortcutKey('shift+control+a', 'X')).toBe('Ctrl+Shift+A');
    expect(normalizeSelectionActionShortcutKey('CommandOrControl+Option+Shift+c', 'X')).toBe(
      'Mod+Alt+Shift+C',
    );
    expect(normalizeSelectionActionShortcutKey('cmd+b', 'X')).toBe('Meta+B');
    expect(normalizeSelectionActionShortcutKey('', 'C')).toBe('');
    expect(normalizeSelectionActionShortcutKey('   ', 'C')).toBe('');
  });

  it('falls back for missing or invalid values', () => {
    expect(normalizeSelectionActionShortcutKey(undefined, 'Q')).toBe('Q');
    expect(normalizeSelectionActionShortcutKey(null, 'Q')).toBe('Q');
    expect(normalizeSelectionActionShortcutKey('1', 'Q')).toBe('Q');
    expect(normalizeSelectionActionShortcutKey('Alt+1', 'Q')).toBe('Q');
    expect(normalizeSelectionActionShortcutKey('Alt+Space', 'Q')).toBe('Q');
    expect(normalizeSelectionActionShortcutKey('Alt+Alt+Q', 'Q')).toBe('Q');
    expect(normalizeSelectionActionShortcutKey('Ctrl+Control+Q', 'Q')).toBe('Q');
    expect(normalizeSelectionActionShortcutKey('Mod+Ctrl+C', 'Q')).toBe('Q');
    expect(normalizeSelectionActionShortcutKey('Mod+Meta+C', 'Q')).toBe('Q');
    expect(normalizeSelectionActionShortcutKey('Super+Q', 'Q')).toBe('Q');
    expect(normalizeSelectionActionShortcutKey('Alt+', 'Q')).toBe('Q');
  });

  it('identifies reserved OS and app chords across platforms', () => {
    expect(isReservedSelectionActionShortcut('Mod+Q')).toBe(true);
    expect(isReservedSelectionActionShortcut('mod+w')).toBe(true);
    expect(isReservedSelectionActionShortcut('CommandOrControl+f')).toBe(true);
    expect(isReservedSelectionActionShortcut('Mod+L')).toBe(true);
    expect(isReservedSelectionActionShortcut('Mod+K')).toBe(true);
    expect(isReservedSelectionActionShortcut('Mod+C')).toBe(true);
    expect(isReservedSelectionActionShortcut('Meta+Q', 'mac')).toBe(true);
    expect(isReservedSelectionActionShortcut('Ctrl+Q', 'windows')).toBe(true);
    expect(isReservedSelectionActionShortcut('Ctrl+Q', 'mac')).toBe(false);
    expect(isReservedSelectionActionShortcut('Alt+Q')).toBe(false);
    expect(isReservedSelectionActionShortcut('Ctrl+Shift+Q')).toBe(false);
    expect(isReservedSelectionActionShortcut('Q')).toBe(false);
    expect(isReservedSelectionActionShortcut('')).toBe(false);
  });

  it('detects platform-equivalent conflicts and sanitizes reserved bindings on normalize', () => {
    expect(
      selectionActionShortcutsConflict(
        { copy: 'Mod+E', annotate: 'Meta+E', ask: 'Q', readerChat: 'Q' },
        'mac',
      ),
    ).toBe(true);
    expect(
      selectionActionShortcutsConflict(
        { copy: 'Mod+E', annotate: 'Ctrl+E', ask: 'Q', readerChat: 'Q' },
        'windows',
      ),
    ).toBe(true);
    expect(
      normalizeSelectionActionShortcuts(
        { copy: 'Mod+Q', annotate: 'Alt+A', ask: 'Q', readerChat: 'Meta+L' },
        'mac',
      ),
    ).toEqual({
      copy: 'C',
      annotate: 'Alt+A',
      ask: 'Q',
      readerChat: 'Q',
    });
  });

  it('allows multiple disabled bindings and shared ask/readerChat keys without conflict', () => {
    expect(selectionActionShortcutsConflict(defaultSelectionActionShortcuts)).toBe(false);
    expect(
      selectionActionShortcutsConflict({
        copy: '',
        annotate: '',
        ask: '',
        readerChat: '',
      }),
    ).toBe(false);
    expect(
      selectionActionShortcutsConflict({
        copy: 'Alt+C',
        annotate: '',
        ask: 'Alt+Q',
        readerChat: 'Alt+Q',
      }),
    ).toBe(false);
    expect(
      selectionActionShortcutsConflict({
        copy: 'Alt+C',
        annotate: 'Alt+C',
        ask: 'Alt+Q',
        readerChat: '',
      }),
    ).toBe(true);
  });

  it('preserves upgraded legacy settings missing readerChat and disabled chords', () => {
    expect(
      normalizeSelectionActionShortcuts({
        copy: 'X',
        annotate: 'B',
        ask: 'Q',
      }),
    ).toEqual({
      copy: 'X',
      annotate: 'B',
      ask: 'Q',
      readerChat: 'Q',
    });

    expect(
      normalizeSelectionActionShortcuts({
        copy: '',
        annotate: '',
        ask: 'Alt+Q',
        readerChat: '',
      }),
    ).toEqual({
      copy: '',
      annotate: '',
      ask: 'Alt+Q',
      readerChat: '',
    });

    expect(
      normalizeSelectionActionShortcutDraft({
        copy: 'shift+alt+c',
        annotate: 'alt+shift+c',
        ask: '',
        readerChat: 'alt+q',
      }),
    ).toEqual({
      copy: 'Alt+Shift+C',
      annotate: 'Alt+Shift+C',
      ask: '',
      readerChat: 'Alt+Q',
    });
  });
});
