import {
  ArrowDown,
  ArrowUp,
  ArrowUpCircle,
  BarChart3,
  Clock,
  ExternalLink,
  Play,
  ScrollText,
  Settings2,
  Trash2,
} from 'lucide-react';
import { pluginIconUrl } from '@/api/plugins';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Switch } from '@/components/ui/Switch';
import { PluginAvatar } from '@/features/plugins/PluginAvatar';
import { CAPABILITY_META, TRUST_META, formatDateTime, hasValidTimestamp } from '@/features/plugins/pluginMeta';
import type { InstalledPlugin } from '@/types/plugins';

interface InstalledPluginCardProps {
  plugin: InstalledPlugin;
  index: number;
  total: number;
  busy: boolean;
  readOnly: boolean;
  onToggle: (plugin: InstalledPlugin, enabled: boolean) => void;
  onMove: (pluginId: string, dir: -1 | 1) => void;
  onConfigure: (plugin: InstalledPlugin) => void;
  onOpenView: (plugin: InstalledPlugin) => void;
  onRunQuickAction: (plugin: InstalledPlugin) => void;
  onOpenLogs: (plugin: InstalledPlugin) => void;
  onUpgrade: (plugin: InstalledPlugin) => void;
  onUninstall: (plugin: InstalledPlugin) => void;
}

