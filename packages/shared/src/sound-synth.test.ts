import { describe, expect, it } from 'vitest';
import {
  createInteractionSoundSynth,
  INTERACTION_SOUND_IDS,
  type MinimalAudioContext,
} from './sound-synth';

function createFakeAudioContextClass() {
  let createdCount = 0;

  class FakeAudioContext implements MinimalAudioContext {
    currentTime = 0;
    sampleRate = 8000;
    state = 'running';
    destination = { connect: () => undefined };

    constructor() {
      createdCount++;
    }

    resume() {
      this.state = 'running';
    }

    createGain() {
      return {
        connect: () => undefined,
        gain: fakeAudioParam(),
      };
    }

    createBiquadFilter() {
      return {
        connect: () => undefined,
        type: 'lowpass',
        frequency: fakeAudioParam(),
        Q: fakeAudioParam(),
      };
    }

    createDynamicsCompressor() {
      return {
        connect: () => undefined,
        threshold: fakeAudioParam(),
        knee: fakeAudioParam(),
        ratio: fakeAudioParam(),
        attack: fakeAudioParam(),
        release: fakeAudioParam(),
      };
    }

    createOscillator() {
      return {
        connect: () => undefined,
        type: 'sine',
        frequency: fakeAudioParam(),
        start: () => undefined,
        stop: () => undefined,
      };
    }

    createBuffer(_channels: number, length: number, sampleRate: number) {
      const data = new Float32Array(length);
      return {
        duration: length / sampleRate,
        getChannelData: () => data,
      };
    }

    createBufferSource() {
      return {
        connect: () => undefined,
        buffer: null,
        start: () => undefined,
      };
    }
  }

  return {
    FakeAudioContext,
    getCreatedCount: () => createdCount,
  };
}

function fakeAudioParam() {
  return {
    value: 0,
    setValueAtTime: () => undefined,
    linearRampToValueAtTime: () => undefined,
    exponentialRampToValueAtTime: () => undefined,
    setTargetAtTime: () => undefined,
  };
}

describe('createInteractionSoundSynth', () => {
  it('stays silent without throwing when Web Audio is unavailable or volume is zero', () => {
    const unavailable = createInteractionSoundSynth({ getAudioContextConstructor: () => null });
    expect(unavailable.play('ui.toggle_on', { volume: 0.7 })).toBe(false);

    const { FakeAudioContext, getCreatedCount } = createFakeAudioContextClass();
    const muted = createInteractionSoundSynth({
      getAudioContextConstructor: () => FakeAudioContext,
    });
    expect(muted.play('ui.toggle_on', { volume: 0 })).toBe(false);
    expect(getCreatedCount()).toBe(0);
  });

  it('plays every registered interaction sound on a single lazy AudioContext', () => {
    const { FakeAudioContext, getCreatedCount } = createFakeAudioContextClass();
    let clock = 1000;
    const synth = createInteractionSoundSynth({
      getAudioContextConstructor: () => FakeAudioContext,
      now: () => clock,
      random: () => 0.5,
    });

    for (const id of INTERACTION_SOUND_IDS) {
      clock += 100;
      expect(synth.play(id, { volume: 0.65, ratio: 0.4, step: 2, index: 3 })).toBe(true);
    }

    expect(getCreatedCount()).toBe(1);
  });

  it('throttles rapid high-frequency tactile sounds within their cooldown window', () => {
    const { FakeAudioContext } = createFakeAudioContextClass();
    let clock = 100;
    const synth = createInteractionSoundSynth({
      getAudioContextConstructor: () => FakeAudioContext,
      now: () => clock,
    });

    expect(synth.play('ui.slider_tick', { ratio: 0.2 })).toBe(true);
    clock += 10;
    expect(synth.play('ui.slider_tick', { ratio: 0.3 })).toBe(false);
    clock += 25;
    expect(synth.play('ui.slider_tick', { ratio: 0.4 })).toBe(true);
  });
});
