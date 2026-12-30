import { useEffect, useRef, useState } from 'react';
export {
  isAppVisible,
  subscribeAndroidVisibility,
  subscribeAppVisibility,
} from '@/lib/appVisibility';

export type AndroidVpnStatus = 'stopped' | 'starting' | 'running' | 'error';

export interface AndroidVpnSnapshot {
  status: AndroidVpnStatus;
  rxBytesPerSec: number;
  txBytesPerSec: number;
  errorMessage: string;
  splitCount: number;
  splitMode: 'bypass' | 'only';
}

interface GlashAndroidBridge {
  getVpnStateJson?: () => string;
  toggleVpn?: () => void;
  openAppBypass?: () => void;
  openNativeSettings?: () => void;
  syncTheme?: (theme: string) => void;
  haptic?: (kind: string) => void;
  installApk?: (path: string) => void;
}

declare global {
  interface Window {
    GlashAndroid?: GlashAndroidBridge;
    __glashOnAndroidVpn?: (rawJson: string) => void;
  }
}

const DEFAULT_VPN: AndroidVpnSnapshot = {
  status: 'stopped',
  rxBytesPerSec: 0,
  txBytesPerSec: 0,
  errorMessage: '',
  splitCount: 0,
  splitMode: 'bypass',
};

const vpnListeners = new Set<(snap: AndroidVpnSnapshot) => void>();
let currentSnap: AndroidVpnSnapshot = DEFAULT_VPN;

function parseSnapshot(raw: string | undefined): AndroidVpnSnapshot | null {
  if (!raw) return null;
  try {
    const obj = JSON.parse(raw) as Partial<AndroidVpnSnapshot>;
    const status: AndroidVpnStatus =
      obj.status === 'running' || obj.status === 'starting' || obj.status === 'error'
        ? obj.status
        : 'stopped';
    return {
      status,
      rxBytesPerSec: typeof obj.rxBytesPerSec === 'number' ? obj.rxBytesPerSec : 0,
      txBytesPerSec: typeof obj.txBytesPerSec === 'number' ? obj.txBytesPerSec : 0,
      errorMessage: typeof obj.errorMessage === 'string' ? obj.errorMessage : '',
      splitCount: typeof obj.splitCount === 'number' ? obj.splitCount : 0,
      splitMode: obj.splitMode === 'only' ? 'only' : 'bypass',
    };
  } catch {
    return null;
  }
}

function getBridge(): GlashAndroidBridge | null {
  if (typeof window === 'undefined') return null;
  return window.GlashAndroid ?? null;
}

export function isAndroidApp(): boolean {
  if (typeof window === 'undefined') return false;
  return Boolean(window.GlashAndroid) || navigator.userAgent.includes('GlashAndroid');
}

function ensureAndroidPlatformAttr(): void {
  if (typeof document === 'undefined' || !isAndroidApp()) return;
  if (document.documentElement.dataset.platform !== 'android') {
    document.documentElement.dataset.platform = 'android';
  }
}

function handleAndroidVpnPush(rawJson: string): void {
  const parsed = parseSnapshot(rawJson);
  if (!parsed) return;
  currentSnap = parsed;
  vpnListeners.forEach((fn) => fn(parsed));
}

if (typeof window !== 'undefined') {
  ensureAndroidPlatformAttr();
}

export function syncAndroidTheme(theme: 'light' | 'dark'): void {
  try { getBridge()?.syncTheme?.(theme); } catch { /* ignore outside Android WebView */ }
}

export function triggerAndroidHaptic(kind: 'tick' | 'tap' | 'confirm' = 'tap'): void {
  try { getBridge()?.haptic?.(kind); } catch { /* ignore outside Android WebView */ }
}

export function toggleAndroidVpn(): void {
  triggerAndroidHaptic('confirm');
  try { getBridge()?.toggleVpn?.(); } catch { /* ignore */ }
}

export function openAndroidAppBypass(): void {
  triggerAndroidHaptic('tap');
  try { getBridge()?.openAppBypass?.(); } catch { /* ignore */ }
}

export function openAndroidNativeSettings(): void {
  triggerAndroidHaptic('tap');
  try { getBridge()?.openNativeSettings?.(); } catch { /* ignore */ }
}

export function installAndroidApk(path: string): boolean {
  const fn = getBridge()?.installApk;
  if (!fn || !path.trim()) return false;
  triggerAndroidHaptic('confirm');
  try {
    fn(path);
    return true;
  } catch {
    return false;
  }
}

export function formatCompactRate(bytesPerSec: number): string {
  if (bytesPerSec >= 1024 * 1024) return `${(bytesPerSec / (1024 * 1024)).toFixed(1)}M/s`;
  if (bytesPerSec >= 1024) return `${Math.round(bytesPerSec / 1024)}K/s`;
  return `${Math.max(0, Math.round(bytesPerSec))}B/s`;
}

function shallowEqual<T>(a: T, b: T): boolean {
  if (Object.is(a, b)) return true;
  if (typeof a !== 'object' || a === null || typeof b !== 'object' || b === null) return false;
  const keysA = Object.keys(a as Record<string, unknown>);
  const keysB = Object.keys(b as Record<string, unknown>);
  if (keysA.length !== keysB.length) return false;
  for (const k of keysA) {
    if (
      !Object.prototype.hasOwnProperty.call(b, k) ||
      !Object.is((a as Record<string, unknown>)[k], (b as Record<string, unknown>)[k])
    ) {
      return false;
    }
  }
  return true;
}

export function useAndroidVpn(): AndroidVpnSnapshot;
export function useAndroidVpn<T>(
  selector: (snap: AndroidVpnSnapshot) => T,
  isEqual?: (a: T, b: T) => boolean,
): T;
export function useAndroidVpn<T = AndroidVpnSnapshot>(
  selector?: (snap: AndroidVpnSnapshot) => T,
  isEqual: (a: T, b: T) => boolean = shallowEqual,
): T {
  const select = (snap: AndroidVpnSnapshot): T =>
    selector ? selector(snap) : (snap as unknown as T);
  const selectorRef = useRef(selector);
  selectorRef.current = selector;
  const equalRef = useRef(isEqual);
  equalRef.current = isEqual;

  const [selected, setSelected] = useState<T>(() => {
    ensureAndroidPlatformAttr();
    const initial = parseSnapshot(getBridge()?.getVpnStateJson?.());
    if (initial) currentSnap = initial;
    return select(currentSnap);
  });

  useEffect(() => {
    if (typeof window === 'undefined' || !isAndroidApp()) return;
    ensureAndroidPlatformAttr();

    const applySnapshot = (nextSnap: AndroidVpnSnapshot) => {
      const nextVal = selectorRef.current
        ? selectorRef.current(nextSnap)
        : (nextSnap as unknown as T);
      setSelected((prev) => (equalRef.current(prev, nextVal) ? prev : nextVal));
    };

    const initial = parseSnapshot(getBridge()?.getVpnStateJson?.());
    if (initial) {
      currentSnap = initial;
      applySnapshot(initial);
    }

    if (vpnListeners.size === 0) {
      window.__glashOnAndroidVpn = handleAndroidVpnPush;
    }
    vpnListeners.add(applySnapshot);

    return () => {
      vpnListeners.delete(applySnapshot);
      if (vpnListeners.size === 0 && window.__glashOnAndroidVpn === handleAndroidVpnPush) {
        delete window.__glashOnAndroidVpn;
      }
    };
  }, []);

  return selected;
}
