import { AlertTriangle, Check, Copy, Loader2, Shield, ShieldCheck } from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { Field, Input, LinesTextarea, Select } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { useCopyFeedback } from '@/hooks/useCopyFeedback';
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
  const { copied, copy } = useCopyFeedback(1500);
  const [confirmUnready, setConfirmUnready] = useState(false);
  const tun = settings.tun;
  const tunReady = diagnostics?.tunReady ?? false;
  const net = diagnostics?.network;
  const effectiveEnabled = tun.managed && tun.enable;

  const patchTun = (patch: Partial<Settings['tun']>) =>
    onChange({ ...settings, tun: { ...tun, ...patch } });

  const executeInstantToggle = (nextEnable: boolean) => {
    onApplyTunOnly?.(
      { managed: true, enable: nextEnable, stack: tun.stack || 'mixed' },
      nextEnable ? 'TUN 已开启并热重载' : 'TUN 已关闭并热重载',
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
    if (await copy(COMPOSE_SNIPPET)) {
      push('ok', '已复制 Compose 配置片段');
    }
  };

  return (
    <div className="space-y-4">
      {!tunReady ? (
        <div className="rounded-panel bg-st-warn-bg/75 p-4 space-y-2.5 shadow-card">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-sm font-medium text-st-warn-tx">
              <AlertTriangle className="w-4 h-4 shrink-0" />
              容器缺少 /dev/net/tun 或 NET_ADMIN 权限
            </div>
            <Button size="xs" variant="secondary" onClick={() => void handleCopySnippet()}>
              {copied ? <Check className="w-3.5 h-3.5 text-st-ok-tx" /> : <Copy className="w-3.5 h-3.5" />}
              {copied ? '已复制' : '复制配置'}
            </Button>
          </div>
          <pre className="m-0 p-3 rounded-card bg-card/85 text-xs mono text-ink overflow-x-auto">
            {COMPOSE_SNIPPET}
          </pre>
        </div>
      ) : null}

      <Card>
        <CardHeader
          title="TUN 透明代理"
          actions={
            !readOnly && onApplyTunOnly ? (
              <Button
                size="sm"
                variant={runtimeTunEnabled ? 'danger' : 'primary'}
                disabled={saving}
                onClick={handleInstantToggle}
                className="shrink-0"
              >
                {saving ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : runtimeTunEnabled ? <Shield className="w-3.5 h-3.5" /> : <ShieldCheck className="w-3.5 h-3.5" />}
                {saving ? '热重载中...' : runtimeTunEnabled ? '关闭 TUN' : '开启 TUN'}
              </Button>
            ) : null
          }
        />

        <div className="space-y-4">
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
            <Badge tone={runtimeTunEnabled ? 'ok' : 'mute'} dot className="whitespace-nowrap shrink-0">
              {runtimeTunEnabled ? `运行中 · ${runtimeStack || tun.stack || 'mixed'}` : '未开启'}
            </Badge>
            <Badge variant="tag" size="xs" tone={net?.networkMode === 'host' ? 'ok' : 'info'} className="whitespace-nowrap shrink-0">
              {net?.networkMode || 'unknown'} 模式
            </Badge>
            <Badge variant="tag" size="xs" tone={net?.hasNftables ? 'ok' : 'warn'} className="whitespace-nowrap shrink-0">
              nftables {net?.hasNftables ? '可用' : '不可用'}
            </Badge>
          </div>
          <Switch
            disabled={readOnly}
            checked={effectiveEnabled}
            onChange={(enable) => patchTun({ managed: true, enable, stack: tun.stack || 'mixed' })}
            label="启用 TUN 透明代理"
            className="rounded-card bg-well px-3.5 py-2.5"
          />

          {effectiveEnabled ? (
            <div className="space-y-4">
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <Field label="网络栈">
                  <Select disabled={readOnly} value={tun.stack || 'mixed'} onChange={(e) => patchTun({ managed: true, stack: e.target.value })}>
                    <option value="mixed">mixed（推荐）</option>
                    <option value="system">system</option>
                    <option value="gvisor">gvisor</option>
                  </Select>
                </Field>
                <Field label="虚拟网卡名">
                  <Input disabled={readOnly} className="mono text-xs" value={tun.device ?? ''} placeholder="默认 Meta" onChange={(e) => patchTun({ managed: true, device: e.target.value })} />
                </Field>
                <Field label="MTU">
                  <Input type="number" min={0} max={65535} disabled={readOnly} value={tun.mtu || ''} placeholder="默认 9000" onChange={(e) => patchTun({ managed: true, mtu: Number(e.target.value) || 0 })} />
                </Field>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                <Switch disabled={readOnly} checked={tun.autoRoute} onChange={(autoRoute) => patchTun({ managed: true, autoRoute })} label="自动路由 (auto-route)" className="rounded-card bg-well px-3.5 py-2.5" />
                <Switch disabled={readOnly} checked={tun.autoRedirect} onChange={(autoRedirect) => patchTun({ managed: true, autoRedirect })} label="自动重定向（需 nftables）" className="rounded-card bg-well px-3.5 py-2.5" />
                <Switch disabled={readOnly} checked={tun.autoDetectInterface} onChange={(autoDetectInterface) => patchTun({ managed: true, autoDetectInterface })} label="自动检测出口网卡" className="rounded-card bg-well px-3.5 py-2.5" />
                <Switch disabled={readOnly} checked={tun.strictRoute} onChange={(strictRoute) => patchTun({ managed: true, strictRoute })} label="严格路由 (strict-route)" className="rounded-card bg-well px-3.5 py-2.5" />
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <Field label="排除路由网段" hint="排除内网 CIDR 防回环，每行一个">
                  <LinesTextarea
                    rows={3}
                    disabled={readOnly}
                    className="mono text-xs"
                    placeholder={'100.64.0.0/10\n172.17.0.0/16'}
                    values={tun.routeExcludeAddress}
                    onChangeValues={(routeExcludeAddress) => patchTun({ managed: true, routeExcludeAddress })}
                  />
                </Field>
                <Field label="排除网络接口">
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

          <Switch
            disabled={readOnly}
            checked={!tun.managed}
            onChange={(passthrough) => patchTun({ managed: !passthrough, enable: passthrough ? false : tun.enable })}
            label="保留订阅原始 TUN 配置"
            className="rounded-card bg-well px-3.5 py-2.5"
          />
        </div>
      </Card>

      <ConfirmDialog
        open={confirmUnready}
        title="TUN 权限未就绪，仍要开启？"
        description="缺少 /dev/net/tun 或 NET_ADMIN，直接开启可能导致内核启动失败。"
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
