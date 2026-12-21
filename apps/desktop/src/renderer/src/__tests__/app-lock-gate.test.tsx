// @vitest-environment jsdom

import { cleanup, createEvent, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AppLockGate } from '../app-lock/app-lock-gate';
import {
  SlideToUnlock,
  SlideToUnlockHandle,
  SlideToUnlockTrack,
} from '../components/ui/slide-to-unlock';
import { initializeAppI18n } from '../i18n/app-i18n';

const originalElementFromPointDescriptor = Object.getOwnPropertyDescriptor(
  document,
  'elementFromPoint',
);

function dispatchPointerEvent(
  target: EventTarget,
  type: 'pointerdown' | 'pointermove' | 'pointerup',
  coords: { x: number; y: number },
) {
  const event = new MouseEvent(type, {
    bubbles: true,
    button: 0,
    cancelable: true,
    clientX: coords.x,
    clientY: coords.y,
  });
  Object.defineProperties(event, {
    isPrimary: { value: true },
    pageX: { value: coords.x },
    pageY: { value: coords.y },
    pointerType: { value: 'mouse' },
  });
  target.dispatchEvent(event);
}

beforeEach(() => {
  initializeAppI18n('zh-CN');
  Object.defineProperty(document, 'elementFromPoint', {
    configurable: true,
    value: vi.fn(() => null),
    writable: true,
  });
});

afterEach(() => {
  cleanup();
  if (originalElementFromPointDescriptor) {
    Object.defineProperty(document, 'elementFromPoint', originalElementFromPointDescriptor);
  } else {
    Reflect.deleteProperty(document, 'elementFromPoint');
  }
  Reflect.deleteProperty(window, 'yomitomoDesktop');
  vi.clearAllMocks();
});

describe('AppLockGate', () => {
  it('does not mount protected children while locked', () => {
    render(
      <AppLockGate enabled locked onStoreUpdated={vi.fn()}>
        {() => <span data-testid="protected-content">敏感内容</span>}
      </AppLockGate>,
    );

    expect(screen.queryByTestId('protected-content')).toBeNull();
    expect(screen.getByRole('dialog')).not.toBeNull();
  });

  it('advances to the PIN screen on single click and focuses the PIN input', async () => {
    render(
      <AppLockGate enabled locked onStoreUpdated={vi.fn()}>
        {() => <span data-testid="protected-content">敏感内容</span>}
      </AppLockGate>,
    );

    const handle = await screen.findByRole('button', { name: '滑动解锁' });

    fireEvent.click(handle);

    const pinInput = await screen.findByRole('textbox', { name: '应用锁 PIN' });
    await waitFor(() => {
      expect(document.activeElement).toBe(pinInput);
    });
  });

  it('advances to the PIN screen when pressing Enter on the slide handle', async () => {
    render(
      <AppLockGate enabled locked onStoreUpdated={vi.fn()}>
        {() => <span data-testid="protected-content">敏感内容</span>}
      </AppLockGate>,
    );

    const handle = await screen.findByRole('button', { name: '滑动解锁' });
    handle.focus();
    fireEvent.keyDown(handle, { key: 'Enter' });

    const pinInput = await screen.findByRole('textbox', { name: '应用锁 PIN' });
    await waitFor(() => {
      expect(document.activeElement).toBe(pinInput);
    });
  });

  it('advances to the PIN screen when pressing Space without default scroll', async () => {
    render(
      <AppLockGate enabled locked onStoreUpdated={vi.fn()}>
        {() => <span data-testid="protected-content">敏感内容</span>}
      </AppLockGate>,
    );

    const handle = await screen.findByRole('button', { name: '滑动解锁' });
    handle.focus();
    const spaceEvent = createEvent.keyDown(handle, { key: ' ' });
    fireEvent(handle, spaceEvent);

    expect(spaceEvent.defaultPrevented).toBe(true);
    expect(await screen.findByRole('textbox', { name: '应用锁 PIN' })).not.toBeNull();
  });
});

