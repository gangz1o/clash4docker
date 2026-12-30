import { AlertTriangle, ArrowUpRight, Check, Copy, HardDrive, Network, Terminal } from 'lucide-react';
import { memo, useEffect, useState } from 'react';
import { apiUrl } from '@/api/http';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Collapsible, CollapsiblePanel } from '@/components/ui/Collapsible';
import { Tooltip } from '@/components/ui/Tooltip';
import { useToast } from '@/context/ToastContext';
import { useCopyFeedback } from '@/hooks/useCopyFeedback';
import { formatBytes } from '@/lib/format';
import type { DiagnosticsReport, EffectivePorts, MihomoStatus, NavSection } from '@/types/glash';
import type { TelemetrySnapshot } from '@/types/ops';

interface HostNetworkPanelProps {
  diagnostics: DiagnosticsReport;
  mihomo: MihomoStatus;
  ports: EffectivePorts;
  onNavigate: (section: NavSection) => void;
  onOpenTunSettings?: () => void;
}

export const HostNetworkPanel = memo(function HostNetworkPanel({
  diagnostics,
  mihomo,
  ports,
  onNavigate,
  onOpenTunSettings,
}: HostNetworkPanelProps) {
  const { push } = useToast();
  const [telemetry, setTelemetry] = useState<TelemetrySnapshot | null>(null);
  const { copiedKey, copy } = useCopyFeedback(1400);
  const [showStderr, setShowStderr] = useState(false);

  useEffect(() => {
    const ctrl = new AbortController();
    void opsApi.getTelemetry(ctrl.signal).then((t) => {
      if (!ctrl.signal.aborted) setTelemetry(t);
    }).catch(() => {});
    return () => ctrl.abort();
  }, []);

  const net = diagnostics.network;
  const host = window.location.hostname || net?.hostIps?.[0] || '127.0.0.1';
  const pacUrl = apiUrl('proxy.pac');

  const snippets = [
    { key: 'pac', label: 'PAC', display: '/proxy.pac', copy: pacUrl },
    {
      key: 'docker',
      label: 'Docker',
      display: 'HTTP_PROXY env',
      copy: `HTTP_PROXY=http://${host}:${ports.mixed}\nHTTPS_PROXY=http://${host}:${ports.mixed}\nNO_PROXY=localhost,127.0.0.1,10.0.0.0/8,192.168.0.0/16`,
    },
    {
      key: 'curl',
      label: 'CLI',
      display: `curl -x :${ports.mixed}`,
      copy: `curl -x http://${host}:${ports.mixed} https://api.ip.sb/geoip`,
    },
  ];

  const handleCopy = async (key: string, text: string) => {
    if (await copy(text, key)) {
      push('ok', '已复制');
    }
  };

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-stretch">
      <Card className="lg:col-span-7 flex flex-col justify-between gap-4">
        <div className="space-y-3">
          <CardHeader
            title="宿主机网络"
            actions={
              onOpenTunSettings ? (
                <Button size="xs" variant="ghost" onClick={onOpenTunSettings} className="text-brand-ink hover:text-brand-ink">
                  TUN 设置
                  <ArrowUpRight className="w-3.5 h-3.5" />
                </Button>
              ) : null
            }
          />
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
            <Badge variant="tag" size="xs" tone={net?.networkMode === 'host' ? 'ok' : 'info'} className="whitespace-nowrap shrink-0">
              <Network className="w-3 h-3" />
              {net?.networkMode || 'unknown'}
            </Badge>
            <Badge variant="tag" size="xs" tone={net?.ipv4Forward ? 'ok' : 'mute'} className="whitespace-nowrap shrink-0">
              IPv4 转发 {net?.ipv4Forward ? '开' : '关'}
            </Badge>
            <Badge variant="tag" size="xs" tone={net?.hasNftables ? 'ok' : 'mute'} className="whitespace-nowrap shrink-0">
              nftables {net?.hasNftables ? '就绪' : '无'}
            </Badge>
            <Badge variant="tag" size="xs" tone={net?.port53Occupied ? 'warn' : 'ok'} className="whitespace-nowrap shrink-0">
              53 端口 {net?.port53Occupied ? '占用' : '空闲'}
            </Badge>
            {(mihomo.restartCount ?? 0) > 0 ? (
              <Badge tone={mihomo.autoRestartPaused ? 'err' : 'warn'} dot className="whitespace-nowrap shrink-0">
                自愈 {mihomo.restartCount} 次{mihomo.autoRestartPaused ? '（已熔断）' : ''}
              </Badge>
            ) : null}
          </div>

          {net?.hints && net.hints.length > 0 ? (
            <div className="space-y-1.5">
              {net.hints.map((h) => (
                <div
                  key={h.code}
                  className={`text-xs px-3 py-2 rounded-card flex items-start gap-2 ${
                    h.level === 'warn' || h.level === 'error'
                      ? 'bg-st-warn-bg text-st-warn-tx'
                      : 'bg-well text-ink-2'
                  }`}
                >
                  <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                  <div>
                    <span className="font-medium text-ink">{h.title}：</span>
                    {h.message}
                  </div>
                </div>
              ))}
            </div>
          ) : null}

          {mihomo.recentStderr && mihomo.recentStderr.length > 0 ? (
            <Collapsible open={showStderr} onOpenChange={setShowStderr}>
              <Button size="xs" variant="ghost" onClick={() => setShowStderr((v) => !v)} className="text-st-warn-tx hover:text-st-warn-tx px-1.5">
                <Terminal className="w-3 h-3" />
                {showStderr ? '隐藏' : '查看'} stderr（{mihomo.recentStderr.length}）
              </Button>
              <CollapsiblePanel>
                <pre className="mt-1.5 p-3 rounded-card bg-well text-xs mono text-ink overflow-x-auto max-h-36">
                  {mihomo.recentStderr.slice(-15).join('\n')}
                </pre>
              </CollapsiblePanel>
            </Collapsible>
          ) : null}
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
          {snippets.map((s) => (
            <Tooltip key={s.key} content={`复制 ${s.label}`}>
              <button
                type="button"
                onClick={() => void handleCopy(s.key, s.copy)}
                className="flex items-center justify-between gap-2 px-3 py-2.5 rounded-card bg-well hover:bg-well-hover border-0 cursor-pointer text-left transition-colors"
              >
                <div className="min-w-0">
                  <div className="text-xs font-medium text-ink">{s.label}</div>
                  <div className="text-2xs mono text-quiet truncate">{s.display}</div>
                </div>
                {copiedKey === s.key ? (
                  <Check className="w-3.5 h-3.5 text-brand-ink shrink-0" />
                ) : (
                  <Copy className="w-3.5 h-3.5 text-quiet shrink-0" />
                )}
              </button>
            </Tooltip>
          ))}
        </div>
      </Card>

      <Card className="lg:col-span-5 flex flex-col justify-between">
        <div>
          <CardHeader
            title="累计与设备"
            actions={
              <Button size="xs" variant="ghost" onClick={() => onNavigate('activity')} className="text-brand-ink hover:text-brand-ink">
                设备
                <ArrowUpRight className="w-3.5 h-3.5" />
              </Button>
            }
          />
          <div className="grid grid-cols-2 gap-2.5 mb-3">
            <div className="px-3.5 py-2.5 rounded-card bg-well">
              <div className="text-2xs text-quiet">累计下载</div>
              <div className="text-md font-semibold tabular text-ink mt-0.5">
                {formatBytes(telemetry?.totalDownload ?? 0)}
              </div>
            </div>
            <div className="px-3.5 py-2.5 rounded-card bg-well">
              <div className="text-2xs text-quiet">累计上传</div>
              <div className="text-md font-semibold tabular text-ink mt-0.5">
                {formatBytes(telemetry?.totalUpload ?? 0)}
              </div>
            </div>
          </div>
          {telemetry && telemetry.topClients.length > 0 ? (
            <div className="space-y-1.5">
              {telemetry.topClients.slice(0, 4).map((c) => (
                <div
                  key={c.key}
                  className="flex items-center justify-between gap-2 text-xs px-3 py-2 rounded-card bg-well"
                >
                  <span className="inline-flex items-center gap-1.5 mono text-ink truncate">
                    <HardDrive className="w-3 h-3 text-quiet shrink-0" />
                    {c.key}
                  </span>
                  <span className="tabular text-ink-2 shrink-0">
                    {formatBytes(c.upload + c.download)}
                  </span>
                </div>
              ))}
            </div>
          ) : (
            <div className="text-xs text-quiet py-2">暂无局域网设备记录</div>
          )}
        </div>
      </Card>
    </div>
  );
});
