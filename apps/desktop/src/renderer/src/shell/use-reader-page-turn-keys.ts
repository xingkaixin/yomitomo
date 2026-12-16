import { useHotkeys } from '@tanstack/react-hotkeys';

export type ReaderPageTurnDirection = 'left' | 'right';

export function useReaderPageTurnKeys({
  allowFocusedButton = false,
  enabled = true,
  onTurnPage,
}: {
  allowFocusedButton?: boolean;
  enabled?: boolean;
  onTurnPage: (direction: ReaderPageTurnDirection) => void;
}) {
  const handleTurnPage = (direction: ReaderPageTurnDirection, event: KeyboardEvent) => {
    if (!allowFocusedButton && isButtonKeyboardEvent(event)) return;
    event.preventDefault();
    onTurnPage(direction);
  };

  useHotkeys(
    [
      { hotkey: 'ArrowLeft', callback: (event) => handleTurnPage('left', event) },
      { hotkey: 'ArrowRight', callback: (event) => handleTurnPage('right', event) },
    ],
    {
      enabled,
      ignoreDefaultPrevented: true,
      preventDefault: false,
      stopPropagation: false,
      target: typeof window === 'undefined' ? null : window,
    },
  );
}

function isButtonKeyboardEvent(event: KeyboardEvent) {
  return (
    matchesKeyboardTargetSelector(event.target, 'button') ||
    (typeof document !== 'undefined' &&
      matchesKeyboardTargetSelector(document.activeElement, 'button'))
  );
}

function matchesKeyboardTargetSelector(target: EventTarget | null, selector: string) {
  if (!target || !('closest' in target)) return false;
  const closest = (target as { closest?: (selector: string) => Element | null }).closest;
  return typeof closest === 'function' && Boolean(closest.call(target, selector));
}

export function readerPageTurnDirectionFromKey(key: string): ReaderPageTurnDirection | null {
  if (key === 'ArrowLeft') return 'left';
  if (key === 'ArrowRight') return 'right';
  return null;
}

export function readerPageTurnDirectionFromKeyboardEvent(
  event: Pick<
    KeyboardEvent,
    'altKey' | 'ctrlKey' | 'defaultPrevented' | 'key' | 'metaKey' | 'target'
  >,
) {
  if (event.defaultPrevented || event.metaKey || event.ctrlKey || event.altKey) return null;
  if (isEditableKeyboardTarget(event.target)) return null;
  return readerPageTurnDirectionFromKey(event.key);
}

export function isEditableKeyboardTarget(target: EventTarget | null) {
  return matchesKeyboardTargetSelector(
    target,
    'input, textarea, select, button, [contenteditable=""], [contenteditable="true"], [role="textbox"]',
  );
}
