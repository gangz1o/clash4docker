import {
  ChevronDown,
  ChevronUp,
  Database,
  Eraser,
  Globe,
  Loader2,
  RotateCcw,
  Unplug,
} from 'lucide-react';
import { useState } from 'react';
import { glashApi } from '@/api/glash';
import { mihomoApi } from '@/api/mihomo';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { useToast } from '@/context/ToastContext';
import { DnsDiagnosticRow } from '@/features/overview/DnsDiagnosticRow';
import type { DiagnosticsReport } from '@/types/glash';

type BusyOp = 'fakeip' | 'dns' | 'closeAll' | 'geodata' | 'restart' | null;

interface UtilityBarPanelProps {
  backendId: string;
  isLocal: boolean;
  readOnly: boolean;
  proxyRunning: boolean;
  canQuery: boolean;
  diagnostics: DiagnosticsReport;
  onRefreshAll: () => Promise<void>;
}

export function UtilityBarPanel({
  backendId,
  isLocal,
  readOnly,
  proxyRunning,
  canQuery,
  diagnostics,
  onRefreshAll,
}: UtilityBarPanelProps) {
  const { push } = useToast();
  const [busy, setBusy] = useState<BusyOp>(null);
  const [healthOpen, setHealthOpen] = useState(false);
  const [confirmOp, setConfirmOp] = useState<'closeAll' | 'restart' | null>(null);

  const geodataOk =
    diagnostics.geodata.geoipMetadb &&
    diagnostics.geodata.geositeDat &&
    diagnostics.geodata.countryMmdb;
  const allHealthy = diagnostics.configDirWritable && diagnostics.tunReady && geodataOk;

  const runOp = async (op: BusyOp, fn: () => Promise<void>, okMsg: string) => {
    setBusy(op);
    try {
      await fn();
      push('ok', okMsg);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '操作失败');
    } finally {
      setBusy(null);
    }
  };

  return (
    <section className="instrument-panel divide-y divide-line">
      <DnsDiagnosticRow backendId={backendId} canQuery={canQuery} />

      <div className="px-5 py-2.5 flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1">
          <button
            type="button"
            disabled={busy !== null || !canQuery}
            onClick={() => void runOp('fakeip', () => mihomoApi.flushFakeIP(backendId), 'Fake-IP 缓存已清空')}
            className="ops-strip-btn"
          >
            {busy === 'fakeip' ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Eraser className="w-3.5 h-3.5" />}
            清空 Fake-IP
          </button>
          <button
            type="button"
            disabled={busy !== null || !canQuery}
            onClick={() => void runOp('dns', () => mihomoApi.flushDNS(backendId), 'DNS 缓存已刷新')}
            className="ops-strip-btn"
          >
            {busy === 'dns' ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Globe className="w-3.5 h-3.5" />}
            刷新 DNS
          </button>
          <button
            type="button"
            disabled={busy !== null || !canQuery}
            onClick={() => setConfirmOp('closeAll')}
            className="ops-strip-btn"
          >
            {busy === 'closeAll' ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Unplug className="w-3.5 h-3.5" />}
            断开全连接
          </button>
          <button
            type="button"
            disabled={busy !== null || !isLocal || readOnly}
            onClick={() =>
              void runOp(
                'geodata',
                async () => {
                  await glashApi.updateGeodata();
                  await onRefreshAll();
                },
                'GeoData 已更新',
              )
            }
            className="ops-strip-btn"
          >
            {busy === 'geodata' ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Database className="w-3.5 h-3.5" />}
            更新 GeoData
          </button>
          {isLocal ? (
            <button
              type="button"
              disabled={busy !== null || !proxyRunning}
              onClick={() => setConfirmOp('restart')}
              className="ops-strip-btn"
            >
              {busy === 'restart' ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <RotateCcw className="w-3.5 h-3.5" />}
              重启内核
            </button>
          ) : null}
        </div>

        <button
          type="button"
          onClick={() => setHealthOpen((v) => !v)}
          className="ops-strip-btn text-xs"
        >
          <span className={`status-dot ${allHealthy ? 'is-ok' : 'is-warn'}`} />
          <span>{allHealthy ? '容器环境就绪' : '容器环境状态'}</span>
          {healthOpen ? <ChevronUp className="w-3.5 h-3.5" /> : <ChevronDown className="w-3.5 h-3.5" />}
        </button>
      </div>

      {healthOpen ? (
        <div className="px-5 py-3 grid grid-cols-2 sm:grid-cols-4 gap-3 text-xs bg-shell">
          <div className="flex items-center justify-between gap-2">
            <span className="text-quiet">配置卷</span>
            <span className="text-ink">{diagnostics.configDirWritable ? '可写托管' : '只读挂载'}</span>
          </div>
          <div className="flex items-center justify-between gap-2">
            <span className="text-quiet">/dev/net/tun</span>
            <span className="text-ink">{diagnostics.tunDevicePresent ? '已挂载' : '未挂载'}</span>
          </div>
          <div className="flex items-center justify-between gap-2">
            <span className="text-quiet">NET_ADMIN</span>
            <span className="text-ink">{diagnostics.hasNetAdmin ? '已授权' : '未授权'}</span>
          </div>
          <div className="flex items-center justify-between gap-2">
            <span className="text-quiet">GeoData</span>
            <span className="text-ink">{geodataOk ? '3/3 完整' : '部分缺失'}</span>
          </div>
        </div>
      ) : null}

      <ConfirmDialog
        open={confirmOp === 'closeAll'}
        title="断开全部活跃连接？"
        description="将立即中断当前所有正在传输的连接，正在下载或长连接会话会重新建立。"
        confirmText="确认断开"
        tone="danger"
        busy={busy === 'closeAll'}
        onCancel={() => setConfirmOp(null)}
        onConfirm={() => {
          setConfirmOp(null);
          void runOp('closeAll', () => mihomoApi.closeAllConnections(backendId), '已断开全部活跃连接');
        }}
      />

      <ConfirmDialog
        open={confirmOp === 'restart'}
        title="重启 Mihomo 内核？"
        description="内核进程将在数秒内重启，期间代理连接会短暂中断。"
        confirmText="确认重启"
        tone="danger"
        busy={busy === 'restart'}
        onCancel={() => setConfirmOp(null)}
        onConfirm={() => {
          setConfirmOp(null);
          void runOp(
            'restart',
            async () => {
              await glashApi.restartMihomo();
              await onRefreshAll();
            },
            'Mihomo 内核已重启',
          );
        }}
      />
    </section>
  );
}
