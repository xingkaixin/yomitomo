import React from 'react';
import { useStableCallback } from '@yomitomo/reader-ui/use-stable-callback';
import './spring-progress-line.css';

type SpringProgressLineProps = {
  ariaLabel: string;
  paused?: boolean;
  percent: number;
  size?: 'default' | 'compact';
};

type SpringState = { value: number; velocity: number };

type WaveKnot = {
  x: number;
  y: number;
  releaseRate?: number;
  value: number;
  velocity: number;
};

type SpringRuntime = {
  progress: number;
  targetProgress: number;
  paused: boolean;
  ampScale: number;
  releaseAnchor: number | null;
  foldCenter: SpringState;
  foldWidth: SpringState;
  waves: WaveKnot[];
  frameId: number | null;
  lastTime: number;
};

const TRACK_WIDTH = 600;
const MAIN_MIDPOINT = -8;
const MIN_FOLD_END = 72;

function clampPercent(value: number) {
  if (!Number.isFinite(value)) return 0;
  return Math.max(0, Math.min(100, value));
}

function prefersReducedMotion() {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  );
}

// Closed-form underdamped spring preserves velocity across mid-flight pause/resume reversals.
function advanceSpring(
  spring: SpringState,
  target: number,
  dt: number,
  stiffness: number,
  damping: number,
) {
  const decayRate = damping / 2;
  const frequency = Math.sqrt(Math.max(0.001, stiffness - decayRate * decayRate));
  const distance = spring.value - target;
  const envelope = Math.exp(-decayRate * dt);
  const cosine = Math.cos(frequency * dt);
  const sineOverFrequency = Math.sin(frequency * dt) / frequency;
  const velocity = spring.velocity;
  spring.value =
    target + envelope * (distance * cosine + (velocity + decayRate * distance) * sineOverFrequency);
  spring.velocity =
    envelope *
    (velocity * cosine - (decayRate * velocity + stiffness * distance) * sineOverFrequency);
}

function createRuntime(initialPercent: number, paused: boolean, ampScale: number): SpringRuntime {
  const progress = clampPercent(initialPercent) / 100;
  const effectivePaused = paused && initialPercent < 100;
  const knotValue = effectivePaused && !prefersReducedMotion() ? 1 : 0;
  return {
    progress,
    targetProgress: progress,
    paused: effectivePaused,
    ampScale,
    releaseAnchor: null,
    foldCenter: { value: effectivePaused ? -68 : -104, velocity: 0 },
    foldWidth: { value: effectivePaused ? 1 : 2.9, velocity: 0 },
    waves: [
      { x: -34, y: 0, value: 0, velocity: 0 },
      { x: -16, y: -11, releaseRate: 18.8, value: knotValue, velocity: 0 },
      { x: 0, y: 11, releaseRate: 20.8, value: knotValue, velocity: 0 },
      { x: 16, y: -5.5, releaseRate: 23.5, value: knotValue, velocity: 0 },
      { x: 32, y: 0, value: 0, velocity: 0 },
    ],
    frameId: null,
    lastTime: 0,
  };
}

function valleyAt(runtime: SpringRuntime, end: number, width: number) {
  return runtime.releaseAnchor === null
    ? end + runtime.foldCenter.value
    : runtime.releaseAnchor - MAIN_MIDPOINT * width;
}

