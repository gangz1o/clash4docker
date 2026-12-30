import { ChevronDown, Copy, ExternalLink, Network, ShieldCheck } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@/components/ui/Collapsible';
import { Field, Input, LinesTextarea } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { copyToClipboard } from '@/lib/theme';
import type { HomeGatewayConfig, HomeTailscaleConfig, TailscaleStatus } from '@/types/home';

interface HomeTailscaleCardProps {
  config: HomeGatewayConfig;
  status: TailscaleStatus;
  commands: Record<string, string>;
  detectedSubnets: string[];
  readOnly: boolean;
  saving: boolean;
  onSaveTailscale: (next: HomeTailscaleConfig) => Promise<void>;
}

export function HomeTailscaleCard({
  config,
  status,
  commands,
  detectedSubnets,
  readOnly,
  saving,
  onSaveTailscale,
}: HomeTailscaleCardProps) {
  const { push } = useToast();
  const normalizedTs = useMemo<HomeTailscaleConfig>(
    () => ({
      ...config?.tailscale,
      coexistGuard: config?.tailscale?.coexistGuard ?? false,
      directRules: config?.tailscale?.directRules ?? true,
      advertiseRoutes: config?.tailscale?.advertiseRoutes ?? [],
    }),
    [config?.tailscale],
  );
  const safeSubnets = detectedSubnets ?? [];
  const safeCommands = commands ?? {};
  const [draft, setDraft] = useState<HomeTailscaleConfig>(normalizedTs);
  const [advOpen, setAdvOpen] = useState(false);
  const [cmdOpen, setCmdOpen] = useState(false);

  const baselineJson = useMemo(() => JSON.stringify(normalizedTs), [normalizedTs]);
  useEffect(() => { setDraft(normalizedTs); }, [baselineJson, normalizedTs]);
  const dirty = useMemo(() => JSON.stringify(draft) !== baselineJson, [draft, baselineJson]);

  const handleCopy = async (text: string, label: string) => {
    const ok = await copyToClipboard(text);
    push(ok ? 'ok' : 'err', ok ? `已复制${label}` : '复制失败');
  };

  const stateBadge = status.available
    ? status.online
      ? <Badge tone="ok" dot>已接入 · {status.tailscaleIpv4 || status.dnsName || 'Online'}</Badge>
      : <Badge tone="warn" dot>{status.backendState || '待认证'}</Badge>
    : <Badge tone="mute">未检测到 Tailscale</Badge>;

  return (
    <Card className="space-y-4">
      <CardHeader title="B1 · Tailscale / Headscale 零公网组网" actions={stateBadge} />

      {status.available ? (
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
          <div className="rounded-card bg-well px-3.5 py-2.5 space-y-0.5 min-w-0">
            <div className="text-2xs text-quiet">本机 Tailnet IP</div>
            <div className="text-xs font-medium mono text-ink truncate">
              {status.tailscaleIpv4 || status.tailscaleIpv6 || '-'}
            </div>
            {status.dnsName ? <div className="text-2xs mono text-quiet truncate">{status.dnsName}</div> : null}
          </div>
          <div className="rounded-card bg-well px-3.5 py-2.5 space-y-0.5 min-w-0">
            <div className="text-2xs text-quiet">网络状态 / 节点</div>
            <div className="text-xs font-medium text-ink truncate">
              {status.detectionSource === 'localapi'
                ? `${status.onlinePeerCount}/${status.peerCount} 节点在线`
                : '网卡模式（仅 IP 探测）'}
            </div>
            <div className="text-2xs text-quiet truncate">
              {status.tailnetName || (status.isExitNode ? '已作为出口节点' : '标准节点')}
            </div>
          </div>
          <div className="rounded-card bg-well px-3.5 py-2.5 space-y-0.5 min-w-0">
            <div className="text-2xs text-quiet">已广播内网路由</div>
            <div className="text-xs font-medium mono text-ink truncate">
              {status.advertisedRoutes && status.advertisedRoutes.length > 0
                ? status.advertisedRoutes.join(', ')
                : '未广播子网'}
            </div>
            <div className="text-2xs text-quiet">
              {status.isExitNode ? '支持作为 Exit Node' : '仅访问本机或已广播网段'}
            </div>
          </div>
        </div>
      ) : (
        <div className="text-xs text-ink-2 rounded-card bg-well px-3.5 py-3 leading-relaxed">
          宿主机未检测到 <span className="mono">tailscaled.sock</span> 或 <span className="mono">tailscale0</span> 网卡。
          Docker 用户可直接使用仓库自带的 <span className="mono">docker-compose.home.yml</span> 挂载 Tailscale Sidecar，零体积膨胀接入免费打洞与 DERP 中继。
        </div>
      )}

      {status.authUrl ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-card bg-st-warn-bg text-st-warn-tx px-3.5 py-2.5 text-xs">
          <span>Tailscale 等待浏览器完成设备授权登录</span>
          <a href={status.authUrl} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 font-medium underline">
            前往授权 <ExternalLink className="w-3.5 h-3.5" />
          </a>
        </div>
      ) : null}

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
        <Switch
          disabled={readOnly}
          checked={draft.coexistGuard}
          onChange={(coexistGuard) => setDraft((d) => ({ ...d, coexistGuard }))}
          label="开启 Mihomo 共存防冲突"
          className="rounded-card bg-well px-3.5 py-2.5"
        />
        <Switch
          disabled={readOnly || !draft.coexistGuard}
          checked={draft.directRules}
          onChange={(directRules) => setDraft((d) => ({ ...d, directRules }))}
          label="自动前置 Tailnet 直连规则"
          className="rounded-card bg-well px-3.5 py-2.5"
        />
      </div>

      <div className="text-xs text-quiet flex items-start gap-2 px-1">
        <ShieldCheck className="w-4 h-4 text-brand-ink shrink-0 mt-0.5" />
        <span>
          开启防冲突后，编译期会自动向 Fake-IP 过滤补齐 <span className="mono">+.tailscale.com / +.ts.net</span>，并在 TUN 模式自动排除{' '}
          <span className="mono">100.64.0.0/10</span> 与 <span className="mono">tailscale0</span>，彻底杜绝透明代理导致的 Tailscale 断连或环路。
        </span>
      </div>

      <Collapsible open={advOpen} onOpenChange={setAdvOpen}>
        <CollapsibleTrigger className="w-full flex items-center justify-between gap-2 rounded-card bg-well px-3.5 py-2 text-xs font-medium text-ink-2 hover:text-ink transition-colors cursor-pointer">
          <span>高级项（Headscale 地址 / Socket 路径 / 广播子网）</span>
          <ChevronDown className={`w-3.5 h-3.5 transition-transform ${advOpen ? 'rotate-180' : ''}`} />
        </CollapsibleTrigger>
        <CollapsiblePanel>
          <div className="space-y-3 pt-2.5">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field label="自建 Headscale 控制面（可选）" hint="填写后自动加入 Fake-IP 过滤与直连规则">
                <Input
                  disabled={readOnly}
                  value={draft.controlUrl ?? ''}
                  onChange={(e) => setDraft((d) => ({ ...d, controlUrl: e.target.value }))}
                  placeholder="https://headscale.example.com"
                />
              </Field>
              <Field label="tailscaled.sock 路径（可选）" hint="留空自动探测常见路径或 GLASH_TAILSCALE_SOCK">
                <Input
                  disabled={readOnly}
                  value={draft.socketPath ?? ''}
                  onChange={(e) => setDraft((d) => ({ ...d, socketPath: e.target.value }))}
                  placeholder="/var/run/tailscale/tailscaled.sock"
                />
              </Field>
            </div>
            <Field
              label="计划广播的局域网网段"
              hint={safeSubnets.length > 0 ? `自动探测到：${safeSubnets.join(', ')}` : '每行一条 CIDR，如 192.168.1.0/24'}
            >
              <LinesTextarea
                disabled={readOnly}
                rows={2}
                values={draft.advertiseRoutes}
                onChangeValues={(advertiseRoutes) => setDraft((d) => ({ ...d, advertiseRoutes }))}
                placeholder={safeSubnets.join('\n') || '192.168.1.0/24'}
              />
            </Field>
          </div>
        </CollapsiblePanel>
      </Collapsible>

      <Collapsible open={cmdOpen} onOpenChange={setCmdOpen}>
        <CollapsibleTrigger className="w-full flex items-center justify-between gap-2 rounded-card bg-well px-3.5 py-2 text-xs font-medium text-ink-2 hover:text-ink transition-colors cursor-pointer">
          <span>一键部署命令（子网路由 / 出口节点）</span>
          <ChevronDown className={`w-3.5 h-3.5 transition-transform ${cmdOpen ? 'rotate-180' : ''}`} />
        </CollapsibleTrigger>
        <CollapsiblePanel>
          <div className="space-y-2.5 pt-2.5">
            {[
              { key: 'subnetRouter', title: '仅广播家庭局域网（推荐）' },
              { key: 'exitNode', title: '同时作为家庭宽带 Exit Node' },
            ].map((item) => {
              const cmd = safeCommands[item.key];
              if (!cmd) return null;
              return (
                <div key={item.key} className="rounded-card bg-well p-3 space-y-1.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-medium text-ink inline-flex items-center gap-1.5">
                      <Network className="w-3.5 h-3.5 text-quiet" />{item.title}
                    </span>
                    <Button size="xs" variant="secondary" onClick={() => void handleCopy(cmd, item.title)}>
                      <Copy className="w-3 h-3" />复制
                    </Button>
                  </div>
                  <pre className="text-2xs mono text-ink-2 whitespace-pre-wrap break-all m-0">{cmd}</pre>
                </div>
              );
            })}
          </div>
        </CollapsiblePanel>
      </Collapsible>

      {!readOnly && dirty ? (
        <div className="flex items-center justify-end gap-2 pt-1">
          <Button size="sm" variant="ghost" disabled={saving} onClick={() => setDraft(normalizedTs)}>重置</Button>
          <Button size="sm" variant="primary" disabled={saving} onClick={() => void onSaveTailscale(draft)}>
            {saving ? '应用中...' : '保存并应用 Tailscale 设置'}
          </Button>
        </div>
      ) : null}
    </Card>
  );
}
