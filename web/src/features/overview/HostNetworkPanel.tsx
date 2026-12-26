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
import { formatBytes } from '@/lib/format';
import { copyToClipboard } from '@/lib/theme';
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
  const [copiedKey, setCopiedKey] = useState('');
  const [showStderr, setShowStderr] = useState(false);

  useEffect(() => {
    void opsApi.getTelemetry().then(setTelemetry).catch(() => {});
  }, []);

  const net = diagnostics.network;
  const host = window.location.hostname || net?.hostIps?.[0] || '127.0.0.1';
  const pacUrl = apiUrl('proxy.pac');

  const snippets = [
    { key: 'pac', label: 'PAC 自动代理', display: `/proxy.pac`, copy: pacUrl },
    {
      key: 'docker',
      label: 'Docker 代理',
      display: 'HTTP_PROXY env',
      copy: `HTTP_PROXY=http://${host}:${ports.mixed}\nHTTPS_PROXY=http://${host}:${ports.mixed}\nNO_PROXY=localhost,127.0.0.1,10.0.0.0/8,192.168.0.0/16`,
    },
    {
      key: 'curl',
      label: 'CLI 测试',
      display: `curl -x :${ports.mixed}`,
      copy: `curl -x http://${host}:${ports.mixed} https://api.ip.sb/geoip`,
    },
  ];

  const handleCopy = async (key: string, text: string) => {
    if (await copyToClipboard(text)) {
      setCopiedKey(key);
      push('ok', '已复制到剪贴板');
      window.setTimeout(() => setCopiedKey(''), 1400);
    }
  };

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-stretch">
      <Card className="lg:col-span-7 flex flex-col justify-between">
        <div>
          <CardHeader
            title="NAS / Linux 宿主机网络体检"
            description="检测透明代理旁路由前置条件、内核自愈状态与快捷接入方式"
            actions={
              onOpenTunSettings ? (
                <Button size="xs" variant="ghost" onClick={onOpenTunSettings} className="text-brand-ink hover:text-brand-ink">
                  TUN / 旁路由
                  <ArrowUpRight className="w-3.5 h-3.5" />
                </Button>
              ) : null
            }
          />
          <div className="flex flex-wrap gap-1.5 mb-3">
            <Badge variant="tag" size="xs" tone={net?.networkMode === 'host' ? 'ok' : 'info'}>
              <Network className="w-3 h-3" />
              网络: {net?.networkMode || 'unknown'}
            </Badge>
            <Badge variant="tag" size="xs" tone={net?.ipv4Forward ? 'ok' : 'mute'}>
              IPv4 转发 {net?.ipv4Forward ? '已开' : '未开'}
            </Badge>
            <Badge variant="tag" size="xs" tone={net?.hasNftables ? 'ok' : 'mute'}>
              nftables {net?.hasNftables ? '就绪' : '无'}
            </Badge>
            <Badge variant="tag" size="xs" tone={net?.port53Occupied ? 'warn' : 'ok'}>
              53 端口 {net?.port53Occupied ? '已被占用' : '空闲'}
            </Badge>
            {(mihomo.restartCount ?? 0) > 0 ? (
              <Badge tone={mihomo.autoRestartPaused ? 'err' : 'warn'} dot>
                自动拉起 {mihomo.restartCount} 次{mihomo.autoRestartPaused ? '（已熔断）' : ''}
              </Badge>
            ) : null}
          </div>

          {net?.hints && net.hints.length > 0 ? (
            <div className="space-y-1.5 mb-3">
              {net.hints.map((h) => (
                <div
                  key={h.code}
                  className={`text-xs px-3 py-2 rounded-sm border flex items-start gap-2 ${
                    h.level === 'warn' || h.level === 'error'
                      ? 'bg-st-warn-bg border-st-warn-bd text-st-warn-tx'
                      : 'bg-well border-line text-ink-2'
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
            <Collapsible open={showStderr} onOpenChange={setShowStderr} className="mb-3">
              <Button size="xs" variant="ghost" onClick={() => setShowStderr((v) => !v)} className="text-st-warn-tx hover:text-st-warn-tx px-1.5">
                <Terminal className="w-3 h-3" />
                {showStderr ? '隐藏' : '查看'}内核最近 stderr 输出（{mihomo.recentStderr.length} 行）
              </Button>
              <CollapsiblePanel>
                <pre className="mt-1.5 p-2.5 rounded-sm bg-well border border-line text-xs mono text-ink overflow-x-auto max-h-36">
                  {mihomo.recentStderr.slice(-15).join('\n')}
                </pre>
              </CollapsiblePanel>
            </Collapsible>
          ) : null}
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-3 gap-2 pt-3 border-t border-line">
          {snippets.map((s) => (
            <Tooltip key={s.key} content={`点击复制 ${s.label}`}>
              <button
                type="button"
                onClick={() => void handleCopy(s.key, s.copy)}
                className="flex items-center justify-between gap-2 px-2.5 py-2 rounded-sm bg-well hover:bg-well-hover border border-line cursor-pointer text-left transition-colors"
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
            title="历史累计与局域网设备"
            description="持久化统计总流量与局域网活跃终端排行"
            actions={
              <Button size="xs" variant="ghost" onClick={() => onNavigate('activity')} className="text-brand-ink hover:text-brand-ink">
                设备管理
                <ArrowUpRight className="w-3.5 h-3.5" />
              </Button>
            }
          />
          <div className="grid grid-cols-2 gap-2.5 mb-3">
            <div className="px-3 py-2.5 rounded-sm bg-well">
              <div className="text-2xs text-quiet">累计下载</div>
              <div className="text-md font-semibold tabular text-ink mt-0.5">
                {formatBytes(telemetry?.totalDownload ?? 0)}
              </div>
            </div>
            <div className="px-3 py-2.5 rounded-sm bg-well">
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
                  className="flex items-center justify-between gap-2 text-xs px-2.5 py-1.5 rounded-xs bg-shell"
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
            <div className="text-xs text-quiet py-2">
              统计引擎每 15 秒自动采样落盘，产生代理流量后将在此展示局域网设备排行。
            </div>
          )}
        </div>
      </Card>
    </div>
  );
});
