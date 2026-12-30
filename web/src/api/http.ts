export class ApiError extends Error {
  readonly status: number;
  readonly payload?: unknown;

  constructor(status: number, message: string, payload?: unknown) {
    super(message);
    this.status = status;
    this.payload = payload;
  }
}

let unauthorizedHandler: (() => void) | null = null;

export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

export function apiUrl(path: string): string {
  if (/^(?:https?|wss?):\/\//i.test(path)) return path;
  const clean = path.replace(/^\/+/, '');
  return new URL(clean, document.baseURI).toString();
}

export function wsUrl(path: string): string {
  const resolved = new URL(apiUrl(path));
  resolved.protocol = resolved.protocol === 'https:' ? 'wss:' : 'ws:';
  return resolved.toString();
}

function isAuthEndpoint(path: string): boolean {
  return /\/api\/glash\/(?:auth\/(?:login|status)|setup(?:\/restore)?)(?:$|\?)/.test(path);
}

export async function apiRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const url = apiUrl(path);
  const headers = new Headers(init?.headers);
  if (init?.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const res = await fetch(url, {
    credentials: 'same-origin',
    ...init,
    headers,
  });

  if (res.status === 204) {
    return undefined as T;
  }

  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
  }

  if (!res.ok) {
    if (res.status === 401 && !isAuthEndpoint(url)) {
      unauthorizedHandler?.();
    }
    const errMsg =
      typeof parsed === 'object' && parsed !== null && 'error' in parsed
        ? String((parsed as { error: unknown }).error)
        : typeof parsed === 'object' && parsed !== null && 'message' in parsed
          ? String((parsed as { message: unknown }).message)
          : text || `HTTP ${res.status}`;
    throw new ApiError(res.status, errMsg, parsed);
  }

  return parsed as T;
}
