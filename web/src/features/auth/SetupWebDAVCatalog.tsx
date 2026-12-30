import { Cloud, Lock } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Checkbox, Field, PasswordInput, Select } from '@/components/ui/Field';
import { formatBytes, formatRelativeTime } from '@/lib/format';
import type { WebDAVRemoteCatalog } from '@/types/webdav';

function formatCatalogTime(raw?: string, fallback = '--'): string {
  if (!raw || raw.startsWith('0001-01-01')) return fallback;
  const d = new Date(raw);
  if (Number.isNaN(d.getTime()) || d.getUTCFullYear() < 1971) return fallback;
  return formatRelativeTime(raw);
}

interface SetupWebDAVCatalogProps {
  catalog: WebDAVRemoteCatalog;
  target: string;
  mode: 'scoped' | 'full';
  encryptionPass: string;
  saveConfig: boolean;
  busy: boolean;
  onSelectTarget: (target: string) => void;
  onModeChange: (mode: 'scoped' | 'full') => void;
  onEncryptionPassChange: (pass: string) => void;
  onSaveConfigChange: (save: boolean) => void;
}

export function SetupWebDAVCatalog({
  catalog,
  target,
  mode,
  encryptionPass,
  saveConfig,
  busy,
  onSelectTarget,
  onModeChange,
  onEncryptionPassChange,
  onSaveConfigChange,
}: SetupWebDAVCatalogProps) {
  const backups = catalog.backups ?? [];
  const needsPass =
    (target === 'sync' && Boolean(catalog.syncManifest?.encrypted)) ||
    Boolean(backups.find((b) => b.path === target)?.encrypted);

  return (
    <div className="space-y-3 pt-1">
      <div className="text-xs font-medium text-ink">选择要恢复的云端文件</div>
      <div className="space-y-1.5 max-h-44 overflow-y-auto overscroll-contain pr-0.5">
        {catalog.syncManifest ? (
          <button
            type="button"
            disabled={busy}
            onClick={() => onSelectTarget('sync')}
            className={`w-full text-left rounded-card px-3 py-2.5 transition-colors cursor-pointer ${
              target === 'sync' ? 'bg-well-hover ring-1 ring-brand' : 'bg-well hover:bg-well-hover'
            }`}
          >
            <div className="flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 text-xs font-medium text-ink">
                <Cloud className="w-3.5 h-3.5 text-brand-ink" />
                云端最新同步档（v{catalog.syncManifest.revision}）
              </span>
              <div className="flex items-center gap-1">
                <Badge size="xs" tone="brand">
                  {catalog.syncManifest.sourceDevice}
                </Badge>
                {catalog.syncManifest.encrypted ? (
                  <Badge size="xs" tone="ok">
                    <Lock className="w-2.5 h-2.5" />
                    加密
                  </Badge>
                ) : null}
              </div>
            </div>
            <div className="text-2xs text-quiet mt-0.5">
              {catalog.syncManifest.summary?.profileCount ?? 0} 配置源 · {catalog.syncManifest.summary?.ruleCount ?? 0} 规则 · 更新于{' '}
              {formatCatalogTime(catalog.syncManifest.updatedAt)}
            </div>
          </button>
        ) : null}

        {backups.map((b) => (
          <button
            key={b.path}
            type="button"
            disabled={busy}
            onClick={() => onSelectTarget(b.path)}
            className={`w-full text-left rounded-card px-3 py-2 transition-colors cursor-pointer ${
              target === b.path ? 'bg-well-hover ring-1 ring-brand' : 'bg-well hover:bg-well-hover'
            }`}
          >
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-ink mono truncate">{b.name}</span>
              {b.encrypted ? (
                <Badge size="xs" tone="ok">
                  <Lock className="w-2.5 h-2.5" />
                  加密
                </Badge>
              ) : null}
            </div>
            <div className="text-2xs text-quiet mt-0.5">
              {formatBytes(b.size)} · {formatCatalogTime(b.lastModified)}
            </div>
          </button>
        ))}
      </div>

      {needsPass ? (
        <Field label="端到端加密口令 *">
          <PasswordInput
            disabled={busy}
            value={encryptionPass}
            onChange={(e) => onEncryptionPassChange(e.target.value)}
            placeholder="输入备份时设置的加密口令"
          />
        </Field>
      ) : null}

      <Field label="恢复模式">
        <Select disabled={busy} value={mode} onChange={(e) => onModeChange(e.target.value as 'scoped' | 'full')}>
          <option value="scoped">跨平台推荐（恢复订阅/规则/策略，保留本机默认端口）</option>
          <option value="full">整机完整恢复（完整覆盖所有设置、端口、TUN 与回家网关）</option>
        </Select>
      </Field>

      <Checkbox
        checked={saveConfig}
        onCheckedChange={onSaveConfigChange}
        disabled={busy}
        label="恢复后自动保存为本机 WebDAV 云端同步配置"
      />
    </div>
  );
}
