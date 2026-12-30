import { ArrowRight, ChevronDown, Globe } from 'lucide-react';
import { Suspense, lazy, memo, useCallback, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Skeleton } from '@/components/ui/Skeleton';
import { FlagRect } from '@/features/overview/EgressFlag';
import type { GeoCoord } from '@/features/overview/globe/geoCatalog';
import { shortPlaceName } from '@/features/overview/globe/placeFormat';
import { readManualOrigin, saveManualOrigin } from '@/features/overview/globe/routeOriginHelpers';
import { RouteRadarOverlays } from '@/features/overview/globe/RouteRadarOverlays';
import { RouteRadarTelemetryStrip } from '@/features/overview/globe/RouteRadarTelemetryStrip';
import type { RadarViewMode } from '@/features/overview/globe/routeTypes';
import { useRouteRadarData } from '@/features/overview/globe/useRouteRadarData';
import type { ConnectionsState } from '@/hooks/useMihomoConnections';
import type { TrafficState } from '@/hooks/useMihomoTraffic';
import { isAndroidApp } from '@/lib/androidBridge';
import type { BackendSummary, EffectivePorts, MihomoStatus, NavSection, Profile } from '@/types/glash';
import type { MihomoConfig, ProxyNode } from '@/types/mihomo';
import type { ConnectivityReport, EgressReport, PurityReport } from '@/types/network';

const RouteRadarCanvas = lazy(() =>
  import('@/features/overview/globe/RouteRadarCanvas').then((m) => ({
    default: m.RouteRadarCanvas,
  })),
);

const VIEW_MODE_KEY = 'glash:radar-mode';
const COLLAPSED_KEY = 'glash:radar-collapsed';

function readViewMode(): RadarViewMode {
  try {
    const saved = localStorage.getItem(VIEW_MODE_KEY);
    if (saved === '2d' || saved === '3d') return saved;
  } catch {
    // ignore
  }
  if (isAndroidApp()) return '2d';
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    if (window.matchMedia('(max-width: 639px)').matches) return '2d';
  }
  return '3d';
}

export function readRadarCollapsed(): boolean {
  try { return localStorage.getItem(COLLAPSED_KEY) === '1'; } catch { return false; }
}

export function saveRadarCollapsed(collapsed: boolean): void {
  try { localStorage.setItem(COLLAPSED_KEY, collapsed ? '1' : '0'); } catch { /* ignore */ }
}

export interface RouteRadarPanelProps {
  isLocal: boolean;
  proxyRunning: boolean;
  readOnly: boolean;
  activeProfile?: Profile | null;
  mihomo: MihomoStatus;
  traffic: TrafficState;
  ports: EffectivePorts;
  mihomoConfig: MihomoConfig | null;
  remoteBackend?: BackendSummary | null;
  egress: EgressReport | null;
  purity: PurityReport | null;
  connectivity: ConnectivityReport | null;
  conn: ConnectionsState;
  proxies: Record<string, ProxyNode>;
  activeGroupName: string;
  maskedIp: boolean;
  busyPower: boolean;
  onStartProxy: () => void;
  onNavigate: (section: NavSection) => void;
  onRefreshProbe?: () => void;
  refreshingProbe?: boolean;
  collapsed?: boolean;
  onToggleCollapse?: () => void;
}

