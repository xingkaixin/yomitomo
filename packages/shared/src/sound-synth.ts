export type InteractionSoundId =
  | 'ui.toggle_on'
  | 'ui.toggle_off'
  | 'ui.segment_switch'
  | 'ui.slider_tick'
  | 'ui.theme_to_light'
  | 'ui.theme_to_dark'
  | 'ui.panel_open'
  | 'ui.panel_close'
  | 'action.send_message'
  | 'action.copy_success'
  | 'library.collection_drop'
  | 'library.import_success_single'
  | 'library.import_success_multiple'
  | 'discussion.capsule_dock'
  | 'discussion.assistant_thought_done'
  | 'search.clear_dissolve'
  | 'reader.translation_on'
  | 'reader.translation_off'
  | 'assistant.reply_ready'
  | 'settings.sound_preview'
  | 'sync.complete'
  | 'island.success'
  | 'island.warning'
  | 'island.error'
  | 'web.bunny_hello'
  | 'web.book_open'
  | 'web.seal_stamp'
  | 'web.companion_pick'
  | 'web.book_peek'
  | 'web.book_close'
  | 'web.download_click';

export type InteractionSoundOptions = {
  volume?: number;
  ratio?: number;
  step?: number;
  index?: number;
};

type MinimalAudioParam = {
  value: number;
  setValueAtTime: (value: number, startTime: number) => unknown;
  linearRampToValueAtTime: (value: number, endTime: number) => unknown;
  exponentialRampToValueAtTime: (value: number, endTime: number) => unknown;
  setTargetAtTime: (target: number, startTime: number, timeConstant: number) => unknown;
};

type MinimalAudioNode = {
  connect: (destination: MinimalAudioNode) => unknown;
};

type MinimalGainNode = MinimalAudioNode & {
  gain: MinimalAudioParam;
};

type MinimalBiquadFilterNode = MinimalAudioNode & {
  type: string;
  frequency: MinimalAudioParam;
  Q: MinimalAudioParam;
};

type MinimalCompressorNode = MinimalAudioNode & {
  threshold: MinimalAudioParam;
  knee: MinimalAudioParam;
  ratio: MinimalAudioParam;
  attack: MinimalAudioParam;
  release: MinimalAudioParam;
};

type MinimalOscillatorNode = MinimalAudioNode & {
  type: string;
  frequency: MinimalAudioParam;
  start: (when?: number) => void;
  stop: (when?: number) => void;
};

type MinimalAudioBuffer = {
  duration: number;
  getChannelData: (channel: number) => Float32Array;
};

type MinimalBufferSourceNode = MinimalAudioNode & {
  buffer: MinimalAudioBuffer | null;
  start: (when?: number, offset?: number, duration?: number) => void;
};

export type MinimalAudioContext = {
  readonly currentTime: number;
  readonly sampleRate: number;
  readonly state: string;
  readonly destination: MinimalAudioNode;
  resume: () => Promise<void> | void;
  createGain: () => MinimalGainNode;
  createBiquadFilter: () => MinimalBiquadFilterNode;
  createDynamicsCompressor?: () => MinimalCompressorNode;
  createOscillator: () => MinimalOscillatorNode;
  createBuffer: (channels: number, length: number, sampleRate: number) => MinimalAudioBuffer;
  createBufferSource: () => MinimalBufferSourceNode;
};

type AudioContextConstructor = new () => MinimalAudioContext;

type ToneParams = {
  start?: number;
  freq: number;
  endFreq?: number | null;
  duration: number;
  gain: number;
  type?: 'sine' | 'triangle';
  harmonic?: number;
  harmonicRatio?: number;
  attack?: number;
  lowpass?: number;
};

type NoiseParams = {
  start?: number;
  duration: number;
  gain: number;
  freq: number;
  endFreq?: number | null;
  q?: number;
  attack?: number;
  hp?: number;
};

const PENTATONIC_D_SCALE = [587.33, 659.25, 739.99, 880, 987.77, 1174.66] as const;
const BUNNY_BASE_FREQS = [523.25, 587.33, 659.25] as const;

