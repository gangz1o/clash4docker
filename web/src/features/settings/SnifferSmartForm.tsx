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
      push('ok', 'Smart LightGBM Model.bin 已更新');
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
          title="域名嗅探（Sniffer）"
          description="NAS 旁路由与 TUN 场景的核心能力：从 TLS/HTTP/QUIC 握手还原真实域名，避免终端硬编码 DNS 导致规则失效"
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
            label="由 glash 接管并持久化 Sniffer 配置"
            description="开启后将覆写订阅中的 sniffer 配置块"
          />

          {sniffer.override ? (
            <div className="pt-3 border-t border-line space-y-3">
              <Switch
                disabled={readOnly}
                checked={sniffer.enable}
                onChange={(enable) => patchSniffer({ enable })}
                label="启用域名嗅探 (sniffer.enable)"
              />
              {sniffer.enable ? (
                <>
                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                    <Switch
                      disabled={readOnly}
                      checked={sniffer.sniffHttp}
                      onChange={(sniffHttp) => patchSniffer({ sniffHttp })}
                      label="嗅探 HTTP (80/8080)"
                    />
                    <Switch
                      disabled={readOnly}
                      checked={sniffer.sniffTls}
                      onChange={(sniffTls) => patchSniffer({ sniffTls })}
                      label="嗅探 TLS (443/8443)"
                    />
                    <Switch
                      disabled={readOnly}
                      checked={sniffer.sniffQuic}
                      onChange={(sniffQuic) => patchSniffer({ sniffQuic })}
                      label="嗅探 QUIC (443/8443)"
                    />
                  </div>

                  <Switch
                    disabled={readOnly}
                    checked={sniffer.forceDnsMapping}
                    onChange={(forceDnsMapping) => patchSniffer({ forceDnsMapping })}
                    label="对 DNS 映射流量强制嗅探（force-dns-mapping）"
                  />
                  <Switch
                    disabled={readOnly}
                    checked={sniffer.parsePureIp}
                    onChange={(parsePureIp) => patchSniffer({ parsePureIp })}
                    label="对纯 IP 连接执行域名嗅探（parse-pure-ip）"
                  />
                  <Switch
                    disabled={readOnly}
                    checked={sniffer.overrideDestination}
                    onChange={(overrideDestination) => patchSniffer({ overrideDestination })}
                    label="使用嗅探到的域名覆盖目标地址（override-destination）"
                  />

                  <Field label="跳过嗅探域名（skip-domain，每行一个）">
                    <LinesTextarea
                      rows={3}
                      disabled={readOnly}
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
          title="Smart 内核专属调优"
          description="面向 Smart 变体镜像的 LightGBM 权重推理配置与模型维护"
          actions={
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant="tag" size="xs" tone={isSmartCore ? 'ai' : 'mute'}>
                <Cpu className="w-3 h-3" />
                {isSmartCore ? 'Smart 内核' : 'Official 内核'}
              </Badge>
              <Badge tone={hasModel ? 'ok' : 'warn'} dot>
                {hasModel ? 'Model.bin 已就绪' : '缺少 Model.bin'}
              </Badge>
              {!readOnly ? (
                <Button size="sm" disabled={busyModel} onClick={() => void handleUpdateModel()}>
                  <Download className="w-3.5 h-3.5" />
                  {busyModel ? '下载中...' : '更新 Model.bin'}
                </Button>
              ) : null}
            </div>
          }
        />

        <div className="space-y-3">
          <Switch
            disabled={readOnly}
            checked={smart.override}
            onChange={(override) => patchSmart({ override })}
            label="统一注入 Smart 策略组参数"
            description="开启后自动对配置中所有 type: smart 策略组应用下方的 LightGBM 与调度策略"
          />

          {smart.override ? (
            <div className="pt-3 border-t border-line space-y-3">
              <Switch
                disabled={readOnly}
                checked={smart.useLightgbm}
                onChange={(useLightgbm) => patchSmart({ useLightgbm })}
                label="启用 LightGBM 模型选路（uselightgbm）"
              />
              <Switch
                disabled={readOnly}
                checked={smart.collectData}
                onChange={(collectData) => patchSmart({ collectData })}
                label="采集连接质量样本用于权重学习（collectdata）"
              />
              <Field label="会话调度策略（strategy）">
                <Select
                  disabled={readOnly}
                  className="max-w-xs"
                  value={smart.strategy || 'sticky-sessions'}
                  onChange={(e) => patchSmart({ strategy: e.target.value })}
                >
                  <option value="sticky-sessions">sticky-sessions（推荐：同站点粘性会话）</option>
                  <option value="round-robin">round-robin（轮询负载均衡）</option>
                </Select>
              </Field>
            </div>
          ) : null}
        </div>
      </Card>
    </div>
  );
}