export const RouteRadarPanel = memo(function RouteRadarPanel({
  isLocal,
  proxyRunning,
  readOnly,
  activeProfile,
  mihomo,
  traffic,
  ports,
  mihomoConfig,
  remoteBackend,
  egress,
  purity,
  connectivity,
  conn,
  proxies,
  activeGroupName,
  maskedIp,
  busyPower,
  onStartProxy,
  onNavigate,
  onRefreshProbe,
  refreshingProbe,
  collapsed: controlledCollapsed,
  onToggleCollapse,
}: RouteRadarPanelProps) {
  const [viewMode, setViewMode] = useState<RadarViewMode>(readViewMode);
  const [internalCollapsed, setInternalCollapsed] = useState<boolean>(readRadarCollapsed);
  const collapsed = controlledCollapsed ?? internalCollapsed;
  const [manualOrigin, setManualOrigin] = useState<GeoCoord | null>(readManualOrigin);
  const [hoverRouteId, setHoverRouteId] = useState<string | null>(null);
  const [focusTarget, setFocusTarget] = useState<{ lat: number; lon: number; seq: number } | null>(null);

  const model = useRouteRadarData({
    enabled: !collapsed,
    isLocal, proxyRunning, egress, connectivity, conn, proxies, activeGroupName, manualOrigin,
  });

  const handleModeChange = useCallback((next: RadarViewMode) => {
    setViewMode(next);
    try { localStorage.setItem(VIEW_MODE_KEY, next); } catch { /* ignore */ }
  }, []);

  const handleToggleCollapse = useCallback(() => {
    if (onToggleCollapse) {
      onToggleCollapse();
      return;
    }
    setInternalCollapsed((prev) => {
      const next = !prev;
      saveRadarCollapsed(next);
      return next;
    });
  }, [onToggleCollapse]);

  const handleChangeOrigin = useCallback((coord: GeoCoord | null) => {
    setManualOrigin(coord);
    saveManualOrigin(coord);
    if (coord) {
      setFocusTarget((prev) => ({ lat: coord.lat, lon: coord.lon, seq: (prev?.seq ?? 0) + 1 }));
    }
  }, []);

  const handleRecenter = useCallback(() => {
    const o = model.origin;
    const p = model.primaryProxy;
    const lat = p ? (o.lat + p.lat) * 0.5 + 6 : o.lat + 6;
    const lon = p ? (o.lon + p.lon) * 0.5 : o.lon;
    setFocusTarget((prev) => ({ lat, lon, seq: (prev?.seq ?? 0) + 1 }));
  }, [model.origin, model.primaryProxy]);

  const originLabel = shortPlaceName(model.origin.label, model.origin.code);
  const proxyLabel = model.primaryProxy
    ? shortPlaceName(model.primaryProxy.label, model.primaryProxy.code)
    : '';

  return (
    <section className="bg-card rounded-panel overflow-hidden shadow-card">
      {collapsed ? (
        <div className="px-4 sm:px-6 py-3 flex items-center justify-between gap-3">
          <div className="flex items-center gap-2 text-xs min-w-0">
            <Globe className="w-4 h-4 text-brand-ink shrink-0" />
            <span className={`status-dot ${proxyRunning ? 'is-ok' : 'is-warn'}`} />
            {proxyRunning || !isLocal ? (
              <span className="inline-flex items-center gap-1.5 min-w-0">
                <FlagRect code={model.origin.code} size="xs" />
                <span className="font-medium text-ink truncate">{originLabel}</span>
                {model.primaryProxy ? (
                  <>
                    <ArrowRight className="w-3 h-3 text-quiet shrink-0" />
                    <FlagRect code={model.primaryProxy.code} size="xs" />
                    <span className="font-semibold text-brand-ink truncate">{proxyLabel}</span>
                  </>
                ) : null}
              </span>
            ) : (
              <span className="text-ink-2 font-medium">
                {!activeProfile && !readOnly ? '尚未添加配置源' : '代理已关闭'}
              </span>
            )}
          </div>
          <Button size="xs" variant="ghost" onClick={handleToggleCollapse}>
            <ChevronDown className="w-3.5 h-3.5" />
            展开雷达
          </Button>
        </div>
      ) : (
        <div className="relative w-full">
          <Suspense
            fallback={
              <div className="h-[320px] sm:h-[384px] lg:h-[420px] bg-map-ocean grid place-items-center p-6">
                <Skeleton className="h-44 w-44 rounded-pill" />
              </div>
            }
          >
            <RouteRadarCanvas
              mode={viewMode}
              model={model}
              activeRouteId={hoverRouteId}
              focusTarget={focusTarget}
              onHoverRouteId={setHoverRouteId}
            />
          </Suspense>

          <RouteRadarOverlays
            isLocal={isLocal}
            proxyRunning={proxyRunning}
            readOnly={readOnly}
            activeProfile={activeProfile}
            mihomo={mihomo}
            egress={egress}
            purity={purity}
            model={model}
            viewMode={viewMode}
            manualOrigin={manualOrigin}
            maskedIp={maskedIp}
            busyPower={busyPower}
            onModeChange={handleModeChange}
            onRecenter={handleRecenter}
            onCollapse={handleToggleCollapse}
            onChangeOrigin={handleChangeOrigin}
            onStartProxy={onStartProxy}
            onNavigate={onNavigate}
            onRefreshProbe={onRefreshProbe}
            refreshingProbe={refreshingProbe}
          />
        </div>
      )}

      <RouteRadarTelemetryStrip
        isLocal={isLocal}
        mihomo={mihomo}
        traffic={traffic}
        conn={conn}
        ports={ports}
        mihomoConfig={mihomoConfig}
        remoteBackend={remoteBackend}
        onNavigate={onNavigate}
      />
    </section>
  );
});
