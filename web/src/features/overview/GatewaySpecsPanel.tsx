import { ArrowUpRight, Check, Copy, RefreshCw } from 'lucide-react';
import { memo } from 'react';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Tooltip } from '@/components/ui/Tooltip';
import { useToast } from '@/context/ToastContext';
import { buildPortItems, extractHost, resolveQuota } from '@/features/overview/overviewHelpers';
import { useCopyFeedback } from '@/hooks/useCopyFeedback';
import {
  formatBytes,
  formatRelativeTime,
  formatRemainingDays,
  formatUnixDate,
} from '@/lib/format';
import type {
  BackendSummary,
  EffectivePorts,
  NavSection,
  Profile,
  RuntimeSummary,
} from '@/types/glash';
import type { MihomoConfig, ProxyProvider } from '@/types/mihomo';

interface GatewaySpecsPanelProps {
  activeProfile?: Profile | null;
  readOnly: boolean;
  isLocal: boolean;
  remoteBackend?: BackendSummary | null;
  proxyProviders: ProxyProvider[];
  leafNodeCount: number;
  groupCount: number;
  rulesCount: number;
  ruleProvidersCount: number;
  busyRefresh: boolean;
  onRefreshSub: () => void;
  ports: EffectivePorts;
  runtime?: RuntimeSummary;
  mihomoConfig: MihomoConfig | null;
  onNavigate: (section: NavSection) => void;
  onOpenTunSettings?: () => void;
}

