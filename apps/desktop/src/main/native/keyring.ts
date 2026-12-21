import { getDesktopAppProfile } from '../app/app-environment';

type KeyringModule = typeof import('@napi-rs/keyring');

let keyringModule: Promise<KeyringModule> | undefined;

export async function saveKeyringSecret(account: string, secret: string): Promise<void> {
  const entry = await createEntry(account);
  await entry.setPassword(secret);
}

export async function readKeyringSecret(account: string): Promise<string | null> {
  const entry = await createEntry(account);
  try {
    return (await entry.getPassword()) ?? null;
  } catch (error) {
    if (isNoEntryError(error)) return null;
    throw error;
  }
}

export async function deleteKeyringSecret(account: string): Promise<void> {
  const entry = await createEntry(account);
  try {
    await entry.deletePassword();
  } catch (error) {
    if (!isNoEntryError(error)) throw error;
  }
}

async function createEntry(account: string) {
  const { AsyncEntry } = await loadKeyring();
  return new AsyncEntry(getDesktopAppProfile().keychainService, account);
}

function loadKeyring() {
  keyringModule ||= import('@napi-rs/keyring');
  return keyringModule;
}

function isNoEntryError(error: unknown) {
  return error instanceof Error && error.message.toLowerCase().includes('noentry');
}
