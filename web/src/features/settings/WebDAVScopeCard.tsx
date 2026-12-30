import { Card, CardHeader } from '@/components/ui/Card';
import { Field, Input, Select } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { WEBDAV_BACKUP_CRON_OPTIONS, WEBDAV_SYNC_CRON_OPTIONS } from '@/lib/webdavPresets';
import type { WebDAVConfig, WebDAVSyncScope } from '@/types/webdav';

interface ScopeItem {
  key: keyof WebDAVSyncScope;
  label: string;
  desc: string;
}

const PORTABLE_SCOPES: ScopeItem[] = [
  { key: 'profiles', label: '配置源与订阅', desc: '订阅列表、本地节点及独立覆写' },
  { key: 'overrides', label: '规则、覆写与链式代理', desc: '自定义规则、规则集、YAML/JS 覆写与补丁' },
  { key: 'autoSwitch', label: '智能选路策略', desc: '测速打分与自动故障转移规则' },
  { key: 'proxyIcons', label: '自定义图标', desc: '策略组与节点的图标映射' },
  { key: 'plugins', label: '插件与配置', desc: '已装插件清单、开关与参数' },
];

const HOST_SCOPES: ScopeItem[] = [
  { key: 'dnsAndSniffer', label: 'DNS / 嗅探与 Smart', desc: '跨路由器与桌面端时按需勾选' },
  { key: 'notify', label: '通知告警渠道', desc: 'Webhook / Telegram / Bark 等通道' },
  { key: 'generalAndPorts', label: '运行模式与代理端口', desc: 'HTTP/SOCKS/Mixed 端口与认证' },
  { key: 'tunAndHome', label: 'TUN 旁路由与回家网关', desc: 'TUN 网卡、回家入口、中继与 LAN 设备' },
  { key: 'securityAndMcp', label: '访问密钥 / MCP / 远端', desc: '登录密码、MCP 令牌与自动更新' },
];

interface WebDAVScopeCardProps {
  config: WebDAVConfig;
  readOnly: boolean;
  onChange: (next: WebDAVConfig) => void;
}

export function WebDAVScopeCard({ config, readOnly, onChange }: WebDAVScopeCardProps) {
  const patch = (p: Partial<WebDAVConfig>) => onChange({ ...config, ...p });
  const patchScope = (key: keyof WebDAVSyncScope, value: boolean) =>
    patch({ scope: { ...config.scope, [key]: value } });

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="跨平台同步范围"
          description="默认仅同步跨平台通用资产，隔离各端端口、TUN 与回家网关，防止路由器与桌面/手机配置互冲"
        />
        <div className="space-y-4">
          <div className="space-y-2">
            <div className="text-xs font-medium text-ink">通用资产（推荐多端开启）</div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              {PORTABLE_SCOPES.map((item) => (
                <div
                  key={item.key}
                  className="rounded-card bg-well px-3.5 py-2.5 flex items-center justify-between gap-3"
                >
                  <div className="min-w-0">
                    <div className="text-xs font-medium text-ink">{item.label}</div>
                    <div className="text-2xs text-quiet truncate">{item.desc}</div>
                  </div>
                  <Switch
                    disabled={readOnly}
                    checked={config.scope[item.key]}
                    onChange={(v) => patchScope(item.key, v)}
                    aria-label={item.label}
                  />
                </div>
              ))}
            </div>
          </div>

          <div className="space-y-2">
            <div className="text-xs font-medium text-ink">设备专属配置（仅同构设备同步时建议开启）</div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              {HOST_SCOPES.map((item) => (
                <div
                  key={item.key}
                  className="rounded-card bg-well px-3.5 py-2.5 flex items-center justify-between gap-3"
                >
                  <div className="min-w-0">
                    <div className="text-xs font-medium text-ink">{item.label}</div>
                    <div className="text-2xs text-quiet truncate">{item.desc}</div>
                  </div>
                  <Switch
                    disabled={readOnly}
                    checked={config.scope[item.key]}
                    onChange={(v) => patchScope(item.key, v)}
                    aria-label={item.label}
                  />
                </div>
              ))}
            </div>
          </div>
        </div>
      </Card>

      <Card>
        <CardHeader
          title="自动化同步与定时备份"
          description="支持变更防抖自动推送、定时双向同步以及历史备份轮转清理"
        />
        <div className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 items-center">
            <Switch
              disabled={readOnly}
              checked={config.autoPushOnChange}
              onChange={(autoPushOnChange) => patch({ autoPushOnChange })}
              label="配置变更后自动推送至云端"
              className="rounded-card bg-well px-3.5 py-2.5"
            />
            <Field label="变更防抖延迟（秒）" hint="连续编辑合并为一次推送，遇到云端冲突时不会强行覆盖">
              <Input
                type="number"
                min={5}
                max={300}
                disabled={readOnly || !config.autoPushOnChange}
                value={config.autoPushDebounce}
                onChange={(e) => patch({ autoPushDebounce: Number(e.target.value) || 20 })}
              />
            </Field>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Field
              label="定时双向同步 Cron"
              actions={
                <Select
                  disabled={readOnly}
                  className="w-28 sm:w-36 shrink-0"
                  value={
                    WEBDAV_SYNC_CRON_OPTIONS.some((o) => o.value === config.autoSyncCron)
                      ? config.autoSyncCron
                      : ''
                  }
                  onChange={(e) => patch({ autoSyncCron: e.target.value })}
                >
                  {WEBDAV_SYNC_CRON_OPTIONS.map((opt) => (
                    <option key={opt.value || 'off'} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </Select>
              }
            >
              <Input
                disabled={readOnly}
                className="mono"
                value={config.autoSyncCron}
                placeholder="留空关闭，如 */30 * * * *"
                onChange={(e) => patch({ autoSyncCron: e.target.value })}
              />
            </Field>

            <Field
              label="定时完整备份 Cron"
              actions={
                <Select
                  disabled={readOnly}
                  className="w-28 sm:w-36 shrink-0"
                  value={
                    WEBDAV_BACKUP_CRON_OPTIONS.some((o) => o.value === config.autoBackupCron)
                      ? config.autoBackupCron
                      : ''
                  }
                  onChange={(e) => patch({ autoBackupCron: e.target.value })}
                >
                  {WEBDAV_BACKUP_CRON_OPTIONS.map((opt) => (
                    <option key={opt.value || 'off'} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </Select>
              }
            >
              <Input
                disabled={readOnly}
                className="mono"
                value={config.autoBackupCron}
                placeholder="留空关闭，如 0 3 * * *"
                onChange={(e) => patch({ autoBackupCron: e.target.value })}
              />
            </Field>

            <Field label="历史备份保留份数" hint="超出份数后自动清理最旧的 glash-backup-* 快照（1~100）">
              <Input
                type="number"
                min={1}
                max={100}
                disabled={readOnly}
                value={config.maxBackups}
                onChange={(e) => patch({ maxBackups: Number(e.target.value) || 10 })}
              />
            </Field>
          </div>
        </div>
      </Card>
    </div>
  );
}
