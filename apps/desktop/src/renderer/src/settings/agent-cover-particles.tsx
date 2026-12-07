import React from 'react';
import { useStableCallback } from '@yomitomo/reader-ui/use-stable-callback';
import { themeRegistry, type AppThemeTone } from '../theme/app-theme';

type AgentParticleCoverProps = {
  alt: string;
  enabled: boolean;
  src: string;
};

type HalftonePalette = {
  paper: string;
  ink: readonly [number, number, number];
  maxRadius: number;
  invert: boolean;
};

type SampleGrid = {
  dpr: number;
  w: number;
  h: number;
  cols: number;
  rows: number;
  pitch: number;
  scale: number;
  sx: number;
  sy: number;
  rgb: Uint8ClampedArray;
  sharpLum: Float32Array;
  dot: Float32Array;
  p: Float32Array;
  start: Float64Array;
};

type CoverRuntime = {
  sample: SampleGrid | null;
  target: 0 | 1;
  animating: boolean;
  frameId: number | null;
  lastFrameTime: number;
  lastEnabled: boolean;
  lastSrc: string;
  tone: AppThemeTone;
};

const PITCH_CSS_PX = 6;
const GAP_CSS_PX = 1.05;
const SHARPEN = 1.15;
const GAMMA = 0.9;
const DURATION_MS = 430;
const SPREAD_MS = 380;
const JITTER_MS = 90;
const ORIGIN_X_RATIO = 0.9;
const ORIGIN_Y_RATIO = 0.96;

function parseHexRgb(hex: string): readonly [number, number, number] {
  const clean = hex.replace('#', '');
  const value = Number.parseInt(clean, 16);
  return [(value >> 16) & 255, (value >> 8) & 255, value & 255];
}

const HALFTONE_PALETTES: Record<AppThemeTone, HalftonePalette> = {
  light: {
    paper: themeRegistry.light.surface.halftone.paper,
    ink: parseHexRgb(themeRegistry.light.surface.halftone.ink),
    maxRadius: 0.42,
    invert: false,
  },
  dark: {
    paper: themeRegistry.dark.surface.halftone.paper,
    ink: parseHexRgb(themeRegistry.dark.surface.halftone.ink),
    maxRadius: 0.37,
    invert: true,
  },
};

function clamp01(value: number) {
  return value < 0 ? 0 : value > 1 ? 1 : value;
}

function ease(t: number) {
  return t * t * (3 - 2 * t);
}

function readDocumentThemeTone(): AppThemeTone {
  return typeof document !== 'undefined' && document.documentElement.dataset.themeTone === 'dark'
    ? 'dark'
    : 'light';
}

function prefersReducedMotion() {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  );
}

function createInitialRuntime(enabled: boolean, src: string): CoverRuntime {
  return {
    sample: null,
    target: enabled ? 1 : 0,
    animating: false,
    frameId: null,
    lastFrameTime: 0,
    lastEnabled: enabled,
    lastSrc: src,
    tone: readDocumentThemeTone(),
  };
}

function computeHalftoneDots(sample: SampleGrid, tone: AppThemeTone) {
  const { sharpLum, cols, rows, pitch, dot } = sample;
  const count = cols * rows;
  const palette = HALFTONE_PALETTES[tone];
  const sorted = sharpLum.toSorted();
  const pLo = sorted[Math.floor(count * 0.04)] ?? 0;
  const pHi = sorted[Math.floor(count * 0.96)] ?? 1;
  const span = Math.max(0.22, pHi - pLo);

  for (let r = 0, i = 0; r < rows; r += 1) {
    const ny = (r + 0.5) / rows - 0.42;
    for (let c = 0; c < cols; c += 1, i += 1) {
      const nx = (c + 0.5) / cols - 0.5;
      const lum = sharpLum[i] ?? 0;
      const normLum = clamp01((lum - pLo) / span);
      const absLum = clamp01(lum);
      // Blend scene-adaptive normalization with absolute luminance so bright and night rooms both stay readable.
      const toneLum = normLum * 0.72 + absLum * 0.28;
      const density = palette.invert ? toneLum : 1 - toneLum;

      const edgeDist = Math.hypot(nx * 1.1, ny * 1.15);
      const focusWeight = 1 - 0.2 * clamp01((edgeDist - 0.42) / 0.55);

      dot[i] = Math.pow(clamp01(density), GAMMA) * focusWeight * pitch * palette.maxRadius;
    }
  }
}

