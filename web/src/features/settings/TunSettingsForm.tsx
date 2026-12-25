import { AlertTriangle, Check, Copy, Loader2, Shield, ShieldCheck } from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Field, Input, Select } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { copyToClipboard } from '@/lib/theme';
import type { DiagnosticsReport, Settings } from '@/types/glash';

const COMPOSE_SNIPPET = `cap_add:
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
  onApplyNow?: (next: Settings, message: string) => void;
}

export function TunSettingsForm({
  settings,
  diagnostics,
  runtimeTunEnabled = false,
  runtimeStack,
  readOnly,
  saving = false,
  onChange,
  onApplyNow,
}: TunSettingsFormProps) {
  const { push } = useToast();
  const [copied, setCopied] = useState(false);
  const tun = settings.tun;
  const tunReady = diagnostics?.tunReady ?? false;
  const effectiveEnabled = tun.managed && tun.enable;

  const buildNext = (patch: Partial<Settings['tun']>): Settings => ({
    ...settings,
    tun: { ...tun, ...patch },
  });

  const patchTun = (patch: Partial<Settings['tun']>) => onChange(buildNext(patch));

  const handleInstantToggle = () => {
    const nextEnable = !runtimeTunEnabled;
    const next = buildNext({
      managed: true,
      enable: nextEnable,
      stack: tun.stack || 'mixed',
    });
    onChange(next);
    onApplyNow?.(next, nextEnable ? 'TUN 模式已开启并持久化热重载生效' : 'TUN 模式已关闭并热重载生效');
  };

  const handleCopySnippet = async () => {
    const ok = await copyToClipboard(COMPOSE_SNIPPET);
    if (ok) {
      setCopied(true);
      push('ok', '已复制 Docker Compose 配置片段');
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
              当前容器未具备完整 TUN 权限
            </div>
            <Button size="sm" variant="secondary" onClick={() => void handleCopySnippet()}>
              {copied ? <Check className="w-3.5 h-3.5 text-st-ok-tx" /> : <Copy className="w-3.5 h-3.5" />}
              {copied ? '已复制' : '复制配置'}
            </Button>
          </div>
          <p className="text-xs text-ink-2 m-0">
            启用 TUN 前请在 docker-compose.yml 中挂载设备并授予 NET_ADMIN：
          </p>
          <pre className="m-0 p-2.5 rounded-sm bg-canvas border border-line text-xs mono text-ink overflow-x-auto">
            {COMPOSE_SNIPPET}
          </pre>
        </div>
      ) : null}

      <Card>
        <CardHeader
          title="TUN 透明代理配置"
          description="开启后会自动补齐 dns-hijack 与必要 DNS 配置，并在订阅更新时持续生效"
          actions={
            <div className="flex items-center gap-2 flex-wrap">
              <Badge tone={runtimeTunEnabled ? 'ok' : 'mute'}>
                {runtimeTunEnabled ? `内核运行中 · ${runtimeStack || tun.stack || 'mixed'}` : '内核未开启'}
              </Badge>
              <Badge tone={tunReady ? 'ok' : 'warn'}>
                {tunReady ? '容器环境就绪' : '缺少权限'}
              </Badge>
              {!readOnly && onApplyNow ? (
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
            onChange={(enable) =>
              patchTun({
                managed: true,
                enable,
                stack: tun.stack || 'mixed',
              })
            }
            label="启用 TUN 透明代理模式 (tun.enable)"
            description="开启时由 glash 托管并持久化 TUN 配置；修改下方参数后点击右上角「保存全部设置」生效"
          />

          {effectiveEnabled ? (
            <div className="pt-3 border-t border-line space-y-3">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <Field label="网络栈（stack）">
                  <Select
                    disabled={readOnly}
                    value={tun.stack || 'mixed'}
                    onChange={(e) => patchTun({ managed: true, stack: e.target.value })}
                  >
                    <option value="mixed">mixed（推荐）</option>
                    <option value="system">system</option>
                    <option value="gvisor">gvisor</option>
                  </Select>
                </Field>
                <Field label="MTU（0 使用默认）">
                  <Input
                    type="number"
                    disabled={readOnly}
                    value={tun.mtu || ''}
                    placeholder="默认 9000"
                    onChange={(e) => patchTun({ managed: true, mtu: Number(e.target.value) || 0 })}
                  />
                </Field>
              </div>

              <Switch
                disabled={readOnly}
                checked={tun.autoRoute}
                onChange={(autoRoute) => patchTun({ managed: true, autoRoute })}
                label="自动设置路由表（auto-route）"
              />
              <Switch
                disabled={readOnly}
                checked={tun.autoRedirect}
                onChange={(autoRedirect) => patchTun({ managed: true, autoRedirect })}
                label="自动重定向（auto-redirect）"
                description="若 NAS 报 netlink / auto redirect 错误，请关闭此项"
              />
              <Switch
                disabled={readOnly}
                checked={tun.autoDetectInterface}
                onChange={(autoDetectInterface) => patchTun({ managed: true, autoDetectInterface })}
                label="自动检测出口网卡（auto-detect-interface）"
              />
              <Switch
                disabled={readOnly}
                checked={tun.strictRoute}
                onChange={(strictRoute) => patchTun({ managed: true, strictRoute })}
                label="严格路由（strict-route）"
              />
            </div>
          ) : null}

          <div className="pt-3 border-t border-line">
            <Switch
              disabled={readOnly}
              checked={!tun.managed}
              onChange={(passthrough) =>
                patchTun({
                  managed: !passthrough,
                  enable: passthrough ? false : tun.enable,
                })
              }
              label="保留原始订阅中的 TUN 配置（不由 glash 接管）"
              description="开启后 glash 不会改写订阅 YAML 中原有的 tun 配置段"
            />
          </div>
        </div>
      </Card>
    </div>
  );
}
