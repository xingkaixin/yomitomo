// @vitest-environment jsdom

import { cleanup, fireEvent, render } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { SelectionActionShortcuts } from '@yomitomo/shared';
import {
  formatReaderShortcutForDisplay,
  selectionActionHotkeys,
  selectionActionShortcut,
} from './reader-shortcuts';
import { SelectionMenu } from './shell/reader-selection-menu';
import { useReaderShellInteractions } from './shell/use-reader-shell-interactions';

afterEach(() => {
  cleanup();
});

describe('reader shortcut matching and formatting', () => {
  it('maps disabled shortcuts to null and preserves modifier chords including readerChat', () => {
    expect(
      selectionActionHotkeys({
        copy: '',
        annotate: 'Alt+A',
        ask: '',
        readerChat: 'Alt+Q',
      }),
    ).toEqual({
      copy: null,
      annotate: 'Alt+A',
      ask: null,
      readerChat: 'Alt+Q',
    });
  });

  it('matches remapped modifier chords and ignores disabled or bare-letter presses', () => {
    const shortcuts: SelectionActionShortcuts = {
      copy: 'Alt+C',
      annotate: 'Ctrl+Shift+A',
      ask: '',
      readerChat: 'Alt+Q',
    };

    expect(selectionActionShortcut({ key: 'c', code: 'KeyC' }, shortcuts, 'linux')).toBe(null);
    expect(
      selectionActionShortcut({ key: 'c', code: 'KeyC', altKey: true }, shortcuts, 'linux'),
    ).toBe('copy');
    expect(
      selectionActionShortcut(
        { key: 'a', code: 'KeyA', ctrlKey: true, shiftKey: true },
        shortcuts,
        'linux',
      ),
    ).toBe('annotate');
    expect(selectionActionShortcut({ key: 'q', code: 'KeyQ' }, shortcuts, 'linux')).toBe(null);
    expect(
      selectionActionShortcut({ key: 'q', code: 'KeyQ', altKey: true }, shortcuts, 'linux'),
    ).toBe(null);
  });

  it('formats modifier chords per platform and returns empty string when disabled', () => {
    expect(formatReaderShortcutForDisplay('Alt+Q', 'mac')).toBe('⌥ Q');
    expect(formatReaderShortcutForDisplay('Alt+Q', 'windows')).toBe('Alt+Q');
    expect(formatReaderShortcutForDisplay('Mod+Shift+C', 'mac')).toBe('⇧ ⌘ C');
    expect(formatReaderShortcutForDisplay('Mod+Shift+C', 'windows')).toBe('Ctrl+Shift+C');
    expect(formatReaderShortcutForDisplay('', 'mac')).toBe('');
  });
});

describe('SelectionMenu shortcut badges', () => {
  it('renders formatted modifier chords and hides Kbd badges for disabled actions', () => {
    const { container } = render(
      <SelectionMenu
        action={{ x: 10, y: 20 }}
        shortcuts={{ copy: '', annotate: 'Alt+A', ask: '', readerChat: '' }}
        onAnnotate={vi.fn()}
        onAsk={vi.fn()}
        onCopy={vi.fn()}
      />,
    );

    const badges = Array.from(container.querySelectorAll('kbd')).map((node) => node.textContent);
    expect(badges).toEqual([formatReaderShortcutForDisplay('Alt+A')]);
  });
});

describe('useReaderShellInteractions reader shortcuts', () => {
  function Harness({
    hasSelection = false,
    readerChatOpen = false,
    shortcuts,
    onAskSelection = vi.fn(),
    onCloseReaderChat = vi.fn(),
    onCopySelection = vi.fn(),
    onOpenComposer = vi.fn(),
    onOpenReaderChat = vi.fn(),
  }: {
    hasSelection?: boolean;
    readerChatOpen?: boolean;
    shortcuts?: Partial<SelectionActionShortcuts>;
    onAskSelection?: () => void;
    onCloseReaderChat?: () => void;
    onCopySelection?: () => void;
    onOpenComposer?: () => void;
    onOpenReaderChat?: () => void;
  }) {
    useReaderShellInteractions({
      activeId: null,
      composer: null,
      highlightChoice: null,
      readerChatOpen,
      selectionAction: hasSelection
        ? {
            anchor: { exact: 'hello', prefix: '', suffix: '', start: 0, end: 5 },
            x: 0,
            y: 0,
          }
        : null,
      selectionActionShortcuts: shortcuts,
      settingsOpen: false,
      visibleAnnotationIds: new Set(),
      onAskSelection,
      onCancelComposer: vi.fn(),
      onClearActiveAnnotation: vi.fn(),
      onClearSelection: vi.fn(),
      onCloseFloatingPanels: vi.fn(),
      onCloseHighlightChoice: vi.fn(),
      onCloseReaderChat,
      onCopySelection,
      onOpenComposer,
      onOpenReaderChat,
      onToggleSettings: vi.fn(),
    });
    return <div data-testid="reader" />;
  }

  it('uses configured readerChat modifier chord and ignores bare Q', () => {
    const onOpenReaderChat = vi.fn();
    render(
      <Harness
        shortcuts={{ copy: 'C', annotate: 'A', ask: 'Q', readerChat: 'Alt+Q' }}
        onOpenReaderChat={onOpenReaderChat}
      />,
    );

    fireEvent.keyDown(document, { key: 'q', code: 'KeyQ' });
    expect(onOpenReaderChat).not.toHaveBeenCalled();

    fireEvent.keyDown(document, { key: 'q', code: 'KeyQ', altKey: true });
    expect(onOpenReaderChat).toHaveBeenCalledTimes(1);
  });

  it('does not fire disabled readerChat or disabled selection shortcuts', () => {
    const onOpenReaderChat = vi.fn();
    const onCopySelection = vi.fn();
    const onOpenComposer = vi.fn();
    const onAskSelection = vi.fn();

    const { rerender } = render(
      <Harness
        shortcuts={{ copy: '', annotate: '', ask: '', readerChat: '' }}
        onAskSelection={onAskSelection}
        onCopySelection={onCopySelection}
        onOpenComposer={onOpenComposer}
        onOpenReaderChat={onOpenReaderChat}
      />,
    );

    fireEvent.keyDown(document, { key: 'q', code: 'KeyQ' });
    expect(onOpenReaderChat).not.toHaveBeenCalled();

    rerender(
      <Harness
        hasSelection
        shortcuts={{ copy: '', annotate: 'Alt+A', ask: '', readerChat: '' }}
        onAskSelection={onAskSelection}
        onCopySelection={onCopySelection}
        onOpenComposer={onOpenComposer}
        onOpenReaderChat={onOpenReaderChat}
      />,
    );

    fireEvent.keyDown(document, { key: 'c', code: 'KeyC' });
    fireEvent.keyDown(document, { key: 'a', code: 'KeyA' });
    fireEvent.keyDown(document, { key: 'q', code: 'KeyQ' });
    expect(onCopySelection).not.toHaveBeenCalled();
    expect(onOpenComposer).not.toHaveBeenCalled();
    expect(onAskSelection).not.toHaveBeenCalled();

    fireEvent.keyDown(document, { key: 'a', code: 'KeyA', altKey: true });
    expect(onOpenComposer).toHaveBeenCalledTimes(1);
  });
});
