import { AlertTriangle, Check, Copy, Loader2, Shield, ShieldCheck } from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { Field, Input, LinesTextarea, Select } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { copyToClipboard } from '@/lib/theme';
import type { DiagnosticsReport, Settings } from '@/types/glash';

const COMPOSE_SNIPPET = `network_mode: host
cap_add:
  - NET_ADMIN
devices:
  - /dev/net/tun:/dev/net/tun`;

interface TunSettingsFormProps {
  settings: Settings;
  diagnostics?: DiagnosticsReport;
  runtimeTunEnabled?: boolean;
  runtimeStack?: string;
  readOnly: boolean;
  saving?: boolean;
  onChange: (next: Settings) => void;
  onApplyTunOnly?: (patch: Partial<Settings['tun']>, message: string) => void;
}

export function TunSettingsForm({
  settings,
  diagnostics,
  runtimeTunEnabled = false,
  runtimeStack,
  readOnly,
  saving = false,
  onChange,
  onApplyTunOnly,
}: TunSettingsFormProps) {
  const { push } = useToast();
  const [copied, setCopied] = useState(false);
  const [confirmUnready, setConfirmUnready] = useState(false);
  const tun = settings.tun;
  const tunReady = diagnostics?.tunReady ?? false;
  const net = diagnostics?.network;
  const effectiveEnabled = tun.managed && tun.enable;

  const patchTun = (patch: Partial<Settings['tun']>) =>
    onChange({ ...settings, tun: { ...tun, ...patch } });

  const executeInstantToggle = (nextEnable: boolean) => {
    const patch: Partial<Settings['tun']> = {
      managed: true,
      enable: nextEnable,
      stack: tun.stack || 'mixed',
    };
    onApplyTunOnly?.(
      patch,
      nextEnable ? 'TUN 模式已开启并持久化热重载生效' : 'TUN 模式已关闭并热重载生效',
    );
  };

  const handleInstantToggle = () => {
    const nextEnable = !runtimeTunEnabled;
    if (nextEnable && !tunReady) {
      setConfirmUnready(true);
      return;
    }
    executeInstantToggle(nextEnable);
  };

  const handleCopySnippet = async () => {
    if (await copyToClipboard(COMPOSE_SNIPPET)) {
      setCopied(true);
      push('ok', '已复制 Docker Compose 旁路由配置片段');
      window.setTimeout(() => setCopied(false), 1500);
    }
  };

  return (
    <div className="space-y-4">
      {!tunReady ? (
        <div className="surface-card p-4 border-st-warn-bd bg-st-warn-bg/50 space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-sm font-medium text-st-warn-tx">
              <AlertTriangle className="w-4 h-4 shrink-0" />
              当前容器未具备完整 TUN 权限（缺少 /dev/net/tun 或 NET_ADMIN）
            </div>
            <Button size="sm" variant="secondary" onClick={() => void handleCopySnippet()}>
              {copied ? <Check className="w-3.5 h-3.5 text-st-ok-tx" /> : <Copy className="w-3.5 h-3.5" />}
              {copied ? '已复制' : '复制配置'}
            </Button>
          </div>
          <pre className="m-0 p-2.5 rounded-sm bg-canvas border border-line text-xs mono text-ink overflow-x-auto">
            {COMPOSE_SNIPPET}
          </pre>
        </div>
      ) : null}

      <Card>
        <CardHeader
          title="TUN 透明代理与旁路由配置"
          description="一键开关仅增量持久化 TUN 状态，不会提交其他标签页未保存草稿"
          actions={
            <div className="flex items-center gap-2 flex-wrap">
              <Badge tone={runtimeTunEnabled ? 'ok' : 'mute'} dot>
                {runtimeTunEnabled ? `运行中 · ${runtimeStack || tun.stack || 'mixed'}` : '内核未开启'}
              </Badge>
              <Badge variant="tag" size="xs" tone={net?.networkMode === 'host' ? 'ok' : 'info'}>
                {net?.networkMode || 'unknown'} 模式
              </Badge>
              <Badge variant="tag" size="xs" tone={net?.hasNftables ? 'ok' : 'warn'}>
                nftables {net?.hasNftables ? '可用' : '不可用'}
              </Badge>
              {!readOnly && onApplyTunOnly ? (
                <Button
                  size="sm"
                  variant={runtimeTunEnabled ? 'danger' : 'primary'}
                  disabled={saving}
                  onClick={handleInstantToggle}
                >
                  {saving ? (
                    <Loader2 className="w-3.5 h-3.5 animate-spin" />
                  ) : runtimeTunEnabled ? (
                    <Shield className="w-3.5 h-3.5" />
                  ) : (
                    <ShieldCheck className="w-3.5 h-3.5" />
                  )}
                  {saving ? '热重载中...' : runtimeTunEnabled ? '立即关闭 TUN' : '一键开启 TUN'}
                </Button>
              ) : null}
            </div>
          }
        />

        <div className="space-y-3">
          <Switch
            disabled={readOnly}
            checked={effectiveEnabled}
            onChange={(enable) => patchTun({ managed: true, enable, stack: tun.stack || 'mixed' })}
            label="启用 TUN 透明代理模式 (tun.enable)"
            description="开启时由 glash 托管并持久化 TUN 配置；修改下方参数后点击右上角保存"
          />

          {effectiveEnabled ? (
            <div className="pt-3 border-t border-line space-y-3">
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <Field label="网络栈（stack）">
                  <Select disabled={readOnly} value={tun.stack || 'mixed'} onChange={(e) => patchTun({ managed: true, stack: e.target.value })}>
                    <option value="mixed">mixed（推荐）</option>
                    <option value="system">system</option>
                    <option value="gvisor">gvisor</option>
                  </Select>
                </Field>
                <Field label="虚拟网卡名（device，可选）">
                  <Input disabled={readOnly} className="mono text-xs" value={tun.device ?? ''} placeholder="默认 Meta" onChange={(e) => patchTun({ managed: true, device: e.target.value })} />
                </Field>
                <Field label="MTU（0 使用默认，有效范围 576~65535）">
                  <Input type="number" min={0} max={65535} disabled={readOnly} value={tun.mtu || ''} placeholder="默认 9000" onChange={(e) => patchTun({ managed: true, mtu: Number(e.target.value) || 0 })} />
                </Field>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <Switch disabled={readOnly} checked={tun.autoRoute} onChange={(autoRoute) => patchTun({ managed: true, autoRoute })} label="自动设置路由表（auto-route）" />
                <Switch disabled={readOnly} checked={tun.autoRedirect} onChange={(autoRedirect) => patchTun({ managed: true, autoRedirect })} label="自动重定向（auto-redirect，需 nftables）" />
                <Switch disabled={readOnly} checked={tun.autoDetectInterface} onChange={(autoDetectInterface) => patchTun({ managed: true, autoDetectInterface })} label="自动检测出口网卡（auto-detect-interface）" />
                <Switch disabled={readOnly} checked={tun.strictRoute} onChange={(strictRoute) => patchTun({ managed: true, strictRoute })} label="严格路由（strict-route）" />
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-2 border-t border-line">
                <Field label="排除路由网段（route-exclude-address，每行一个）" hint="排除 Docker/Tailscale/NAS 内网 CIDR 防回环，例如 100.64.0.0/10">
                  <LinesTextarea
                    rows={3}
                    disabled={readOnly}
                    className="mono text-xs"
                    placeholder={'100.64.0.0/10\n172.17.0.0/16'}
                    values={tun.routeExcludeAddress}
                    onChangeValues={(routeExcludeAddress) => patchTun({ managed: true, routeExcludeAddress })}
                  />
                </Field>
                <Field label="排除网络接口（exclude-interface，每行一个）" hint="例如 docker0 / tailscale0 / wg0">
                  <LinesTextarea
                    rows={3}
                    disabled={readOnly}
                    className="mono text-xs"
                    placeholder={'docker0\ntailscale0'}
                    values={tun.excludeInterface}
                    onChangeValues={(excludeInterface) => patchTun({ managed: true, excludeInterface })}
                  />
                </Field>
              </div>
            </div>
          ) : null}

          <div className="pt-3 border-t border-line">
            <Switch
              disabled={readOnly}
              checked={!tun.managed}
              onChange={(passthrough) => patchTun({ managed: !passthrough, enable: passthrough ? false : tun.enable })}
              label="保留原始订阅中的 TUN 配置（不由 glash 接管）"
            />
          </div>
        </div>
      </Card>

      <ConfirmDialog
        open={confirmUnready}
        title="容器 TUN 权限未就绪，仍要尝试开启吗？"
        description="检测到当前容器缺少 /dev/net/tun 设备或 NET_ADMIN 权限，直接开启可能导致 Mihomo 校验或启动失败。建议先按上方片段修改 docker-compose.yml 后再开启。"
        confirmText="仍尝试开启"
        tone="warn"
        busy={saving}
        onCancel={() => setConfirmUnready(false)}
        onConfirm={() => {
          setConfirmUnready(false);
          executeInstantToggle(true);
        }}
      />
    </div>
  );
}
