import { AlertTriangle, Copy, RefreshCw } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { Field, Input, PasswordInput } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { HomeRelayMappings } from '@/features/settings/HomeRelayMappings';
import { copyToClipboard } from '@/lib/theme';
import type { HomeGatewayConfig, HomeRelayConfig, RelayClientStatus } from '@/types/home';

interface HomeRelayCardProps {
  config: HomeGatewayConfig;
  status: RelayClientStatus;
  commands: Record<string, string>;
  readOnly: boolean;
  saving: boolean;
  onSaveRelay: (next: HomeRelayConfig) => Promise<void>;
  onRotateToken: () => Promise<void>;
}

function formatBytes(n: number): string {
  if (!n || n < 1024) return `${n || 0} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(2)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

export function HomeRelayCard({
  config,
  status,
  commands,
  readOnly,
  saving,
  onSaveRelay,
  onRotateToken,
}: HomeRelayCardProps) {
  const { push } = useToast();
  const normalizedRelay = useMemo<HomeRelayConfig>(
    () => ({ ...config?.relay, enabled: config?.relay?.enabled ?? false, mappings: config?.relay?.mappings ?? [] }),
    [config?.relay],
  );
  const [draft, setDraft] = useState<HomeRelayConfig>(normalizedRelay);
  const [confirmRotate, setConfirmRotate] = useState(false);

  const baselineJson = useMemo(() => JSON.stringify(normalizedRelay), [normalizedRelay]);
  useEffect(() => { setDraft(normalizedRelay); }, [baselineJson, normalizedRelay]);
  const dirty = useMemo(() => JSON.stringify(draft) !== baselineJson, [draft, baselineJson]);

  const handleCopy = async (text: string, label: string) => {
    const ok = await copyToClipboard(text);
    push(ok ? 'ok' : 'err', ok ? `已复制${label}` : '复制失败');
  };

  const badge =
    status.state === 'connected' ? (
      <Badge tone="ok" dot>已连接 · {status.latencyMs}ms</Badge>
    ) : status.state === 'connecting' ? (
      <Badge tone="info" dot>连接中...</Badge>
    ) : status.state === 'error' ? (
      <Badge tone="err" dot>连接异常</Badge>
    ) : (
      <Badge tone="mute">未启用</Badge>
    );

  return (
    <Card className="space-y-4">
      <CardHeader title="B2 · 轻量反向中继穿透（不抢 iOS VPN 槽位）" actions={badge} />

      <div className="text-xs text-quiet leading-relaxed">
        无公网 IP 时，由家里 <span className="mono">glashd</span> 主动通过 TLS 1.3 反向连向你的轻量公网 VPS（支持 TCP 与 Hysteria2/SS UDP 透传）。
        外网手机上的 <b>Surge / Shadowrocket / Clash</b> 直接填中继地址即可无感回家，无需安装第二个 VPN App。
      </div>

      {status.state === 'connected' ? (
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
          <div className="rounded-card bg-well px-3 py-2">
            <div className="text-2xs text-quiet">隧道 RTT</div>
            <div className="text-xs font-semibold mono text-ink">{status.latencyMs} ms</div>
          </div>
          <div className="rounded-card bg-well px-3 py-2">
            <div className="text-2xs text-quiet">活跃流 (TCP / UDP)</div>
            <div className="text-xs font-semibold mono text-ink">
              {status.activeTcpStreams} / {status.activeUdpSessions}
            </div>
          </div>
          <div className="rounded-card bg-well px-3 py-2">
            <div className="text-2xs text-quiet">累计上行</div>
            <div className="text-xs font-semibold mono text-ink">{formatBytes(status.bytesTx)}</div>
          </div>
          <div className="rounded-card bg-well px-3 py-2">
            <div className="text-2xs text-quiet">累计下行</div>
            <div className="text-xs font-semibold mono text-ink">{formatBytes(status.bytesRx)}</div>
          </div>
        </div>
      ) : null}

      {status.lastError ? (
        <div className="flex items-start gap-2 rounded-card bg-st-err-bg text-st-err-tx px-3.5 py-2.5 text-xs">
          <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5" />
          <span className="mono break-all">{status.lastError}</span>
        </div>
      ) : null}

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
        <Switch
          disabled={readOnly}
          checked={draft.enabled}
          onChange={(enabled) => setDraft((d) => ({ ...d, enabled }))}
          label="启用反向中继穿透"
          className="rounded-card bg-well px-3.5 py-2.5"
        />
        <Switch
          disabled={readOnly || Boolean(draft.certFingerprint?.trim())}
          checked={Boolean(draft.insecureSkipVerify)}
          onChange={(insecureSkipVerify) => setDraft((d) => ({ ...d, insecureSkipVerify }))}
          label="跳过证书校验（推荐改用下方指纹钉扎）"
          className="rounded-card bg-well px-3.5 py-2.5"
        />
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <Field label="VPS 中继控制地址" hint="需包含端口，例如 vps.example.com:9443">
          <Input
            disabled={readOnly}
            value={draft.serverAddr ?? ''}
            onChange={(e) => setDraft((d) => ({ ...d, serverAddr: e.target.value }))}
            placeholder="vps.example.com:9443"
          />
        </Field>
        <Field label="导出节点域名/IP（可选）" hint="留空则默认使用中继控制地址的主机名">
          <Input
            disabled={readOnly}
            value={draft.publicHost ?? ''}
            onChange={(e) => setDraft((d) => ({ ...d, publicHost: e.target.value }))}
            placeholder="home-relay.example.com"
          />
        </Field>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <Field label="共享认证令牌（HMAC）" hint="两端一致，认证时不以明文传输">
          <div className="flex items-center gap-1.5 min-w-0">
            <div className="flex-1 min-w-0">
              <PasswordInput
                disabled={readOnly}
                value={draft.token ?? ''}
                onChange={(e) => setDraft((d) => ({ ...d, token: e.target.value }))}
                placeholder="留空保存时自动生成"
              />
            </div>
            <Button size="icon-sm" variant="secondary" aria-label="复制中继令牌" onClick={() => void handleCopy(draft.token ?? '', '中继令牌')}>
              <Copy className="w-3.5 h-3.5" />
            </Button>
            {!readOnly ? (
              <Button size="icon-sm" variant="secondary" aria-label="轮换中继令牌" onClick={() => setConfirmRotate(true)}>
                <RefreshCw className="w-3.5 h-3.5" />
              </Button>
            ) : null}
          </div>
        </Field>
        <Field label="服务端证书 SHA-256 指纹钉扎（推荐）" hint="VPS 启动 glash-relay 时会直接打印该指纹">
          <Input
            disabled={readOnly}
            value={draft.certFingerprint ?? ''}
            onChange={(e) => setDraft((d) => ({ ...d, certFingerprint: e.target.value }))}
            placeholder="AA:BB:CC:...（留空则走系统 CA）"
            className="mono text-xs"
          />
        </Field>
      </div>

      <HomeRelayMappings
        endpoints={config?.endpoints ?? []}
        mappings={draft.mappings ?? []}
        commands={commands ?? {}}
        readOnly={readOnly}
        onChangeMappings={(mappings) => setDraft((d) => ({ ...d, mappings }))}
        onCopy={(text, label) => void handleCopy(text, label)}
      />

      {!readOnly && dirty ? (
        <div className="flex items-center justify-end gap-2 pt-1">
          <Button size="sm" variant="ghost" disabled={saving} onClick={() => setDraft(normalizedRelay)}>
            重置
          </Button>
          <Button size="sm" variant="primary" disabled={saving} onClick={() => void onSaveRelay(draft)}>
            {saving ? '保存中...' : '保存并应用中继设置'}
          </Button>
        </div>
      ) : null}

      <ConfirmDialog
        open={confirmRotate}
        title="轮换中继认证令牌？"
        description="将立即生成新令牌，需同步更新 VPS 端 glash-relay 的 --token 参数。"
        confirmText="立即轮换"
        tone="danger"
        onCancel={() => setConfirmRotate(false)}
        onConfirm={() => { setConfirmRotate(false); void onRotateToken(); }}
      />
    </Card>
  );
}
