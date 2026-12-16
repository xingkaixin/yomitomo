// @vitest-environment jsdom

import { cleanup, fireEvent, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  isEditableKeyboardTarget,
  readerPageTurnDirectionFromKeyboardEvent,
  useReaderPageTurnKeys,
} from '../shell/use-reader-page-turn-keys';

afterEach(() => {
  cleanup();
  document.body.innerHTML = '';
});

function keyEvent(key: string, target: EventTarget | null = document.body) {
  return {
    altKey: false,
    ctrlKey: false,
    defaultPrevented: false,
    key,
    metaKey: false,
    target,
  };
}

describe('reader page turn keys', () => {
  it('detects editable targets by closest() instead of same-window Element identity', () => {
    const crossDocumentLikeTarget = {
      closest: (selector: string) => (selector.includes('button') ? {} : null),
    } as unknown as EventTarget;

    expect(isEditableKeyboardTarget(crossDocumentLikeTarget)).toBe(true);
    expect(
      readerPageTurnDirectionFromKeyboardEvent(keyEvent('ArrowRight', crossDocumentLikeTarget)),
    ).toBeNull();
  });

  it('ignores focused buttons by default and allows them only when opted in', () => {
    const button = document.createElement('button');
    const input = document.createElement('input');
    document.body.append(button, input);

    const onTurnPage = vi.fn();
    const { rerender } = renderHook(
      ({ allowFocusedButton }: { allowFocusedButton?: boolean }) =>
        useReaderPageTurnKeys({ allowFocusedButton, onTurnPage }),
      { initialProps: { allowFocusedButton: false } },
    );

    button.focus();
    fireEvent.keyDown(button, { key: 'ArrowRight' });
    expect(onTurnPage).not.toHaveBeenCalled();

    rerender({ allowFocusedButton: true });
    fireEvent.keyDown(button, { key: 'ArrowRight' });
    expect(onTurnPage).toHaveBeenCalledWith('right');

    onTurnPage.mockClear();
    input.focus();
    fireEvent.keyDown(input, { key: 'ArrowRight' });
    expect(onTurnPage).not.toHaveBeenCalled();
  });
});
