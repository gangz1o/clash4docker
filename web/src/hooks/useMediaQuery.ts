import { useCallback, useSyncExternalStore } from 'react';
import { getMediaQuerySnapshot, subscribeMediaQuery } from '@/lib/mediaQuery';

export function useMediaQuery(query: string, fallback = false): boolean {
  const subscribe = useCallback((cb: () => void) => subscribeMediaQuery(query, cb), [query]);
  const getSnapshot = useCallback(() => getMediaQuerySnapshot(query, fallback), [query, fallback]);
  const getServerSnapshot = useCallback(() => fallback, [fallback]);
  return useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
}
