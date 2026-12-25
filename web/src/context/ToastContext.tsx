import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';

export type ToastTone = 'ok' | 'err' | 'info' | 'warn';

export interface ToastItem {
  id: string;
  tone: ToastTone;
  message: string;
  durationMs: number;
}

interface TimerMeta {
  timerId: number | null;
  remainingMs: number;
  startedAt: number;
}

const DURATION_BY_TONE: Record<ToastTone, number> = {
  ok: 3800,
  info: 4000,
  warn: 5200,
  err: 6500,
};

interface ToastContextValue {
  items: ToastItem[];
  push: (tone: ToastTone, message: string) => void;
  dismiss: (id: string) => void;
  pause: (id: string) => void;
  resume: (id: string) => void;
}

const ToastContext = createContext<ToastContextValue | null>(null);

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const timersRef = useRef<Map<string, TimerMeta>>(new Map());

  const clearTimer = useCallback((id: string) => {
    const meta = timersRef.current.get(id);
    if (meta?.timerId !== null && meta?.timerId !== undefined) {
      window.clearTimeout(meta.timerId);
    }
    timersRef.current.delete(id);
  }, []);

  const dismiss = useCallback(
    (id: string) => {
      clearTimer(id);
      setItems((prev) => prev.filter((item) => item.id !== id));
    },
    [clearTimer],
  );

  const schedule = useCallback(
    (id: string, ms: number) => {
      const timerId = window.setTimeout(() => dismiss(id), ms);
      timersRef.current.set(id, { timerId, remainingMs: ms, startedAt: Date.now() });
    },
    [dismiss],
  );

  const pause = useCallback((id: string) => {
    const meta = timersRef.current.get(id);
    if (!meta || meta.timerId === null) return;
    window.clearTimeout(meta.timerId);
    const elapsed = Date.now() - meta.startedAt;
    meta.timerId = null;
    meta.remainingMs = Math.max(800, meta.remainingMs - elapsed);
  }, []);

  const resume = useCallback(
    (id: string) => {
      const meta = timersRef.current.get(id);
      if (!meta || meta.timerId !== null) return;
      schedule(id, meta.remainingMs);
    },
    [schedule],
  );

  const push = useCallback(
    (tone: ToastTone, message: string) => {
      const id = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
      const durationMs = DURATION_BY_TONE[tone];
      setItems((prev) => {
        const trimmed = prev.slice(-3);
        const kept = new Set(trimmed.map((x) => x.id));
        for (const old of prev) {
          if (!kept.has(old.id)) clearTimer(old.id);
        }
        return [...trimmed, { id, tone, message, durationMs }];
      });
      schedule(id, durationMs);
    },
    [clearTimer, schedule],
  );

  useEffect(() => {
    return () => {
      for (const meta of timersRef.current.values()) {
        if (meta.timerId !== null) window.clearTimeout(meta.timerId);
      }
      timersRef.current.clear();
    };
  }, []);

  const value = useMemo(
    () => ({ items, push, dismiss, pause, resume }),
    [items, push, dismiss, pause, resume],
  );
  return <ToastContext.Provider value={value}>{children}</ToastContext.Provider>;
}

export function useToast() {
  const ctx = useContext(ToastContext);
  if (!ctx) throw new Error('useToast must be used within ToastProvider');
  return ctx;
}