export const INTERACTION_SOUND_IDS: readonly InteractionSoundId[] = [
  'ui.toggle_on',
  'ui.toggle_off',
  'ui.segment_switch',
  'ui.slider_tick',
  'ui.theme_to_light',
  'ui.theme_to_dark',
  'ui.panel_open',
  'ui.panel_close',
  'action.send_message',
  'action.copy_success',
  'library.collection_drop',
  'library.import_success_single',
  'library.import_success_multiple',
  'discussion.capsule_dock',
  'discussion.assistant_thought_done',
  'search.clear_dissolve',
  'reader.translation_on',
  'reader.translation_off',
  'assistant.reply_ready',
  'settings.sound_preview',
  'sync.complete',
  'island.success',
  'island.warning',
  'island.error',
  'web.bunny_hello',
  'web.book_open',
  'web.seal_stamp',
  'web.companion_pick',
  'web.book_peek',
  'web.book_close',
  'web.download_click',
];

export type InteractionSoundSynth = {
  play: (id: InteractionSoundId, options?: InteractionSoundOptions) => boolean;
  resetCooldowns: () => void;
};

export function createInteractionSoundSynth(
  deps: {
    getAudioContextConstructor?: () => AudioContextConstructor | null;
    now?: () => number;
    random?: () => number;
  } = {},
): InteractionSoundSynth {
  const getAudioContextConstructor =
    deps.getAudioContextConstructor ?? defaultAudioContextConstructor;
  const now =
    deps.now ?? (() => (typeof performance !== 'undefined' ? performance.now() : Date.now()));
  const random = deps.random ?? Math.random;

  let ctx: MinimalAudioContext | null = null;
  let master: MinimalGainNode | null = null;
  let noiseBuffer: MinimalAudioBuffer | null = null;
  const lastPlayedAt = new Map<InteractionSoundId, number>();

  function ensureContext(volume: number): MinimalAudioContext | null {
    if (!ctx) {
      const Ctor = getAudioContextConstructor();
      if (!Ctor) return null;
      ctx = new Ctor();

      const warmth = ctx.createBiquadFilter();
      warmth.type = 'lowpass';
      warmth.frequency.value = 8200;
      warmth.Q.value = 0.6;

      master = ctx.createGain();
      master.gain.value = volume;
      master.connect(warmth);

      if (typeof ctx.createDynamicsCompressor === 'function') {
        const compressor = ctx.createDynamicsCompressor();
        compressor.threshold.value = -14;
        compressor.knee.value = 18;
        compressor.ratio.value = 4;
        compressor.attack.value = 0.003;
        compressor.release.value = 0.12;
        warmth.connect(compressor);
        compressor.connect(ctx.destination);
      } else {
        warmth.connect(ctx.destination);
      }

      noiseBuffer = buildPinkishNoise(ctx, 1.4, random);
    } else if (master) {
      master.gain.setTargetAtTime(volume, ctx.currentTime, 0.012);
    }

    if (ctx.state === 'suspended') {
      try {
        const resumeResult = ctx.resume();
        if (resumeResult instanceof Promise) {
          void resumeResult.catch(() => undefined);
        }
      } catch {
        // Autoplay restrictions may reject resume; UI interaction continues silently.
      }
    }
    return ctx;
  }

  function jitter(amount = 0.018): number {
    return 1 + (random() * 2 - 1) * amount;
  }

  function allowCooldown(id: InteractionSoundId, cooldownMs: number): boolean {
    const current = now();
    const prev = lastPlayedAt.get(id);
    if (prev !== undefined && current - prev < cooldownMs) return false;
    lastPlayedAt.set(id, current);
    return true;
  }

  function tone(activeCtx: MinimalAudioContext, params: ToneParams): void {
    if (!master) return;
    const {
      start = 0,
      freq,
      endFreq = null,
      duration,
      gain,
      type = 'sine',
      harmonic = 0,
      harmonicRatio = 2.756,
      attack = 0.003,
      lowpass = 3600,
    } = params;

    const t0 = activeCtx.currentTime + start;
    const t1 = t0 + duration;

    const out = activeCtx.createGain();
    out.gain.setValueAtTime(0.0001, t0);
    out.gain.linearRampToValueAtTime(gain, t0 + attack);
    out.gain.exponentialRampToValueAtTime(0.0001, t1);

    const lp = activeCtx.createBiquadFilter();
    lp.type = 'lowpass';
    lp.frequency.setValueAtTime(lowpass, t0);

    const osc = activeCtx.createOscillator();
    osc.type = type;
    osc.frequency.setValueAtTime(freq, t0);
    if (endFreq !== null) {
      osc.frequency.exponentialRampToValueAtTime(Math.max(30, endFreq), t1);
    }

    osc.connect(lp);
    lp.connect(out);
    out.connect(master);

    osc.start(t0);
    osc.stop(t1 + 0.015);

    if (harmonic > 0) {
      const hOsc = activeCtx.createOscillator();
      const hGain = activeCtx.createGain();
      hOsc.type = 'sine';
      hOsc.frequency.setValueAtTime(freq * harmonicRatio, t0);
      if (endFreq !== null) {
        hOsc.frequency.exponentialRampToValueAtTime(Math.max(40, endFreq * harmonicRatio), t1);
      }
      hGain.gain.setValueAtTime(0.0001, t0);
      hGain.gain.linearRampToValueAtTime(gain * harmonic, t0 + attack);
      hGain.gain.exponentialRampToValueAtTime(0.0001, t0 + duration * 0.55);
      hOsc.connect(hGain);
      hGain.connect(master);
      hOsc.start(t0);
      hOsc.stop(t0 + duration * 0.6 + 0.01);
    }
  }

  function noise(activeCtx: MinimalAudioContext, params: NoiseParams): void {
    if (!master || !noiseBuffer) return;
    const {
      start = 0,
      duration,
      gain,
      freq,
      endFreq = null,
      q = 1.6,
      attack = 0.005,
      hp = 220,
    } = params;

    const t0 = activeCtx.currentTime + start;
    const t1 = t0 + duration;

    const src = activeCtx.createBufferSource();
    src.buffer = noiseBuffer;
    const maxOffset = Math.max(0.05, noiseBuffer.duration - duration - 0.05);
    const offset = random() * maxOffset;

    const bp = activeCtx.createBiquadFilter();
    bp.type = 'bandpass';
    bp.frequency.setValueAtTime(freq, t0);
    if (endFreq !== null) {
      bp.frequency.exponentialRampToValueAtTime(Math.max(120, endFreq), t1);
    }
    bp.Q.value = q;

    const highpass = activeCtx.createBiquadFilter();
    highpass.type = 'highpass';
    highpass.frequency.value = hp;

    const env = activeCtx.createGain();
    env.gain.setValueAtTime(0.0001, t0);
    env.gain.linearRampToValueAtTime(gain, t0 + attack);
    env.gain.exponentialRampToValueAtTime(0.0001, t1);

    src.connect(bp);
    bp.connect(highpass);
    highpass.connect(env);
    env.connect(master);

    src.start(t0, offset, duration + 0.02);
  }

  function play(id: InteractionSoundId, options: InteractionSoundOptions = {}): boolean {
    const rawVolume =
      typeof options.volume === 'number' && Number.isFinite(options.volume) ? options.volume : 0.7;
    const volume = clamp(rawVolume, 0, 1);
    if (volume <= 0.001) return false;

    if (id === 'ui.segment_switch' && !allowCooldown(id, 42)) return false;
    if (id === 'ui.slider_tick' && !allowCooldown(id, 30)) return false;

    try {
      const activeCtx = ensureContext(volume);
      if (!activeCtx) return false;
      const j = jitter(0.018);

      switch (id) {
        case 'ui.toggle_on':
          noise(activeCtx, { duration: 0.016, gain: 0.28, freq: 2400 * j, q: 2, attack: 0.001 });
          tone(activeCtx, {
            freq: 470 * j,
            endFreq: 740 * j,
            duration: 0.036,
            gain: 0.22,
            harmonic: 0.18,
            attack: 0.002,
          });
          return true;

        case 'ui.toggle_off':
          noise(activeCtx, { duration: 0.016, gain: 0.24, freq: 1600 * j, q: 1.8, attack: 0.001 });
          tone(activeCtx, {
            freq: 520 * j,
            endFreq: 310 * j,
            duration: 0.034,
            gain: 0.2,
            harmonic: 0.12,
            attack: 0.002,
          });
          return true;

        case 'ui.segment_switch':
          noise(activeCtx, { duration: 0.014, gain: 0.2, freq: 2100 * j, q: 2.2, attack: 0.001 });
          tone(activeCtx, {
            freq: 560 * j,
            endFreq: 420 * j,
            duration: 0.028,
            gain: 0.17,
            harmonic: 0.22,
            harmonicRatio: 2.6,
            attack: 0.0015,
          });
          return true;

        case 'ui.slider_tick': {
          const ratio = clamp(typeof options.ratio === 'number' ? options.ratio : 0.5, 0, 1);
          const pitch = 620 + ratio * 580;
          noise(activeCtx, {
            duration: 0.01,
            gain: 0.18,
            freq: 2800 + ratio * 1200,
            q: 2.5,
            attack: 0.001,
          });
          tone(activeCtx, {
            freq: pitch * j,
            endFreq: pitch * 0.85,
            duration: 0.017,
            gain: 0.14,
            attack: 0.001,
          });
          return true;
        }

        case 'ui.theme_to_light':
          noise(activeCtx, {
            duration: 0.095,
            gain: 0.16,
            freq: 700,
            endFreq: 2100,
            q: 1.1,
            attack: 0.018,
          });
          tone(activeCtx, {
            start: 0,
            freq: 392,
            duration: 0.13,
            gain: 0.19,
            harmonic: 0.16,
            harmonicRatio: 2,
            attack: 0.006,
          });
          tone(activeCtx, {
            start: 0.045,
            freq: 587.33,
            duration: 0.16,
            gain: 0.21,
            harmonic: 0.18,
            harmonicRatio: 2,
            attack: 0.006,
          });
          return true;

        case 'ui.theme_to_dark':
          noise(activeCtx, {
            duration: 0.11,
            gain: 0.16,
            freq: 1800,
            endFreq: 480,
            q: 1.1,
            attack: 0.014,
          });
          tone(activeCtx, {
            start: 0,
            freq: 493.88,
            duration: 0.13,
            gain: 0.18,
            harmonic: 0.1,
            harmonicRatio: 2,
            lowpass: 1800,
            attack: 0.007,
          });
          tone(activeCtx, {
            start: 0.052,
            freq: 293.66,
            duration: 0.175,
            gain: 0.22,
            harmonic: 0.08,
            harmonicRatio: 2,
            lowpass: 1400,
            attack: 0.008,
          });
          return true;

        case 'ui.panel_open':
          noise(activeCtx, {
            duration: 0.088,
            gain: 0.28,
            freq: 460,
            endFreq: 1280,
            q: 1.35,
            attack: 0.016,
            hp: 180,
          });
          tone(activeCtx, {
            start: 0.012,
            freq: 310 * j,
            endFreq: 420 * j,
            duration: 0.055,
            gain: 0.08,
            lowpass: 1400,
            attack: 0.01,
          });
          return true;

        case 'ui.panel_close':
          noise(activeCtx, {
            duration: 0.072,
            gain: 0.24,
            freq: 1120,
            endFreq: 380,
            q: 1.35,
            attack: 0.01,
            hp: 160,
          });
          tone(activeCtx, {
            start: 0.008,
            freq: 360 * j,
            endFreq: 250 * j,
            duration: 0.048,
            gain: 0.08,
            lowpass: 1200,
            attack: 0.006,
          });
          return true;

        case 'action.send_message':
          noise(activeCtx, {
            duration: 0.055,
            gain: 0.22,
            freq: 950,
            endFreq: 2200,
            q: 1.5,
            attack: 0.006,
          });
          tone(activeCtx, {
            freq: 370 * j,
            endFreq: 587.33 * j,
            duration: 0.095,
            gain: 0.24,
            type: 'triangle',
            lowpass: 2400,
            attack: 0.004,
          });
          return true;

        case 'action.copy_success':
          noise(activeCtx, { duration: 0.012, gain: 0.2, freq: 2600, q: 2.2, attack: 0.001 });
          tone(activeCtx, {
            start: 0,
            freq: 659.25 * j,
            duration: 0.045,
            gain: 0.19,
            harmonic: 0.2,
            attack: 0.002,
          });
          noise(activeCtx, {
            start: 0.046,
            duration: 0.012,
            gain: 0.18,
            freq: 3100,
            q: 2.2,
            attack: 0.001,
          });
          tone(activeCtx, {
            start: 0.046,
            freq: 880 * j,
            duration: 0.06,
            gain: 0.21,
            harmonic: 0.22,
            attack: 0.002,
          });
          return true;

        case 'library.collection_drop':
          tone(activeCtx, {
            start: 0,
            freq: 148 * j,
            endFreq: 86,
            duration: 0.125,
            gain: 0.42,
            lowpass: 900,
            attack: 0.002,
          });
          tone(activeCtx, {
            start: 0.006,
            freq: 310 * j,
            endFreq: 255 * j,
            duration: 0.072,
            gain: 0.22,
            harmonic: 0.28,
            harmonicRatio: 2.42,
            lowpass: 1800,
            attack: 0.002,
          });
          noise(activeCtx, {
            start: 0,
            duration: 0.032,
            gain: 0.34,
            freq: 680,
            endFreq: 320,
            q: 1.4,
            attack: 0.002,
            hp: 100,
          });
          return true;

        case 'discussion.capsule_dock':
          tone(activeCtx, {
            start: 0,
            freq: 185 * j,
            endFreq: 268 * j,
            duration: 0.068,
            gain: 0.28,
            lowpass: 1500,
            attack: 0.003,
          });
          noise(activeCtx, {
            start: 0.022,
            duration: 0.018,
            gain: 0.24,
            freq: 1850,
            q: 2.4,
            attack: 0.001,
          });
          tone(activeCtx, {
            start: 0.024,
            freq: 520 * j,
            endFreq: 440 * j,
            duration: 0.048,
            gain: 0.15,
            attack: 0.002,
          });
          return true;

        case 'search.clear_dissolve':
          noise(activeCtx, {
            start: 0,
            duration: 0.125,
            gain: 0.36,
            freq: 2700,
            endFreq: 780,
            q: 1.05,
            attack: 0.012,
            hp: 420,
          });
          noise(activeCtx, {
            start: 0.02,
            duration: 0.095,
            gain: 0.18,
            freq: 4200,
            endFreq: 1600,
            q: 1.4,
            attack: 0.01,
            hp: 900,
          });
          return true;

        case 'reader.translation_on':
          noise(activeCtx, {
            duration: 0.07,
            gain: 0.2,
            freq: 900,
            endFreq: 1900,
            q: 1.3,
            attack: 0.012,
          });
          tone(activeCtx, {
            start: 0,
            freq: 440,
            duration: 0.14,
            gain: 0.18,
            harmonic: 0.15,
            harmonicRatio: 2,
            attack: 0.006,
          });
          tone(activeCtx, {
            start: 0.036,
            freq: 659.25,
            duration: 0.155,
            gain: 0.19,
            harmonic: 0.16,
            harmonicRatio: 2,
            attack: 0.006,
          });
          return true;

        case 'reader.translation_off':
          noise(activeCtx, {
            duration: 0.055,
            gain: 0.16,
            freq: 1500,
            endFreq: 650,
            q: 1.3,
            attack: 0.008,
          });
          tone(activeCtx, {
            start: 0,
            freq: 587.33,
            endFreq: 440,
            duration: 0.095,
            gain: 0.17,
            lowpass: 1900,
            attack: 0.005,
          });
          return true;

        case 'assistant.reply_ready':
          tone(activeCtx, {
            start: 0,
            freq: 587.33,
            duration: 0.22,
            gain: 0.18,
            harmonic: 0.14,
            harmonicRatio: 2,
            lowpass: 2800,
            attack: 0.006,
          });
          tone(activeCtx, {
            start: 0.056,
            freq: 739.99,
            duration: 0.24,
            gain: 0.18,
            harmonic: 0.14,
            harmonicRatio: 2,
            lowpass: 2800,
            attack: 0.006,
          });
          tone(activeCtx, {
            start: 0.114,
            freq: 880,
            duration: 0.28,
            gain: 0.2,
            harmonic: 0.16,
            harmonicRatio: 2,
            lowpass: 3000,
            attack: 0.007,
          });
          return true;

        case 'library.import_success_single':
          noise(activeCtx, {
            start: 0,
            duration: 0.03,
            gain: 0.16,
            freq: 920,
            endFreq: 480,
            q: 1.5,
            attack: 0.003,
            hp: 150,
          });
          tone(activeCtx, {
            start: 0.01,
            freq: 587.33 * j,
            duration: 0.15,
            gain: 0.2,
            harmonic: 0.16,
            harmonicRatio: 2,
            lowpass: 3100,
            attack: 0.004,
          });
          tone(activeCtx, {
            start: 0.068,
            freq: 739.99 * j,
            duration: 0.24,
            gain: 0.22,
            harmonic: 0.18,
            harmonicRatio: 2,
            lowpass: 3400,
            attack: 0.004,
          });
          return true;

        case 'library.import_success_multiple':
          noise(activeCtx, {
            start: 0,
            duration: 0.042,
            gain: 0.16,
            freq: 1050,
            endFreq: 520,
            q: 1.4,
            attack: 0.004,
            hp: 160,
          });
          tone(activeCtx, {
            start: 0.008,
            freq: 587.33 * j,
            duration: 0.15,
            gain: 0.17,
            harmonic: 0.14,
            harmonicRatio: 2,
            lowpass: 3000,
            attack: 0.004,
          });
          tone(activeCtx, {
            start: 0.064,
            freq: 739.99 * j,
            duration: 0.17,
            gain: 0.19,
            harmonic: 0.16,
            harmonicRatio: 2,
            lowpass: 3200,
            attack: 0.004,
          });
          tone(activeCtx, {
            start: 0.122,
            freq: 880 * j,
            duration: 0.21,
            gain: 0.2,
            harmonic: 0.18,
            harmonicRatio: 2,
            lowpass: 3400,
            attack: 0.004,
          });
          tone(activeCtx, {
            start: 0.184,
            freq: 1174.66 * j,
            duration: 0.3,
            gain: 0.21,
            harmonic: 0.14,
            harmonicRatio: 2,
            lowpass: 3800,
            attack: 0.005,
          });
          return true;

        case 'discussion.assistant_thought_done':
          noise(activeCtx, {
            start: 0,
            duration: 0.032,
            gain: 0.11,
            freq: 1400,
            endFreq: 900,
            q: 1.6,
            attack: 0.005,
          });
          tone(activeCtx, {
            start: 0.008,
            freq: 739.99 * j,
            duration: 0.2,
            gain: 0.17,
            harmonic: 0.14,
            harmonicRatio: 2,
            lowpass: 2700,
            attack: 0.005,
          });
          tone(activeCtx, {
            start: 0.068,
            freq: 880 * j,
            duration: 0.29,
            gain: 0.2,
            harmonic: 0.16,
            harmonicRatio: 2,
            lowpass: 2900,
            attack: 0.006,
          });
          tone(activeCtx, {
            start: 0.068,
            freq: 587.33 * j,
            duration: 0.26,
            gain: 0.09,
            lowpass: 1800,
            attack: 0.008,
          });
          return true;

        case 'settings.sound_preview':
          noise(activeCtx, {
            start: 0,
            duration: 0.018,
            gain: 0.14,
            freq: 2200,
            q: 2,
            attack: 0.002,
          });
          tone(activeCtx, {
            start: 0,
            freq: 587.33 * j,
            duration: 0.16,
            gain: 0.2,
            harmonic: 0.18,
            harmonicRatio: 2,
            lowpass: 3200,
            attack: 0.004,
          });
          tone(activeCtx, {
            start: 0.072,
            freq: 880 * j,
            duration: 0.26,
            gain: 0.22,
            harmonic: 0.2,
            harmonicRatio: 2,
            lowpass: 3600,
            attack: 0.005,
          });
          return true;

        case 'sync.complete':
          noise(activeCtx, {
            start: 0,
            duration: 0.045,
            gain: 0.16,
            freq: 1100,
            endFreq: 680,
            q: 1.4,
            attack: 0.006,
          });
          tone(activeCtx, {
            start: 0.015,
            freq: 523.25,
            duration: 0.2,
            gain: 0.2,
            harmonic: 0.12,
            harmonicRatio: 2,
            attack: 0.005,
          });
          tone(activeCtx, {
            start: 0.082,
            freq: 783.99,
            duration: 0.26,
            gain: 0.22,
            harmonic: 0.15,
            harmonicRatio: 2,
            attack: 0.006,
          });
          return true;

        case 'island.success':
          tone(activeCtx, {
            start: 0,
            freq: 440 * j,
            duration: 0.1,
            gain: 0.2,
            harmonic: 0.15,
            harmonicRatio: 2,
            attack: 0.004,
          });
          tone(activeCtx, {
            start: 0.052,
            freq: 587.33 * j,
            duration: 0.135,
            gain: 0.23,
            harmonic: 0.18,
            harmonicRatio: 2,
            attack: 0.004,
          });
          return true;

        case 'island.warning':
          tone(activeCtx, {
            start: 0,
            freq: 440,
            duration: 0.11,
            gain: 0.22,
            type: 'triangle',
            lowpass: 1700,
            attack: 0.004,
          });
          tone(activeCtx, {
            start: 0.095,
            freq: 392,
            duration: 0.155,
            gain: 0.22,
            type: 'triangle',
            lowpass: 1550,
            attack: 0.005,
          });
          return true;

        case 'island.error':
          tone(activeCtx, {
            start: 0,
            freq: 225,
            endFreq: 190,
            duration: 0.095,
            gain: 0.3,
            type: 'triangle',
            lowpass: 950,
            attack: 0.003,
          });
          tone(activeCtx, {
            start: 0.088,
            freq: 178,
            endFreq: 142,
            duration: 0.14,
            gain: 0.32,
            type: 'triangle',
            lowpass: 820,
            attack: 0.003,
          });
          noise(activeCtx, {
            start: 0,
            duration: 0.025,
            gain: 0.18,
            freq: 520,
            q: 1.5,
            attack: 0.002,
          });
          return true;

        case 'web.bunny_hello': {
          const stepIndex = Math.abs(Math.trunc(options.step ?? 0)) % BUNNY_BASE_FREQS.length;
          const base = BUNNY_BASE_FREQS[stepIndex] ?? 523.25;
          noise(activeCtx, {
            start: 0,
            duration: 0.05,
            gain: 0.18,
            freq: 1700,
            endFreq: 2800,
            q: 1.4,
            attack: 0.008,
          });
          tone(activeCtx, {
            start: 0.01,
            freq: base,
            endFreq: base * 1.12,
            duration: 0.08,
            gain: 0.22,
            harmonic: 0.18,
            harmonicRatio: 2,
            attack: 0.004,
          });
          tone(activeCtx, {
            start: 0.072,
            freq: base * 1.25,
            duration: 0.13,
            gain: 0.22,
            harmonic: 0.2,
            harmonicRatio: 2,
            attack: 0.004,
          });
          return true;
        }

        case 'web.book_open':
          tone(activeCtx, {
            start: 0,
            freq: 165,
            endFreq: 112,
            duration: 0.085,
            gain: 0.26,
            lowpass: 750,
            attack: 0.004,
          });
          noise(activeCtx, {
            start: 0.015,
            duration: 0.22,
            gain: 0.42,
            freq: 620,
            endFreq: 1950,
            q: 1,
            attack: 0.045,
            hp: 200,
          });
          noise(activeCtx, {
            start: 0.11,
            duration: 0.12,
            gain: 0.22,
            freq: 2200,
            endFreq: 980,
            q: 1.25,
            attack: 0.015,
            hp: 360,
          });
          return true;

        case 'web.seal_stamp':
          tone(activeCtx, {
            start: 0,
            freq: 138,
            endFreq: 72,
            duration: 0.11,
            gain: 0.44,
            lowpass: 800,
            attack: 0.002,
          });
          noise(activeCtx, {
            start: 0,
            duration: 0.028,
            gain: 0.42,
            freq: 1200,
            endFreq: 420,
            q: 1.5,
            attack: 0.001,
            hp: 160,
          });
          tone(activeCtx, {
            start: 0.025,
            freq: 440,
            duration: 0.11,
            gain: 0.13,
            harmonic: 0.2,
            harmonicRatio: 2.756,
            lowpass: 2100,
            attack: 0.003,
          });
          return true;

        case 'web.companion_pick': {
          const idx = clamp(Math.trunc(options.index ?? 1), 0, PENTATONIC_D_SCALE.length - 1);
          const f = PENTATONIC_D_SCALE[idx] ?? 659.25;
          noise(activeCtx, {
            start: 0,
            duration: 0.036,
            gain: 0.22,
            freq: 1350 + idx * 140,
            endFreq: 900,
            q: 1.6,
            attack: 0.004,
          });
          tone(activeCtx, {
            start: 0.006,
            freq: f,
            duration: 0.11,
            gain: 0.2,
            harmonic: 0.16,
            harmonicRatio: 2,
            lowpass: 3200,
            attack: 0.003,
          });
          return true;
        }

        case 'web.book_peek':
          noise(activeCtx, {
            start: 0,
            duration: 0.085,
            gain: 0.3,
            freq: 780,
            endFreq: 1650,
            q: 1.3,
            attack: 0.015,
          });
          tone(activeCtx, {
            start: 0.018,
            freq: 340 * j,
            endFreq: 493.88 * j,
            duration: 0.09,
            gain: 0.16,
            lowpass: 2000,
            attack: 0.005,
          });
          return true;

        case 'web.book_close':
          noise(activeCtx, {
            start: 0,
            duration: 0.068,
            gain: 0.26,
            freq: 1350,
            endFreq: 520,
            q: 1.35,
            attack: 0.008,
          });
          tone(activeCtx, {
            start: 0.018,
            freq: 220 * j,
            endFreq: 140 * j,
            duration: 0.07,
            gain: 0.24,
            lowpass: 1000,
            attack: 0.002,
          });
          return true;

        case 'web.download_click':
          tone(activeCtx, {
            start: 0,
            freq: 440,
            duration: 0.14,
            gain: 0.2,
            harmonic: 0.15,
            harmonicRatio: 2,
            attack: 0.005,
          });
          tone(activeCtx, {
            start: 0.055,
            freq: 659.25,
            duration: 0.19,
            gain: 0.22,
            harmonic: 0.18,
            harmonicRatio: 2,
            attack: 0.005,
          });
          return true;
      }
    } catch {
      return false;
    }
  }

  return {
    play,
    resetCooldowns: () => lastPlayedAt.clear(),
  };
}

