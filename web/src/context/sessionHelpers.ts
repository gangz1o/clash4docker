import type { AuthStatus, Overview } from '@/types/glash';

export const UNAUTHORIZED_FALLBACK_AUTH: AuthStatus = {
  authEnabled: true,
  authenticated: false,
  initialized: true,
  mode: 'managed',
  readOnly: false,
  version: '',
};

export function resolveValidBackendId(currentId: string, ov: Overview): string {
  if (currentId !== 'local' && !ov.remoteBackends.some((b) => b.id === currentId)) {
    return 'local';
  }
  return currentId;
}

export function configFetchKey(backendId: string, running: boolean): string {
  return `${backendId}:${running ? '1' : '0'}`;
}
