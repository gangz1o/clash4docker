import { ArrowUpRight, Check, Copy, RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { useToast } from '@/context/ToastContext';
import { buildPortItems, extractHost, resolveQuota } from '@/features/overview/overviewHelpers';
import {
  formatBytes,
  formatRelativeTime,
  formatRemainingDays,
  formatUnixDate,
} from '@/lib/format';
import { copyToClipboard } from '@/lib/theme';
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

export function GatewaySpecsPanel({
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
  const [copiedKey, setCopiedKey] = useState('');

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
  const dnsText = runtime?.dnsEnabled ? runtime.dnsEnhancedMode || 'enabled' : 'default';

  const assets = [
    { label: '节点', value: leafNodeCount, target: 'proxies' as NavSection, accent: 'text-brand-ink' },
    { label: '策略组', value: groupCount, target: 'proxies' as NavSection, accent: 'text-st-info-tx' },
    { label: '规则', value: rulesCount, target: 'rules' as NavSection, accent: 'text-ink' },
    { label: '规则集', value: ruleProvidersCount, target: 'rules' as NavSection, accent: 'text-ink' },
  ];

  const handleCopy = async (key: string, value: string) => {
    if (await copyToClipboard(value)) {
      setCopiedKey(key);
      push('ok', '已复制到剪贴板');
      window.setTimeout(() => setCopiedKey(''), 1400);
    }
  };

  return (
    <section className="instrument-panel flex-1 flex flex-col justify-between divide-y divide-line">
      <div className="px-5 py-3.5 space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <div className="min-w-0">
            <div className="flex items-center gap-2 min-w-0">
              <h2 className="text-md font-semibold tracking-[-0.015em] text-ink m-0 truncate">
                {!isLocal
                  ? remoteBackend?.name || '远端 Mihomo 实例'
                  : activeProfile?.name || (readOnly ? '只读本地配置' : '配置与网关')}
              </h2>
              {!isLocal ? <Badge variant="tag" size="xs" tone="info">远端模式</Badge> : null}
            </div>
            <div className="text-xs text-ink-2 tabular mt-0.5 truncate">
              {!isLocal ? (
                <span className="mono">{remoteBackend?.url || '未配置地址'}</span>
              ) : (
                <>
                  更新于 {formatRelativeTime(activeProfile?.updatedAt)}
                  {activeProfile?.cron ? (
                    <span className="text-quiet mono"> · {activeProfile.cron}</span>
                  ) : null}
                </>
              )}
            </div>
          </div>

          {isLocal ? (
            <div className="flex items-center gap-2.5 shrink-0">
              {!readOnly && activeProfile?.type === 'subscription' ? (
                <button
                  type="button"
                  disabled={busyRefresh}
                  onClick={onRefreshSub}
                  className="inline-flex items-center gap-1 text-xs font-medium text-ink hover:text-brand-ink bg-transparent border-0 p-0 cursor-pointer disabled:opacity-40"
                >
                  <RefreshCw className={`w-3 h-3 ${busyRefresh ? 'animate-spin' : ''}`} />
                  更新
                </button>
              ) : null}
              <button
                type="button"
                onClick={() => onNavigate('profiles')}
                className="inline-flex items-center gap-0.5 text-xs font-medium text-brand-ink hover:underline bg-transparent border-0 p-0 cursor-pointer"
              >
                订阅
                <ArrowUpRight className="w-3.5 h-3.5" />
              </button>
            </div>
          ) : null}
        </div>

        {quota ? (
          <div className="space-y-1.5 pt-0.5">
            <div className="flex items-center justify-between text-xs tabular">
              <span className="text-ink font-medium">
                剩余 {formatBytes(remaining)}
                <span className="text-quiet font-normal"> / {formatBytes(quota.total)}</span>
              </span>
              <Badge variant="tag" size="xs" tone={expireTone}>
                {expireMeta.label} · {formatUnixDate(quota.expire)}
              </Badge>
            </div>
            <div className="h-1.5 rounded-full bg-well overflow-hidden">
              <div
                className="h-full rounded-full"
                style={{ width: `${pct}%`, background: pct > 85 ? 'var(--st-err-dot)' : 'var(--brand)' }}
              />
            </div>
          </div>
        ) : null}
      </div>

      <div className="grid grid-cols-4 divide-x divide-line">
        {assets.map((item) => (
          <button
            key={item.label}
            type="button"
            onClick={() => onNavigate(item.target)}
            className="px-3.5 py-3 text-left bg-transparent hover:bg-shell border-0 cursor-pointer transition-colors"
          >
            <div className="text-xs font-medium text-ink-2">{item.label}</div>
            <div className={`text-lg font-semibold tabular mt-0.5 ${item.accent}`}>{item.value}</div>
          </button>
        ))}
      </div>

      <div className="px-5 py-3.5 space-y-2.5">
        <div className="flex flex-wrap items-center gap-1.5">
          <Badge variant="tag" size="xs" tone={allowLan ? 'ok' : 'mute'}>
            LAN {allowLan ? '开放' : allowLan === false ? '仅本机' : '--'}
          </Badge>
          <Badge
            variant="tag"
            size="xs"
            tone={tunOn ? 'ok' : 'mute'}
            onClick={isLocal ? onOpenTunSettings : undefined}
            disabled={!isLocal || !onOpenTunSettings}
          >
            TUN {tunOn ? mihomoConfig?.tun?.stack || '开' : '关'}
          </Badge>
          {isLocal ? (
            <Badge variant="tag" size="xs" tone={runtime?.dnsEnabled ? 'info' : 'mute'}>
              DNS {dnsText}
            </Badge>
          ) : null}
          {isLocal && runtime?.snifferEnabled ? (
            <Badge variant="tag" size="xs" tone="ok">Sniffer</Badge>
          ) : null}
          <Badge variant="tag" size="xs" tone={ipv6On ? 'ai' : 'mute'}>
            IPv6 {ipv6On ? 'on' : 'off'}
          </Badge>
          {isLocal && runtime?.proxyAuth ? (
            <Badge variant="tag" size="xs" tone="warn">Auth</Badge>
          ) : null}
        </div>

        {portItems.length > 0 ? (
          <div className="grid grid-cols-2 gap-x-4 gap-y-1.5 pt-2 border-t border-line">
            {portItems.map((item) => (
              <button
                key={item.key}
                type="button"
                onClick={() => void handleCopy(item.key, item.copy)}
                title={`点击复制 ${item.copy}`}
                className="flex items-center justify-between gap-2 py-1 px-1.5 -mx-1.5 rounded-xs bg-transparent hover:bg-well border-0 cursor-pointer text-left transition-colors"
              >
                <span className="text-xs font-medium text-ink-2 shrink-0">{item.label}</span>
                <span className="inline-flex items-center gap-1.5 min-w-0">
                  <span className="text-xs mono font-medium text-ink truncate">{item.display}</span>
                  {copiedKey === item.key ? (
                    <Check className="w-3.5 h-3.5 text-brand-ink shrink-0" />
                  ) : (
                    <Copy className="w-3 h-3 text-quiet shrink-0" />
                  )}
                </span>
              </button>
            ))}
          </div>
        ) : (
          <div className="pt-2 border-t border-line text-xs text-quiet">
            未检测到远端代理端口配置
          </div>
        )}
      </div>
    </section>
  );
}
