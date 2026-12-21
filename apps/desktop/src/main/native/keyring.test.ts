import { beforeEach, describe, expect, it, vi } from 'vitest';

type KeyringAdapterModule = typeof import('./keyring');

type EntryCall = {
  service: string;
  account: string;
};

type KeyringState = {
  entryCalls: EntryCall[];
  keychainService: string;
  loadCount: number;
  nextDeleteError: Error | null;
  nextGetError: Error | null;
  passwords: Map<string, string>;
};

const state: KeyringState = {
  entryCalls: [],
  keychainService: 'app.yomitomo.desktop.test',
  loadCount: 0,
  nextDeleteError: null,
  nextGetError: null,
  passwords: new Map(),
};

describe('native keyring adapter', () => {
  beforeEach(() => {
    state.entryCalls = [];
    state.keychainService = 'app.yomitomo.desktop.test';
    state.loadCount = 0;
    state.nextDeleteError = null;
    state.nextGetError = null;
    state.passwords = new Map();
    vi.resetModules();
    vi.doMock('../app/app-environment', () => ({
      getDesktopAppProfile: () => ({
        environment: 'development',
        keychainService: state.keychainService,
        userDataDirectory: '@yomitomo/desktop-test',
      }),
    }));
    vi.doMock('@napi-rs/keyring', () => {
      state.loadCount += 1;
      return { AsyncEntry: FakeAsyncEntry };
    });
  });

  it('loads @napi-rs/keyring lazily on first use and caches the module across operations', async () => {
    const keyring = await loadKeyringAdapter();

    expect(state.loadCount).toBe(0);

    await keyring.saveKeyringSecret('provider:openai:apiKey', 'secret-1');
    await expect(keyring.readKeyringSecret('provider:openai:apiKey')).resolves.toBe('secret-1');
    await keyring.deleteKeyringSecret('provider:openai:apiKey');

    expect(state.loadCount).toBe(1);
  });

  it('isolates secrets by the current desktop profile keychain service', async () => {
    const keyring = await loadKeyringAdapter();

    state.keychainService = 'app.yomitomo.desktop.dev';
    await keyring.saveKeyringSecret('app-lock:default:pin', 'dev-secret');

    state.keychainService = 'app.yomitomo.desktop.dev.isolated';
    await expect(keyring.readKeyringSecret('app-lock:default:pin')).resolves.toBeNull();
    await keyring.saveKeyringSecret('app-lock:default:pin', 'isolated-secret');
    await expect(keyring.readKeyringSecret('app-lock:default:pin')).resolves.toBe(
      'isolated-secret',
    );

    state.keychainService = 'app.yomitomo.desktop.dev';
    await expect(keyring.readKeyringSecret('app-lock:default:pin')).resolves.toBe('dev-secret');

    expect(state.entryCalls).toEqual([
      { service: 'app.yomitomo.desktop.dev', account: 'app-lock:default:pin' },
      { service: 'app.yomitomo.desktop.dev.isolated', account: 'app-lock:default:pin' },
      { service: 'app.yomitomo.desktop.dev.isolated', account: 'app-lock:default:pin' },
      { service: 'app.yomitomo.desktop.dev.isolated', account: 'app-lock:default:pin' },
      { service: 'app.yomitomo.desktop.dev', account: 'app-lock:default:pin' },
    ]);
  });

  it('saves, reads, and deletes secrets', async () => {
    const keyring = await loadKeyringAdapter();

    await keyring.saveKeyringSecret('weread:default:apiKey', 'token-123');
    await expect(keyring.readKeyringSecret('weread:default:apiKey')).resolves.toBe('token-123');

    await keyring.deleteKeyringSecret('weread:default:apiKey');
    await expect(keyring.readKeyringSecret('weread:default:apiKey')).resolves.toBeNull();
  });

  it('treats NoEntry errors as null on read and succeeds silently on delete', async () => {
    const keyring = await loadKeyringAdapter();

    state.nextGetError = new Error('NoEntry: no matching entry found in secure storage');
    await expect(keyring.readKeyringSecret('missing:account')).resolves.toBeNull();

    state.nextDeleteError = new Error('noentry: credential does not exist');
    await expect(keyring.deleteKeyringSecret('missing:account')).resolves.toBeUndefined();
  });

  it('propagates unexpected errors on read and delete', async () => {
    const keyring = await loadKeyringAdapter();

    state.nextGetError = new Error('Keychain access denied');
    await expect(keyring.readKeyringSecret('provider:anthropic:apiKey')).rejects.toThrow(
      'Keychain access denied',
    );

    state.nextDeleteError = new Error('Keychain locked');
    await expect(keyring.deleteKeyringSecret('provider:anthropic:apiKey')).rejects.toThrow(
      'Keychain locked',
    );
  });
});

class FakeAsyncEntry {
  private readonly key: string;

  constructor(service: string, account: string) {
    this.key = `${service}\0${account}`;
    state.entryCalls.push({ service, account });
  }

  async setPassword(password: string) {
    state.passwords.set(this.key, password);
  }

  async getPassword() {
    if (state.nextGetError) {
      const error = state.nextGetError;
      state.nextGetError = null;
      throw error;
    }
    return state.passwords.get(this.key);
  }

  async deletePassword() {
    if (state.nextDeleteError) {
      const error = state.nextDeleteError;
      state.nextDeleteError = null;
      throw error;
    }
    state.passwords.delete(this.key);
  }
}

async function loadKeyringAdapter(): Promise<KeyringAdapterModule> {
  return import('./keyring');
}
