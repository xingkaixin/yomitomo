import type {
  InteractionSoundId,
  InteractionSoundOptions,
  ResolvedAppSettings,
} from '@yomitomo/shared';
import { normalizeSoundEffectsVolume, playInteractionSound } from '@yomitomo/shared';
import highlightOnPaperSoundUrl1 from '../assets/audio/highlight-on-paper-01.mp3';
import highlightOnPaperSoundUrl2 from '../assets/audio/highlight-on-paper-02.mp3';
import highlightOnPaperSoundUrl3 from '../assets/audio/highlight-on-paper-03.mp3';
import brandPronunciationUrl from '../assets/audio/yomitomo.m4a';
import distillationCardFlipUrl from '../assets/audio/distillation-card-flip.mp3';
import distillationCommitStampUrl from '../assets/audio/distillation-commit-stamp.mp3';
import importSuccessMultipleSoundUrl from '../assets/audio/import-success-multiple.mp3';
import importSuccessSingleSoundUrl from '../assets/audio/import-success-single.mp3';
import appLockLockedSoundUrl from '../assets/audio/app-lock-locked.mp3';
import appLockUnlockedSoundUrl from '../assets/audio/app-lock-unlocked.mp3';
import pagesScatterSoundUrl from '../assets/audio/pages-scatter.mp3';
import pencilWritingLoopSoundUrl from '../assets/audio/pencil-writing-loop.mp3';
import soundPreviewUrl from '../assets/audio/sound-preview.mp3';
import thoughtDoneSoundUrl from '../assets/audio/thought-done.mp3';

export type DesktopSynthesizedSoundEffectId = Exclude<InteractionSoundId, `web.${string}`>;

export type RecordedAppSoundEffectId =
  | 'brand.pronunciation'
  | 'discussion.assistant_thought_done'
  | 'discussion.assistant_thought_writing'
  | 'library.import_success_multiple'
  | 'library.import_success_single'
  | 'library.delete_item'
  | 'app_lock.locked'
  | 'app_lock.unlocked'
  | 'reader.annotation_created'
  | 'reader.distillation_committed'
  | 'reader.distillation_flipped'
  | 'settings.sound_preview';

export type AppSoundEffectId = RecordedAppSoundEffectId | DesktopSynthesizedSoundEffectId;

export type AppSoundEffectSettings = Partial<
  Pick<ResolvedAppSettings, 'soundEffectsEnabled' | 'soundEffectsVolume'>
>;

type SoundEffectDefinition = {
  baseVolume: number;
  loop?: boolean;
  replayBehavior?: 'restart' | 'skip_while_playing';
  urls: string[];
};

const recordedSoundEffects: Record<RecordedAppSoundEffectId, SoundEffectDefinition> = {
  'brand.pronunciation': {
    baseVolume: 1,
    replayBehavior: 'skip_while_playing',
    urls: [brandPronunciationUrl],
  },
  'discussion.assistant_thought_done': {
    baseVolume: 0.6,
    replayBehavior: 'restart',
    urls: [thoughtDoneSoundUrl],
  },
  'discussion.assistant_thought_writing': {
    baseVolume: 0.9,
    loop: true,
    replayBehavior: 'skip_while_playing',
    urls: [pencilWritingLoopSoundUrl],
  },
  'library.import_success_multiple': {
    baseVolume: 0.75,
    urls: [importSuccessMultipleSoundUrl],
  },
  'library.import_success_single': {
    baseVolume: 0.75,
    urls: [importSuccessSingleSoundUrl],
  },
  'library.delete_item': {
    baseVolume: 0.74,
    urls: [pagesScatterSoundUrl],
  },
  'app_lock.locked': {
    baseVolume: 0.47,
    replayBehavior: 'restart',
    urls: [appLockLockedSoundUrl],
  },
  'app_lock.unlocked': {
    baseVolume: 0.6,
    replayBehavior: 'restart',
    urls: [appLockUnlockedSoundUrl],
  },
  'reader.annotation_created': {
    baseVolume: 0.75,
    urls: [highlightOnPaperSoundUrl1, highlightOnPaperSoundUrl2, highlightOnPaperSoundUrl3],
  },
  'reader.distillation_committed': {
    baseVolume: 0.8,
    urls: [distillationCommitStampUrl],
  },
  'reader.distillation_flipped': {
    baseVolume: 0.65,
    urls: [distillationCardFlipUrl],
  },
  'settings.sound_preview': {
    baseVolume: 0.6,
    urls: [soundPreviewUrl],
  },
};

