import { FlaskConical, Save } from 'lucide-react';
import { useEffect, useState } from 'react';
import { pluginsApi } from '@/api/plugins';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Input } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { PillChip } from '@/components/ui/PillChip';
import { Separator } from '@/components/ui/Separator';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { PluginSchemaField } from '@/features/plugins/PluginSchemaField';
import { PERMISSION_META } from '@/features/plugins/pluginMeta';
import type { DynamicFormSources } from '@/features/plugins/usePluginsData';
import type { InstalledPlugin, PluginDryRunPreview } from '@/types/plugins';

interface PluginConfigDrawerProps {
  plugin: InstalledPlugin | null;
  readOnly: boolean;
  sources: DynamicFormSources;
  onClose: () => void;
  onSaved: () => Promise<void>;
}

const CRON_PRESETS = [
  { label: '停用定时', value: '' },
  { label: '每 6 小时', value: '0 */6 * * *' },
  { label: '每天 08:00', value: '0 8 * * *' },
  { label: '每天 22:00', value: '0 22 * * *' },
];

export function PluginConfigDrawer({
  plugin,
  readOnly,
  sources,
  onClose,
  onSaved,
}: PluginConfigDrawerProps) {
  const { push } = useToast();
  const [enabled, setEnabled] = useState(false);
  const [cron, setCron] = useState('');
  const [settings, setSettings] = useState<Record<string, unknown>>({});
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [preview, setPreview] = useState<PluginDryRunPreview | null>(null);
  const [previewErr, setPreviewErr] = useState('');

  useEffect(() => {
    if (!plugin) return;
    setEnabled(plugin.enabled);
    setCron(plugin.cron ?? plugin.manifest.defaultCron ?? '');
    setSettings({ ...(plugin.settings ?? {}) });
    setDirty(false);
    setPreview(null);
    setPreviewErr('');
  }, [plugin]);

  const isCompile = Boolean(plugin?.manifest.capabilities.includes('compile'));
  const isCron = Boolean(plugin?.manifest.capabilities.includes('cron'));

  const handleDryRun = async () => {
    if (!plugin) return;
    setTesting(true);
    setPreview(null);
    setPreviewErr('');
    try {
      const res = await pluginsApi.dryRunConfig(plugin.id, {
        enabled: true,
        settings,
        cron,
      });
      setPreview(res);
      push('ok', '试运行编译校验通过');
    } catch (err) {
      setPreviewErr(err instanceof Error ? err.message : '试运行失败');
    } finally {
      setTesting(false);
    }
  };

  const handleSave = async () => {
    if (!plugin) return;
    setSaving(true);
    try {
      await pluginsApi.updateConfig(plugin.id, {
        enabled,
        settings,
        cron,
      });
      setDirty(false);
      push('ok', `插件「${plugin.manifest.name}」配置已保存`);
      await onSaved();
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存插件配置失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <InspectorDrawer
      open={plugin !== null}
      title={plugin ? `配置：${plugin.manifest.name}` : '插件配置'}
      subtitle={plugin ? `${plugin.id} · v${plugin.manifest.version}` : undefined}
      dirty={dirty}
      onClose={onClose}
      footer={
        <>
          {isCompile ? (
            <Button
              size="sm"
              variant="secondary"
              disabled={testing || saving}
              onClick={() => void handleDryRun()}
              className="mr-auto"
            >
              <FlaskConical className="w-3.5 h-3.5" />
              {testing ? '试运行中...' : '试运行校验'}
            </Button>
          ) : null}
          <Button size="sm" variant="secondary" onClick={onClose} disabled={saving}>
            取消
          </Button>
          <Button
            size="sm"
            variant="primary"
            disabled={saving || readOnly}
            onClick={() => void handleSave()}
          >
            <Save className="w-3.5 h-3.5" />
            {saving ? '保存中...' : '保存并生效'}
          </Button>
        </>
      }
    >
      {plugin ? (
        <div className="space-y-4">
          <Switch
            checked={enabled}
            disabled={readOnly}
            label="启用此插件"
            description={
              isCompile
                ? '启用后将自动参与配置编译并热重载生效（失败自动回滚）'
                : '启用后将按计划调度或响应通知事件'
            }
            onChange={(next) => {
              setEnabled(next);
              setDirty(true);
            }}
          />

          <Separator />

          {(plugin.manifest.configSchema?.length ?? 0) === 0 ? (
            <p className="text-xs text-quiet m-0">此插件无需额外参数配置，开启即可使用。</p>
          ) : (
            <div className="space-y-3.5">
              {plugin.manifest.configSchema!.map((field) => (
                <PluginSchemaField
                  key={field.key}
                  field={field}
                  value={settings[field.key] ?? field.default}
                  disabled={readOnly}
                  sources={sources}
                  onChange={(val) => {
                    setSettings((prev) => ({ ...prev, [field.key]: val }));
                    setDirty(true);
                  }}
                />
              ))}
            </div>
          )}

          {isCron ? (
            <>
              <Separator />
              <Field label="定时调度 (Cron)" hint="留空则仅手动触发；支持标准 5 段 Cron（分 时 日 月 周）">
                <div className="space-y-1.5">
                  <Input
                    value={cron}
                    disabled={readOnly}
                    placeholder="0 */6 * * *"
                    onChange={(e) => {
                      setCron(e.target.value);
                      setDirty(true);
                    }}
                    className="mono"
                  />
                  <div className="flex items-center gap-1.5 flex-wrap">
                    {CRON_PRESETS.map((p) => (
                      <PillChip
                        key={p.label}
                        active={cron.trim() === p.value}
                        disabled={readOnly}
                        onClick={() => {
                          setCron(p.value);
                          setDirty(true);
                        }}
                      >
                        {p.label}
                      </PillChip>
                    ))}
                  </div>
                </div>
              </Field>
            </>
          ) : null}

          {(plugin.grantedPermissions?.length ?? 0) > 0 ? (
            <div className="rounded-md border border-line bg-well p-3 space-y-1.5">
              <div className="text-xs font-medium text-ink">已授予权限</div>
              <div className="flex items-center gap-1.5 flex-wrap">
                {plugin.grantedPermissions!.map((perm) => (
                  <Badge
                    key={perm}
                    tone={PERMISSION_META[perm]?.highRisk ? 'warn' : 'info'}
                    size="xs"
                  >
                    {PERMISSION_META[perm]?.label ?? perm}
                  </Badge>
                ))}
              </div>
            </div>
          ) : null}

          {previewErr ? (
            <div className="rounded-md border border-st-err-bd bg-st-err-bg text-st-err-tx p-3 text-xs break-words">
              {previewErr}
            </div>
          ) : null}

          {preview ? (
            <div className="rounded-md border border-st-ok-bd bg-st-ok-bg p-3 space-y-2">
              <div className="text-xs font-medium text-st-ok-tx">
                试运行通过（输出配置 {preview.yaml.length.toLocaleString()} 字节）
              </div>
              {(preview.scriptLogs?.length ?? 0) > 0 ? (
                <pre className="rounded-sm bg-canvas border border-line p-2 text-2xs mono text-ink-2 overflow-x-auto max-h-[160px] m-0">
                  {preview.scriptLogs!.join('\n')}
                </pre>
              ) : null}
            </div>
          ) : null}
        </div>
      ) : null}
    </InspectorDrawer>
  );
}