function buildLinePath(runtime: SpringRuntime, reduced: boolean) {
  const end = TRACK_WIDTH * runtime.progress;
  if (end <= 0.5) return 'M 0 0 L 0 0';
  if (reduced || end < 4) return `M 0 0 L ${end.toFixed(1)} 0`;

  const movingKnots = runtime.waves.filter((knot) => knot.y !== 0);
  const maxHeight = Math.max(...movingKnots.map((knot) => Math.abs(knot.y * knot.value))) / 11;
  if (maxHeight < 0.002) return `M 0 0 L ${end.toFixed(1)} 0`;

  const lengthScale = Math.min(1, end / MIN_FOLD_END);
  const width = Math.max(0.32, runtime.foldWidth.value) * lengthScale;
  const leftMargin = Math.min(38, end * 0.48);
  const rightMargin = Math.min(34, end * 0.42);
  const rawCenter = valleyAt(runtime, end, width);
  const center = Math.max(leftMargin, Math.min(end - rightMargin, rawCenter));
  const xAt = (offset: number) => Math.max(0, Math.min(end, center + offset * width));
  const tightness = Math.max(0, Math.min(1, maxHeight, (3.2 - runtime.foldWidth.value) / 2.2));
  const blend = tightness * tightness * (3 - 2 * tightness);
  const handleFraction = 1 / 3 + (0.82 - 1 / 3) * blend;
  const ampScale = runtime.ampScale * Math.max(0.45, lengthScale);

  const commands = ['M 0 0', `L ${xAt(runtime.waves[0].x).toFixed(1)} 0`];
  for (let i = 1; i < runtime.waves.length; i++) {
    const left = runtime.waves[i - 1];
    const right = runtime.waves[i];
    const x1 = xAt(left.x);
    const x2 = xAt(right.x);
    const y1 = left.y * left.value * ampScale;
    const y2 = right.y * right.value * ampScale;
    const handle = (x2 - x1) * handleFraction;
    commands.push(
      `C ${(x1 + handle).toFixed(1)} ${y1.toFixed(1)} ${(x2 - handle).toFixed(1)} ${y2.toFixed(1)} ${x2.toFixed(1)} ${y2.toFixed(1)}`,
    );
  }
  commands.push(`L ${end.toFixed(1)} 0`);
  return commands.join(' ');
}

