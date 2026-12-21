import { deleteKeyringSecret, readKeyringSecret, saveKeyringSecret } from '../native/keyring';

export function providerApiKeyRef(providerId: string) {
  return `provider:${providerId}:apiKey`;
}

export function wereadApiKeyRef(accountId = 'default') {
  return `weread:${accountId}:apiKey`;
}

export function chatgptOAuthCredentialRef(accountId = 'default') {
  return `chatgpt-oauth:${accountId}:credentials`;
}

export async function saveProviderApiKey(providerId: string, apiKey: string) {
  const ref = providerApiKeyRef(providerId);
  await saveStoredSecret(ref, apiKey);
  return ref;
}

export async function saveWeReadApiKey(apiKey: string, accountId = 'default') {
  const ref = wereadApiKeyRef(accountId);
  await saveStoredSecret(ref, apiKey);
  return ref;
}

export async function saveStoredSecret(ref: string, secret: string) {
  await saveKeyringSecret(ref, secret);
}

export function readProviderApiKey(apiKeyRef?: string | null) {
  return readStoredSecret(apiKeyRef);
}

export function readWeReadApiKey(apiKeyRef?: string | null) {
  return readStoredSecret(apiKeyRef);
}

export async function readStoredSecret(ref?: string | null) {
  if (!ref) return '';
  return (await readKeyringSecret(ref)) || '';
}

export async function deleteStoredSecret(secretRef: string) {
  await deleteKeyringSecret(secretRef);
}
