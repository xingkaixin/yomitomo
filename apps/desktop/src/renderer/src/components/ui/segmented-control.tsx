import React from 'react';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { cn } from '../../lib/utils';
import { playAppSoundEffect } from '../../sound/app-sound-effects';

export type SegmentedControlOption<T extends string> = {
  value: T;
  label: React.ReactNode;
  ariaLabel?: string;
  tooltip?: React.ReactNode;
  disabled?: boolean;
};

export type SegmentedControlProps<T extends string> = {
  value: T;
  options: Array<SegmentedControlOption<T>>;
  onValueChange: (value: T) => void;
  'aria-label': string;
  role?: 'radiogroup' | 'tablist';
  className?: string;
  optionClassName?: string;
  silentSound?: boolean;
};

export function SegmentedControl<T extends string>({
  value,
  options,
  onValueChange,
  'aria-label': ariaLabel,
  role = 'radiogroup',
  className,
  optionClassName,
  silentSound = false,
}: SegmentedControlProps<T>) {
  const selectedIndex = Math.max(
    options.findIndex((option) => option.value === value),
    0,
  );
  const enabledOptions = options.filter((option) => !option.disabled);
  const currentEnabledIndex = Math.max(
    enabledOptions.findIndex((option) => option.value === value),
    0,
  );

  function selectValue(nextValue: T) {
    if (!silentSound && nextValue !== value) {
      playAppSoundEffect('ui.segment_switch');
    }
    onValueChange(nextValue);
  }

  function moveSelection(direction: -1 | 1, group: HTMLDivElement) {
    if (enabledOptions.length === 0) return;
    const nextIndex =
      (currentEnabledIndex + direction + enabledOptions.length) % enabledOptions.length;
    selectValue(enabledOptions[nextIndex].value);
    group.querySelectorAll<HTMLButtonElement>(':scope > button:not(:disabled)')[nextIndex]?.focus();
  }

  return (
    <div
      aria-label={ariaLabel}
      className={cn('segmented-control', className)}
      role={role}
      style={
        {
          '--segment-count': options.length,
          '--segment-index': selectedIndex,
        } as React.CSSProperties
      }
      onKeyDown={(event) => {
        if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
          event.preventDefault();
          moveSelection(-1, event.currentTarget);
        }
        if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
          event.preventDefault();
          moveSelection(1, event.currentTarget);
        }
      }}
    >
      <span className="segmented-control-indicator" aria-hidden="true" />
      {options.map((option) => {
        const button = (
          <button
            aria-label={option.ariaLabel}
            aria-checked={role === 'radiogroup' ? value === option.value : undefined}
            aria-selected={role === 'tablist' ? value === option.value : undefined}
            className={cn('segmented-control-option', optionClassName)}
            disabled={option.disabled}
            key={option.tooltip ? undefined : option.value}
            role={role === 'tablist' ? 'tab' : 'radio'}
            tabIndex={option.value === enabledOptions[currentEnabledIndex]?.value ? 0 : -1}
            type="button"
            onClick={() => selectValue(option.value)}
          >
            {option.label}
          </button>
        );
        if (!option.tooltip) return button;
        return (
          <ReaderTooltip content={option.tooltip} key={option.value} side="top">
            {button}
          </ReaderTooltip>
        );
      })}
    </div>
  );
}