describe('SlideToUnlockHandle', () => {
  it('calls onUnlock only once across rapid clicks and keyboard presses', () => {
    const onUnlock = vi.fn();
    render(
      <SlideToUnlock onUnlock={onUnlock}>
        <SlideToUnlockTrack>
          <SlideToUnlockHandle aria-label="滑动解锁" />
        </SlideToUnlockTrack>
      </SlideToUnlock>,
    );

    const handle = screen.getByRole('button', { name: '滑动解锁' });
    fireEvent.click(handle);
    fireEvent.click(handle);
    fireEvent.keyDown(handle, { key: 'Enter' });
    fireEvent.keyDown(handle, { key: ' ' });

    expect(onUnlock).toHaveBeenCalledTimes(1);
  });

  it('does not unlock when a synthetic click follows a canceled drag', async () => {
    const onUnlock = vi.fn();
    const onDragStart = vi.fn();
    render(
      <SlideToUnlock onUnlock={onUnlock}>
        <SlideToUnlockTrack>
          <SlideToUnlockHandle aria-label="滑动解锁" onDragStart={onDragStart} />
        </SlideToUnlockTrack>
      </SlideToUnlock>,
    );

    const handle = screen.getByRole('button', { name: '滑动解锁' });
    dispatchPointerEvent(handle, 'pointerdown', { x: 10, y: 10 });
    dispatchPointerEvent(window, 'pointermove', { x: 40, y: 10 });

    await waitFor(() => {
      expect(onDragStart).toHaveBeenCalledTimes(1);
    });

    dispatchPointerEvent(window, 'pointerup', { x: 40, y: 10 });
    fireEvent.click(handle);

    expect(onUnlock).not.toHaveBeenCalled();

    // Subsequent normal click still unlocks
    dispatchPointerEvent(handle, 'pointerdown', { x: 10, y: 10 });
    fireEvent.click(handle);
    expect(onUnlock).toHaveBeenCalledTimes(1);
  });

  it('ignores modified keys and IME composition on the slide handle', () => {
    const onUnlock = vi.fn();
    render(
      <SlideToUnlock onUnlock={onUnlock}>
        <SlideToUnlockTrack>
          <SlideToUnlockHandle aria-label="滑动解锁" />
        </SlideToUnlockTrack>
      </SlideToUnlock>,
    );

    const handle = screen.getByRole('button', { name: '滑动解锁' });
    fireEvent.keyDown(handle, { ctrlKey: true, key: ' ' });
    fireEvent.keyDown(handle, { key: ' ', metaKey: true });
    fireEvent.keyDown(handle, { altKey: true, key: 'Enter' });
    fireEvent.keyDown(handle, { isComposing: true, key: 'Enter' });

    expect(onUnlock).not.toHaveBeenCalled();
  });

  it('recovers for direct click activation after a canceled drag released outside the handle', async () => {
    const onUnlock = vi.fn();
    const onDragStart = vi.fn();
    const onDragEnd = vi.fn();
    render(
      <SlideToUnlock onUnlock={onUnlock}>
        <SlideToUnlockTrack>
          <SlideToUnlockHandle
            aria-label="滑动解锁"
            onDragEnd={onDragEnd}
            onDragStart={onDragStart}
          />
        </SlideToUnlockTrack>
      </SlideToUnlock>,
    );

    const handle = screen.getByRole('button', { name: '滑动解锁' });
    dispatchPointerEvent(handle, 'pointerdown', { x: 10, y: 10 });
    dispatchPointerEvent(window, 'pointermove', { x: 40, y: 10 });
    await waitFor(() => {
      expect(onDragStart).toHaveBeenCalledTimes(1);
    });
    dispatchPointerEvent(window, 'pointerup', { x: 40, y: 10 });
    await waitFor(() => {
      expect(onDragEnd).toHaveBeenCalledTimes(1);
    });

    // No synthetic click fires when pointer is released outside the handle; after the turn settles,
    // a programmatic/assistive-tech click without pointerdown should still unlock.
    await new Promise((resolve) => window.setTimeout(resolve, 0));
    fireEvent.click(handle);
    expect(onUnlock).toHaveBeenCalledTimes(1);
  });
});
