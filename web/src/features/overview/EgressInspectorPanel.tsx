import { Check, Copy, Eye, EyeOff, RefreshCw } from 'lucide-react';
import { memo, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Skeleton } from '@/components/ui/Skeleton';
import { useToast } from '@/context/ToastContext';
import {
  FlagCircle,
  formatIpLocation,
  MASK_IP_KEY,
  readMaskPref,
} from '@/features/overview/EgressFlag';
import { EgressPuritySection } from '@/features/overview/EgressPuritySection';
import { formatRelativeTime, maskIP } from '@/lib/format';
import { copyToClipboard } from '@/lib/theme';
import type { EgressReport, PurityReport } from '@/types/network';

interface EgressInspectorPanelProps {
  isLocal: boolean;
  proxyRunning: boolean;
  egress: EgressReport | null;
  loadingEgress: boolean;
  purity: PurityReport | null;
  loadingPurity: boolean;
  onRefreshEgress: () => void;
  onCheckPurity: (force: boolean) => void;
}

export const EgressInspectorPanel = memo(function EgressInspectorPanel({
  isLocal,
  proxyRunning,
  egress,
  loadingEgress,
  purity,
  loadingPurity,
  onRefreshEgress,
  onCheckPurity,
}: EgressInspectorPanelProps) {
  const { push } = useToast();
  const [masked, setMasked] = useState<boolean>(readMaskPref);
  const [copied, setCopied] = useState('');

  const toggleMask = () => {
    setMasked((prev) => {
      const next = !prev;
      try { localStorage.setItem(MASK_IP_KEY, next ? '1' : '0'); } catch { /* ignore */ }
      return next;
    });
  };

  const copyIP = async (ip: string) => {
    if (await copyToClipboard(ip)) {
      setCopied(ip);
      push('ok', `已复制 ${ip}`);
      window.setTimeout(() => setCopied(''), 1200);
    }
  };

  const proxyV4 = egress?.proxy.ipv4 ?? null;
  const proxyV6 = egress?.proxy.ipv6 ?? null;
  const proxyMain = proxyV4 ?? proxyV6;
  const directV4 = egress?.direct.ipv4 ?? null;
  const directV6 = egress?.direct.ipv6 ?? null;
  const directMain = directV4 ?? directV6;

  const stackMatrix = [
    { label: '代理 IPv4', ok: Boolean(proxyV4) },
    { label: '代理 IPv6', ok: Boolean(proxyV6) },
    { label: '直连 IPv4', ok: Boolean(directV4) },
    { label: '直连 IPv6', ok: Boolean(directV6) },
  ];

  return (
    <section className="instrument-panel flex-1 flex flex-col divide-y divide-line">
      <div className="px-4 sm:px-5 py-3.5 flex items-center justify-between gap-2">
        <div className="min-w-0">
          <h2 className="text-md font-semibold tracking-[-0.015em] text-ink m-0">出口身份</h2>
          {isLocal && egress?.checkedAt ? (
            <div className="text-2xs text-quiet tabular mt-0.5">
              服务端双路实测 · {formatRelativeTime(egress.checkedAt)}
            </div>
          ) : null}
        </div>

        {isLocal ? (
          <div className="flex items-center gap-1">
            <Button
              size="icon-xs"
              variant="ghost"
              onClick={toggleMask}
              tooltip={masked ? '显示完整 IP' : '脱敏隐藏 IP'}
              aria-label={masked ? '显示完整 IP' : '脱敏隐藏 IP'}
            >
              {masked ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
            </Button>
            <Button
              size="icon-xs"
              variant="ghost"
              disabled={loadingEgress}
              onClick={onRefreshEgress}
              tooltip="刷新出口探测"
              aria-label="刷新出口探测"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${loadingEgress ? 'animate-spin' : ''}`} />
            </Button>
          </div>
        ) : null}
      </div>

      {!isLocal ? (
        <div className="px-4 sm:px-5 py-8 text-sm text-quiet flex-1">
          远端 Mihomo 实例不支持由本机容器代测出口 IP，请切回「本机 Mihomo」查看双路 GeoIP 与纯净度。
        </div>
      ) : (
        <>
          <div className="px-4 sm:px-5 py-4 space-y-3 egress-hero-band">
            <div className="flex items-center justify-between gap-2">
              <Badge variant="tag" size="xs" tone="ok">代理出口</Badge>
              {proxyMain?.latencyMs ? (
                <span className="text-xs mono text-ink-2">
                  {proxyMain.latencyMs} ms · <span className="text-quiet">{proxyMain.source}</span>
                </span>
              ) : null}
            </div>

            {loadingEgress && !proxyMain ? (
              <div className="space-y-2 py-1">
                <Skeleton className="h-7 w-48" />
                <Skeleton className="h-4 w-56" />
              </div>
            ) : proxyMain ? (
              <div className="space-y-2.5">
                <div className="flex items-center gap-3 min-w-0">
                  <FlagCircle code={proxyMain.countryCode} size="md" />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1">
                      <span className="text-md sm:text-lg font-semibold mono tracking-[-0.02em] text-ink truncate">
                        {masked ? maskIP(proxyMain.ip) : proxyMain.ip}
                      </span>
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        onClick={() => void copyIP(proxyMain.ip)}
                        aria-label="复制代理 IP"
                        tooltip="复制代理 IP"
                        className="h-6 w-6"
                      >
                        {copied === proxyMain.ip ? (
                          <Check className="w-3.5 h-3.5 text-brand-ink" />
                        ) : (
                          <Copy className="w-3.5 h-3.5" />
                        )}
                      </Button>
                    </div>
                    <div className="text-sm font-medium text-ink truncate mt-0.5">
                      {formatIpLocation(proxyMain) || '未知地区'}
                    </div>
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-1.5 text-xs">
                  {proxyMain.asn ? (
                    <Badge variant="tag" size="xs" tone="info">{proxyMain.asn}</Badge>
                  ) : null}
                  {proxyMain.org ? (
                    <span className="text-ink-2 font-medium truncate">{proxyMain.org}</span>
                  ) : null}
                </div>

                {proxyV4 && proxyV6 ? (
                  <div className="flex items-center justify-between gap-2 pt-2 border-t border-line text-xs">
                    <Badge variant="tag" size="xs" tone="ai">IPv6</Badge>
                    <div className="flex items-center gap-1 min-w-0">
                      <span className="mono font-medium text-ink truncate">
                        {masked ? maskIP(proxyV6.ip) : proxyV6.ip}
                      </span>
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        onClick={() => void copyIP(proxyV6.ip)}
                        aria-label="复制代理 IPv6"
                        tooltip="复制代理 IPv6"
                        className="h-5 w-5"
                      >
                        {copied === proxyV6.ip ? (
                          <Check className="w-3 h-3 text-brand-ink" />
                        ) : (
                          <Copy className="w-3 h-3" />
                        )}
                      </Button>
                    </div>
                  </div>
                ) : null}
              </div>
            ) : (
              <div className="text-sm text-st-warn-tx font-medium py-1">
                {proxyRunning ? '代理出口探测超时，请检查节点后重试' : '代理服务已关闭'}
              </div>
            )}
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-4 bg-shell">
            {stackMatrix.map((item, idx) => (
              <div
                key={item.label}
                className={`px-2.5 py-2 text-center border-line ${
                  idx % 2 === 0 ? 'border-r' : 'sm:border-r'
                } ${idx < 2 ? 'border-b sm:border-b-0' : ''} ${idx === 3 ? 'sm:border-r-0' : ''}`}
              >
                <div className="text-2xs text-quiet truncate">{item.label}</div>
                <div
                  className={`text-xs font-medium mt-0.5 ${
                    item.ok ? 'text-brand-ink' : 'text-faint'
                  }`}
                >
                  {item.ok ? '已连通' : '无'}
                </div>
              </div>
            ))}
          </div>

          <div className="px-4 sm:px-5 py-3.5 space-y-2">
            <div className="flex items-center justify-between">
              <Badge variant="tag" size="xs" tone="info">直连基线</Badge>
              <span className="text-2xs text-quiet">容器宿主机</span>
            </div>
            {directMain ? (
              <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-1 sm:gap-2 min-w-0">
                <div className="flex items-center gap-2 min-w-0">
                  <FlagCircle code={directMain.countryCode} size="sm" />
                  <span className="text-sm sm:text-base font-medium mono text-ink truncate">
                    {masked ? maskIP(directMain.ip) : directMain.ip}
                  </span>
                </div>
                <span className="text-xs font-medium text-ink-2 truncate sm:text-right pl-7 sm:pl-0">
                  {[directMain.region || directMain.country, directMain.city, directMain.org]
                    .filter(Boolean)
                    .join(' ')}
                </span>
              </div>
            ) : (
              <div className="text-xs text-quiet">
                {loadingEgress ? '探测中...' : '未检测到直连 IP'}
              </div>
            )}
          </div>

          <EgressPuritySection
            assessment={egress?.assessment}
            purity={purity}
            loadingPurity={loadingPurity}
            canCheck={Boolean(proxyMain || directMain)}
            onCheckPurity={onCheckPurity}
          />
        </>
      )}
    </section>
  );
});
