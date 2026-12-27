import { useSyncExternalStore } from 'react';
import { useHotkeys } from '@tanstack/react-hotkeys';
import {
  readPdfEyeCareMode,
  subscribePdfEyeCareMode,
  writePdfEyeCareMode,
} from '../../settings/app-reader-settings';

export function usePdfEyeCareMode() {
  const enabled = useSyncExternalStore(subscribePdfEyeCareMode, readPdfEyeCareMode, () => false);
  return [enabled, writePdfEyeCareMode] as const;
}

export function usePdfZoomShortcuts({
  enabled = true,
  onZoomIn,
  onZoomOut,
  onZoomReset,
}: {
  enabled?: boolean;
  onZoomIn: () => void;
  onZoomOut: () => void;
  onZoomReset: () => void;
}) {
  useHotkeys(
    [
      { hotkey: { default: 'Mod+=', alternates: ['Mod++'] }, callback: () => onZoomIn() },
      { hotkey: { default: 'Mod+-', alternates: ['Mod+_'] }, callback: () => onZoomOut() },
      { hotkey: 'Mod+0', callback: () => onZoomReset() },
    ],
    {
      capture: true,
      enabled,
      ignoreDefaultPrevented: true,
      ignoreInputs: true,
    },
  );
}