let defaultSynth: InteractionSoundSynth | null = null;

export function playInteractionSound(
  id: InteractionSoundId,
  options?: InteractionSoundOptions,
): boolean {
  defaultSynth ??= createInteractionSoundSynth();
  return defaultSynth.play(id, options);
}

function defaultAudioContextConstructor(): AudioContextConstructor | null {
  const scope = globalThis as unknown as {
    AudioContext?: AudioContextConstructor;
    webkitAudioContext?: AudioContextConstructor;
  };
  return scope.AudioContext ?? scope.webkitAudioContext ?? null;
}

function buildPinkishNoise(
  ctx: MinimalAudioContext,
  seconds: number,
  random: () => number,
): MinimalAudioBuffer {
  const length = Math.max(1, Math.floor(ctx.sampleRate * seconds));
  const buffer = ctx.createBuffer(1, length, ctx.sampleRate);
  const data = buffer.getChannelData(0);
  let b0 = 0;
  let b1 = 0;
  let b2 = 0;
  let b3 = 0;
  let b4 = 0;
  let b5 = 0;
  let b6 = 0;
  for (let i = 0; i < length; i++) {
    const white = random() * 2 - 1;
    b0 = 0.99886 * b0 + white * 0.0555179;
    b1 = 0.99332 * b1 + white * 0.0750759;
    b2 = 0.969 * b2 + white * 0.153852;
    b3 = 0.8665 * b3 + white * 0.3104856;
    b4 = 0.55 * b4 + white * 0.5329522;
    b5 = -0.7616 * b5 - white * 0.016898;
    data[i] = (b0 + b1 + b2 + b3 + b4 + b5 + b6 + white * 0.5362) * 0.06;
    b6 = white * 0.115926;
  }
  return buffer;
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}
