import { Check, Copy, Eye, EyeOff, RefreshCw } from 'lucide-react';
import { memo, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Skeleton } from '@/components/ui/Skeleton';
import { useToast } from '@/context/ToastContext';
import { FlagCircle, formatIpLocation } from '@/features/overview/EgressFlag';
import { EgressPuritySection } from '@/features/overview/EgressPuritySection';
import { maskIP } from '@/lib/format';
import { copyToClipboard } from '@/lib/theme';
import type { EgressReport, PurityReport } from '@/types/network';

interface EgressInspectorPanelProps {
  isLocal: boolean;
  proxyRunning: boolean;
  egress: EgressReport | null;
  loadingEgress: boolean;
  purity: PurityReport | null;
  loadingPurity: boolean;
  masked: boolean;
  onToggleMask: () => void;
  onRefreshEgress: () => void;
  onCheckPurity: (force: boolean) => void;
}

function StackDots({ v4, v6 }: { v4: boolean; v6: boolean }) {
  return (
    <span className="inline-flex items-center gap-2 text-2xs mono text-quiet">
      <span className="inline-flex items-center gap-1">
        <span className={`status-dot ${v4 ? 'is-ok' : 'is-mute'}`} />
        v4
      </span>
      <span className="inline-flex items-center gap-1">
        <span className={`status-dot ${v6 ? 'is-ok' : 'is-mute'}`} />
        v6
      </span>
    </span>
  );
}

export const EgressInspectorPanel = memo(function EgressInspectorPanel({
  isLocal,
  proxyRunning,
  egress,
  loadingEgress,
  purity,
  loadingPurity,
  masked,
  onToggleMask,
  onRefreshEgress,
  onCheckPurity,
}: EgressInspectorPanelProps) {
  const { push } = useToast();
  const [copied, setCopied] = useState('');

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

  return (
    <section className="bg-card rounded-panel shadow-card p-4 sm:p-5 flex-1 flex flex-col justify-between gap-3.5">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-md font-semibold tracking-[-0.015em] text-ink m-0">出口 IP</h2>
        {isLocal ? (
          <div className="flex items-center gap-1">
            <Button
              size="icon-xs"
              variant="ghost"
              onClick={onToggleMask}
              tooltip={masked ? '显示完整 IP' : '隐藏 IP'}
              aria-label={masked ? '显示完整 IP' : '隐藏 IP'}
            >
              {masked ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
            </Button>
            <Button
              size="icon-xs"
              variant="ghost"
              disabled={loadingEgress}
              onClick={onRefreshEgress}
              tooltip="刷新探测"
              aria-label="刷新探测"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${loadingEgress ? 'animate-spin' : ''}`} />
            </Button>
          </div>
        ) : null}
      </div>

      {!isLocal ? (
        <div className="py-8 text-xs text-quiet flex-1 grid place-items-center text-center">
          远端实例暂不支持出口探测
        </div>
      ) : (
        <div className="flex-1 flex flex-col justify-between gap-3">
          {/* Proxy Egress */}
          <div className="bg-well rounded-card p-3.5 space-y-2.5">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-brand-ink">代理出口</span>
              <div className="flex items-center gap-2.5">
                {proxyMain?.latencyMs ? (
                  <span className="text-2xs mono text-quiet tabular">{proxyMain.latencyMs}ms</span>
                ) : null}
                <StackDots v4={Boolean(proxyV4)} v6={Boolean(proxyV6)} />
              </div>
            </div>

            {loadingEgress && !proxyMain ? (
              <div className="space-y-2 py-1">
                <Skeleton className="h-6 w-44" />
                <Skeleton className="h-3.5 w-52" />
              </div>
            ) : proxyMain ? (
              <div className="space-y-2">
                <div className="flex items-center gap-3 min-w-0">
                  <FlagCircle code={proxyMain.countryCode} size="md" />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1">
                      <span className="text-base font-semibold mono tracking-[-0.02em] text-ink truncate">
                        {masked ? maskIP(proxyMain.ip) : proxyMain.ip}
                      </span>
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        onClick={() => void copyIP(proxyMain.ip)}
                        aria-label="复制代理 IP"
                        tooltip="复制"
                        className="h-6 w-6"
                      >
                        {copied === proxyMain.ip ? (
                          <Check className="w-3.5 h-3.5 text-brand-ink" />
                        ) : (
                          <Copy className="w-3.5 h-3.5" />
                        )}
                      </Button>
                    </div>
                    <div className="text-xs text-ink-2 truncate mt-0.5">
                      {[formatIpLocation(proxyMain), proxyMain.asn, proxyMain.org]
                        .filter(Boolean)
                        .join(' · ')}
                    </div>
                  </div>
                </div>

                {proxyV4 && proxyV6 ? (
                  <div className="flex items-center justify-between gap-2 text-xs text-ink-2">
                    <span className="mono text-2xs text-quiet shrink-0">IPv6</span>
                    <div className="flex items-center gap-1 min-w-0">
                      <span className="mono text-xs text-ink truncate">
                        {masked ? maskIP(proxyV6.ip) : proxyV6.ip}
                      </span>
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        onClick={() => void copyIP(proxyV6.ip)}
                        aria-label="复制 IPv6"
                        tooltip="复制"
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
              <div className="text-xs text-quiet py-1">
                {proxyRunning ? '探测超时' : '--'}
              </div>
            )}
          </div>

          {/* Direct Egress */}
          <div className="bg-well rounded-card px-3.5 py-2.5 space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-st-info-tx">直连</span>
              <StackDots v4={Boolean(directV4)} v6={Boolean(directV6)} />
            </div>
            {directMain ? (
              <div className="flex items-center justify-between gap-2 min-w-0">
                <div className="flex items-center gap-2 min-w-0">
                  <FlagCircle code={directMain.countryCode} size="sm" />
                  <span className="text-sm font-medium mono text-ink truncate">
                    {masked ? maskIP(directMain.ip) : directMain.ip}
                  </span>
                  <Button
                    size="icon-xs"
                    variant="ghost"
                    onClick={() => void copyIP(directMain.ip)}
                    aria-label="复制直连 IP"
                    tooltip="复制"
                    className="h-5 w-5"
                  >
                    {copied === directMain.ip ? (
                      <Check className="w-3 h-3 text-brand-ink" />
                    ) : (
                      <Copy className="w-3 h-3" />
                    )}
                  </Button>
                </div>
                <span className="text-xs text-quiet truncate text-right">
                  {[directMain.region || directMain.country, directMain.city].filter(Boolean).join(' ')}
                </span>
              </div>
            ) : (
              <div className="text-xs text-quiet">{loadingEgress ? '探测中...' : '--'}</div>
            )}
          </div>

          <EgressPuritySection
            assessment={egress?.assessment}
            purity={purity}
            loadingPurity={loadingPurity}
            canCheck={Boolean(proxyMain || directMain)}
            onCheckPurity={onCheckPurity}
          />
        </div>
      )}
    </section>
  );
});
