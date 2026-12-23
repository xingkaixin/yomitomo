import { describe, expect, it } from 'vitest';
import { readerThemeToCssVariables } from '@yomitomo/reader-ui/reader-theme';

import { darkTheme, lightTheme, themeToCssVariables } from './app-theme';

function parseHexOrHslToRgb(value: string): [number, number, number] {
  const trimmed = value.trim();
  if (trimmed.startsWith('#')) {
    const hex = trimmed.slice(1);
    const full = hex.length === 3 ? hex.replace(/./g, '$&$&') : hex;
    return [
      Number.parseInt(full.slice(0, 2), 16),
      Number.parseInt(full.slice(2, 4), 16),
      Number.parseInt(full.slice(4, 6), 16),
    ];
  }
  const [h = 0, s = 0, l = 0] = trimmed.split(/[\s,/]+/).map(Number.parseFloat);
  const sat = s / 100;
  const lig = l / 100;
  const k = (n: number) => (n + h / 30) % 12;
  const a = sat * Math.min(lig, 1 - lig);
  const f = (n: number) => 255 * (lig - a * Math.max(-1, Math.min(k(n) - 3, 9 - k(n), 1)));
  return [f(0), f(8), f(4)];
}

function relativeLuminance([r, g, b]: [number, number, number]): number {
  const linear = [r, g, b].map((channel) => {
    const c = channel / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2];
}

function contrastRatio(first: string, second: string): number {
  const l1 = relativeLuminance(parseHexOrHslToRgb(first));
  const l2 = relativeLuminance(parseHexOrHslToRgb(second));
  const [lighter, darker] = l1 >= l2 ? [l1, l2] : [l2, l1];
  return (lighter + 0.05) / (darker + 0.05);
}

describe('focus ring theme token contract', () => {
  it('maps --focus-ring and --focus-ring-offset-bg for desktop and reader themes', () => {
    for (const theme of [lightTheme, darkTheme]) {
      const appVars = themeToCssVariables(theme);
      expect(appVars['--app-interactive-focus-ring']).toBe(theme.interactive.focusRing);
      expect(appVars['--focus-ring']).toBe('var(--app-interactive-focus-ring)');
      expect(appVars['--focus-ring-offset-bg']).toBe('hsl(var(--background))');

      const readerVars = readerThemeToCssVariables(theme.reader);
      expect(readerVars['--app-reader-focus-ring']).toBe(theme.reader.focusRing);
      expect(readerVars['--focus-ring']).toBe('var(--app-reader-focus-ring)');
      expect(readerVars['--focus-ring-offset-bg']).toBe('var(--app-reader-paper)');
    }
  });

  it('maintains at least 3:1 contrast for focus rings against adjacent surfaces in light and dark themes', () => {
    for (const theme of [lightTheme, darkTheme]) {
      expect(
        contrastRatio(theme.interactive.focusRing, theme.palette.background),
      ).toBeGreaterThanOrEqual(3);
      expect(
        contrastRatio(theme.interactive.focusRing, theme.interactive.hoverBackground),
      ).toBeGreaterThanOrEqual(3);
      expect(contrastRatio(theme.reader.focusRing, theme.reader.paper)).toBeGreaterThanOrEqual(3);
      expect(
        contrastRatio(theme.reader.focusRing, theme.reader.toolbar.controlHoverBackground),
      ).toBeGreaterThanOrEqual(3);
    }
  });

  it('emits desktop and reader scrollbar tokens for both light and dark themes', () => {
    for (const theme of [lightTheme, darkTheme]) {
      const appVars = themeToCssVariables(theme);
      expect(appVars['--app-scrollbar-thumb']).toBe(theme.scrollbar.thumb);
      expect(appVars['--app-scrollbar-sticky-solid']).toBe(theme.scrollbar.stickySolid);
      expect(appVars['--app-scrollbar-sticky-ring']).toBe(theme.scrollbar.stickyRing);

      const readerVars = readerThemeToCssVariables(theme.reader);
      expect(readerVars['--app-reader-scrollbar-thumb']).toBe(theme.reader.scrollbar.thumb);
      expect(readerVars['--app-reader-scrollbar-sticky-solid']).toBe(
        theme.reader.scrollbar.stickySolid,
      );
    }
  });
});
