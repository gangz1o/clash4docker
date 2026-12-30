import { useCallback, useEffect, useRef, useState } from 'react';

type StorageKind = 'local' | 'session';

function getStorage(kind: StorageKind): Storage | null {
  try {
    return kind === 'session' ? window.sessionStorage : window.localStorage;
  } catch {
    return null;
  }
}

function readStoredString(key: string, kind: StorageKind): string | null {
  try {
    return getStorage(kind)?.getItem(key) ?? null;
  } catch {
    return null;
  }
}

function writeStoredString(key: string, value: string, kind: StorageKind): void {
  try {
    const store = getStorage(kind);
    if (!store) return;
    if (value === '') {
      store.removeItem(key);
    } else {
      store.setItem(key, value);
    }
  } catch {
    /* ignore storage quota or privacy-mode errors */
  }
}

function readStoredEnum<T extends string>(
  key: string,
  defaultValue: T,
  allowed: readonly T[],
  storage: StorageKind,
): T {
  const raw = readStoredString(key, storage);
  return raw && (allowed as readonly string[]).includes(raw) ? (raw as T) : defaultValue;
}

export function usePersistedSearch(key: string): [string, (next: string) => void] {
  const [value, setValue] = useState<string>(() => readStoredString(key, 'local') ?? '');
  const keyRef = useRef(key);

  useEffect(() => {
    if (keyRef.current === key) return;
    keyRef.current = key;
    setValue(readStoredString(key, 'local') ?? '');
  }, [key]);

  const update = useCallback(
    (next: string) => {
      setValue(next);
      writeStoredString(key, next, 'local');
    },
    [key],
  );

  return [value, update];
}

export function usePersistedEnum<T extends string>(
  key: string,
  defaultValue: T,
  allowed: readonly T[],
  storage: StorageKind = 'session',
): [T, (next: T) => void] {
  const [value, setValue] = useState<T>(() => readStoredEnum(key, defaultValue, allowed, storage));
  const keyRef = useRef(key);
  const allowedRef = useRef(allowed);
  allowedRef.current = allowed;

  useEffect(() => {
    if (keyRef.current === key) return;
    keyRef.current = key;
    setValue(readStoredEnum(key, defaultValue, allowedRef.current, storage));
  }, [key, defaultValue, storage]);

  const update = useCallback(
    (next: T) => {
      setValue(next);
      writeStoredString(key, next, storage);
    },
    [key, storage],
  );

  return [value, update];
}