export function InstalledPluginCard({
  plugin,
  index,
  total,
  busy,
  readOnly,
  onToggle,
  onMove,
  onConfigure,
  onOpenView,
  onRunQuickAction,
  onOpenLogs,
  onUpgrade,
  onUninstall,
}: InstalledPluginCardProps) {
  const { manifest } = plugin;
  const trust = TRUST_META[plugin.repoTrust] ?? TRUST_META.custom;
  const iconSrc = plugin.hasLocalIcon ? pluginIconUrl({ id: plugin.id }) : null;
  const hasView = manifest.capabilities.includes('view');
  const hasRunnable =
    manifest.capabilities.includes('action') ||
    manifest.capabilities.includes('cron') ||
    manifest.capabilities.includes('notify');

  return (
    <Card className="p-4 flex flex-col gap-3">
      <div className="flex items-start justify-between gap-3">
        <div className="flex items-start gap-3 min-w-0 flex-1">
          <PluginAvatar name={manifest.name} src={iconSrc} size="md" />
          <div className="min-w-0 flex-1 space-y-1">
            <div className="flex items-center gap-1.5 min-w-0">
              <span className="text-sm font-semibold text-ink truncate min-w-0">{manifest.name}</span>
              <span className="text-2xs mono text-quiet shrink-0 whitespace-nowrap">v{manifest.version}</span>
            </div>
            <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
              <Badge tone={trust.tone} size="xs" className="shrink-0">
                {trust.label}
              </Badge>
              {plugin.hasUpdate && plugin.latestVersion ? (
                <Badge tone="info" size="xs" dot className="shrink-0">
                  可更新 v{plugin.latestVersion}
                </Badge>
              ) : null}
              {plugin.lastRunStatus === 'error' ? (
                <Badge tone="err" size="xs" tooltip={plugin.lastRunError} className="shrink-0">
                  执行异常
                </Badge>
              ) : null}
            </div>
            <p className="text-xs text-ink-2 m-0 line-clamp-2">{manifest.description}</p>
            <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar whitespace-nowrap pt-0.5">
              {manifest.capabilities.map((cap) => {
                const meta = CAPABILITY_META[cap];
                return (
                  <Badge key={cap} tone={meta?.tone ?? 'mute'} variant="tag" size="xs" className="shrink-0">
                    {meta?.label ?? cap}
                  </Badge>
                );
              })}
              {plugin.cron ? (
                <span className="inline-flex items-center gap-1 text-2xs mono text-quiet shrink-0">
                  <Clock className="w-3 h-3" />
                  {plugin.cron}
                </span>
              ) : null}
              {manifest.authorUrl ? (
                <a
                  href={manifest.authorUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-0.5 text-2xs text-quiet hover:text-ink no-underline shrink-0"
                >
                  {manifest.author}
                  <ExternalLink className="w-2.5 h-2.5" />
                </a>
              ) : (
                <span className="text-2xs text-quiet shrink-0">{manifest.author}</span>
              )}
            </div>
          </div>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          <Switch
            checked={plugin.enabled}
            disabled={busy || readOnly}
            aria-label={`启用 ${manifest.name}`}
            onChange={(next) => onToggle(plugin, next)}
          />
        </div>
      </div>

      <div className="pt-1 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
        <div className="text-2xs text-quiet tabular whitespace-nowrap truncate">
          {hasValidTimestamp(plugin.lastRunAt) ? (
            <span>
              运行于 {formatDateTime(plugin.lastRunAt)}
              {plugin.lastRunDurationMs ? ` (${plugin.lastRunDurationMs}ms)` : ''}
            </span>
          ) : (
            <span>安装于 {formatDateTime(plugin.installedAt)}</span>
          )}
        </div>

        <div className="flex items-center justify-end sm:justify-start gap-1.5 flex-nowrap overflow-x-auto no-scrollbar max-w-full">
          {total > 1 ? (
            <div className="inline-flex items-center gap-0.5 shrink-0">
              <Button
                size="icon-xs"
                variant="ghost"
                disabled={index === 0 || busy || readOnly}
                tooltip="上移编译顺序"
                aria-label="上移顺序"
                onClick={() => onMove(plugin.id, -1)}
              >
                <ArrowUp className="w-3.5 h-3.5" />
              </Button>
              <Button
                size="icon-xs"
                variant="ghost"
                disabled={index === total - 1 || busy || readOnly}
                tooltip="下移编译顺序"
                aria-label="下移顺序"
                onClick={() => onMove(plugin.id, 1)}
              >
                <ArrowDown className="w-3.5 h-3.5" />
              </Button>
            </div>
          ) : null}

          {hasView ? (
            <Button size="xs" variant="secondary" className="shrink-0" onClick={() => onOpenView(plugin)}>
              <BarChart3 className="w-3.5 h-3.5" />
              状态页
            </Button>
          ) : null}

          {hasRunnable ? (
            <Button
              size="xs"
              variant="secondary"
              className="shrink-0"
              disabled={busy || readOnly}
              onClick={() => onRunQuickAction(plugin)}
            >
              <Play className="w-3.5 h-3.5" />
              {manifest.capabilities.includes('notify') && !manifest.capabilities.includes('action')
                ? '测试通知'
                : '运行'}
            </Button>
          ) : null}

          <Button size="xs" variant="secondary" className="shrink-0" onClick={() => onConfigure(plugin)}>
            <Settings2 className="w-3.5 h-3.5" />
            配置
          </Button>

          <Button
            size="icon-xs"
            variant="ghost"
            className="shrink-0"
            tooltip="运行日志"
            aria-label="运行日志"
            onClick={() => onOpenLogs(plugin)}
          >
            <ScrollText className="w-3.5 h-3.5" />
          </Button>

          {plugin.hasUpdate ? (
            <Button
              size="xs"
              variant="primary"
              className="shrink-0"
              disabled={busy || readOnly}
              onClick={() => onUpgrade(plugin)}
            >
              <ArrowUpCircle className="w-3.5 h-3.5" />
              更新
            </Button>
          ) : null}

          <Button
            size="icon-xs"
            variant="ghost"
            disabled={busy || readOnly}
            tooltip="卸载插件"
            aria-label="卸载插件"
            onClick={() => onUninstall(plugin)}
            className="text-st-err-tx shrink-0"
          >
            <Trash2 className="w-3.5 h-3.5" />
          </Button>
        </div>
      </div>
    </Card>
  );
}