export function SpringProgressLine({
  ariaLabel,
  paused = false,
  percent,
  size = 'default',
}: SpringProgressLineProps) {
  const clamped = clampPercent(percent);
  const resolvedTone = clamped >= 100 ? 'done' : paused ? 'paused' : 'active';
  const ampScale = size === 'compact' ? 0.55 : 1;
  const pathRef = React.useRef<SVGPathElement | null>(null);
  const runtimeRef = React.useRef<SpringRuntime | null>(null);

  const readProps = useStableCallback(() => ({ ampScale, clamped, paused }));

  const ensureRuntime = () => {
    if (!runtimeRef.current) {
      const latest = readProps();
      runtimeRef.current = createRuntime(latest.clamped, latest.paused, latest.ampScale);
    }
    return runtimeRef.current;
  };

  const stopFrame = () => {
    const runtime = runtimeRef.current;
    if (runtime && runtime.frameId !== null) {
      cancelAnimationFrame(runtime.frameId);
      runtime.frameId = null;
      runtime.lastTime = 0;
    }
  };

  const paintPath = (runtime: SpringRuntime, reduced: boolean) => {
    pathRef.current?.setAttribute('d', buildLinePath(runtime, reduced));
  };

  const tick = useStableCallback((now: number) => {
    const runtime = runtimeRef.current;
    if (!runtime || !pathRef.current) return;
    runtime.frameId = null;
    const dt = Math.min(0.04, (now - (runtime.lastTime || now - 16)) / 1000);
    runtime.lastTime = now;

    const diff = runtime.targetProgress - runtime.progress;
    if (Math.abs(diff) > 0.0005) {
      runtime.progress += diff * (1 - Math.exp(-dt * 12));
    } else {
      runtime.progress = runtime.targetProgress;
    }

    const foldTarget = runtime.paused ? 1 : 0;
    const centerTarget = runtime.paused ? -68 : -104;
    let widthTarget = runtime.paused ? 1 : 2.9;
    if (runtime.releaseAnchor !== null) {
      const rightSpan = runtime.waves[runtime.waves.length - 1].x - MAIN_MIDPOINT;
      widthTarget = Math.min(
        3.2,
        (TRACK_WIDTH * runtime.progress - runtime.releaseAnchor - 6) / rightSpan,
      );
    }

    const movingKnots = runtime.waves.filter((knot) => knot.y !== 0);
    for (const knot of movingKnots) {
      const releaseRate = knot.releaseRate ?? 20;
      const stiffness = runtime.paused ? 295 : releaseRate * releaseRate;
      const damping = runtime.paused ? 13.5 : 0.88 * releaseRate;
      advanceSpring(knot, foldTarget, dt, stiffness, damping);
    }
    advanceSpring(
      runtime.foldCenter,
      centerTarget,
      dt,
      runtime.paused ? 275 : 380,
      runtime.paused ? 13.5 : 23,
    );
    advanceSpring(
      runtime.foldWidth,
      widthTarget,
      dt,
      runtime.paused ? 280 : 380,
      runtime.paused ? 13.5 : 23,
    );

    const rippleMoving = movingKnots.some(
      (knot) => Math.abs(knot.value - foldTarget) > 0.002 || Math.abs(knot.velocity) > 0.03,
    );
    if (runtime.releaseAnchor !== null && !rippleMoving && !runtime.paused) {
      for (const knot of movingKnots) {
        knot.value = 0;
        knot.velocity = 0;
      }
      runtime.releaseAnchor = null;
    }

    paintPath(runtime, false);

    const progressMoving = Math.abs(runtime.targetProgress - runtime.progress) > 0.0005;
    if (progressMoving || rippleMoving) {
      runtime.frameId = requestAnimationFrame(tick);
    } else {
      runtime.lastTime = 0;
    }
  });

  const applyTargets = useStableCallback(() => {
    const runtime = ensureRuntime();
    const latest = readProps();
    const nextTarget = latest.clamped / 100;
    const nextPaused = latest.paused && latest.clamped < 100;
    const end = runtime.progress * TRACK_WIDTH;
    const width = Math.max(0.32, runtime.foldWidth.value);

    runtime.ampScale = latest.ampScale;
    if (nextPaused !== runtime.paused) {
      if (!nextPaused && runtime.paused) {
        runtime.releaseAnchor = end + runtime.foldCenter.value + MAIN_MIDPOINT * width;
      } else if (nextPaused && runtime.releaseAnchor !== null) {
        runtime.foldCenter.value = valleyAt(runtime, end, width) - end;
        runtime.foldCenter.velocity = -MAIN_MIDPOINT * runtime.foldWidth.velocity;
        runtime.releaseAnchor = null;
      }
      runtime.paused = nextPaused;
    }
    runtime.targetProgress = nextTarget;

    if (prefersReducedMotion()) {
      stopFrame();
      runtime.progress = nextTarget;
      runtime.releaseAnchor = null;
      for (const knot of runtime.waves) {
        knot.value = 0;
        knot.velocity = 0;
      }
      paintPath(runtime, true);
      return;
    }

    paintPath(runtime, false);
    if (runtime.frameId === null) {
      runtime.lastTime = performance.now();
      runtime.frameId = requestAnimationFrame(tick);
    }
  });

  const bindPath = useStableCallback((node: SVGPathElement | null) => {
    pathRef.current = node;
    if (!node) return;
    applyTargets();
    return () => {
      stopFrame();
      if (pathRef.current === node) pathRef.current = null;
    };
  });

  const syncTargets = useStableCallback((node: HTMLSpanElement | null) => {
    if (!node || !pathRef.current) return;
    applyTargets();
  });

  const viewBox = size === 'compact' ? '0 -10 600 20' : '0 -18 600 36';

  return (
    <div
      aria-label={ariaLabel}
      aria-valuemax={100}
      aria-valuemin={0}
      aria-valuenow={Math.round(clamped)}
      className={`spring-progress-line is-${size} is-${resolvedTone}`}
      role="progressbar"
    >
      <svg aria-hidden="true" preserveAspectRatio="none" viewBox={viewBox}>
        <line className="spring-progress-rail" x1="0" x2={TRACK_WIDTH} y1="0" y2="0" />
        <path ref={bindPath} className="spring-progress-stroke" />
      </svg>
      <span key={`${clamped}:${paused ? 1 : 0}:${ampScale}`} ref={syncTargets} aria-hidden hidden />
    </div>
  );
}
