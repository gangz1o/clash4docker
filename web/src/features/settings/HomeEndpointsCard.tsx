import { KeyRound, Pencil, Plus, QrCode, Trash2 } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { EmptyState } from '@/components/ui/EmptyState';
import { Switch } from '@/components/ui/Switch';
import type { HomeEndpoint } from '@/types/home';

const ROUTE_LABELS: Record<string, string> = {
  lan_only: '仅访问内网',
  home_direct: '家宽直出',
  full_rules: '复用全屋规则',
  custom_group: '指定策略组',
};

interface HomeEndpointsCardProps {
  endpoints: HomeEndpoint[];
  relayPortByEp: Map<string, number>;
  readOnly: boolean;
  saving: boolean;
  onCreate: () => void;
  onEdit: (ep: HomeEndpoint) => void;
  onExport: (ep: HomeEndpoint) => void;
  onToggle: (ep: HomeEndpoint, enabled: boolean) => void;
  onRotate: (ep: HomeEndpoint) => void;
  onDelete: (ep: HomeEndpoint) => void;
}

export function HomeEndpointsCard({
  endpoints,
  relayPortByEp,
  readOnly,
  saving,
  onCreate,
  onEdit,
  onExport,
  onToggle,
  onRotate,
  onDelete,
}: HomeEndpointsCardProps) {
  const safeEndpoints = endpoints ?? [];
  return (
    <Card className="space-y-3">
      <CardHeader
        title="A · 回家入站服务（Mihomo Listeners）"
        actions={
          !readOnly ? (
            <Button size="xs" variant="primary" onClick={onCreate}>
              <Plus className="w-3.5 h-3.5" />新增入口
            </Button>
          ) : null
        }
      />

      {safeEndpoints.length === 0 ? (
        <EmptyState
          title="暂无回家入口"
          description="支持 Snell（Surge 首选）、Shadowsocks、VLESS-Reality 与 Hysteria2，默认仅开放内网 CIDR，安全零门槛。"
          action={
            !readOnly ? (
              <Button size="sm" variant="primary" onClick={onCreate}>
                <Plus className="w-3.5 h-3.5" />创建首个回家入口
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className="space-y-2.5">
          {safeEndpoints.map((ep) => {
            const relayPort = relayPortByEp.get(ep.id);
            return (
              <div key={ep.id} className="rounded-card bg-well px-3.5 py-3 space-y-2">
                <div className="flex items-center justify-between gap-2 flex-nowrap">
                  <div className="flex items-center gap-2 min-w-0 flex-1">
                    {!readOnly ? (
                      <Switch
                        checked={ep.enabled}
                        disabled={saving}
                        onChange={(v) => onToggle(ep, v)}
                        aria-label={`启停 ${ep.name}`}
                      />
                    ) : null}
                    <span className="text-sm font-semibold text-ink truncate">{ep.name}</span>
                    <Badge size="xs" tone="info" className="whitespace-nowrap shrink-0">{ep.protocol.toUpperCase()}</Badge>
                  </div>
                  <div className="flex items-center gap-1 shrink-0 flex-nowrap">
                    {!readOnly ? (
                      <>
                        <Button size="icon-sm" variant="ghost" tooltip="轮换密钥与证书" aria-label="轮换密钥" onClick={() => onRotate(ep)}>
                          <KeyRound className="w-3.5 h-3.5" />
                        </Button>
                        <Button size="icon-sm" variant="ghost" tooltip="编辑入口" aria-label="编辑入口" onClick={() => onEdit(ep)}>
                          <Pencil className="w-3.5 h-3.5" />
                        </Button>
                        <Button size="icon-sm" variant="danger" tooltip="删除入口" aria-label="删除入口" onClick={() => onDelete(ep)}>
                          <Trash2 className="w-3.5 h-3.5" />
                        </Button>
                      </>
                    ) : null}
                  </div>
                </div>
                <div className="flex items-center justify-between gap-2 flex-nowrap">
                  <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar min-w-0 flex-1">
                    <Badge size="xs" tone="mute" className="whitespace-nowrap shrink-0"><span className="mono">{ep.listen || '0.0.0.0'}:{ep.port}</span></Badge>
                    <Badge size="xs" tone={ep.routeMode === 'lan_only' ? 'ok' : 'warn'} className="whitespace-nowrap shrink-0">
                      {ROUTE_LABELS[ep.routeMode] ?? ep.routeMode}
                      {ep.routeMode === 'custom_group' && ep.targetGroup ? ` · ${ep.targetGroup}` : ''}
                    </Badge>
                    {relayPort ? <Badge size="xs" tone="brand" className="whitespace-nowrap shrink-0">中继 :{relayPort}</Badge> : null}
                  </div>
                  <Button size="xs" variant="secondary" onClick={() => onExport(ep)} className="shrink-0">
                    <QrCode className="w-3.5 h-3.5" />扫码 / 导出
                  </Button>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </Card>
  );
}
