import { beforeEach, describe, expect, it, vi } from 'vitest';

const passwords = new Map<string, string>();
let nextReadError: Error | null = null;

vi.mock('../native/keyring', () => ({
  saveKeyringSecret: async (account: string, secret: string) => {
    passwords.set(account, secret);
  },
  readKeyringSecret: async (account: string) => {
    if (nextReadError) {
      const error = nextReadError;
      nextReadError = null;
      throw error;
    }
    return passwords.get(account) ?? null;
  },
  deleteKeyringSecret: async (account: string) => {
    passwords.delete(account);
  },
}));

import {
  deleteAppLockPin,
  hasAppLockPin,
  saveAppLockPin,
  verifyAppLockPin,
} from './app-lock-secrets';

describe('app lock pin secrets', () => {
  beforeEach(() => {
    passwords.clear();
    nextReadError = null;
  });

  it('saves a salted pin hash instead of the raw pin', async () => {
    await expect(saveAppLockPin('1234')).resolves.toBe('app-lock:default:pin');

    const stored = passwords.get('app-lock:default:pin') || '';
    expect(stored).not.toContain('1234');
    expect(JSON.parse(stored)).toMatchObject({
      version: 1,
      keyLength: 32,
    });
  });

  it('verifies correct pins and rejects wrong pins', async () => {
    await saveAppLockPin('1234');

    await expect(hasAppLockPin()).resolves.toBe(true);
    await expect(verifyAppLockPin('1234')).resolves.toBe(true);
    await expect(verifyAppLockPin('4321')).resolves.toBe(false);
    await expect(verifyAppLockPin('bad')).resolves.toBe(false);
  });

  it('deletes saved pins and treats missing pins as absent', async () => {
    await expect(hasAppLockPin()).resolves.toBe(false);
    await expect(verifyAppLockPin('1234')).resolves.toBe(false);

    await saveAppLockPin('1234');
    await deleteAppLockPin();

    await expect(hasAppLockPin()).resolves.toBe(false);
    await expect(verifyAppLockPin('1234')).resolves.toBe(false);
  });

  it('rethrows unexpected keyring read errors', async () => {
    nextReadError = new Error('Keychain unavailable');
    await expect(hasAppLockPin()).rejects.toThrow('Keychain unavailable');
  });
});
