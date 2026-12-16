import {
  detectPlatform,
  formatForDisplay,
  matchesKeyboardEvent,
  type HotkeyPlatform,
  type LetterKey,
} from '@tanstack/react-hotkeys';
import type { MessageSendShortcut, SelectionActionShortcuts } from '@yomitomo/shared';
import {
  defaultMessageSendShortcut,
  defaultSelectionActionShortcuts,
  normalizeMessageSendShortcut,
  normalizeSelectionActionShortcuts,
} from '@yomitomo/shared';

export type MessageSendShortcutKeyboardEvent = {
  key: string;
  code?: string;
  keyCode?: number;
  metaKey?: boolean;
  ctrlKey?: boolean;
  altKey?: boolean;
  shiftKey?: boolean;
  isComposing?: boolean;
  nativeEvent?: {
    isComposing?: boolean;
  };
};

export function resolveHotkeyPlatform(platform?: string): HotkeyPlatform {
  if (!platform) return detectPlatform();
  if (/darwin|mac|iphone|ipad|ipod/i.test(platform)) return 'mac';
  if (/win/i.test(platform)) return 'windows';
  return 'linux';
}

export function getShortcutModifier(platform?: HotkeyPlatform) {
  return formatForDisplay('Mod', { platform: platform ?? detectPlatform() });
}

export function messageSendShortcutKeys(
  shortcut: MessageSendShortcut | undefined,
  modifier = getShortcutModifier(),
) {
  return normalizeMessageSendShortcut(shortcut) === 'mod-enter' ? [modifier, '⏎'] : ['⏎'];
}

export function isMessageSendShortcutEvent(
  event: MessageSendShortcutKeyboardEvent,
  shortcut: MessageSendShortcut | undefined = defaultMessageSendShortcut,
  platform?: string,
) {
  if (event.isComposing || event.nativeEvent?.isComposing) return false;
  const chord = normalizeMessageSendShortcut(shortcut) === 'mod-enter' ? 'Mod+Enter' : 'Enter';
  return matchesKeyboardEvent(toHotkeyEvent(event), chord, resolveHotkeyPlatform(platform));
}

export type SelectionActionShortcut = 'annotate' | 'ask' | 'copy';

export type SelectionActionHotkeys = Record<SelectionActionShortcut, LetterKey>;

export type SelectionActionShortcutKeyboardEvent = {
  key: string;
  code?: string;
  keyCode?: number;
  metaKey?: boolean;
  ctrlKey?: boolean;
  altKey?: boolean;
  shiftKey?: boolean;
  repeat?: boolean;
  isComposing?: boolean;
  nativeEvent?: {
    isComposing?: boolean;
  };
};

export function selectionActionHotkeys(
  shortcuts: Partial<SelectionActionShortcuts> = defaultSelectionActionShortcuts,
): SelectionActionHotkeys {
  const normalized = normalizeSelectionActionShortcuts(shortcuts);
  return {
    annotate: normalized.annotate as LetterKey,
    ask: normalized.ask as LetterKey,
    copy: normalized.copy as LetterKey,
  };
}

export function selectionActionShortcut(
  event: SelectionActionShortcutKeyboardEvent,
  shortcuts: Partial<SelectionActionShortcuts> = defaultSelectionActionShortcuts,
): SelectionActionShortcut | null {
  if (event.repeat || event.isComposing || event.nativeEvent?.isComposing) return null;

  const hotkeyEvent = toHotkeyEvent(event);
  const hotkeys = selectionActionHotkeys(shortcuts);
  if (matchesKeyboardEvent(hotkeyEvent, hotkeys.ask)) return 'ask';
  if (matchesKeyboardEvent(hotkeyEvent, hotkeys.annotate)) return 'annotate';
  if (matchesKeyboardEvent(hotkeyEvent, hotkeys.copy)) return 'copy';
  return null;
}

function toHotkeyEvent(
  event: MessageSendShortcutKeyboardEvent | SelectionActionShortcutKeyboardEvent,
): KeyboardEvent {
  if (typeof KeyboardEvent !== 'undefined' && event.nativeEvent instanceof KeyboardEvent) {
    return event.nativeEvent;
  }
  if (typeof KeyboardEvent !== 'undefined' && event instanceof KeyboardEvent) {
    return event;
  }
  return {
    altKey: Boolean(event.altKey),
    code: event.code ?? '',
    ctrlKey: Boolean(event.ctrlKey),
    isComposing: Boolean(event.isComposing || event.nativeEvent?.isComposing),
    key: event.key,
    keyCode: event.keyCode ?? 0,
    metaKey: Boolean(event.metaKey),
    shiftKey: Boolean(event.shiftKey),
  } as KeyboardEvent;
}
