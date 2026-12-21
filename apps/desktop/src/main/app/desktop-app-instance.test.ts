import { describe, expect, it, vi } from 'vitest';
import { claimDesktopAppInstance } from './desktop-app-instance';

describe('desktop app instance', () => {
  it('quits when another process owns the app data', () => {
    const input = createInput(false);

    expect(claimDesktopAppInstance(input.options)).toBe(false);

    expect(input.quit).toHaveBeenCalledOnce();
    expect(input.onSecondInstance).not.toHaveBeenCalled();
  });

  it('focuses the main window and forwards deep-link argv on second-instance', () => {
    const window = {
      isMinimized: vi.fn(() => true),
      restore: vi.fn(),
      show: vi.fn(),
      focus: vi.fn(),
    };
    const onDeepLink = vi.fn();
    let secondInstanceHandler:
      | ((event: unknown, argv: string[], workingDirectory: string) => void)
      | undefined;

    const claimed = claimDesktopAppInstance({
      requestLock: () => true,
      quit: vi.fn(),
      onSecondInstance: (listener) => {
        secondInstanceHandler = listener;
      },
      getWindow: () => window,
      onDeepLink,
    });

    expect(claimed).toBe(true);
    const argv = ['yomitomo.exe', 'yomitomo://import?url=https%3A%2F%2Fexample.com%2Fpost'];
    secondInstanceHandler?.({}, argv, '/');

    expect(window.restore).toHaveBeenCalledOnce();
    expect(window.show).toHaveBeenCalledOnce();
    expect(window.focus).toHaveBeenCalledOnce();
    expect(onDeepLink).toHaveBeenCalledWith(argv);
  });
});

function createInput(ownsLock: boolean) {
  const quit = vi.fn();
  const onSecondInstance = vi.fn();
  return {
    quit,
    onSecondInstance,
    options: {
      requestLock: () => ownsLock,
      quit,
      onSecondInstance,
      getWindow: () => null,
    },
  };
}
