import { Card, CardHeader } from '@/components/ui/Card';
import { Field, Input, LinesTextarea, Select } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import type { Settings } from '@/types/glash';

interface DnsSettingsFormProps {
  settings: Settings;
  readOnly: boolean;
  onChange: (next: Settings) => void;
}

export function DnsSettingsForm({ settings, readOnly, onChange }: DnsSettingsFormProps) {
  const dns = settings.dns;
  const patchDns = (patch: Partial<Settings['dns']>) =>
    onChange({ ...settings, dns: { ...dns, ...patch } });

  return (
    <Card>
      <CardHeader title="DNS 覆写" />

      <Switch
        disabled={readOnly}
        checked={dns.override}
        onChange={(override) => patchDns({ override })}
        label="接管顶层 DNS 配置"
        className="rounded-card bg-well px-3.5 py-2.5"
      />

      {dns.override ? (
        <div className="mt-4 space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <Field label="监听地址">
              <Input
                disabled={readOnly}
                className="mono"
                value={dns.listen}
                onChange={(e) => patchDns({ listen: e.target.value })}
              />
            </Field>
            <Field label="增强模式">
              <Select
                disabled={readOnly}
                value={dns.enhancedMode}
                onChange={(e) => patchDns({ enhancedMode: e.target.value })}
              >
                <option value="fake-ip">fake-ip（推荐）</option>
                <option value="redir-host">redir-host</option>
              </Select>
            </Field>
            <Field label="Fake-IP 网段">
              <Input
                disabled={readOnly}
                className="mono"
                value={dns.fakeIpRange}
                onChange={(e) => patchDns({ fakeIpRange: e.target.value })}
              />
            </Field>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
            <Switch
              disabled={readOnly}
              checked={dns.preferH3}
              onChange={(preferH3) => patchDns({ preferH3 })}
              label="优先 HTTP/3"
              className="rounded-card bg-well px-3.5 py-2.5"
            />
            <Switch
              disabled={readOnly}
              checked={dns.respectRules}
              onChange={(respectRules) => patchDns({ respectRules })}
              label="遵循分流规则"
              className="rounded-card bg-well px-3.5 py-2.5"
            />
            <Switch
              disabled={readOnly}
              checked={dns.useHosts}
              onChange={(useHosts) => patchDns({ useHosts })}
              label="自定义 hosts"
              className="rounded-card bg-well px-3.5 py-2.5"
            />
            <Switch
              disabled={readOnly}
              checked={dns.fallbackFilterGeoip}
              onChange={(fallbackFilterGeoip) => patchDns({ fallbackFilterGeoip })}
              label="Fallback GeoIP 过滤"
              className="rounded-card bg-well px-3.5 py-2.5"
            />
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Field label="默认上游 DNS">
              <LinesTextarea
                rows={4}
                disabled={readOnly}
                placeholder="每行一个"
                className="mono text-xs"
                values={dns.defaultNameserver}
                onChangeValues={(defaultNameserver) => patchDns({ defaultNameserver })}
              />
            </Field>
            <Field label="主 Nameserver">
              <LinesTextarea
                rows={4}
                disabled={readOnly}
                placeholder="每行一个"
                className="mono text-xs"
                values={dns.nameserver}
                onChangeValues={(nameserver) => patchDns({ nameserver })}
              />
            </Field>
            <Field label="Fallback 上游">
              <LinesTextarea
                rows={4}
                disabled={readOnly}
                placeholder="每行一个"
                className="mono text-xs"
                values={dns.fallback}
                onChangeValues={(fallback) => patchDns({ fallback })}
              />
            </Field>
            <Field label="Fake-IP 过滤">
              <LinesTextarea
                rows={4}
                disabled={readOnly}
                placeholder="每行一条规则"
                className="mono text-xs"
                values={dns.fakeIpFilter}
                onChangeValues={(fakeIpFilter) => patchDns({ fakeIpFilter })}
              />
            </Field>
          </div>
        </div>
      ) : null}
    </Card>
  );
}
