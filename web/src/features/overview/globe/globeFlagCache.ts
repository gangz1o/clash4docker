interface FlagCacheEntry {
  status: 'loading' | 'ready' | 'error';
  img: HTMLImageElement;
}

const ISO_RE = /^[a-z]{2}$/;
const MAX_FLAG_CACHE = 48;
const flagCache = new Map<string, FlagCacheEntry>();
const listeners = new Set<() => void>();

function disposeEntry(entry: FlagCacheEntry) {
  entry.img.onload = null;
  entry.img.onerror = null;
  entry.img.src = '';
}

export function clearFlagCache(): void {
  for (const entry of flagCache.values()) {
    disposeEntry(entry);
  }
  flagCache.clear();
}

export function subscribeFlagLoaded(cb: () => void): () => void {
  listeners.add(cb);
  return () => {
    listeners.delete(cb);
  };
}

function notifyFlagLoaded() {
  for (const cb of listeners) cb();
}

export function getFlagImage(code?: string): HTMLImageElement | null {
  const lower = (code || '').trim().toLowerCase();
  if (!ISO_RE.test(lower)) return null;

  const existing = flagCache.get(lower);
  if (existing) {
    // Refresh LRU order.
    flagCache.delete(lower);
    flagCache.set(lower, existing);
    return existing.status === 'ready' ? existing.img : null;
  }

  if (flagCache.size >= MAX_FLAG_CACHE) {
    const oldestKey = flagCache.keys().next().value;
    if (oldestKey !== undefined) {
      const oldest = flagCache.get(oldestKey);
      if (oldest) disposeEntry(oldest);
      flagCache.delete(oldestKey);
    }
  }

  const img = new Image();
  img.decoding = 'async';
  const entry: FlagCacheEntry = { status: 'loading', img };
  flagCache.set(lower, entry);

  let triedFallback = false;
  const fallbackOrFail = () => {
    if (!triedFallback) {
      triedFallback = true;
      img.src = `./flags/${lower}.svg`;
      return;
    }
    entry.status = 'error';
  };
  img.onload = () => {
    if (!img.complete || img.naturalWidth <= 0) {
      fallbackOrFail();
      return;
    }
    entry.status = 'ready';
    notifyFlagLoaded();
  };
  img.onerror = fallbackOrFail;
  img.src = `./flags-rect/${lower}.svg`;
  return null;
}