const ISLAND_SUCCESS_SUPPRESS_MS = 350;

const islandSuccessSuppressors = new Set<AppSoundEffectId>([
  'action.copy_success',
  'library.collection_drop',
  'library.delete_item',
  'library.import_success_multiple',
  'library.import_success_single',
  'reader.distillation_committed',
  'sync.complete',
]);

const audioByUrl = new Map<string, HTMLAudioElement>();
const playingUrls = new Set<string>();

let syncedSoundSettings: Pick<ResolvedAppSettings, 'soundEffectsEnabled' | 'soundEffectsVolume'> = {
  soundEffectsEnabled: true,
  soundEffectsVolume: 0.7,
};
let lastSuppressorPlayedAt = -Infinity;

export function syncAppSoundEffectSettings(settings?: AppSoundEffectSettings | null) {
  if (!settings) return;
  syncedSoundSettings = {
    soundEffectsEnabled:
      settings.soundEffectsEnabled !== undefined
        ? settings.soundEffectsEnabled
        : syncedSoundSettings.soundEffectsEnabled,
    soundEffectsVolume:
      settings.soundEffectsVolume !== undefined
        ? normalizeSoundEffectsVolume(settings.soundEffectsVolume)
        : syncedSoundSettings.soundEffectsVolume,
  };
}

export function playAppSoundEffect(
  effectId: AppSoundEffectId,
  settings?: AppSoundEffectSettings,
  options?: Omit<InteractionSoundOptions, 'volume'>,
) {
  const enabled = settings?.soundEffectsEnabled ?? syncedSoundSettings.soundEffectsEnabled;
  if (!enabled) return;

  const baseSettingVolume =
    settings?.soundEffectsVolume !== undefined
      ? normalizeSoundEffectsVolume(settings.soundEffectsVolume)
      : syncedSoundSettings.soundEffectsVolume;

  const now = performance.now();
  if (effectId === 'island.success' && now - lastSuppressorPlayedAt < ISLAND_SUCCESS_SUPPRESS_MS) {
    return;
  }

  if (islandSuccessSuppressors.has(effectId)) {
    lastSuppressorPlayedAt = now;
  }

  if (!isRecordedSoundEffect(effectId)) {
    if (baseSettingVolume <= 0) return;
    playInteractionSound(effectId, {
      ...options,
      volume: baseSettingVolume,
    });
    return;
  }

  const definition = recordedSoundEffects[effectId];
  const volume = baseSettingVolume * definition.baseVolume;
  if (volume <= 0) return;

  const url = chooseSoundUrl(definition.urls);
  const audio = audioByUrl.get(url) || createAudio(url);
  if (definition.replayBehavior === 'skip_while_playing' && playingUrls.has(url)) return;

  audio.volume = volume;
  audio.loop = definition.loop === true;
  audio.currentTime = 0;
  if (definition.replayBehavior === 'skip_while_playing') markAudioPlaying(url, audio);
  try {
    const playResult = audio.play();
    if (playResult instanceof Promise) {
      void playResult.catch(() => {
        playingUrls.delete(url);
      });
    }
  } catch {
    playingUrls.delete(url);
    // Browser autoplay/media support can reject effect playback; the UI action should still succeed.
  }
}

export function stopAppSoundEffect(effectId: RecordedAppSoundEffectId) {
  for (const url of recordedSoundEffects[effectId].urls) {
    const audio = audioByUrl.get(url);
    if (!audio || audio.paused) continue;
    audio.pause();
    audio.currentTime = 0;
  }
}

function isRecordedSoundEffect(effectId: AppSoundEffectId): effectId is RecordedAppSoundEffectId {
  return Object.prototype.hasOwnProperty.call(recordedSoundEffects, effectId);
}

function chooseSoundUrl(urls: string[]) {
  if (urls.length <= 1) return urls[0] || '';
  return urls[Math.floor(Math.random() * urls.length)] || urls[0];
}

function createAudio(url: string) {
  const audio = new Audio(url);
  audioByUrl.set(url, audio);
  return audio;
}

function markAudioPlaying(url: string, audio: HTMLAudioElement) {
  playingUrls.add(url);
  const clearPlaying = () => {
    playingUrls.delete(url);
  };
  audio.addEventListener('ended', clearPlaying, { once: true });
  audio.addEventListener('pause', clearPlaying, { once: true });
}
