import { useSyncExternalStore } from 'react';
import { useHotkeys } from '@tanstack/react-hotkeys';

const PDF_EYE_CARE_STORAGE_KEY = 'yomitomo.desktop.pdfEyeCareMode';
const PDF_EYE_CARE_EVENT = 'yomitomo:desktop-pdf-eye-care';

export function readPdfEyeCareMode(): boolean {
  if (typeof window === 'undefined') return false;
  try {
    return window.localStorage.getItem(PDF_EYE_CARE_STORAGE_KEY) === '1';
  } catch {
    return false;
  }
}

export function writePdfEyeCareMode(enabled: boolean) {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(PDF_EYE_CARE_STORAGE_KEY, enabled ? '1' : '0');
    window.dispatchEvent(new CustomEvent<boolean>(PDF_EYE_CARE_EVENT, { detail: enabled }));
  } catch {
    // Eye-care preference is local; persistence failure should not interrupt reading.
  }
}

function subscribePdfEyeCareMode(listener: () => void) {
  if (typeof window === 'undefined') return () => undefined;
  window.addEventListener(PDF_EYE_CARE_EVENT, listener);
  return () => window.removeEventListener(PDF_EYE_CARE_EVENT, listener);
}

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
