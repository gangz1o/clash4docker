import { ShieldAlert, ShieldCheck } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { PERMISSION_META, isHighRiskPermission } from '@/features/plugins/pluginMeta';
import type { PendingPermissionApproval } from '@/features/plugins/usePluginsData';

interface PluginPermissionDialogProps {
  pending: PendingPermissionApproval | null;
  onCancel: () => void;
  onConfirm: () => void;
}

export function PluginPermissionDialog({
  pending,
  onCancel,
  onConfirm,
}: PluginPermissionDialogProps) {
  const perms = pending?.permissions ?? [];
  const hasHighRisk = perms.some(isHighRiskPermission);

  return (
    <InspectorDrawer
      open={pending !== null}
      title={
        pending?.mode === 'upgrade'
          ? `升级权限确认：${pending.pluginName}`
          : `安装权限确认：${pending?.pluginName ?? ''}`
      }
      subtitle={
        pending?.mode === 'upgrade'
          ? `v${pending.version} 新增权限`
          : `v${pending?.version ?? ''} 请求以下权限`
      }
      onClose={onCancel}
      footer={
        <>
          <Button variant="secondary" size="sm" onClick={onCancel}>
            取消
          </Button>
          <Button variant={hasHighRisk ? 'danger' : 'primary'} size="sm" onClick={onConfirm}>
            {pending?.mode === 'upgrade' ? '授权并升级' : '授权并安装'}
          </Button>
        </>
      }
    >
      <div
        className={`rounded-card px-3.5 py-3 flex items-start gap-2.5 text-xs ${
          hasHighRisk
            ? 'bg-st-warn-bg text-st-warn-tx'
            : 'bg-st-info-bg text-st-info-tx'
        }`}
      >
        {hasHighRisk ? (
          <ShieldAlert className="w-4 h-4 shrink-0 mt-0.5" />
        ) : (
          <ShieldCheck className="w-4 h-4 shrink-0 mt-0.5" />
        )}
        <div className="space-y-1">
          <div className="font-medium">
            {hasHighRisk ? '含高敏感权限，请确认来源可信' : '运行于 Goja 隔离沙箱'}
          </div>
          <p className="m-0 opacity-90">
            onCompile 钩子断网执行，无法读取或篡改受保护密钥与端口。
          </p>
        </div>
      </div>

      <div className="space-y-2">
        {perms.map((perm) => {
          const meta = PERMISSION_META[perm];
          const high = Boolean(meta?.highRisk);
          return (
            <div
              key={perm}
              className="rounded-card bg-well px-3.5 py-2.5 flex items-start justify-between gap-3"
            >
              <div className="space-y-0.5 min-w-0 flex-1">
                <div className="flex items-center gap-1.5 min-w-0">
                  <span className="text-xs font-semibold text-ink truncate">{meta?.label ?? perm}</span>
                  <span className="text-2xs mono text-quiet whitespace-nowrap shrink-0">{perm}</span>
                </div>
                <p className="text-xs text-quiet m-0">
                  {meta?.description ?? '插件运行时权限'}
                </p>
              </div>
              <Badge tone={high ? 'warn' : 'info'} size="xs" className="shrink-0">
                {high ? '高敏感' : '常规'}
              </Badge>
            </div>
          );
        })}
      </div>
    </InspectorDrawer>
  );
}
