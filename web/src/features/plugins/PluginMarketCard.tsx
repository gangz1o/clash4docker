import { ArrowUpCircle, Check, Download, ExternalLink, ShieldCheck, ShieldAlert } from 'lucide-react';
import { memo } from 'react';
import { pluginIconUrl } from '@/api/plugins';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Tooltip } from '@/components/ui/Tooltip';
import { PluginAvatar } from '@/features/plugins/PluginAvatar';
import {
  CAPABILITY_META,
  TRUST_META,
  formatDownloads,
  isHighRiskPermission,
} from '@/features/plugins/pluginMeta';
import type { MarketPluginItem } from '@/types/plugins';

interface PluginMarketCardProps {
  item: MarketPluginItem;
  busy: boolean;
  readOnly: boolean;
  statsEnabled: boolean;
  onSelect: (item: MarketPluginItem) => void;
  onInstall: (item: MarketPluginItem) => void;
  onUpgrade: (item: MarketPluginItem) => void;
}

export const PluginMarketCard = memo(function PluginMarketCard({
  item,
  busy,
  readOnly,
  statsEnabled,
  onSelect,
  onInstall,
  onUpgrade,
}: PluginMarketCardProps) {
  const { manifest } = item;
  const trust = TRUST_META[item.repoTrust] ?? TRUST_META.custom;
  const iconSrc = item.iconPath
    ? pluginIconUrl({
        id: item.installed ? item.id : undefined,
        repoUrl: item.repoUrl,
        branch: item.repoBranch,
        iconPath: item.iconPath,
      })
    : null;

  const perms = manifest.permissions ?? [];
  const hasHighRisk = perms.some(isHighRiskPermission);

  return (
    <Card className="p-4 flex flex-col justify-between gap-3.5 hover:shadow-card-hover transition-shadow">
      <div className="space-y-2.5">
        <div className="flex items-start gap-3">
          <button
            type="button"
            onClick={() => onSelect(item)}
            className="p-0 border-0 bg-transparent cursor-pointer shrink-0"
            aria-label={`查看 ${manifest.name} 详情`}
          >
            <PluginAvatar name={manifest.name} src={iconSrc} size="md" />
          </button>

          <div className="min-w-0 flex-1">
            <div className="flex items-center justify-between gap-1.5 min-w-0">
              <button
                type="button"
                onClick={() => onSelect(item)}
                className="text-sm font-semibold text-ink hover:text-brand transition-colors text-left truncate bg-transparent border-0 p-0 cursor-pointer min-w-0 flex-1"
              >
                {manifest.name}
              </button>
              <Badge tone={trust.tone} size="xs" className="shrink-0">
                {trust.label}
              </Badge>
            </div>
            <div className="flex items-center gap-2 mt-0.5 text-2xs text-quiet mono flex-nowrap overflow-x-auto no-scrollbar whitespace-nowrap">
              <span className="shrink-0">v{manifest.version}</span>
              {perms.length === 0 ? (
                <Tooltip content="离线编译沙箱，零网络权限">
                  <span className="inline-flex items-center gap-0.5 text-st-ok-tx shrink-0">
                    <ShieldCheck className="w-3 h-3" />
                    零权限
                  </span>
                </Tooltip>
              ) : hasHighRisk ? (
                <Tooltip content={`${perms.length} 项权限（含高敏感）`}>
                  <span className="inline-flex items-center gap-0.5 text-st-warn-tx shrink-0">
                    <ShieldAlert className="w-3 h-3" />
                    {perms.length} 项权限
                  </span>
                </Tooltip>
              ) : (
                <span className="shrink-0">{perms.length} 项权限</span>
              )}
            </div>
          </div>
        </div>

        <p
          onClick={() => onSelect(item)}
          className="text-xs text-ink-2 leading-relaxed line-clamp-2 m-0 cursor-pointer min-h-[2.4rem]"
        >
          {manifest.description || '暂无简介'}
        </p>

        <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
          {manifest.capabilities.slice(0, 3).map((cap) => {
            const meta = CAPABILITY_META[cap];
            return (
              <Badge key={cap} tone={meta?.tone ?? 'mute'} variant="tag" size="xs" className="shrink-0">
                {meta?.label ?? cap}
              </Badge>
            );
          })}
          {(manifest.labels ?? []).slice(0, 3).map((lb) => (
            <Badge key={lb} tone="mute" variant="tag" size="xs" className="shrink-0">
              {lb}
            </Badge>
          ))}
        </div>
      </div>

      <div className="pt-1 flex items-center justify-between gap-2">
        <div className="flex items-center gap-2.5 min-w-0 text-xs text-quiet">
          {manifest.authorUrl ? (
            <a
              href={manifest.authorUrl}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 text-quiet hover:text-ink truncate max-w-[120px] no-underline"
            >
              <span className="truncate">{manifest.author}</span>
              <ExternalLink className="w-3 h-3 shrink-0 opacity-70" />
            </a>
          ) : (
            <span className="truncate max-w-[120px]">{manifest.author}</span>
          )}

          {statsEnabled || item.downloads > 0 ? (
            <Tooltip content={`下载 ${item.downloads.toLocaleString()} 次`}>
              <span className="inline-flex items-center gap-1 text-2xs mono tabular text-quiet shrink-0">
                <Download className="w-3 h-3" />
                {formatDownloads(item.downloads)}
              </span>
            </Tooltip>
          ) : null}
        </div>

        <div className="shrink-0">
          {item.installed ? (
            item.hasUpdate ? (
              <Button
                size="xs"
                variant="primary"
                disabled={busy || readOnly}
                onClick={() => onUpgrade(item)}
              >
                <ArrowUpCircle className="w-3.5 h-3.5" />
                {busy ? '升级中...' : '更新'}
              </Button>
            ) : (
              <Button size="xs" variant="secondary" onClick={() => onSelect(item)}>
                <Check className="w-3.5 h-3.5 text-st-ok-tx" />
                已安装
              </Button>
            )
          ) : (
            <Button
              size="xs"
              variant="primary"
              disabled={busy || readOnly}
              onClick={() => onInstall(item)}
            >
              <Download className="w-3.5 h-3.5" />
              {busy ? '安装中...' : '安装'}
            </Button>
          )}
        </div>
      </div>
    </Card>
  );
});
