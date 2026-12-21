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
  deleteStoredSecret,
  readProviderApiKey,
  readStoredSecret,
  readWeReadApiKey,
  saveProviderApiKey,
  saveStoredSecret,
  wereadApiKeyRef,
} from './provider-secrets';

describe('provider secrets', () => {
  beforeEach(() => {
    passwords.clear();
    nextReadError = null;
  });

  it('saves and reads provider and WeRead api keys under their expected account refs', async () => {
    await expect(saveProviderApiKey('anthropic', 'provider-secret')).resolves.toBe(
      'provider:anthropic:apiKey',
    );
    const wereadRef = wereadApiKeyRef('weread_1');
    expect(wereadRef).toBe('weread:weread_1:apiKey');
    await saveStoredSecret(wereadRef, 'weread-secret');

    expect(passwords.get('provider:anthropic:apiKey')).toBe('provider-secret');
    expect(passwords.get('weread:weread_1:apiKey')).toBe('weread-secret');
    await expect(readProviderApiKey('provider:anthropic:apiKey')).resolves.toBe('provider-secret');
    await expect(readWeReadApiKey('weread:weread_1:apiKey')).resolves.toBe('weread-secret');
  });

  it('returns an empty string when the ref is empty or the secret is missing', async () => {
    await expect(readStoredSecret()).resolves.toBe('');
    await expect(readStoredSecret(null)).resolves.toBe('');
    await expect(readStoredSecret('')).resolves.toBe('');
    await expect(readStoredSecret('provider:missing:apiKey')).resolves.toBe('');
  });

  it('deletes stored secrets', async () => {
    const ref = await saveProviderApiKey('openai', 'openai-secret');
    await deleteStoredSecret(ref);

    await expect(readStoredSecret(ref)).resolves.toBe('');
  });

  it('rethrows unexpected keyring read errors', async () => {
    nextReadError = new Error('Keychain unavailable');
    await expect(readStoredSecret('provider:anthropic:apiKey')).rejects.toThrow(
      'Keychain unavailable',
    );
  });
});
