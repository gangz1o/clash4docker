declare global {
  interface Window {
    __glashOnAndroidVisibility?: (visible: boolean) => void;
  }
}

const visibilityListeners = new Set<(visible: boolean) => void>();
let androidVisible = true;

if (typeof window !== 'undefined') {
  window.__glashOnAndroidVisibility = (visible: boolean) => {
    const next = Boolean(visible);
    if (next === androidVisible) return;
    androidVisible = next;
    visibilityListeners.forEach((cb) => cb(next));
  };
}

export function subscribeAndroidVisibility(cb: (visible: boolean) => void): () => void {
  visibilityListeners.add(cb);
  return () => {
    visibilityListeners.delete(cb);
  };
}

export function isAppVisible(): boolean {
  const docVisible =
    typeof document === 'undefined' ? true : document.visibilityState !== 'hidden';
  return docVisible && androidVisible;
}

export function subscribeAppVisibility(cb: (visible: boolean) => void): () => void {
  if (typeof window === 'undefined' || typeof document === 'undefined') {
    return () => {};
  }

  let last = isAppVisible();
  const emit = (next: boolean) => {
    if (next === last) return;
    last = next;
    cb(next);
  };
  const sync = () => emit(isAppVisible());
  const onHide = () => emit(false);

  document.addEventListener('visibilitychange', sync);
  document.addEventListener('freeze', onHide);
  document.addEventListener('resume', sync);
  window.addEventListener('pagehide', onHide);
  window.addEventListener('pageshow', sync);
  const unsubAndroid = subscribeAndroidVisibility(sync);

  return () => {
    document.removeEventListener('visibilitychange', sync);
    document.removeEventListener('freeze', onHide);
    document.removeEventListener('resume', sync);
    window.removeEventListener('pagehide', onHide);
    window.removeEventListener('pageshow', sync);
    unsubAndroid();
  };
}
