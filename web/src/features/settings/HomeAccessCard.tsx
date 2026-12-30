import { AlertTriangle, Globe, Home, RefreshCw, Save } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Field, Input } from '@/components/ui/Field';
import type { HomeGatewayStatus } from '@/types/home';

interface HomeAccessCardProps {
  status: HomeGatewayStatus;
  enabledCount: number;
  publicHost: string;
  publicIpv6: string;
  hostsDirty: boolean;
  readOnly: boolean;
  probing: boolean;
  saving: boolean;
  onChangePublicHost: (v: string) => void;
  onChangePublicIpv6: (v: string) => void;
  onProbe: () => void;
  onSaveHosts: () => void;
}

export function HomeAccessCard({
  status,
  enabledCount,
  publicHost,
  publicIpv6,
  hostsDirty,
  readOnly,
  probing,
  saving,
  onChangePublicHost,
  onChangePublicIpv6,
  onProbe,
  onSaveHosts,
}: HomeAccessCardProps) {
  return (
    <Card className="space-y-4">
      <CardHeader
        title="回家网关"
        description="类 Surge Ponte · 跨平台全生态"
        actions={
          <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap shrink-0">
            <Badge tone={enabledCount > 0 ? 'ok' : 'mute'} dot className="whitespace-nowrap shrink-0">
              <Home className="w-3 h-3" />{enabledCount} 入口
            </Badge>
            <Button size="xs" variant="secondary" disabled={probing} onClick={onProbe} className="shrink-0">
              <RefreshCw className={`w-3.5 h-3.5 ${probing ? 'animate-spin' : ''}`} />探测公网
            </Button>
          </div>
        }
      />

      {status.networkMode === 'bridge' ? (
        <div className="flex items-start gap-2 rounded-card bg-st-warn-bg text-st-warn-tx px-3.5 py-2.5 text-xs">
          <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5" />
          <span>
            当前为 Docker Bridge 网络：如通过公网 IP/DDNS 直连回家入站，请在 docker-compose 中映射对应端口；若仅走下方「B2 中继穿透」则无需额外映射宿主机端口。
          </span>
        </div>
      ) : null}

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <Field
          label="公网 IPv4 / DDNS 域名"
          hint={status.detectedPublicIpv4 ? `探测到直连 IPv4：${status.detectedPublicIpv4}` : '用于生成直连回家二维码与配置'}
          actions={
            status.detectedPublicIpv4 && !readOnly ? (
              <Button size="xs" variant="ghost" onClick={() => onChangePublicHost(status.detectedPublicIpv4 ?? '')}>
                <Globe className="w-3 h-3" />填入探测值
              </Button>
            ) : null
          }
        >
          <Input disabled={readOnly} value={publicHost} onChange={(e) => onChangePublicHost(e.target.value)} placeholder="home.example.com" />
        </Field>
        <Field
          label="公网 IPv6 / IPv6 DDNS（可选）"
          hint={status.detectedPublicIpv6 ? `探测到直连 IPv6：${status.detectedPublicIpv6}` : '国内家宽免费公网 IPv6 零中继直连'}
          actions={
            status.detectedPublicIpv6 && !readOnly ? (
              <Button size="xs" variant="ghost" onClick={() => onChangePublicIpv6(status.detectedPublicIpv6 ?? '')}>
                <Globe className="w-3 h-3" />填入探测值
              </Button>
            ) : null
          }
        >
          <Input disabled={readOnly} value={publicIpv6} onChange={(e) => onChangePublicIpv6(e.target.value)} placeholder="v6.home.example.com" />
        </Field>
      </div>

      {!readOnly && hostsDirty ? (
        <div className="flex justify-end">
          <Button size="xs" variant="primary" disabled={saving} onClick={onSaveHosts}>
            <Save className="w-3.5 h-3.5" />保存访问地址
          </Button>
        </div>
      ) : null}
    </Card>
  );
}
