import { ArrowUpCircle, Check, Download, ExternalLink, ShieldCheck } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { pluginIconUrl, pluginsApi } from '@/api/plugins';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Skeleton } from '@/components/ui/Skeleton';
import { PluginAvatar } from '@/features/plugins/PluginAvatar';
import {
  PERMISSION_META,
  TRUST_META,
  formatDownloads,
  formatShortDate,
  parseSimpleMarkdown,
} from '@/features/plugins/pluginMeta';
import type { MarketDetailResult, MarketPluginItem } from '@/types/plugins';

interface PluginDetailDrawerProps {
  item: MarketPluginItem | null;
  busy: boolean;
  readOnly: boolean;
  onClose: () => void;
  onInstall: (item: MarketPluginItem) => void;
  onUpgrade: (item: MarketPluginItem) => void;
}

type DetailTab = 'readme' | 'history' | 'source';

export function PluginDetailDrawer({
  item,
  busy,
  readOnly,
  onClose,
  onInstall,
  onUpgrade,
}: PluginDetailDrawerProps) {
  const [tab, setTab] = useState<DetailTab>('readme');
  const [detail, setDetail] = useState<MarketDetailResult | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!item) {
      setDetail(null);
      return;
    }
    setTab('readme');
    let cancelled = false;
    setLoading(true);
    pluginsApi
      .marketDetail(item.repoId, item.id)
      .then((res) => { if (!cancelled) setDetail(res); })
      .catch(() => { if (!cancelled) setDetail(null); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [item]);

  const manifest = item?.manifest;
  const trust = item ? (TRUST_META[item.repoTrust] ?? TRUST_META.custom) : TRUST_META.custom;
  const iconSrc =
    item && item.iconPath
      ? pluginIconUrl({
          id: item.installed ? item.id : undefined,
          repoUrl: item.repoUrl,
          branch: item.repoBranch,
          iconPath: item.iconPath,
        })
      : null;

  const historyEntries = useMemo(
    () => Object.entries(manifest?.history ?? {}).sort(([a], [b]) => b.localeCompare(a, undefined, { numeric: true })),
    [manifest?.history],
  );
  const mdBlocks = useMemo(
    () => parseSimpleMarkdown(detail?.readme || manifest?.description || ''),
    [detail?.readme, manifest?.description],
  );

  return (
    <InspectorDrawer
      open={item !== null}
      title={manifest?.name ?? '插件详情'}
      subtitle={item ? `${item.id} · v${manifest?.version} · ${item.repoName}` : undefined}
      onClose={onClose}
      footer={
        item ? (
          <>
            {manifest?.homepage ? (
              <a
                href={manifest.homepage}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 text-xs text-quiet hover:text-ink mr-auto no-underline whitespace-nowrap shrink-0"
              >
                <ExternalLink className="w-3.5 h-3.5" />
                项目主页
              </a>
            ) : null}
            <Button variant="secondary" size="sm" onClick={onClose}>
              关闭
            </Button>
            {item.installed ? (
              item.hasUpdate ? (
                <Button size="sm" variant="primary" disabled={busy || readOnly} onClick={() => onUpgrade(item)}>
                  <ArrowUpCircle className="w-3.5 h-3.5" />
                  {busy ? '升级中...' : `升级到 v${manifest?.version}`}
                </Button>
              ) : (
                <Button size="sm" variant="secondary" disabled>
                  <Check className="w-3.5 h-3.5 text-st-ok-tx" />
                  已安装
                </Button>
              )
            ) : (
              <Button size="sm" variant="primary" disabled={busy || readOnly} onClick={() => onInstall(item)}>
                <Download className="w-3.5 h-3.5" />
                {busy ? '安装中...' : '安装'}
              </Button>
            )}
          </>
        ) : null
      }
    >
      {item && manifest ? (
        <div className="space-y-4">
          <div className="flex items-start gap-3.5">
            <PluginAvatar name={manifest.name} src={iconSrc} size="lg" />
            <div className="min-w-0 flex-1 space-y-1.5">
              <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
                <Badge tone={trust.tone} size="xs" className="shrink-0">
                  {trust.label}
                </Badge>
                <Badge tone="mute" size="xs" className="shrink-0">
                  v{manifest.version}
                </Badge>
                {item.downloads > 0 ? (
                  <Badge tone="info" size="xs" className="shrink-0">
                    下载 {formatDownloads(item.downloads)}
                  </Badge>
                ) : null}
              </div>
              <div className="text-xs text-quiet flex items-center gap-3 flex-nowrap overflow-x-auto no-scrollbar whitespace-nowrap">
                <span className="shrink-0">
                  作者：
                  {manifest.authorUrl ? (
                    <a
                      href={manifest.authorUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="text-ink hover:text-brand underline ml-0.5"
                    >
                      {manifest.author}
                    </a>
                  ) : (
                    <span className="text-ink ml-0.5">{manifest.author}</span>
                  )}
                </span>
                {item.updatedAt ? <span className="shrink-0">更新：{formatShortDate(item.updatedAt)}</span> : null}
              </div>
            </div>
          </div>

          <div className="rounded-card bg-well p-3.5 space-y-2">
            <div className="text-xs font-medium text-ink flex items-center gap-1.5">
              <ShieldCheck className="w-3.5 h-3.5 text-brand" />
              权限声明
            </div>
            {(manifest.permissions?.length ?? 0) === 0 ? (
              <p className="text-xs text-st-ok-tx m-0">零网络权限（离线沙箱）</p>
            ) : (
              <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
                {manifest.permissions!.map((p) => {
                  const meta = PERMISSION_META[p];
                  return (
                    <Badge
                      key={p}
                      tone={meta?.highRisk ? 'warn' : 'info'}
                      size="xs"
                      tooltip={meta?.description}
                      className="shrink-0"
                    >
                      {meta?.label ?? p}
                    </Badge>
                  );
                })}
              </div>
            )}
          </div>

          <SegmentedControl
            soft
            fullWidth
            value={tab}
            onChange={setTab}
            options={[
              { value: 'readme', label: '说明文档' },
              { value: 'history', label: `更新日志 (${historyEntries.length})` },
              { value: 'source', label: '源码审查' },
            ]}
          />

          {loading ? (
            <div className="space-y-2.5">
              <Skeleton className="h-4 w-40" />
              <Skeleton className="h-24 w-full" />
            </div>
          ) : tab === 'readme' ? (
            <div className="space-y-2.5 text-xs text-ink-2 leading-relaxed">
              {mdBlocks.map((b, i) => {
                if (b.type === 'h1') return <h3 key={i} className="text-base font-semibold text-ink m-0 pt-1">{b.text}</h3>;
                if (b.type === 'h2') return <h4 key={i} className="text-sm font-semibold text-ink m-0 pt-1">{b.text}</h4>;
                if (b.type === 'h3') return <h5 key={i} className="text-xs font-semibold text-ink m-0 pt-1">{b.text}</h5>;
                if (b.type === 'ul') {
                  return (
                    <ul key={i} className="list-disc pl-4 space-y-1 m-0">
                      {(b.items ?? []).map((li, j) => (
                        <li key={j}>{li}</li>
                      ))}
                    </ul>
                  );
                }
                if (b.type === 'code') {
                  return (
                    <pre key={i} className="rounded-card bg-well p-3 text-2xs mono overflow-x-auto m-0">
                      {b.text}
                    </pre>
                  );
                }
                return <p key={i} className="m-0">{b.text}</p>;
              })}
            </div>
          ) : tab === 'history' ? (
            historyEntries.length === 0 ? (
              <p className="text-xs text-quiet">暂无更新日志</p>
            ) : (
              <div className="space-y-2">
                {historyEntries.map(([ver, note]) => (
                  <div key={ver} className="rounded-card bg-well px-3.5 py-2.5 space-y-0.5">
                    <div className="text-xs font-semibold mono text-ink">v{ver}</div>
                    <p className="text-xs text-ink-2 m-0">{note}</p>
                  </div>
                ))}
              </div>
            )
          ) : (
            <pre className="rounded-card bg-well p-3.5 text-2xs mono text-ink overflow-x-auto max-h-[380px] overflow-y-auto overscroll-contain m-0">
              {detail?.source || '// 暂无源码'}
            </pre>
          )}
        </div>
      ) : null}
    </InspectorDrawer>
  );
}