export const GatewaySpecsPanel = memo(function GatewaySpecsPanel({
  activeProfile,
  readOnly,
  isLocal,
  remoteBackend,
  proxyProviders,
  leafNodeCount,
  groupCount,
  rulesCount,
  ruleProvidersCount,
  busyRefresh,
  onRefreshSub,
  ports,
  runtime,
  mihomoConfig,
  onNavigate,
  onOpenTunSettings,
}: GatewaySpecsPanelProps) {
  const { push } = useToast();
  const { copiedKey, copy } = useCopyFeedback(1400);

  const host = isLocal ? window.location.hostname || '127.0.0.1' : extractHost(remoteBackend?.url);
  const portItems = buildPortItems(
    host,
    isLocal ? ports.mixed : mihomoConfig?.['mixed-port'] || 0,
    isLocal ? ports.http : mihomoConfig?.port || 0,
    isLocal ? ports.socks : mihomoConfig?.['socks-port'] || 0,
  );

  const quota = isLocal
    ? resolveQuota(activeProfile, proxyProviders)
    : resolveQuota(null, proxyProviders);
  const used = quota ? quota.upload + quota.download : 0;
  const remaining = quota ? Math.max(0, quota.total - used) : 0;
  const pct =
    quota && quota.total > 0 ? Math.min(100, Math.round((used / quota.total) * 100)) : 0;
  const expireMeta = formatRemainingDays(quota?.expire);
  const expireTone: BadgeTone =
    expireMeta.tone === 'err' ? 'err' : expireMeta.tone === 'warn' ? 'warn' : 'ok';

  const allowLan = mihomoConfig?.['allow-lan'];
  const tunOn = Boolean(mihomoConfig?.tun?.enable);
  const ipv6On = Boolean(mihomoConfig?.ipv6);
  const dnsText = runtime?.dnsEnabled ? runtime.dnsEnhancedMode || 'on' : 'default';

  const assets = [
    { label: '节点', value: leafNodeCount, target: 'proxies' as NavSection, accent: 'text-brand-ink' },
    { label: '策略组', value: groupCount, target: 'proxies' as NavSection, accent: 'text-st-info-tx' },
    { label: '规则', value: rulesCount, target: 'rules' as NavSection, accent: 'text-ink' },
    { label: '规则集', value: ruleProvidersCount, target: 'rules' as NavSection, accent: 'text-ink' },
  ];

  const handleCopy = async (key: string, value: string) => {
    if (await copy(value, key)) {
      push('ok', '已复制');
    }
  };

  return (
    <section className="bg-card rounded-panel shadow-card p-4 sm:p-5 flex-1 flex flex-col justify-between gap-4">
      <div className="space-y-3">
        <div className="flex items-center justify-between gap-2">
          <div className="min-w-0">
            <div className="flex items-center gap-2 min-w-0">
              <h2 className="text-md font-semibold tracking-[-0.015em] text-ink m-0 truncate">
                {!isLocal
                  ? remoteBackend?.name || '远端实例'
                  : activeProfile?.name || (readOnly ? '只读配置' : '配置与网关')}
              </h2>
              {!isLocal ? <Badge variant="tag" size="xs" tone="info">远端</Badge> : null}
            </div>
            {!isLocal && remoteBackend?.url ? (
              <div className="text-2xs mono text-quiet truncate mt-0.5">{remoteBackend.url}</div>
            ) : activeProfile ? (
              <div className="text-2xs text-quiet tabular truncate mt-0.5">
                {formatRelativeTime(activeProfile.updatedAt)}
                {activeProfile.cron ? ` · ${activeProfile.cron}` : ''}
              </div>
            ) : null}
          </div>

          {isLocal ? (
            <div className="flex items-center gap-1 shrink-0">
              {!readOnly && activeProfile?.type === 'subscription' ? (
                <Button size="xs" variant="ghost" disabled={busyRefresh} onClick={onRefreshSub}>
                  <RefreshCw className={`w-3 h-3 ${busyRefresh ? 'animate-spin' : ''}`} />
                  更新
                </Button>
              ) : null}
              <Button size="xs" variant="ghost" onClick={() => onNavigate('profiles')} className="text-brand-ink hover:text-brand-ink">
                订阅
                <ArrowUpRight className="w-3.5 h-3.5" />
              </Button>
            </div>
          ) : null}
        </div>

        {quota ? (
          <div className="space-y-1.5">
            <div className="flex items-center justify-between gap-2 text-xs tabular">
              <span className="text-ink font-medium whitespace-nowrap truncate">
                剩余 {formatBytes(remaining)}
                <span className="text-quiet font-normal"> / {formatBytes(quota.total)}</span>
              </span>
              <Badge variant="tag" size="xs" tone={expireTone} className="whitespace-nowrap shrink-0">
                {expireMeta.label} · {formatUnixDate(quota.expire)}
              </Badge>
            </div>
            <div className="h-1.5 rounded-pill bg-well overflow-hidden">
              <div
                className="h-full rounded-pill"
                style={{ width: `${pct}%`, background: pct > 85 ? 'var(--st-err-dot)' : 'var(--brand)' }}
              />
            </div>
          </div>
        ) : null}
      </div>

      <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
        {assets.map((item) => (
          <button
            key={item.label}
            type="button"
            onClick={() => onNavigate(item.target)}
            className="px-2.5 py-2.5 rounded-card bg-well hover:bg-well-hover text-left border-0 cursor-pointer transition-colors"
          >
            <div className="text-2xs text-quiet">{item.label}</div>
            <div className={`text-md sm:text-lg font-semibold tabular mt-0.5 ${item.accent}`}>{item.value}</div>
          </button>
        ))}
      </div>

      <div className="space-y-3">
        <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
          <Badge variant="tag" size="xs" tone={allowLan ? 'ok' : 'mute'} className="whitespace-nowrap shrink-0">
            LAN {allowLan ? '开放' : allowLan === false ? '本机' : '--'}
          </Badge>
          <Badge
            variant="tag"
            size="xs"
            tone={tunOn ? 'ok' : 'mute'}
            className="whitespace-nowrap shrink-0"
            onClick={isLocal ? onOpenTunSettings : undefined}
            disabled={!isLocal || !onOpenTunSettings}
          >
            TUN {tunOn ? mihomoConfig?.tun?.stack || '开' : '关'}
          </Badge>
          {isLocal ? (
            <Badge variant="tag" size="xs" tone={runtime?.dnsEnabled ? 'info' : 'mute'} className="whitespace-nowrap shrink-0">
              DNS {dnsText}
            </Badge>
          ) : null}
          {isLocal && runtime?.snifferEnabled ? (
            <Badge variant="tag" size="xs" tone="ok" className="whitespace-nowrap shrink-0">Sniffer</Badge>
          ) : null}
          <Badge variant="tag" size="xs" tone={ipv6On ? 'ai' : 'mute'} className="whitespace-nowrap shrink-0">
            IPv6 {ipv6On ? 'on' : 'off'}
          </Badge>
          {isLocal && runtime?.proxyAuth ? (
            <Badge variant="tag" size="xs" tone="warn" className="whitespace-nowrap shrink-0">Auth</Badge>
          ) : null}
        </div>

        {portItems.length > 0 ? (
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
            {portItems.map((item) => (
              <Tooltip key={item.key} content={`复制 ${item.copy}`}>
                <button
                  type="button"
                  onClick={() => void handleCopy(item.key, item.copy)}
                  className="flex items-center justify-between gap-2 px-3 py-2 rounded-card bg-well hover:bg-well-hover border-0 cursor-pointer text-left transition-colors"
                >
                  <span className="text-xs font-medium text-quiet shrink-0">{item.label}</span>
                  <span className="inline-flex items-center gap-1.5 min-w-0">
                    <span className="text-xs mono font-medium text-ink truncate">{item.display}</span>
                    {copiedKey === item.key ? (
                      <Check className="w-3.5 h-3.5 text-brand-ink shrink-0" />
                    ) : (
                      <Copy className="w-3 h-3 text-quiet shrink-0" />
                    )}
                  </span>
                </button>
              </Tooltip>
            ))}
          </div>
        ) : (
          <div className="text-xs text-quiet">--</div>
        )}
      </div>
    </section>
  );
});
