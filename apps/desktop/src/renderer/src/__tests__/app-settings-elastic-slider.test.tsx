// @vitest-environment jsdom

import React from 'react';
import { cleanup, fireEvent, render } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { SettingsElasticSlider } from '../settings/app-settings-elastic-slider';

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function mockTrackRect(element: HTMLElement, left = 0, width = 236) {
  vi.spyOn(element, 'getBoundingClientRect').mockReturnValue({
    bottom: 40,
    height: 40,
    left,
    right: left + width,
    toJSON: () => ({}),
    top: 0,
    width,
    x: left,
    y: 0,
  });
}

function ControlledSlider({
  initialValue = 70,
  disabled = false,
  onCommit = vi.fn(),
  onValueChange = vi.fn(),
}: {
  initialValue?: number;
  disabled?: boolean;
  onCommit?: (value: number) => void;
  onValueChange?: (value: number) => void;
}) {
  const [value, setValue] = React.useState(initialValue);
  return (
    <SettingsElasticSlider
      ariaLabel="音效响度"
      disabled={disabled}
      formatValue={(next) => `${next}%`}
      max={100}
      min={0}
      step={5}
      value={value}
      onCommit={onCommit}
      onValueChange={(next) => {
        setValue(next);
        onValueChange(next);
      }}
    />
  );
}

describe('SettingsElasticSlider', () => {
  it('updates value during pointer drag, clamps at bounds, and commits once on release or cancel', () => {
    const onCommit = vi.fn();
    const onValueChange = vi.fn();
    const { getByRole } = render(
      <ControlledSlider initialValue={50} onCommit={onCommit} onValueChange={onValueChange} />,
    );
    const slider = getByRole('slider', { name: '音效响度' });
    mockTrackRect(slider, 100, 236);

    fireEvent.pointerDown(slider, { button: 0, clientX: 500, pointerId: 1 });
    expect(slider.getAttribute('aria-valuenow')).toBe('100');

    fireEvent.pointerMove(slider, { clientX: 10, pointerId: 1 });
    expect(slider.getAttribute('aria-valuenow')).toBe('0');

    fireEvent.pointerUp(slider, { clientX: 218, pointerId: 1 });
    expect(slider.getAttribute('aria-valuenow')).toBe('50');
    expect(onCommit).toHaveBeenCalledTimes(1);
    expect(onCommit).toHaveBeenLastCalledWith(50);

    fireEvent.pointerDown(slider, { button: 0, clientX: 336, pointerId: 2 });
    fireEvent.pointerCancel(slider, { pointerId: 2 });
    expect(onCommit).toHaveBeenCalledTimes(2);
    expect(onCommit).toHaveBeenLastCalledWith(100);
  });

  it('catches the visible knob mid-animation without jumping or losing full track range', () => {
    const queue = new Map<number, FrameRequestCallback>();
    let nextId = 1;
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
      const id = nextId;
      nextId += 1;
      queue.set(id, cb);
      return id;
    });
    vi.spyOn(window, 'cancelAnimationFrame').mockImplementation((id) => {
      queue.delete(id);
    });

    const onCommit = vi.fn();
    const { getByRole } = render(<ControlledSlider initialValue={20} onCommit={onCommit} />);
    const slider = getByRole('slider', { name: '音效响度' });
    mockTrackRect(slider, 0, 236);

    // Trigger End so target jumps to 100% while the visual knob is still near 20% (center ~59px)
    fireEvent.keyDown(slider, { key: 'End' });
    expect(slider.getAttribute('aria-valuenow')).toBe('100');

    // Grab the visible knob near its right edge (~69px, +10px off its ~59px center)
    fireEvent.pointerDown(slider, { button: 0, clientX: 69, pointerId: 3 });
    expect(slider.getAttribute('aria-valuenow')).toBe('20');

    // Dragging all the way to the left bound still reaches 0%
    fireEvent.pointerMove(slider, { clientX: 0, pointerId: 3 });
    expect(slider.getAttribute('aria-valuenow')).toBe('0');
    fireEvent.pointerUp(slider, { clientX: 0, pointerId: 3 });
    expect(onCommit).toHaveBeenLastCalledWith(0);
  });

  it('steps cleanly from off-grid values with keyboard arrows and commits on keyup', () => {
    const onCommit = vi.fn();
    const { getByRole } = render(<ControlledSlider initialValue={82} onCommit={onCommit} />);
    const slider = getByRole('slider', { name: '音效响度' });

    fireEvent.keyDown(slider, { key: 'ArrowRight' });
    expect(slider.getAttribute('aria-valuenow')).toBe('87');
    fireEvent.keyUp(slider, { key: 'ArrowRight' });
    expect(onCommit).toHaveBeenLastCalledWith(87);

    fireEvent.keyDown(slider, { key: 'ArrowLeft' });
    expect(slider.getAttribute('aria-valuenow')).toBe('82');
    fireEvent.keyUp(slider, { key: 'ArrowLeft' });
    expect(onCommit).toHaveBeenLastCalledWith(82);

    fireEvent.keyDown(slider, { key: 'ArrowLeft', shiftKey: true });
    expect(slider.getAttribute('aria-valuenow')).toBe('81');
    fireEvent.keyUp(slider, { key: 'ArrowLeft' });
    expect(onCommit).toHaveBeenLastCalledWith(81);

    fireEvent.keyDown(slider, { key: 'Home' });
    expect(slider.getAttribute('aria-valuenow')).toBe('0');
    fireEvent.keyDown(slider, { key: 'End' });
    expect(slider.getAttribute('aria-valuenow')).toBe('100');
  });

  it('wakes rAF on interaction, stops once settled, and cancels active motion + bubble when disabled', () => {
    let nextId = 1;
    const queue = new Map<number, FrameRequestCallback>();
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
      const id = nextId;
      nextId += 1;
      queue.set(id, cb);
      return id;
    });
    vi.spyOn(window, 'cancelAnimationFrame').mockImplementation((id) => {
      queue.delete(id);
    });

    const onCommit = vi.fn();
    const { getByRole, rerender } = render(
      <ControlledSlider initialValue={70} onCommit={onCommit} />,
    );
    const slider = getByRole('slider', { name: '音效响度' });

    expect(queue.size).toBe(0);

    fireEvent.keyDown(slider, { key: 'ArrowRight' });
    fireEvent.keyUp(slider, { key: 'ArrowRight' });
    expect(queue.size).toBe(1);
    expect(slider.dataset.active).toBe('true');

    let now = performance.now();
    for (let i = 0; i < 60 && queue.size > 0; i += 1) {
      now += 50;
      const callbacks = Array.from(queue.entries());
      queue.clear();
      for (const [, cb] of callbacks) {
        cb(now);
      }
    }
    expect(queue.size).toBe(0);

    // Start another interaction and disable the slider mid-animation
    fireEvent.keyDown(slider, { key: 'ArrowRight' });
    expect(queue.size).toBe(1);
    expect(slider.dataset.active).toBe('true');

    rerender(<ControlledSlider disabled initialValue={70} onCommit={onCommit} />);
    expect(queue.size).toBe(0);
    expect(slider.dataset.active).toBe('false');

    const commitCountBeforeDisabledInput = onCommit.mock.calls.length;
    fireEvent.keyDown(slider, { key: 'ArrowLeft' });
    fireEvent.keyUp(slider, { key: 'ArrowLeft' });
    expect(onCommit).toHaveBeenCalledTimes(commitCountBeforeDisabledInput);
  });
});
