import React from 'react';
import { useStableCallback } from '@yomitomo/reader-ui/use-stable-callback';
import { playAppSoundEffect } from '../sound/app-sound-effects';

type SettingsElasticSliderProps = {
  ariaLabel: string;
  disabled?: boolean;
  formatValue: (value: number) => string;
  max: number;
  min: number;
  step: number;
  tickVolume?: (value: number) => number;
  value: number;
  onCommit: (value: number) => void;
  onValueChange: (value: number) => void;
};

const DEFAULT_TRACK_WIDTH = 236;
const KNOB_SIZE = 32;
const TRACK_PAD = 4;
const TICK_EDGE = 14;
const TICK_COUNT = 21;
const TICK_GAP = 3.5;
const KEY_BUBBLE_HIDE_MS = 650;

const elasticSliderCommitKeys = new Set([
  'ArrowLeft',
  'ArrowRight',
  'ArrowUp',
  'ArrowDown',
  'Home',
  'End',
  'PageUp',
  'PageDown',
]);

const tickIndices = Array.from({ length: TICK_COUNT }, (_, index) => index);

function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value));
}

function decimalsForStep(step: number) {
  const [, decimals = ''] = step.toString().split('.');
  return decimals.length;
}

function roundToStep(value: number, min: number, max: number, step: number) {
  const rounded = min + Math.round((value - min) / step) * step;
  return Number(clamp(rounded, min, max).toFixed(decimalsForStep(step)));
}

function valueToRatio(value: number, min: number, max: number) {
  const span = max - min;
  if (span <= 0) return 0;
  return clamp((value - min) / span, 0, 1);
}

function prefersReducedMotion() {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  );
}

function waveSample(index: number, seed: number, timeSec: number) {
  return (
    0.55 * Math.sin(index * 0.9 - timeSec * 4.2 + seed) +
    0.3 * Math.sin(index * 2.3 + timeSec * 6.1) +
    0.15 * Math.sin(index * 5.1 - timeSec * 9.3 + seed * 2)
  );
}

type SliderMotion = {
  shownRatio: number;
  stretch: number;
  stretchVel: number;
  lastKnobLeft: number;
  energy: number;
  dragging: boolean;
  grabOffset: number;
  frameId: number | null;
  prevTime: number;
  keyBubbleTimer: number | null;
  lastValue: number;
  lastDisabled: boolean;
  pendingCommitValue: number;
  tickHeights: number[];
  tickOn: Array<boolean | null>;
};

function createInitialMotion(initialRatio: number, value: number, disabled: boolean): SliderMotion {
  const initialTravel = DEFAULT_TRACK_WIDTH - TRACK_PAD * 2 - KNOB_SIZE;
  return {
    shownRatio: initialRatio,
    stretch: 1,
    stretchVel: 0,
    lastKnobLeft: TRACK_PAD + initialRatio * initialTravel,
    energy: 0,
    dragging: false,
    grabOffset: 0,
    frameId: null,
    prevTime: 0,
    keyBubbleTimer: null,
    lastValue: value,
    lastDisabled: disabled,
    pendingCommitValue: value,
    tickHeights: Array.from({ length: TICK_COUNT }, () => 2.5),
    tickOn: Array.from({ length: TICK_COUNT }, () => null),
  };
}

