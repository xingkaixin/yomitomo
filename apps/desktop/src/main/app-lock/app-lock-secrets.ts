import { randomBytes, scrypt as scryptCallback, timingSafeEqual } from 'node:crypto';
import { promisify } from 'node:util';
import { deleteKeyringSecret, readKeyringSecret, saveKeyringSecret } from '../native/keyring';

type AppLockPinRecord = {
  hash: string;
  keyLength: number;
  salt: string;
  version: 1;
};

const scrypt = promisify(scryptCallback);
const appLockPinKeyLength = 32;

export function appLockPinRef(accountId = 'default') {
  return `app-lock:${accountId}:pin`;
}

export function isValidAppLockPin(pin: string) {
  return /^\d{4}$/.test(pin);
}

export async function hasAppLockPin(accountId = 'default') {
  return Boolean(await readAppLockPinRecord(accountId));
}

export async function saveAppLockPin(pin: string, accountId = 'default') {
  if (!isValidAppLockPin(pin)) throw new Error('APP_LOCK_PIN_INVALID');
  const salt = randomBytes(16).toString('base64url');
  const hash = await hashAppLockPin(pin, salt, appLockPinKeyLength);
  const record: AppLockPinRecord = {
    version: 1,
    salt,
    hash: hash.toString('base64url'),
    keyLength: appLockPinKeyLength,
  };
  const ref = appLockPinRef(accountId);
  await saveKeyringSecret(ref, JSON.stringify(record));
  return ref;
}

export async function verifyAppLockPin(pin: string, accountId = 'default') {
  if (!isValidAppLockPin(pin)) return false;
  const record = await readAppLockPinRecord(accountId);
  if (!record) return false;
  const expected = Buffer.from(record.hash, 'base64url');
  const actual = await hashAppLockPin(pin, record.salt, record.keyLength);
  return actual.length === expected.length && timingSafeEqual(actual, expected);
}

export async function deleteAppLockPin(accountId = 'default') {
  await deleteKeyringSecret(appLockPinRef(accountId));
}

async function readAppLockPinRecord(accountId: string) {
  return parseAppLockPinRecord(await readKeyringSecret(appLockPinRef(accountId)));
}

async function hashAppLockPin(pin: string, salt: string, keyLength: number) {
  return (await scrypt(pin, salt, keyLength)) as Buffer;
}

function parseAppLockPinRecord(value: string | null | undefined) {
  if (!value) return null;
  try {
    const record = JSON.parse(value) as Partial<AppLockPinRecord>;
    if (
      record.version !== 1 ||
      typeof record.salt !== 'string' ||
      typeof record.hash !== 'string' ||
      record.keyLength !== appLockPinKeyLength
    ) {
      return null;
    }
    return record as AppLockPinRecord;
  } catch {
    return null;
  }
}
