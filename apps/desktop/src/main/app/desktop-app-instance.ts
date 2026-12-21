type DesktopAppWindow = {
  isMinimized(): boolean;
  restore(): void;
  show(): void;
  focus(): void;
};

type DesktopAppInstanceOptions = {
  requestLock(): boolean;
  quit(): void;
  onSecondInstance(
    listener: (event: unknown, argv: string[], workingDirectory: string) => void,
  ): void;
  getWindow(): DesktopAppWindow | null;
  onDeepLink?: (argv: readonly string[]) => void;
};

export function claimDesktopAppInstance(options: DesktopAppInstanceOptions) {
  if (!options.requestLock()) {
    options.quit();
    return false;
  }

  options.onSecondInstance((_event, argv) => {
    const window = options.getWindow();
    if (window) {
      if (window.isMinimized()) window.restore();
      window.show();
      window.focus();
    }
    if (argv.length > 0) {
      options.onDeepLink?.(argv);
    }
  });
  return true;
}
