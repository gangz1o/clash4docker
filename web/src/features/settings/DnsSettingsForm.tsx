import { Card, CardHeader } from '@/components/ui/Card';
import { Field, Input, Select, Textarea } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import type { Settings } from '@/types/glash';

interface DnsSettingsFormProps {
  settings: Settings;
  readOnly: boolean;
  onChange: (next: Settings) => void;
}

const joinLines = (arr: string[]) => (arr ?? []).join('\n');
const splitLines = (text: string) =>
  text
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean);

export function DnsSettingsForm({ settings, readOnly, onChange }: DnsSettingsFormProps) {
  const dns = settings.dns;
  const patchDns = (patch: Partial<Settings['dns']>) =>
    onChange({ ...settings, dns: { ...dns, ...patch } });

  return (
    <Card>
      <CardHeader
        title="DNS 覆写中心"
        description="开启后使用下方可视化配置完整接管顶层 dns 段（升级替代 DNS_OVERRIDE）"
      />

      <Switch
        disabled={readOnly}
        checked={dns.override}
        onChange={(override) => patchDns({ override })}
        label="启用 DNS 完整覆写"
        description="关闭时保留订阅或本地配置中的原始 DNS 设置"
      />

      {dns.override ? (
        <div className="mt-4 pt-4 border-t border-line space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <Field label="DNS 监听地址">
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

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-1">
            <Switch
              disabled={readOnly}
              checked={dns.preferH3}
              onChange={(preferH3) => patchDns({ preferH3 })}
              label="优先 HTTP/3 (prefer-h3)"
            />
            <Switch
              disabled={readOnly}
              checked={dns.respectRules}
              onChange={(respectRules) => patchDns({ respectRules })}
              label="遵循分流规则 (respect-rules)"
            />
            <Switch
              disabled={readOnly}
              checked={dns.useHosts}
              onChange={(useHosts) => patchDns({ useHosts })}
              label="启用自定义 hosts"
            />
            <Switch
              disabled={readOnly}
              checked={dns.fallbackFilterGeoip}
              onChange={(fallbackFilterGeoip) => patchDns({ fallbackFilterGeoip })}
              label="Fallback GeoIP 过滤"
            />
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Field label="默认上游 DNS（每行一个，用于解析 DoH 域名）">
              <Textarea
                rows={3}
                disabled={readOnly}
                className="mono text-xs"
                value={joinLines(dns.defaultNameserver)}
                onChange={(e) => patchDns({ defaultNameserver: splitLines(e.target.value) })}
              />
            </Field>
            <Field label="主 Nameserver（每行一个）">
              <Textarea
                rows={3}
                disabled={readOnly}
                className="mono text-xs"
                value={joinLines(dns.nameserver)}
                onChange={(e) => patchDns({ nameserver: splitLines(e.target.value) })}
              />
            </Field>
            <Field label="Fallback 上游（每行一个）">
              <Textarea
                rows={3}
                disabled={readOnly}
                className="mono text-xs"
                value={joinLines(dns.fallback)}
                onChange={(e) => patchDns({ fallback: splitLines(e.target.value) })}
              />
            </Field>
            <Field label="Fake-IP Filter（每行一条规则）">
              <Textarea
                rows={3}
                disabled={readOnly}
                className="mono text-xs"
                value={joinLines(dns.fakeIpFilter)}
                onChange={(e) => patchDns({ fakeIpFilter: splitLines(e.target.value) })}
              />
            </Field>
          </div>
        </div>
      ) : null}
    </Card>
  );
}
