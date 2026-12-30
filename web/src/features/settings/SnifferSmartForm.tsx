import { Cpu, Download, Radar } from 'lucide-react';
import { useState } from 'react';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Field, LinesTextarea, Select } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import type { Settings } from '@/types/glash';
import type { SmartSettings, SnifferSettings } from '@/types/ops';

const DEFAULT_SNIFFER: SnifferSettings = {
  override: false,
  enable: true,
  forceDnsMapping: true,
  parsePureIp: true,
  overrideDestination: true,
  sniffHttp: true,
  sniffTls: true,
  sniffQuic: true,
  skipDomain: ['Mijia Cloud', '+.push.apple.com'],
};

const DEFAULT_SMART: SmartSettings = {
  override: false,
  useLightgbm: true,
  collectData: true,
  strategy: 'sticky-sessions',
};

interface SnifferSmartFormProps {
  settings: Settings;
  readOnly: boolean;
  onChange: (next: Settings) => void;
}

export function SnifferSmartForm({ settings, readOnly, onChange }: SnifferSmartFormProps) {
  const { overview, refreshAll } = useAppSession();
  const { push } = useToast();
  const [busyModel, setBusyModel] = useState(false);

  const sniffer = settings.sniffer ?? DEFAULT_SNIFFER;
  const smart = settings.smart ?? DEFAULT_SMART;
  const isSmartCore = overview?.mihomo.variant === 'smart';
  const hasModel = Boolean(overview?.diagnostics.geodata.smartModel);

  const patchSniffer = (patch: Partial<SnifferSettings>) =>
    onChange({ ...settings, sniffer: { ...sniffer, ...patch } });

  const patchSmart = (patch: Partial<SmartSettings>) =>
    onChange({ ...settings, smart: { ...smart, ...patch } });

  const handleUpdateModel = async () => {
    setBusyModel(true);
    try {
      await opsApi.updateSmartModel();
      await refreshAll();
      push('ok', 'Model.bin 已更新');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '更新 Model.bin 失败');
    } finally {
      setBusyModel(false);
    }
  };

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="域名嗅探"
          actions={
            <Badge tone={sniffer.override && sniffer.enable ? 'ok' : 'mute'}>
              <Radar className="w-3 h-3" />
              {sniffer.override ? (sniffer.enable ? '托管开启' : '托管关闭') : '跟随订阅'}
            </Badge>
          }
        />

        <div className="space-y-3">
          <Switch
            disabled={readOnly}
            checked={sniffer.override}
            onChange={(override) => patchSniffer({ override })}
            label="托管 Sniffer 配置"
            className="rounded-card bg-well px-3.5 py-2.5"
          />

          {sniffer.override ? (
            <div className="space-y-3">
              <Switch
                disabled={readOnly}
                checked={sniffer.enable}
                onChange={(enable) => patchSniffer({ enable })}
                label="启用域名嗅探"
                className="rounded-card bg-well px-3.5 py-2.5"
              />
              {sniffer.enable ? (
                <>
                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                    <Switch
                      disabled={readOnly}
                      checked={sniffer.sniffHttp}
                      onChange={(sniffHttp) => patchSniffer({ sniffHttp })}
                      label="HTTP (80/8080)"
                      className="rounded-card bg-well px-3.5 py-2.5"
                    />
                    <Switch
                      disabled={readOnly}
                      checked={sniffer.sniffTls}
                      onChange={(sniffTls) => patchSniffer({ sniffTls })}
                      label="TLS (443/8443)"
                      className="rounded-card bg-well px-3.5 py-2.5"
                    />
                    <Switch
                      disabled={readOnly}
                      checked={sniffer.sniffQuic}
                      onChange={(sniffQuic) => patchSniffer({ sniffQuic })}
                      label="QUIC (443/8443)"
                      className="rounded-card bg-well px-3.5 py-2.5"
                    />
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                    <Switch
                      disabled={readOnly}
                      checked={sniffer.forceDnsMapping}
                      onChange={(forceDnsMapping) => patchSniffer({ forceDnsMapping })}
                      label="强制 DNS 映射嗅探"
                      className="rounded-card bg-well px-3.5 py-2.5"
                    />
                    <Switch
                      disabled={readOnly}
                      checked={sniffer.parsePureIp}
                      onChange={(parsePureIp) => patchSniffer({ parsePureIp })}
                      label="纯 IP 域名嗅探"
                      className="rounded-card bg-well px-3.5 py-2.5"
                    />
                    <Switch
                      disabled={readOnly}
                      checked={sniffer.overrideDestination}
                      onChange={(overrideDestination) => patchSniffer({ overrideDestination })}
                      label="覆盖目标地址"
                      className="rounded-card bg-well px-3.5 py-2.5"
                    />
                  </div>

                  <Field label="跳过嗅探域名">
                    <LinesTextarea
                      rows={3}
                      disabled={readOnly}
                      placeholder="每行一个"
                      className="mono text-xs"
                      values={sniffer.skipDomain}
                      onChangeValues={(skipDomain) => patchSniffer({ skipDomain })}
                    />
                  </Field>
                </>
              ) : null}
            </div>
          ) : null}
        </div>
      </Card>

      <Card>
        <CardHeader
          title="Smart 内核调优"
          actions={
            !readOnly ? (
              <Button size="sm" disabled={busyModel} onClick={() => void handleUpdateModel()} className="shrink-0">
                <Download className="w-3.5 h-3.5" />
                {busyModel ? '下载中...' : '更新 Model.bin'}
              </Button>
            ) : null
          }
        />

        <div className="space-y-3">
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
            <Badge variant="tag" size="xs" tone={isSmartCore ? 'ai' : 'mute'} className="whitespace-nowrap shrink-0">
              <Cpu className="w-3 h-3" />
              {isSmartCore ? 'Smart 内核' : 'Official 内核'}
            </Badge>
            <Badge tone={hasModel ? 'ok' : 'warn'} dot className="whitespace-nowrap shrink-0">
              {hasModel ? 'Model.bin 就绪' : '缺少 Model.bin'}
            </Badge>
          </div>
          <Switch
            disabled={readOnly}
            checked={smart.override}
            onChange={(override) => patchSmart({ override })}
            label="注入 Smart 策略组参数"
            className="rounded-card bg-well px-3.5 py-2.5"
          />

          {smart.override ? (
            <div className="space-y-3">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                <Switch
                  disabled={readOnly}
                  checked={smart.useLightgbm}
                  onChange={(useLightgbm) => patchSmart({ useLightgbm })}
                  label="LightGBM 模型选路"
                  className="rounded-card bg-well px-3.5 py-2.5"
                />
                <Switch
                  disabled={readOnly}
                  checked={smart.collectData}
                  onChange={(collectData) => patchSmart({ collectData })}
                  label="采集连接样本"
                  className="rounded-card bg-well px-3.5 py-2.5"
                />
              </div>
              <Field label="调度策略">
                <Select
                  disabled={readOnly}
                  className="w-full sm:max-w-xs"
                  value={smart.strategy || 'sticky-sessions'}
                  onChange={(e) => patchSmart({ strategy: e.target.value })}
                >
                  <option value="sticky-sessions">sticky-sessions（粘性会话）</option>
                  <option value="round-robin">round-robin（轮询）</option>
                </Select>
              </Field>
            </div>
          ) : null}
        </div>
      </Card>
    </div>
  );
}
