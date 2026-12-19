import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const playInteractionSoundMock = vi.hoisted(() => vi.fn(() => true));

vi.mock('@yomitomo/shared', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@yomitomo/shared')>();
  return {
    ...actual,
    playInteractionSound: playInteractionSoundMock,
  };
});

import { playAppSoundEffect, syncAppSoundEffectSettings } from './app-sound-effects';

describe('app-sound-effects', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    playInteractionSoundMock.mockClear();
    syncAppSoundEffectSettings({ soundEffectsEnabled: true, soundEffectsVolume: 0.7 });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('respects synced enabled and volume settings for synthesized UI sounds', () => {
    playAppSoundEffect('ui.toggle_on');
    expect(playInteractionSoundMock).toHaveBeenCalledWith('ui.toggle_on', { volume: 0.7 });

    playInteractionSoundMock.mockClear();
    syncAppSoundEffectSettings({ soundEffectsEnabled: false, soundEffectsVolume: 0.7 });
    playAppSoundEffect('ui.toggle_on');
    expect(playInteractionSoundMock).not.toHaveBeenCalled();
  });

  it('suppresses generic island.success right after a dedicated completion sound', () => {
    playAppSoundEffect('library.collection_drop');
    playAppSoundEffect('island.success');

    expect(playInteractionSoundMock).toHaveBeenCalledTimes(1);
    expect(playInteractionSoundMock).toHaveBeenCalledWith('library.collection_drop', {
      volume: 0.7,
    });

    vi.advanceTimersByTime(400);
    playAppSoundEffect('island.success');
    expect(playInteractionSoundMock).toHaveBeenCalledTimes(2);
    expect(playInteractionSoundMock).toHaveBeenLastCalledWith('island.success', { volume: 0.7 });
  });
});