export function SettingsElasticSlider({
  ariaLabel,
  disabled = false,
  formatValue,
  max,
  min,
  step,
  tickVolume,
  value,
  onCommit,
  onValueChange,
}: SettingsElasticSliderProps) {
  const trackRef = React.useRef<HTMLDivElement | null>(null);
  const fillRef = React.useRef<HTMLSpanElement | null>(null);
  const knobRef = React.useRef<HTMLSpanElement | null>(null);
  const bubbleRef = React.useRef<HTMLSpanElement | null>(null);
  const tickRefs = React.useRef<Array<HTMLSpanElement | null>>([]);
  const wave1Ref = React.useRef<SVGPathElement | null>(null);
  const wave2Ref = React.useRef<SVGPathElement | null>(null);
  const muteCrossRef = React.useRef<SVGPathElement | null>(null);
  const motionRef = React.useRef<SliderMotion | null>(null);

  const [{ dragging, knobHovered, keyboardActive }, dispatch] = React.useReducer(
    elasticSliderReducer,
    {
      dragging: false,
      knobHovered: false,
      keyboardActive: false,
    },
  );

  const readProps = useStableCallback(() => ({
    disabled,
    max,
    min,
    value,
  }));

  const displayValue = formatValue(value);
  const bubbleVisible = !disabled && (dragging || knobHovered || keyboardActive);

  function ensureMotion() {
    if (motionRef.current === null) {
      const latest = readProps();
      motionRef.current = createInitialMotion(
        valueToRatio(latest.value, latest.min, latest.max),
        latest.value,
        latest.disabled,
      );
    }
    return motionRef.current;
  }

  function measureTrackWidth() {
    const track = trackRef.current;
    if (!track) return DEFAULT_TRACK_WIDTH;
    const width = track.clientWidth || track.getBoundingClientRect().width;
    return width > KNOB_SIZE + TRACK_PAD * 2 ? width : DEFAULT_TRACK_WIDTH;
  }

  function clearKeyBubbleTimer() {
    const motion = motionRef.current;
    if (!motion || motion.keyBubbleTimer === null) return;
    window.clearTimeout(motion.keyBubbleTimer);
    motion.keyBubbleTimer = null;
  }

  function stopFrame() {
    const motion = motionRef.current;
    if (!motion || motion.frameId === null) return;
    window.cancelAnimationFrame(motion.frameId);
    motion.frameId = null;
  }

  function paintFrame(now: number, snap = false) {
    const motion = ensureMotion();
    const fill = fillRef.current;
    const knob = knobRef.current;
    const bubble = bubbleRef.current;
    if (!fill || !knob || !bubble) return false;

    const latest = readProps();
    const targetRatio = valueToRatio(latest.value, latest.min, latest.max);
    const trackWidth = measureTrackWidth();
    const travel = Math.max(1, trackWidth - TRACK_PAD * 2 - KNOB_SIZE);
    const tickStep = (trackWidth - TICK_EDGE * 2) / (TICK_COUNT - 1);
    const reduced = snap || prefersReducedMotion();

    const dt =
      motion.prevTime > 0
        ? Math.min(0.05, Math.max(0.001, (now - motion.prevTime) / 1000))
        : 1 / 60;
    motion.prevTime = now;
    const timeSec = now / 1000;

    if (latest.disabled) {
      motion.dragging = false;
      motion.energy = 0;
    }

    if (reduced) {
      motion.shownRatio = targetRatio;
      motion.stretch = 1;
      motion.stretchVel = 0;
      motion.energy = 0;
    } else {
      const followRate = motion.dragging ? 30 : 14;
      motion.shownRatio += (targetRatio - motion.shownRatio) * (1 - Math.exp(-dt * followRate));
      if (Math.abs(targetRatio - motion.shownRatio) < 0.0004) {
        motion.shownRatio = targetRatio;
      }
    }

    const knobLeft = TRACK_PAD + motion.shownRatio * travel;
    const velocity = snap ? 0 : (knobLeft - motion.lastKnobLeft) / dt;
    motion.lastKnobLeft = knobLeft;

    if (!reduced) {
      const targetStretch =
        1 + Math.min(Math.abs(velocity) / 1150, 0.2) + (motion.dragging ? 0.04 : 0);
      motion.stretchVel += ((targetStretch - motion.stretch) * 420 - motion.stretchVel * 22) * dt;
      motion.stretch += motion.stretchVel * dt;
      if (
        !motion.dragging &&
        Math.abs(motion.stretch - 1) < 0.0015 &&
        Math.abs(motion.stretchVel) < 0.01
      ) {
        motion.stretch = 1;
        motion.stretchVel = 0;
      }
      if (!motion.dragging) {
        motion.energy = Math.max(0, motion.energy - dt * 1.45);
      }
    }

    const knobWidth = KNOB_SIZE * motion.stretch;
    const knobX = knobLeft + KNOB_SIZE / 2 - knobWidth / 2;
    const scaleY = 1 - (motion.stretch - 1) * 0.35;
    const rimAngle =
      motion.shownRatio * 360 + (reduced ? 0 : Math.sin(timeSec * 2.2) * 12 * motion.energy);

    knob.style.width = `${knobWidth}px`;
    knob.style.transform = `translateX(${knobX}px) scaleY(${scaleY})`;
    knob.style.setProperty('--settings-elastic-slider-rim', `${rimAngle}deg`);

    const knobCenter = knobLeft + KNOB_SIZE / 2;
    fill.style.width = `${knobCenter}px`;
    bubble.style.left = `${knobCenter}px`;

    const level = motion.shownRatio;
    const baseHeight = 7 + level * 5;
    const waveAmp = Math.max(0, (level - 0.12) / 0.88) * 12 * motion.energy;
    let tickMoving = false;

    for (let i = 0; i < TICK_COUNT; i += 1) {
      const tickEl = tickRefs.current[i];
      if (!tickEl) continue;
      const tickX = TICK_EDGE + i * tickStep;
      const leftOf = tickX < knobX - TICK_GAP;
      const rightOf = tickX > knobX + knobWidth + TICK_GAP;

      if (!leftOf && !rightOf) {
        tickEl.style.opacity = '0';
        continue;
      }
      tickEl.style.opacity = '1';

      const activeTick = leftOf && !latest.disabled;
      let targetHeight: number;
      if (activeTick) {
        const dist = (knobX - tickX) / tickStep;
        const taper = Math.min(1, 0.4 + dist * 0.28);
        const staticContour = 0.78 + 0.22 * Math.sin(i * 0.85 + 0.6);
        const dynamicWave =
          waveAmp > 0 ? waveAmp * (0.5 + 0.5 * waveSample(i, (i * 1.37) % 10, timeSec)) : 0;
        targetHeight = Math.max(4, (baseHeight * staticContour + dynamicWave) * taper);
      } else {
        targetHeight = 2.5;
      }

      if (reduced) {
        motion.tickHeights[i] = targetHeight;
      } else {
        motion.tickHeights[i] += (targetHeight - motion.tickHeights[i]) * (1 - Math.exp(-dt * 18));
        if (Math.abs(targetHeight - motion.tickHeights[i]) > 0.08) {
          tickMoving = true;
        } else {
          motion.tickHeights[i] = targetHeight;
        }
      }

      if (motion.tickOn[i] !== activeTick) {
        tickEl.dataset.state = activeTick ? 'on' : 'off';
        motion.tickOn[i] = activeTick;
      }

      const height = motion.tickHeights[i];
      const halfWidth = activeTick ? 1.25 : 1;
      tickEl.style.height = `${height}px`;
      tickEl.style.transform = `translate(${tickX - halfWidth}px, ${-height / 2}px)`;
    }

    const muted = latest.disabled || level <= 0.005;
    if (wave1Ref.current) wave1Ref.current.style.opacity = muted ? '0' : '1';
    if (wave2Ref.current) {
      const loud = !muted && level > 0.5;
      wave2Ref.current.style.opacity = loud ? '1' : '0';
      wave2Ref.current.style.transform = loud ? 'scale(1)' : 'scale(0.6)';
    }
    if (muteCrossRef.current) muteCrossRef.current.style.opacity = muted ? '1' : '0';

    if (reduced) return false;
    return (
      motion.dragging ||
      Math.abs(targetRatio - motion.shownRatio) > 0.0004 ||
      Math.abs(motion.stretch - 1) > 0.0015 ||
      Math.abs(motion.stretchVel) > 0.01 ||
      motion.energy > 0.005 ||
      tickMoving
    );
  }

  const wakeLoop = useStableCallback(() => {
    const motion = ensureMotion();
    if (motion.frameId !== null) return;
    motion.prevTime = performance.now();
    const stepFrame = (now: number) => {
      const current = motionRef.current;
      if (!current) return;
      const needsMore = paintFrame(now, false);
      if (needsMore) {
        current.frameId = window.requestAnimationFrame(stepFrame);
      } else {
        current.frameId = null;
      }
    };
    motion.frameId = window.requestAnimationFrame(stepFrame);
  });

  const bindTrack = useStableCallback((node: HTMLDivElement | null) => {
    trackRef.current = node;
    if (!node) return;

    ensureMotion();
    paintFrame(performance.now(), true);

    let resizeObserver: ResizeObserver | null = null;
    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(() => {
        paintFrame(performance.now(), true);
      });
      resizeObserver.observe(node);
    }

    return () => {
      resizeObserver?.disconnect();
      clearKeyBubbleTimer();
      stopFrame();
      if (trackRef.current === node) {
        trackRef.current = null;
      }
    };
  });

  const syncExternalProps = useStableCallback((node: HTMLSpanElement | null) => {
    if (!node) return;
    const motion = ensureMotion();
    const latest = readProps();
    const valueChanged = latest.value !== motion.lastValue;
    const disabledChanged = latest.disabled !== motion.lastDisabled;
    motion.lastValue = latest.value;
    motion.lastDisabled = latest.disabled;
    motion.pendingCommitValue = latest.value;

    if (disabledChanged && latest.disabled) {
      motion.dragging = false;
      motion.energy = 0;
      clearKeyBubbleTimer();
      dispatch({ type: 'disabled' });
      paintFrame(performance.now(), true);
      stopFrame();
      return;
    }

    if (disabledChanged && !latest.disabled) {
      motion.energy = 0.85;
      wakeLoop();
      return;
    }

    if (valueChanged) {
      wakeLoop();
    }
  });

  function valueFromClientX(clientX: number, grabOffset: number) {
    const track = trackRef.current;
    if (!track) return value;
    const rect = track.getBoundingClientRect();
    const width = rect.width > 0 ? rect.width : DEFAULT_TRACK_WIDTH;
    const left = rect.width > 0 ? rect.left : 0;
    const travel = Math.max(1, width - TRACK_PAD * 2 - KNOB_SIZE);
    const localX = clientX - left - grabOffset - KNOB_SIZE / 2;
    const ratio = clamp((localX - TRACK_PAD) / travel, 0, 1);
    const rawValue = min + ratio * (max - min);
    // Keep pointer dragging smooth at 1-unit resolution for integer ranges while respecting fractional steps.
    const dragStep = step >= 1 ? 1 : step;
    return roundToStep(rawValue, min, max, dragStep);
  }

  function emitTick(nextValue: number) {
    playAppSoundEffect(
      'ui.slider_tick',
      tickVolume ? { soundEffectsVolume: tickVolume(nextValue) } : undefined,
      { ratio: valueToRatio(nextValue, min, max) },
    );
  }

  function handlePointerDown(event: React.PointerEvent<HTMLDivElement>) {
    if (disabled || event.button !== 0) return;
    const track = trackRef.current;
    if (!track) return;

    const motion = ensureMotion();
    event.preventDefault();
    event.currentTarget.setPointerCapture?.(event.pointerId);

    const rect = track.getBoundingClientRect();
    const width = rect.width > 0 ? rect.width : DEFAULT_TRACK_WIDTH;
    const left = rect.width > 0 ? rect.left : 0;
    const travel = Math.max(1, width - TRACK_PAD * 2 - KNOB_SIZE);
    const pointerX = event.clientX - left;
    const shownCenter = TRACK_PAD + motion.shownRatio * travel + KNOB_SIZE / 2;
    const shownWidth = KNOB_SIZE * motion.stretch;
    const shownLeft = shownCenter - shownWidth / 2;
    motion.grabOffset =
      pointerX >= shownLeft && pointerX <= shownLeft + shownWidth ? pointerX - shownCenter : 0;

    motion.dragging = true;
    motion.energy = 1;
    clearKeyBubbleTimer();
    dispatch({ type: 'dragStarted' });

    const nextValue = valueFromClientX(event.clientX, motion.grabOffset);
    motion.pendingCommitValue = nextValue;
    if (nextValue !== value) emitTick(nextValue);
    onValueChange(nextValue);
    wakeLoop();
  }

  function handlePointerMove(event: React.PointerEvent<HTMLDivElement>) {
    const motion = motionRef.current;
    if (!motion || !motion.dragging || disabled) return;
    motion.energy = 1;
    const nextValue = valueFromClientX(event.clientX, motion.grabOffset);
    motion.pendingCommitValue = nextValue;
    if (nextValue !== value) {
      emitTick(nextValue);
      onValueChange(nextValue);
    }
    wakeLoop();
  }

  function finishPointerDrag(clientX: number | null) {
    const motion = motionRef.current;
    if (!motion || !motion.dragging) return;
    motion.dragging = false;
    dispatch({ type: 'dragEnded' });
    if (disabled) {
      motion.energy = 0;
      wakeLoop();
      return;
    }

    const nextValue =
      clientX === null ? motion.pendingCommitValue : valueFromClientX(clientX, motion.grabOffset);
    motion.pendingCommitValue = nextValue;
    motion.energy = 1;
    if (nextValue !== value) {
      onValueChange(nextValue);
    }
    onCommit(nextValue);
    wakeLoop();
  }

  function handlePointerUp(event: React.PointerEvent<HTMLDivElement>) {
    finishPointerDrag(event.clientX);
  }

  function handlePointerCancel() {
    finishPointerDrag(null);
  }

  function handleKeyDown(event: React.KeyboardEvent<HTMLDivElement>) {
    if (disabled) return;
    const motion = ensureMotion();

    const fineStep = step >= 1 && event.shiftKey ? 1 : step;
    const precision = step >= 1 ? 1 : step;
    let nextValue: number | null = null;
    if (event.key === 'ArrowRight' || event.key === 'ArrowUp') nextValue = value + fineStep;
    if (event.key === 'ArrowLeft' || event.key === 'ArrowDown') nextValue = value - fineStep;
    if (event.key === 'PageUp') nextValue = value + step * 4;
    if (event.key === 'PageDown') nextValue = value - step * 4;
    if (event.key === 'Home') nextValue = min;
    if (event.key === 'End') nextValue = max;
    if (nextValue === null) return;

    event.preventDefault();
    const clamped = roundToStep(nextValue, min, max, precision);
    motion.pendingCommitValue = clamped;
    motion.energy = 1;
    dispatch({ type: 'keyboardActivated' });
    clearKeyBubbleTimer();
    motion.keyBubbleTimer = window.setTimeout(() => {
      const current = motionRef.current;
      if (current) current.keyBubbleTimer = null;
      dispatch({ type: 'keyboardSettled' });
    }, KEY_BUBBLE_HIDE_MS);

    if (clamped !== value) emitTick(clamped);
    onValueChange(clamped);
    wakeLoop();
  }

  function handleKeyUp(event: React.KeyboardEvent<HTMLDivElement>) {
    if (disabled || !elasticSliderCommitKeys.has(event.key)) return;
    const motion = ensureMotion();
    motion.energy = 1;
    onCommit(motion.pendingCommitValue);
    wakeLoop();
  }

  function handleBlur() {
    clearKeyBubbleTimer();
    dispatch({ type: 'blurred' });
    if (!disabled) {
      onCommit(motionRef.current ? motionRef.current.pendingCommitValue : value);
    }
  }

  return (
    <div
      className="settings-elastic-slider-control"
      data-active={bubbleVisible ? 'true' : 'false'}
      data-disabled={disabled ? 'true' : undefined}
    >
      <div
        ref={bindTrack}
        className="settings-elastic-slider"
        data-active={bubbleVisible ? 'true' : 'false'}
        data-disabled={disabled ? 'true' : undefined}
        role="slider"
        tabIndex={disabled ? -1 : 0}
        aria-disabled={disabled || undefined}
        aria-label={ariaLabel}
        aria-orientation="horizontal"
        aria-valuemax={max}
        aria-valuemin={min}
        aria-valuenow={value}
        aria-valuetext={displayValue}
        onBlur={handleBlur}
        onKeyDown={handleKeyDown}
        onKeyUp={handleKeyUp}
        onPointerCancel={handlePointerCancel}
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={handlePointerUp}
      >
        <span ref={fillRef} className="settings-elastic-slider-fill" aria-hidden="true" />
        <span className="settings-elastic-slider-ticks" aria-hidden="true">
          {tickIndices.map((index) => (
            <span
              key={index}
              ref={(node) => {
                tickRefs.current[index] = node;
              }}
              className="settings-elastic-slider-tick"
            />
          ))}
        </span>
        <span
          ref={bubbleRef}
          className="settings-elastic-slider-bubble"
          data-visible={bubbleVisible ? 'true' : 'false'}
          aria-hidden="true"
        >
          {displayValue}
        </span>
        <span
          ref={knobRef}
          className="settings-elastic-slider-knob"
          aria-hidden="true"
          onPointerEnter={() => {
            if (!disabled) dispatch({ type: 'knobEntered' });
          }}
          onPointerLeave={() => dispatch({ type: 'knobLeft' })}
        >
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.8"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            <path d="M3.5 9.2h3L11 5.5v13l-4.5-3.7h-3z" />
            <path ref={wave1Ref} d="M14.2 10.1a2.6 2.6 0 0 1 0 3.8" />
            <path ref={wave2Ref} d="M16.8 7.8a5.8 5.8 0 0 1 0 8.4" />
            <path ref={muteCrossRef} d="M15 9.5l5 5M20 9.5l-5 5" />
          </svg>
        </span>
        <span
          key={`${value}:${disabled ? 1 : 0}`}
          ref={syncExternalProps}
          aria-hidden="true"
          hidden
        />
      </div>
      <span className="settings-elastic-slider-value" aria-hidden="true">
        {displayValue}
      </span>
    </div>
  );
}

type ElasticSliderState = {
  dragging: boolean;
  knobHovered: boolean;
  keyboardActive: boolean;
};

type ElasticSliderEvent =
  | { type: 'dragStarted' }
  | { type: 'dragEnded' }
  | { type: 'knobEntered' }
  | { type: 'knobLeft' }
  | { type: 'keyboardActivated' }
  | { type: 'keyboardSettled' }
  | { type: 'blurred' }
  | { type: 'disabled' };

function elasticSliderReducer(
  state: ElasticSliderState,
  event: ElasticSliderEvent,
): ElasticSliderState {
  switch (event.type) {
    case 'dragStarted':
      return { ...state, dragging: true, keyboardActive: false };
    case 'dragEnded':
      return { ...state, dragging: false };
    case 'knobEntered':
      return { ...state, knobHovered: true };
    case 'knobLeft':
      return { ...state, knobHovered: false };
    case 'keyboardActivated':
      return { ...state, keyboardActive: true };
    case 'keyboardSettled':
      return { ...state, keyboardActive: false };
    case 'blurred':
      return { ...state, keyboardActive: false };
    case 'disabled':
      return { dragging: false, knobHovered: false, keyboardActive: false };
  }
}
