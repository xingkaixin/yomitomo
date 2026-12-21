import type { MessageSendShortcut, SelectionActionShortcuts } from './types';

export const defaultMessageSendShortcut: MessageSendShortcut = 'enter';

export function normalizeMessageSendShortcut(value: unknown): MessageSendShortcut {
  return value === 'mod-enter' ? 'mod-enter' : defaultMessageSendShortcut;
}

export const defaultSelectionActionShortcuts: SelectionActionShortcuts = {
  copy: 'C',
  annotate: 'A',
  ask: 'Q',
  readerChat: 'Q',
};

const shortcutModifierAliases: Record<string, string> = {
  mod: 'Mod',
  commandorcontrol: 'Mod',
  ctrl: 'Ctrl',
  control: 'Ctrl',
  alt: 'Alt',
  option: 'Alt',
  shift: 'Shift',
  meta: 'Meta',
  cmd: 'Meta',
  command: 'Meta',
};

const shortcutModifierOrder = ['Mod', 'Ctrl', 'Alt', 'Shift', 'Meta'] as const;

const reservedSelectionActionShortcuts = new Set(['Mod+Q', 'Mod+W', 'Mod+F']);

export function normalizeSelectionActionShortcutKey(value: unknown, fallback: string) {
  if (typeof value !== 'string') return fallback;
  const trimmed = value.trim();
  if (trimmed === '') return '';

  const parts = trimmed.split('+').map((part) => part.trim());
  if (parts.some((part) => !part)) return fallback;

  const key = parts[parts.length - 1].toUpperCase();
  if (!/^[A-Z]$/.test(key)) return fallback;

  if (parts.length === 1) return key;

  const modifiers = new Set<string>();
  for (const rawModifier of parts.slice(0, -1)) {
    const modifier = shortcutModifierAliases[rawModifier.toLowerCase()];
    if (!modifier || modifiers.has(modifier)) return fallback;
    modifiers.add(modifier);
  }

  const orderedModifiers = shortcutModifierOrder.filter((modifier) => modifiers.has(modifier));
  return [...orderedModifiers, key].join('+');
}

export function isReservedSelectionActionShortcut(value: unknown) {
  const normalized = normalizeSelectionActionShortcutKey(value, '');
  return Boolean(normalized) && reservedSelectionActionShortcuts.has(normalized);
}

export function normalizeSelectionActionShortcutDraft(value: unknown): SelectionActionShortcuts {
  const shortcuts =
    value && typeof value === 'object' ? (value as Partial<SelectionActionShortcuts>) : undefined;
  return {
    copy: normalizeSelectionActionShortcutKey(
      shortcuts?.copy,
      defaultSelectionActionShortcuts.copy,
    ),
    annotate: normalizeSelectionActionShortcutKey(
      shortcuts?.annotate,
      defaultSelectionActionShortcuts.annotate,
    ),
    ask: normalizeSelectionActionShortcutKey(shortcuts?.ask, defaultSelectionActionShortcuts.ask),
    readerChat: normalizeSelectionActionShortcutKey(
      shortcuts?.readerChat,
      defaultSelectionActionShortcuts.readerChat,
    ),
  };
}

export function selectionActionShortcutsConflict(shortcuts: SelectionActionShortcuts) {
  const keys = [shortcuts.copy, shortcuts.annotate, shortcuts.ask].filter(Boolean);
  return new Set(keys).size !== keys.length;
}

export function normalizeSelectionActionShortcuts(value: unknown): SelectionActionShortcuts {
  const shortcuts = normalizeSelectionActionShortcutDraft(value);
  return selectionActionShortcutsConflict(shortcuts) ? defaultSelectionActionShortcuts : shortcuts;
}
