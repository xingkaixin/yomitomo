import {
  playInteractionSound,
  type InteractionSoundId,
  type InteractionSoundOptions,
} from '@yomitomo/shared/sound-synth';

const SOUND_STORAGE_KEY = 'yomitomo-sound';
const DEFAULT_LANDING_VOLUME = 0.62;

export function isLandingSoundEnabled(): boolean {
  if (typeof document !== 'undefined' && document.documentElement.dataset.sound === 'off') {
    return false;
  }
  try {
    return localStorage.getItem(SOUND_STORAGE_KEY) !== 'off';
  } catch {
    return true;
  }
}

export function setLandingSoundEnabled(enabled: boolean): void {
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.sound = enabled ? 'on' : 'off';
  }
  try {
    localStorage.setItem(SOUND_STORAGE_KEY, enabled ? 'on' : 'off');
  } catch {
    // Storage access can be restricted in private browsing.
  }
}

export function playLandingSound(
  id: InteractionSoundId,
  options: Omit<InteractionSoundOptions, 'volume'> = {},
): boolean {
  if (!isLandingSoundEnabled()) return false;
  return playInteractionSound(id, { ...options, volume: DEFAULT_LANDING_VOLUME });
}
