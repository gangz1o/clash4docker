interface QueryEntry {
  mql: MediaQueryList;
  listeners: Set<() => void>;
  onChange: () => void;
}

const entries = new Map<string, QueryEntry>();

function getOrCreateEntry(query: string): QueryEntry | null {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return null;
  }
  const existing = entries.get(query);
  if (existing) return existing;

  const mql = window.matchMedia(query);
  const listeners = new Set<() => void>();
  const onChange = () => {
    listeners.forEach((cb) => cb());
  };
  mql.addEventListener('change', onChange);
  const entry: QueryEntry = { mql, listeners, onChange };
  entries.set(query, entry);
  return entry;
}

export function getMediaQuerySnapshot(query: string, fallback = false): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return fallback;
  }
  const existing = entries.get(query);
  if (existing) return existing.mql.matches;
  return window.matchMedia(query).matches;
}

export function subscribeMediaQuery(query: string, cb: () => void): () => void {
  const entry = getOrCreateEntry(query);
  if (!entry) return () => {};
  entry.listeners.add(cb);
  return () => {
    entry.listeners.delete(cb);
    if (entry.listeners.size === 0) {
      entry.mql.removeEventListener('change', entry.onChange);
      entries.delete(query);
    }
  };
}
