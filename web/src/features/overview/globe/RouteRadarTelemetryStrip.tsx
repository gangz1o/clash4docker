import { Check, Copy } from 'lucide-react';
import { useState } from 'react';
import { Tooltip } from '@/components/ui/Tooltip';
import { useToast } from '@/context/ToastContext';
import { extractHost } from '@/features/overview/overviewHelpers';
import type { ConnectionsState } from '@/hooks/useMihomoConnections';
import type { TrafficState } from '@/hooks/useMihomoTraffic';
import { formatBytes, formatSpeed, formatUptime } from '@/lib/format';
import { copyToClipboard } from '@/lib/theme';
import type { BackendSummary, EffectivePorts, MihomoStatus, NavSection } from '@/types/glash';
import type { MihomoConfig } from '@/types/mihomo';

interface RouteRadarTelemetryStripProps {
  isLocal: boolean;
  mihomo: MihomoStatus;
  traffic: TrafficState;
  conn: ConnectionsState;
  ports: EffectivePorts;
  mihomoConfig: MihomoConfig | null;
  remoteBackend?: BackendSummary | null;
  onNavigate: (section: NavSection) => void;
}

export function RouteRadarTelemetryStrip({
  isLocal,
  mihomo,
  traffic,
  conn,
  ports,
  mihomoConfig,
  remoteBackend,
  onNavigate,
}: RouteRadarTelemetryStripProps) {
  const { push } = useToast();
  const [copiedPort, setCopiedPort] = useState(false);

  let proxyConns = 0;
  let directConns = 0;
  for (const c of conn.connections) {
    const exit = (c.chains?.[0] || '').toUpperCase();
    if (exit === 'DIRECT') directConns += 1;
    else if (exit !== 'REJECT' && !exit.startsWith('REJECT-')) proxyConns += 1;
  }

  const host = isLocal ? window.location.hostname || '127.0.0.1' : extractHost(remoteBackend?.url);
  const mixedPort = isLocal ? ports.mixed : mihomoConfig?.['mixed-port'] || 0;
  const fallbackPort = isLocal ? ports.http || ports.socks : mihomoConfig?.port || mihomoConfig?.['socks-port'] || 0;
  const displayPort = mixedPort || fallbackPort;
  const portLabel = mixedPort ? '混合端口' : '代理端口';
  const portCopy = displayPort > 0 ? `${host}:${displayPort}` : '';
  const hasDown = traffic.current.down > 0;

  const handleCopyPort = async () => {
    if (!portCopy) return;
    if (await copyToClipboard(portCopy)) {
      setCopiedPort(true);
      push('ok', `已复制 ${portCopy}`);
      window.setTimeout(() => setCopiedPort(false), 1200);
    }
  };

  return (
    <div className="bg-map-strip grid grid-cols-2 sm:grid-cols-4 gap-3 sm:gap-5 px-4 sm:px-6 py-3.5">
      <div className="min-w-0">
        <div className="flex items-center gap-1.5 text-2xs font-medium text-quiet">
          <span className={`status-dot ${traffic.connected ? 'is-ok' : 'is-mute'}`} />
          <span>实时下行</span>
        </div>
        <div
          className={`text-md sm:text-lg font-semibold tracking-[-0.025em] tabular mt-1 truncate ${
            hasDown ? 'text-brand-ink' : 'text-ink'
          }`}
        >
          {formatSpeed(traffic.current.down)}
        </div>
        <div className="text-2xs mono text-quiet tabular truncate">
          ↑ {formatSpeed(traffic.current.up)}
        </div>
      </div>

      <button
        type="button"
        onClick={() => onNavigate('activity')}
        className="min-w-0 text-left bg-transparent hover:opacity-80 transition-opacity cursor-pointer p-0 border-0"
      >
        <div className="text-2xs font-medium text-quiet">活跃连接</div>
        <div className="text-md sm:text-lg font-semibold tracking-[-0.025em] text-ink tabular mt-1">
          {conn.connections.length}
        </div>
        <div className="text-2xs text-quiet tabular truncate">
          代理 {proxyConns} · 直连 {directConns}
        </div>
      </button>

      <div className="min-w-0">
        <div className="text-2xs font-medium text-quiet">内核内存</div>
        <div className="text-md sm:text-lg font-semibold tracking-[-0.025em] text-ink tabular mt-1 truncate">
          {formatBytes(traffic.memory.inuse || conn.memory)}
        </div>
        <div className="text-2xs text-quiet tabular truncate">
          {mihomo.running && mihomo.startedAt ? formatUptime(mihomo.startedAt) : isLocal ? '--' : '远端'}
        </div>
      </div>

      <Tooltip content={portCopy ? `复制 ${portCopy}` : '未配置端口'}>
        <button
          type="button"
          disabled={!portCopy}
          onClick={() => void handleCopyPort()}
          className="min-w-0 text-left bg-transparent hover:opacity-80 disabled:opacity-60 disabled:cursor-default transition-opacity cursor-pointer p-0 border-0"
        >
          <div className="flex items-center gap-1.5 text-2xs font-medium text-quiet">
            <span>{portLabel}</span>
            {portCopy ? (
              copiedPort ? (
                <Check className="w-3 h-3 text-brand-ink" />
              ) : (
                <Copy className="w-3 h-3 opacity-60" />
              )
            ) : null}
          </div>
          <div className="text-md sm:text-lg font-semibold tracking-[-0.025em] mono text-ink tabular mt-1 truncate">
            {displayPort > 0 ? `:${displayPort}` : '--'}
          </div>
          <div className="text-2xs mono text-quiet truncate">{portCopy || '--'}</div>
        </button>
      </Tooltip>
    </div>
  );
}
