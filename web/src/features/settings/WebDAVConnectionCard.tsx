import { Lock, PlugZap, Save, Sparkles } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Field, Input, PasswordInput, Select } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { matchWebDAVPreset, WEBDAV_PRESETS } from '@/lib/webdavPresets';
import type { WebDAVConfig, WebDAVProviderPreset, WebDAVProxyMode } from '@/types/webdav';

interface WebDAVConnectionCardProps {
  config: WebDAVConfig;
  dirty: boolean;
  readOnly: boolean;
  testing: boolean;
  saving: boolean;
  onChange: (next: WebDAVConfig) => void;
  onTest: () => void;
  onSave: () => void;
}

export function WebDAVConnectionCard({
  config,
  dirty,
  readOnly,
  testing,
  saving,
  onChange,
  onTest,
  onSave,
}: WebDAVConnectionCardProps) {
  const patch = (p: Partial<WebDAVConfig>) => onChange({ ...config, ...p });
  const activePreset = matchWebDAVPreset(config.url);

  const selectPreset = (preset: WebDAVProviderPreset) => {
    patch({
      url: preset.url,
      proxyMode: preset.defaultProxyMode,
      enabled: true,
    });
  };

  return (
    <Card>
      <CardHeader
        title="WebDAV 服务连接"
        description="点选常用网盘自动填入标准地址，只需填写用户名与应用密码即可开箱使用"
        actions={
          <Switch
            disabled={readOnly}
            checked={config.enabled}
            onChange={(enabled) => patch({ enabled })}
            label={config.enabled ? '已启用' : '未启用'}
          />
        }
      />

      <div className="space-y-4">
        <div className="space-y-2">
          <div className="flex items-center justify-between gap-2 flex-nowrap">
            <span className="text-xs font-medium text-ink whitespace-nowrap">选择云盘 / NAS 预设</span>
            {activePreset?.readyToUse ? (
              <Badge size="xs" tone="ok" className="whitespace-nowrap shrink-0">
                <Sparkles className="w-2.5 h-2.5" />
                免改地址 · 开箱即用
              </Badge>
            ) : null}
          </div>
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
            {WEBDAV_PRESETS.map((preset) => (
              <Button
                key={preset.id}
                size="xs"
                className="shrink-0"
                variant={activePreset?.id === preset.id ? 'primary' : 'secondary'}
                disabled={readOnly}
                onClick={() => selectPreset(preset)}
              >
                {preset.label}
              </Button>
            ))}
            <Button
              size="xs"
              className="shrink-0"
              variant={!activePreset && config.url.trim() ? 'primary' : 'ghost'}
              disabled={readOnly}
              onClick={() => patch({ url: '' })}
            >
              自定义
            </Button>
          </div>
          {activePreset ? (
            <div className="rounded-card bg-well px-3 py-2 text-xs text-ink-2 leading-relaxed">
              {activePreset.hint}
            </div>
          ) : null}
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <Field
            label="WebDAV 地址 *"
            hint={activePreset?.readyToUse ? '已使用官方标准 WebDAV 地址，通常无需修改' : undefined}
            className="sm:col-span-2"
          >
            <Input
              disabled={readOnly}
              className="mono"
              value={config.url}
              placeholder="https://dav.jianguoyun.com/dav/"
              onChange={(e) => patch({ url: e.target.value })}
            />
          </Field>

          <Field label={activePreset?.userLabel ?? '用户名 / 邮箱'}>
            <Input
              disabled={readOnly}
              value={config.username}
              placeholder={activePreset?.userPlaceholder ?? 'WebDAV 登录账号'}
              autoComplete="username"
              onChange={(e) => patch({ username: e.target.value })}
            />
          </Field>

          <Field label={activePreset?.passLabel ?? '密码 / 应用专用密码'}>
            <PasswordInput
              disabled={readOnly}
              value={config.password}
              placeholder={activePreset?.passPlaceholder ?? '推荐使用应用密码'}
              autoComplete="current-password"
              onChange={(e) => patch({ password: e.target.value })}
            />
          </Field>

          <Field label="远端目录" hint="自动创建 sync/ 与 backups/ 子目录">
            <Input
              disabled={readOnly}
              className="mono"
              value={config.remoteDir}
              placeholder="/glash"
              onChange={(e) => patch({ remoteDir: e.target.value })}
            />
          </Field>

          <Field label="本机设备名称" hint="用于区分多端来源与历史备份文件名">
            <Input
              disabled={readOnly}
              value={config.deviceName}
              placeholder="例如 MacBook / OpenWrt / NAS"
              onChange={(e) => patch({ deviceName: e.target.value })}
            />
          </Field>

          <Field label="网络路由策略">
            <Select
              disabled={readOnly}
              value={config.proxyMode}
              onChange={(e) => patch({ proxyMode: e.target.value as WebDAVProxyMode })}
            >
              <option value="auto">自动（直连优先，失败自动回退本地代理）</option>
              <option value="direct">仅直连（适合坚果云、局域网 NAS）</option>
              <option value="local">仅走本机代理（适合海外网盘）</option>
            </Select>
          </Field>

          <div className="flex items-end">
            <Switch
              disabled={readOnly}
              checked={Boolean(config.insecureSkipVerify)}
              onChange={(insecureSkipVerify) => patch({ insecureSkipVerify })}
              label="跳过自签名 HTTPS 证书校验"
              className="w-full rounded-card bg-well px-3.5 py-2.5"
            />
          </div>
        </div>

        <div className="rounded-card bg-well p-3.5 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="inline-flex items-center gap-2 text-xs font-medium text-ink">
              <Lock className="w-3.5 h-3.5 text-brand-ink" />
              端到端加密（AES-256-GCM）
            </div>
            <Switch
              disabled={readOnly}
              checked={config.encryptionEnabled}
              onChange={(encryptionEnabled) => patch({ encryptionEnabled })}
              label={config.encryptionEnabled ? '上传前本地加密' : '仅 gzip 压缩'}
            />
          </div>

          {config.encryptionEnabled ? (
            <Field
              label="加密口令 *"
              hint="订阅链接与自建节点密文上传，云盘无法读取；多台设备须填写相同口令，遗忘无法找回"
            >
              <PasswordInput
                disabled={readOnly}
                value={config.encryptionPass}
                placeholder="请输入高强度加密口令"
                autoComplete="new-password"
                onChange={(e) => patch({ encryptionPass: e.target.value })}
              />
            </Field>
          ) : (
            <p className="text-xs text-quiet m-0">
              建议在使用第三方公共网盘时开启端到端加密，保护订阅链接与节点凭证隐私。
            </p>
          )}
        </div>

        {!readOnly ? (
          <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
            <Button
              size="sm"
              variant="secondary"
              disabled={testing || saving || !config.url.trim()}
              onClick={onTest}
            >
              <PlugZap className="w-3.5 h-3.5" />
              {testing ? '测试中...' : '测试连接'}
            </Button>
            <Button
              size="sm"
              variant={dirty ? 'primary' : 'secondary'}
              disabled={saving}
              onClick={onSave}
            >
              <Save className="w-3.5 h-3.5" />
              {saving ? '保存中...' : dirty ? '保存配置' : '已保存'}
            </Button>
          </div>
        ) : null}
      </div>
    </Card>
  );
}
