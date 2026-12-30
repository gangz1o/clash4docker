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
import { memo, useState } from 'react';
import { glashApi } from '@/api/glash';
import { mihomoApi } from '@/api/mihomo';
import { Button } from '@/components/ui/Button';
import { Collapsible, CollapsiblePanel } from '@/components/ui/Collapsible';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { Tooltip } from '@/components/ui/Tooltip';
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
  defaultHealthOpen?: boolean;
  onRefreshAll: () => Promise<void>;
}

export const UtilityBarPanel = memo(function UtilityBarPanel({
  backendId,
  isLocal,
  readOnly,
  proxyRunning,
  canQuery,
  diagnostics,
  defaultHealthOpen = false,
  onRefreshAll,
}: UtilityBarPanelProps) {
  const { push } = useToast();
  const [busy, setBusy] = useState<BusyOp>(null);
  const [healthOpen, setHealthOpen] = useState(defaultHealthOpen);
  const [confirmOp, setConfirmOp] = useState<'closeAll' | 'restart' | null>(null);

  const geodataFiles: Array<[string, boolean]> = [
    ['geoip.metadb', diagnostics.geodata.geoipMetadb],
    ['geosite.dat', diagnostics.geodata.geositeDat],
    ['country.mmdb', diagnostics.geodata.countryMmdb],
    ...(diagnostics.geodata.asnMmdb !== undefined
      ? ([['ASN.mmdb', diagnostics.geodata.asnMmdb]] as Array<[string, boolean]>)
      : []),
  ];
  const geodataTotal = geodataFiles.length;
  const geodataPresent = geodataFiles.filter(([, ok]) => ok).length;
  const geodataMissing = geodataFiles.filter(([, ok]) => !ok).map(([name]) => name);
  const geodataOk = geodataPresent === geodataTotal;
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
    <section className="bg-card rounded-panel shadow-card p-4 sm:p-5 space-y-3.5">
      <DnsDiagnosticRow backendId={backendId} canQuery={canQuery} />

      <Collapsible open={healthOpen} onOpenChange={setHealthOpen}>
        <div className="p-2 rounded-card bg-well flex items-center justify-between gap-2 flex-nowrap">
          <div className="flex items-center gap-1 flex-nowrap overflow-x-auto no-scrollbar min-w-0 flex-1">
            <Button
              size="xs"
              variant="ghost"
              className="shrink-0"
              disabled={busy !== null || !canQuery}
              onClick={() => void runOp('fakeip', () => mihomoApi.flushFakeIP(backendId), 'Fake-IP 已清空')}
            >
              {busy === 'fakeip' ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Eraser className="w-3.5 h-3.5" />}
              清空 Fake-IP
            </Button>
            <Button
              size="xs"
              variant="ghost"
              className="shrink-0"
              disabled={busy !== null || !canQuery}
              onClick={() => void runOp('dns', () => mihomoApi.flushDNS(backendId), 'DNS 缓存已刷新')}
            >
              {busy === 'dns' ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Globe className="w-3.5 h-3.5" />}
              刷新 DNS
            </Button>
            <Button
              size="xs"
              variant="ghost"
              className="shrink-0"
              disabled={busy !== null || !canQuery}
              onClick={() => setConfirmOp('closeAll')}
            >
              {busy === 'closeAll' ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Unplug className="w-3.5 h-3.5" />}
              断开连接
            </Button>
            <Button
              size="xs"
              variant="ghost"
              className="shrink-0"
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
            >
              {busy === 'geodata' ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Database className="w-3.5 h-3.5" />}
              更新 GeoData
            </Button>
            {isLocal ? (
              <Button
                size="xs"
                variant="ghost"
                className="shrink-0"
                disabled={busy !== null || !proxyRunning}
                onClick={() => setConfirmOp('restart')}
              >
                {busy === 'restart' ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <RotateCcw className="w-3.5 h-3.5" />}
                重启内核
              </Button>
            ) : null}
          </div>

          <Button size="xs" variant="ghost" className="shrink-0" onClick={() => setHealthOpen((v) => !v)}>
            <span className={`status-dot ${allHealthy ? 'is-ok' : 'is-warn'}`} />
            <span>{allHealthy ? '环境就绪' : '环境检查'}</span>
            {healthOpen ? <ChevronUp className="w-3.5 h-3.5" /> : <ChevronDown className="w-3.5 h-3.5" />}
          </Button>
        </div>

        <CollapsiblePanel>
          <div className="mt-2.5 px-3.5 py-3 rounded-card bg-well grid grid-cols-2 sm:grid-cols-4 gap-3 text-xs">
            <div className="flex items-center justify-between gap-2">
              <span className="text-quiet">配置卷</span>
              <span className="text-ink font-medium">{diagnostics.configDirWritable ? '可写' : '只读'}</span>
            </div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-quiet">TUN 设备</span>
              <span className="text-ink font-medium">{diagnostics.tunDevicePresent ? '已挂载' : '未挂载'}</span>
            </div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-quiet">NET_ADMIN</span>
              <span className="text-ink font-medium">{diagnostics.hasNetAdmin ? '已授权' : '未授权'}</span>
            </div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-quiet">GeoData</span>
              {geodataMissing.length > 0 ? (
                <Tooltip content={`缺失：${geodataMissing.join('、')}（点击「更新 GeoData」即可补齐）`}>
                  <span className="text-st-warn-tx font-medium cursor-help">{`${geodataPresent}/${geodataTotal}`}</span>
                </Tooltip>
              ) : (
                <span className="text-ink font-medium">{`${geodataTotal}/${geodataTotal}`}</span>
              )}
            </div>
          </div>
        </CollapsiblePanel>
      </Collapsible>

      <ConfirmDialog
        open={confirmOp === 'closeAll'}
        title="断开全部活跃连接？"
        description="将立即中断当前所有活跃会话。"
        confirmText="断开"
        tone="danger"
        busy={busy === 'closeAll'}
        onCancel={() => setConfirmOp(null)}
        onConfirm={() => {
          setConfirmOp(null);
          void runOp('closeAll', () => mihomoApi.closeAllConnections(backendId), '已断开全部连接');
        }}
      />

      <ConfirmDialog
        open={confirmOp === 'restart'}
        title="重启 Mihomo 内核？"
        description="代理连接将短暂中断数秒。"
        confirmText="重启"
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
            '内核已重启',
          );
        }}
      />
    </section>
  );
});
