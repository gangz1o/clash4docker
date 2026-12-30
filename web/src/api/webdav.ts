import { apiRequest, apiUrl } from '@/api/http';
import type { Overview } from '@/types/glash';
import type {
  SetupWebDAVRequest,
  WebDAVConfig,
  WebDAVRemoteBackupItem,
  WebDAVRemoteCatalog,
  WebDAVStatusReport,
  WebDAVSyncResult,
} from '@/types/webdav';

const u = (path: string) => apiUrl(path);

export const webdavApi = {
  getStatus: (probe = false, signal?: AbortSignal) =>
    apiRequest<WebDAVStatusReport>(u(`api/glash/webdav${probe ? '?probe=1' : ''}`), { signal }),

  saveConfig: (config: WebDAVConfig) =>
    apiRequest<WebDAVStatusReport>(u('api/glash/webdav'), {
      method: 'PUT',
      body: JSON.stringify(config),
    }),

  testConnection: (config: WebDAVConfig) =>
    apiRequest<{ ok: boolean }>(u('api/glash/webdav/test'), {
      method: 'POST',
      body: JSON.stringify(config),
    }),

  sync: (action: 'auto' | 'push' | 'pull' | 'force_push' | 'force_pull') =>
    apiRequest<WebDAVSyncResult>(u('api/glash/webdav/sync'), {
      method: 'POST',
      body: JSON.stringify({ action }),
    }),

  listBackups: () =>
    apiRequest<WebDAVRemoteCatalog>(u('api/glash/webdav/backups')),

  createBackup: () =>
    apiRequest<WebDAVRemoteBackupItem>(u('api/glash/webdav/backups'), {
      method: 'POST',
    }),

  restoreBackup: (path: string, mode: 'scoped' | 'full', encryptionPass?: string) =>
    apiRequest<Overview>(u('api/glash/webdav/backups/restore'), {
      method: 'POST',
      body: JSON.stringify({
        path,
        mode,
        encryptionPass: encryptionPass?.trim() || undefined,
      }),
    }),

  deleteBackup: (path: string) =>
    apiRequest<{ ok: boolean }>(u('api/glash/webdav/backups'), {
      method: 'DELETE',
      body: JSON.stringify({ path }),
    }),

  setupList: (req: SetupWebDAVRequest) =>
    apiRequest<WebDAVRemoteCatalog>(u('api/glash/setup/webdav/list'), {
      method: 'POST',
      body: JSON.stringify(req),
    }),

  setupRestore: (req: SetupWebDAVRequest) =>
    apiRequest<Overview>(u('api/glash/setup/webdav/restore'), {
      method: 'POST',
      body: JSON.stringify(req),
    }),
};
