import { normalizeSoundEffectsVolume, type ResolvedAppSettings } from '@yomitomo/shared';
import { useReducer, useRef } from 'react';
import onboardingBgmUrl from '../assets/audio/onboarding-bgm.m4a';
import { useMountEffect } from '@yomitomo/reader-ui/use-mount-effect';

export function useOnboardingMusic(
  settings: Pick<ResolvedAppSettings, 'soundEffectsEnabled' | 'soundEffectsVolume'>,
) {
  const player = useRef<HTMLAudioElement | null>(null);
  const [playing, setPlaying] = useReducer((_: boolean, next: boolean) => next, false);
  const volume = normalizeSoundEffectsVolume(settings.soundEffectsVolume);
  useMountEffect(() => () => player.current?.pause());

  function toggle() {
    const audio = (player.current ??= new Audio(onboardingBgmUrl));
    if (!audio.paused) {
      audio.pause();
      setPlaying(false);
      return;
    }
    audio.loop = true;
    audio.volume = volume * 0.72;
    void audio.play().then(
      () => setPlaying(true),
      () => setPlaying(false),
    );
  }

  return { enabled: settings.soundEffectsEnabled && volume > 0, playing, toggle };
}