function sampleImageToGrid(
  img: HTMLImageElement,
  stage: HTMLElement,
  tone: AppThemeTone,
  initialProgress: 0 | 1,
  previous: SampleGrid | null,
): SampleGrid | null {
  if (!img.complete || img.naturalWidth === 0 || img.naturalHeight === 0) return null;
  const rect = stage.getBoundingClientRect();
  if (rect.width <= 0 || rect.height <= 0) return null;

  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  const w = Math.round(rect.width * dpr);
  const h = Math.round(rect.height * dpr);
  if (w <= 0 || h <= 0) return null;

  const cols = Math.max(12, Math.round(rect.width / PITCH_CSS_PX));
  const pitch = w / cols;
  const rows = Math.ceil(h / pitch);

  const scale = Math.max(w / img.naturalWidth, h / img.naturalHeight);
  const sx = (img.naturalWidth - w / scale) * 0.5;
  const sy = (img.naturalHeight - h / scale) * 0.5;

  const offscreen = document.createElement('canvas');
  offscreen.width = cols;
  offscreen.height = rows;
  const sctx = offscreen.getContext('2d', { willReadFrequently: true });
  if (!sctx) return null;

  let data: Uint8ClampedArray;
  try {
    sctx.imageSmoothingQuality = 'high';
    sctx.drawImage(img, sx, sy, (cols * pitch) / scale, (rows * pitch) / scale, 0, 0, cols, rows);
    data = sctx.getImageData(0, 0, cols, rows).data;
  } catch {
    return null;
  }

  const count = cols * rows;
  const rgb = new Uint8ClampedArray(count * 3);
  const lum = new Float32Array(count);
  for (let i = 0; i < count; i += 1) {
    const srcIdx = i * 4;
    const dstIdx = i * 3;
    const r = data[srcIdx] ?? 0;
    const g = data[srcIdx + 1] ?? 0;
    const b = data[srcIdx + 2] ?? 0;
    rgb[dstIdx] = r;
    rgb[dstIdx + 1] = g;
    rgb[dstIdx + 2] = b;
    lum[i] = (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255;
  }

  // Local unsharp mask preserves eyes, glasses, and facial structure at halftone grid resolution.
  const sharpLum = new Float32Array(count);
  for (let r = 0, i = 0; r < rows; r += 1) {
    for (let c = 0; c < cols; c += 1, i += 1) {
      let sum = 0;
      let neighbors = 0;
      for (let dy = -1; dy <= 1; dy += 1) {
        for (let dx = -1; dx <= 1; dx += 1) {
          const rr = r + dy;
          const cc = c + dx;
          if (rr < 0 || cc < 0 || rr >= rows || cc >= cols) continue;
          sum += lum[rr * cols + cc] ?? 0;
          neighbors += 1;
        }
      }
      const center = lum[i] ?? 0;
      sharpLum[i] = center + SHARPEN * (center - sum / neighbors);
    }
  }

  const reuseProgress = previous && previous.cols === cols && previous.rows === rows;
  const p = reuseProgress ? previous.p : new Float32Array(count).fill(initialProgress);
  const start = reuseProgress ? previous.start : new Float64Array(count);

  const sample: SampleGrid = {
    dpr,
    w,
    h,
    cols,
    rows,
    pitch,
    scale,
    sx,
    sy,
    rgb,
    sharpLum,
    dot: new Float32Array(count),
    p,
    start,
  };
  computeHalftoneDots(sample, tone);
  return sample;
}

function scheduleSwitchCornerRipple(sample: SampleGrid, now: number) {
  const { cols, rows, pitch, w, h, start } = sample;
  const ox = w * ORIGIN_X_RATIO;
  const oy = h * ORIGIN_Y_RATIO;
  const maxDist = Math.max(1, Math.hypot(Math.max(ox, w - ox), Math.max(oy, h - oy)));

  for (let r = 0, i = 0; r < rows; r += 1) {
    const cy = (r + 0.5) * pitch - oy;
    for (let c = 0; c < cols; c += 1, i += 1) {
      const cx = (c + 0.5) * pitch - ox;
      const dist = Math.hypot(cx, cy) / maxDist;
      start[i] = now + dist * SPREAD_MS + Math.random() * JITTER_MS;
    }
  }
}

function stepSample(sample: SampleGrid, target: 0 | 1, now: number, dt: number) {
  const { p, start } = sample;
  const delta = dt / DURATION_MS;
  let moving = false;

  for (let i = 0; i < p.length; i += 1) {
    const current = p[i] ?? 0;
    if (current === target) continue;
    moving = true;
    if (now < (start[i] ?? 0)) continue;
    p[i] = target === 1 ? Math.min(1, current + delta) : Math.max(0, current - delta);
  }
  return moving;
}

function drawHalftoneFrame(
  ctx: CanvasRenderingContext2D,
  sample: SampleGrid,
  img: HTMLImageElement,
  tone: AppThemeTone,
) {
  const { w, h, cols, rows, pitch, p, rgb, dot, scale, sx, sy, dpr } = sample;
  const palette = HALFTONE_PALETTES[tone];

  ctx.fillStyle = palette.paper;
  ctx.fillRect(0, 0, w, h);

  let allFull = true;
  for (let i = 0; i < p.length; i += 1) {
    if ((p[i] ?? 0) < 1) {
      allFull = false;
      break;
    }
  }
  if (allFull) {
    ctx.drawImage(img, sx, sy, w / scale, h / scale, 0, 0, w, h);
    return;
  }

  const gap = GAP_CSS_PX * dpr;
  const [inkR, inkG, inkB] = palette.ink;

  for (let r = 0, i = 0; r < rows; r += 1) {
    const y0 = Math.round(r * pitch);
    const y1 = Math.round((r + 1) * pitch);
    const ch = y1 - y0;
    for (let c = 0; c < cols; c += 1, i += 1) {
      const x0 = Math.round(c * pitch);
      const x1 = Math.round((c + 1) * pitch);
      const cw = x1 - x0;

      const e = ease(p[i] ?? 0);
      const a = ease(clamp01(e / 0.55));
      const b = ease(clamp01((e - 0.45) / 0.55));

      const cell = Math.min(cw, ch);
      const full = cell - gap * (1 - b);
      const baseDot = (dot[i] ?? 0) * 2;
      const size = baseDot + (full - baseDot) * a;

      if (size > 0.45) {
        const k = i * 3;
        const cr = inkR + ((rgb[k] ?? 0) - inkR) * a;
        const cg = inkG + ((rgb[k + 1] ?? 0) - inkG) * a;
        const cb = inkB + ((rgb[k + 2] ?? 0) - inkB) * a;
        ctx.fillStyle = `rgb(${cr | 0},${cg | 0},${cb | 0})`;

        const cx = x0 + cw / 2;
        const cy = y0 + ch / 2;
        const half = size / 2;
        const radius = half * (1 - a) + 0.5 * dpr * a * (1 - b);

        ctx.beginPath();
        if (a <= 0.001) {
          ctx.arc(cx, cy, half, 0, Math.PI * 2);
        } else {
          ctx.roundRect(cx - half, cy - half, size, size, radius);
        }
        ctx.fill();
      }

      if (b > 0) {
        ctx.globalAlpha = b;
        ctx.drawImage(
          img,
          sx + x0 / scale,
          sy + y0 / scale,
          cw / scale,
          ch / scale,
          x0,
          y0,
          cw,
          ch,
        );
        ctx.globalAlpha = 1;
      }
    }
  }
}

export function AgentParticleCover({ alt, enabled, src }: AgentParticleCoverProps) {
  const stageRef = React.useRef<HTMLDivElement | null>(null);
  const canvasRef = React.useRef<HTMLCanvasElement | null>(null);
  const imgRef = React.useRef<HTMLImageElement | null>(null);
  const runtimeRef = React.useRef<CoverRuntime | null>(null);

  const readProps = useStableCallback(() => ({ enabled, src }));

  function ensureRuntime() {
    if (runtimeRef.current === null) {
      const latest = readProps();
      runtimeRef.current = createInitialRuntime(latest.enabled, latest.src);
    }
    return runtimeRef.current;
  }

  function setStageFlags(ready: boolean, animating: boolean) {
    const stage = stageRef.current;
    if (!stage) return;
    if (ready) {
      stage.dataset.halftoneReady = 'true';
    } else {
      delete stage.dataset.halftoneReady;
    }
    if (animating) {
      stage.dataset.animating = 'true';
    } else {
      delete stage.dataset.animating;
    }
  }

  function stopFrame() {
    const runtime = runtimeRef.current;
    if (!runtime || runtime.frameId === null) return;
    window.cancelAnimationFrame(runtime.frameId);
    runtime.frameId = null;
  }

  function paintCurrent() {
    const runtime = ensureRuntime();
    const canvas = canvasRef.current;
    const img = imgRef.current;
    if (!runtime.sample || !canvas || !img) return false;
    const ctx = canvas.getContext('2d');
    if (!ctx) return false;
    if (canvas.width !== runtime.sample.w || canvas.height !== runtime.sample.h) {
      canvas.width = runtime.sample.w;
      canvas.height = runtime.sample.h;
    }
    drawHalftoneFrame(ctx, runtime.sample, img, runtime.tone);
    return true;
  }

  function ensureSampled(initialProgress: 0 | 1, forceResample = false) {
    const runtime = ensureRuntime();
    const stage = stageRef.current;
    const img = imgRef.current;
    if (!stage || !img) return false;

    if (!forceResample && runtime.sample) return true;
    const nextSample = sampleImageToGrid(
      img,
      stage,
      runtime.tone,
      initialProgress,
      forceResample ? runtime.sample : null,
    );
    if (!nextSample) return false;
    runtime.sample = nextSample;
    return true;
  }

  const startLoop = useStableCallback(() => {
    const runtime = ensureRuntime();
    if (runtime.frameId !== null) return;
    runtime.lastFrameTime = performance.now();

    const tick = (now: number) => {
      const current = runtimeRef.current;
      if (!current || !current.sample || !current.animating) {
        if (current) current.frameId = null;
        return;
      }
      if (prefersReducedMotion()) {
        current.frameId = null;
        current.animating = false;
        current.sample.p.fill(0);
        paintCurrent();
        setStageFlags(true, false);
        return;
      }
      const dt = Math.min(now - current.lastFrameTime, 50);
      current.lastFrameTime = now;
      const moving = stepSample(current.sample, current.target, now, dt);
      paintCurrent();

      if (moving) {
        current.frameId = window.requestAnimationFrame(tick);
      } else {
        current.frameId = null;
        current.animating = false;
        setStageFlags(true, false);
      }
    };

    runtime.frameId = window.requestAnimationFrame(tick);
  });

  const handleImageLoad = useStableCallback(() => {
    const runtime = ensureRuntime();
    const latest = readProps();
    // Skip sampling on mount when already enabled; sample lazily on first disable to avoid idle canvas work.
    if (latest.enabled && !runtime.animating && !runtime.sample) return;
    const progress: 0 | 1 = prefersReducedMotion() ? 0 : latest.enabled ? 1 : 0;
    if (ensureSampled(progress, true) && paintCurrent()) {
      setStageFlags(true, runtime.animating);
    }
  });

  const handleImageError = useStableCallback(() => {
    const runtime = ensureRuntime();
    stopFrame();
    runtime.sample = null;
    runtime.animating = false;
    setStageFlags(false, false);
  });

  const syncProps = useStableCallback((node: HTMLSpanElement | null) => {
    if (!node) return;
    const runtime = ensureRuntime();
    const latest = readProps();
    const nextTarget: 0 | 1 = latest.enabled ? 1 : 0;

    if (runtime.lastSrc !== latest.src) {
      runtime.lastSrc = latest.src;
      runtime.lastEnabled = latest.enabled;
      runtime.target = nextTarget;
      runtime.animating = false;
      runtime.sample = null;
      stopFrame();
      setStageFlags(false, false);
      if (!latest.enabled && ensureSampled(0, true) && paintCurrent()) {
        setStageFlags(true, false);
      }
      return;
    }

    if (runtime.lastEnabled === latest.enabled) return;
    const prevEnabled = runtime.lastEnabled;
    const wasAnimating = runtime.animating;
    runtime.lastEnabled = latest.enabled;
    runtime.target = nextTarget;

    if (prefersReducedMotion()) {
      stopFrame();
      runtime.animating = false;
      if (ensureSampled(0, false) && runtime.sample) {
        runtime.sample.p.fill(0);
        if (paintCurrent()) {
          setStageFlags(true, false);
        }
      }
      return;
    }

    const initialProgress: 0 | 1 = prevEnabled ? 1 : 0;
    if (!ensureSampled(initialProgress, false) || !runtime.sample) {
      setStageFlags(false, false);
      return;
    }

    const now = performance.now();
    if (wasAnimating) {
      // Mid-flight reversals resume immediately from each cell's current progress without waiting for a new wave delay.
      runtime.sample.start.fill(now);
    } else {
      // Reset settled progress to the pre-toggle state (e.g. after returning from reduced-motion mode).
      runtime.sample.p.fill(initialProgress);
      scheduleSwitchCornerRipple(runtime.sample, now);
    }

    if (!paintCurrent()) {
      setStageFlags(false, false);
      return;
    }
    runtime.animating = true;
    setStageFlags(true, true);
    startLoop();
  });

  const bindStage = useStableCallback((node: HTMLDivElement | null) => {
    stageRef.current = node;
    if (!node) return;

    const runtime = ensureRuntime();
    runtime.tone = readDocumentThemeTone();

    const latest = readProps();
    if (!latest.enabled && ensureSampled(0, false) && paintCurrent()) {
      setStageFlags(true, false);
    }

    let resizeObserver: ResizeObserver | null = null;
    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(() => {
        const current = runtimeRef.current;
        if (!current) return;
        const props = readProps();
        if (!current.sample) {
          if (!props.enabled && ensureSampled(0, true) && paintCurrent()) {
            setStageFlags(true, false);
          }
          return;
        }
        const rect = node.getBoundingClientRect();
        const dpr = Math.min(window.devicePixelRatio || 1, 2);
        const nextW = Math.round(rect.width * dpr);
        const nextH = Math.round(rect.height * dpr);
        if (
          nextW === current.sample.w &&
          nextH === current.sample.h &&
          dpr === current.sample.dpr
        ) {
          return;
        }
        const fallbackProgress: 0 | 1 = prefersReducedMotion() ? 0 : current.target;
        if (ensureSampled(fallbackProgress, true) && paintCurrent()) {
          setStageFlags(true, current.animating);
        }
      });
      resizeObserver.observe(node);
    }

    let themeObserver: MutationObserver | null = null;
    if (typeof MutationObserver !== 'undefined' && typeof document !== 'undefined') {
      themeObserver = new MutationObserver(() => {
        const current = runtimeRef.current;
        if (!current) return;
        const nextTone = readDocumentThemeTone();
        if (nextTone === current.tone) return;
        current.tone = nextTone;
        if (current.sample) {
          computeHalftoneDots(current.sample, nextTone);
          paintCurrent();
        }
      });
      themeObserver.observe(document.documentElement, {
        attributes: true,
        attributeFilter: ['data-theme-tone'],
      });
    }

    return () => {
      resizeObserver?.disconnect();
      themeObserver?.disconnect();
      stopFrame();
      if (stageRef.current === node) {
        stageRef.current = null;
      }
    };
  });

  return (
    <div ref={bindStage} className="agent-list-cover-stage">
      <canvas ref={canvasRef} className="agent-list-cover-canvas" aria-hidden="true" />
      <img
        ref={imgRef}
        className="agent-list-cover"
        src={src}
        alt={alt}
        onError={handleImageError}
        onLoad={handleImageLoad}
      />
      <span key={`${enabled ? 1 : 0}:${src}`} ref={syncProps} aria-hidden="true" hidden />
    </div>
  );
}
