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

const reservedSelectionActionShortcuts = new Set([
  'Mod+A',
  'Mod+Alt+N',
  'Mod+C',
  'Mod+F',
  'Mod+H',
  'Mod+K',
  'Mod+L',
  'Mod+M',
  'Mod+N',
  'Mod+Q',
  'Mod+Shift+N',
  'Mod+Shift+Z',
  'Mod+V',
  'Mod+W',
  'Mod+X',
  'Mod+Z',
]);

function isMacShortcutPlatform(platform?: string) {
  if (platform) return /mac|darwin/i.test(platform);
  const navigatorLike = (globalThis as { navigator?: { platform?: string; userAgent?: string } })
    .navigator;
  if (navigatorLike?.platform) return /mac/i.test(navigatorLike.platform);
  if (navigatorLike?.userAgent) return /mac os x|macintosh/i.test(navigatorLike.userAgent);
  const processLike = (globalThis as { process?: { platform?: string } }).process;
  return processLike?.platform === 'darwin';
}

function remapShortcutModifiers(
  normalized: string,
  mapModifier: (modifier: string) => string,
): string {
  if (!normalized) return '';
  const parts = normalized.split('+');
  if (parts.length === 1) return normalized;
  const key = parts[parts.length - 1];
  const modifiers = new Set(parts.slice(0, -1).map(mapModifier));
  const orderedModifiers = shortcutModifierOrder.filter((modifier) => modifiers.has(modifier));
  return [...orderedModifiers, key].join('+');
}

export function canonicalizeSelectionActionShortcut(value: unknown, platform?: string) {
  const normalized = normalizeSelectionActionShortcutKey(value, '');
  if (!normalized) return '';
  const modTarget = isMacShortcutPlatform(platform) ? 'Meta' : 'Ctrl';
  return remapShortcutModifiers(normalized, (modifier) =>
    modifier === 'Mod' ? modTarget : modifier,
  );
}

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
  if (modifiers.has('Mod') && (modifiers.has('Ctrl') || modifiers.has('Meta'))) return fallback;

  const orderedModifiers = shortcutModifierOrder.filter((modifier) => modifiers.has(modifier));
  return [...orderedModifiers, key].join('+');
}

export function isReservedSelectionActionShortcut(value: unknown, platform?: string) {
  const normalized = normalizeSelectionActionShortcutKey(value, '');
  if (!normalized) return false;
  if (reservedSelectionActionShortcuts.has(normalized)) return true;
  const primaryModifier = isMacShortcutPlatform(platform) ? 'Meta' : 'Ctrl';
  const asMod = remapShortcutModifiers(normalized, (modifier) =>
    modifier === primaryModifier ? 'Mod' : modifier,
  );
  return reservedSelectionActionShortcuts.has(asMod);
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

export function selectionActionShortcutsConflict(
  shortcuts: SelectionActionShortcuts,
  platform?: string,
) {
  const keys = [shortcuts.copy, shortcuts.annotate, shortcuts.ask]
    .filter(Boolean)
    .map((key) => canonicalizeSelectionActionShortcut(key, platform));
  return new Set(keys).size !== keys.length;
}

export function normalizeSelectionActionShortcuts(
  value: unknown,
  platform?: string,
): SelectionActionShortcuts {
  const draft = normalizeSelectionActionShortcutDraft(value);
  const sanitized: SelectionActionShortcuts = {
    copy: isReservedSelectionActionShortcut(draft.copy, platform)
      ? defaultSelectionActionShortcuts.copy
      : draft.copy,
    annotate: isReservedSelectionActionShortcut(draft.annotate, platform)
      ? defaultSelectionActionShortcuts.annotate
      : draft.annotate,
    ask: isReservedSelectionActionShortcut(draft.ask, platform)
      ? defaultSelectionActionShortcuts.ask
      : draft.ask,
    readerChat: isReservedSelectionActionShortcut(draft.readerChat, platform)
      ? defaultSelectionActionShortcuts.readerChat
      : draft.readerChat,
  };
  return selectionActionShortcutsConflict(sanitized, platform)
    ? defaultSelectionActionShortcuts
    : sanitized;
}
