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
          ? `确认新版本权限：${pending.pluginName}`
          : `确认安装权限：${pending?.pluginName ?? ''}`
      }
      subtitle={
        pending?.mode === 'upgrade'
          ? `v${pending.version} 新增了以下运行时权限，请审阅后再决定是否升级`
          : `v${pending?.version ?? ''} 需要以下运行时权限才能正常工作`
      }
      onClose={onCancel}
      footer={
        <>
          <Button variant="secondary" size="sm" onClick={onCancel}>
            取消
          </Button>
          <Button variant={hasHighRisk ? 'danger' : 'primary'} size="sm" onClick={onConfirm}>
            {pending?.mode === 'upgrade' ? '同意授权并升级' : '同意授权并安装'}
          </Button>
        </>
      }
    >
      <div
        className={`rounded-card border px-3.5 py-3 flex items-start gap-2.5 text-xs ${
          hasHighRisk
            ? 'border-st-warn-bd bg-st-warn-bg text-st-warn-tx'
            : 'border-st-info-bd bg-st-info-bg text-st-info-tx'
        }`}
      >
        {hasHighRisk ? (
          <ShieldAlert className="w-4 h-4 shrink-0 mt-0.5" />
        ) : (
          <ShieldCheck className="w-4 h-4 shrink-0 mt-0.5" />
        )}
        <div className="space-y-1">
          <div className="font-medium">
            {hasHighRisk ? '包含高敏感权限，请确认信任插件来源' : '插件运行于纯 Go Goja 沙箱内'}
          </div>
          <p className="m-0 opacity-90">
            无论是否授权网络权限，配置编译钩子 (onCompile) 均严格断网执行，且无法篡改受保护的控制端密钥与端口。
          </p>
        </div>
      </div>

      <div className="space-y-2.5">
        {perms.map((perm) => {
          const meta = PERMISSION_META[perm];
          const high = Boolean(meta?.highRisk);
          return (
            <div
              key={perm}
              className="rounded-md border border-line bg-card px-3.5 py-2.5 flex items-start justify-between gap-3"
            >
              <div className="space-y-0.5 min-w-0">
                <div className="flex items-center gap-1.5 flex-wrap">
                  <span className="text-xs font-semibold text-ink">{meta?.label ?? perm}</span>
                  <span className="text-2xs mono text-quiet">{perm}</span>
                </div>
                <p className="text-xs text-quiet m-0">
                  {meta?.description ?? '插件请求的运行时能力权限'}
                </p>
              </div>
              <Badge tone={high ? 'warn' : 'info'} size="xs">
                {high ? '高敏感' : '常规'}
              </Badge>
            </div>
          );
        })}
      </div>
    </InspectorDrawer>
  );
}
