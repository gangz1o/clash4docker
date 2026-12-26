import { ArrowRight, ChevronDown, ChevronUp, Compass, Globe } from 'lucide-react';
import { Suspense, lazy, memo, useCallback, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { SegmentedControl, type SegmentedOption } from '@/components/ui/SegmentedControl';
import { Skeleton } from '@/components/ui/Skeleton';
import type { GeoCoord } from '@/features/overview/globe/geoCatalog';
import { RouteRadarSidebar } from '@/features/overview/globe/RouteRadarSidebar';
import { readManualOrigin, saveManualOrigin } from '@/features/overview/globe/routeOriginHelpers';
import type { LiveRouteRow, RadarViewMode } from '@/features/overview/globe/routeTypes';
import { useRouteRadarData } from '@/features/overview/globe/useRouteRadarData';
import type { ConnectionsState } from '@/hooks/useMihomoConnections';
import { formatSpeed } from '@/lib/format';
import type { ProxyNode } from '@/types/mihomo';
import type { ConnectivityReport, EgressReport } from '@/types/network';

const RouteRadarCanvas = lazy(() =>
  import('@/features/overview/globe/RouteRadarCanvas').then((m) => ({
    default: m.RouteRadarCanvas,
  })),
);

const VIEW_MODE_KEY = 'glash:radar-mode';
const COLLAPSED_KEY = 'glash:radar-collapsed';

const MODE_OPTIONS: SegmentedOption<RadarViewMode>[] = [
  { value: '3d', label: '3D 地球' },
  { value: '2d', label: '2D 地图' },
];

function readViewMode(): RadarViewMode {
  try {
    return localStorage.getItem(VIEW_MODE_KEY) === '2d' ? '2d' : '3d';
  } catch {
    return '3d';
  }
}

function readCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSED_KEY) === '1';
  } catch {
    return false;
  }
}

export interface RouteRadarPanelProps {
  isLocal: boolean;
  proxyRunning: boolean;
  egress: EgressReport | null;
  connectivity: ConnectivityReport | null;
  conn: ConnectionsState;
  proxies: Record<string, ProxyNode>;
  activeGroupName: string;
}

export const RouteRadarPanel = memo(function RouteRadarPanel({
  isLocal,
  proxyRunning,
  egress,
  connectivity,
  conn,
  proxies,
  activeGroupName,
}: RouteRadarPanelProps) {
  const [viewMode, setViewMode] = useState<RadarViewMode>(readViewMode);
  const [collapsed, setCollapsed] = useState<boolean>(readCollapsed);
  const [manualOrigin, setManualOrigin] = useState<GeoCoord | null>(readManualOrigin);
  const [hoverRouteId, setHoverRouteId] = useState<string | null>(null);
  const [focusTarget, setFocusTarget] = useState<{ lat: number; lon: number; seq: number } | null>(null);

  const model = useRouteRadarData({
    isLocal,
    proxyRunning,
    egress,
    connectivity,
    conn,
    proxies,
    activeGroupName,
    manualOrigin,
  });

  const handleModeChange = (next: RadarViewMode) => {
    setViewMode(next);
    try { localStorage.setItem(VIEW_MODE_KEY, next); } catch { /* ignore */ }
  };

  const handleToggleCollapse = () => {
    setCollapsed((prev) => {
      const next = !prev;
      try { localStorage.setItem(COLLAPSED_KEY, next ? '1' : '0'); } catch { /* ignore */ }
      return next;
    });
  };

  const handleChangeOrigin = useCallback((coord: GeoCoord | null) => {
    setManualOrigin(coord);
    saveManualOrigin(coord);
    if (coord) {
      setFocusTarget((prev) => ({ lat: coord.lat, lon: coord.lon, seq: (prev?.seq ?? 0) + 1 }));
    }
  }, []);

  const handleRecenter = () => {
    const o = model.origin;
    const p = model.primaryProxy;
    const lat = p ? (o.lat + p.lat) * 0.5 + 6 : o.lat + 6;
    const lon = p ? (o.lon + p.lon) * 0.5 : o.lon;
    setFocusTarget((prev) => ({ lat, lon, seq: (prev?.seq ?? 0) + 1 }));
  };

  const handleSelectRoute = useCallback((row: LiveRouteRow) => {
    setHoverRouteId(row.id);
    setFocusTarget((prev) => ({
      lat: (row.focusLat + row.destLat) * 0.5,
      lon: (row.focusLon + row.destLon) * 0.5,
      seq: (prev?.seq ?? 0) + 1,
    }));
  }, []);

  const liveActive = !model.isStandby && (model.proxyConns > 0 || model.directConns > 0);
  const topDestLabels = model.routes.slice(0, 3).map((r) => r.destLabel);

  return (
    <section className="instrument-panel">
      <div className="px-4 sm:px-5 py-2.5 flex flex-wrap items-center justify-between gap-2.5 border-b border-line">
        <div className="flex items-center gap-2.5 min-w-0 flex-1">
          <span className="inline-flex items-center gap-1.5 text-sm font-semibold tracking-[-0.015em] text-ink shrink-0">
            <Globe className="w-4 h-4 text-brand-ink" />
            全球路由雷达
          </span>
          <span className={`status-dot ${liveActive ? 'is-ok' : proxyRunning ? 'is-info' : 'is-mute'}`} />
          <div className="hidden md:flex items-center gap-1.5 text-xs text-ink-2 min-w-0 truncate">
            <span className="font-medium text-ink">{model.origin.label}</span>
            {model.primaryProxy ? (
              <>
                <ArrowRight className="w-3 h-3 text-faint shrink-0" />
                <span className="font-medium text-brand-ink">{model.primaryProxy.label}</span>
              </>
            ) : null}
            {topDestLabels.length > 0 ? (
              <>
                <ArrowRight className="w-3 h-3 text-faint shrink-0" />
                <span className="text-quiet truncate">{topDestLabels.join(' · ')}</span>
              </>
            ) : null}
          </div>
          {liveActive && model.totalDownSpeed > 128 ? (
            <Badge variant="tag" size="xs" tone="ok" className="hidden lg:inline-flex mono tabular">
              ↓ {formatSpeed(model.totalDownSpeed)}
            </Badge>
          ) : null}
        </div>

        <div className="flex items-center gap-1.5 shrink-0">
          {!collapsed ? (
            <>
              <SegmentedControl
                value={viewMode}
                onChange={handleModeChange}
                options={MODE_OPTIONS}
                soft
                aria-label="切换地球视图模式"
              />
              {viewMode === '3d' ? (
                <Button
                  size="icon-xs"
                  variant="ghost"
                  onClick={handleRecenter}
                  tooltip="视角归位到当前主链路"
                  aria-label="视角归位"
                >
                  <Compass className="w-3.5 h-3.5" />
                </Button>
              ) : null}
            </>
          ) : null}
          <Button
            size="xs"
            variant="ghost"
            onClick={handleToggleCollapse}
            tooltip={collapsed ? '展开全球路由地球' : '收起为精简路由条'}
          >
            {collapsed ? (
              <>
                <ChevronDown className="w-3.5 h-3.5" />
                <span className="hidden sm:inline">展开</span>
              </>
            ) : (
              <>
                <ChevronUp className="w-3.5 h-3.5" />
                <span className="hidden sm:inline">收起</span>
              </>
            )}
          </Button>
        </div>
      </div>

      {collapsed ? (
        <div className="px-4 sm:px-5 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs bg-shell">
          <div className="flex items-center gap-2 min-w-0 flex-wrap">
            <Badge variant="tag" size="xs" tone="mute">本机</Badge>
            <span className="font-medium text-ink">{model.origin.label}</span>
            {model.primaryProxy ? (
              <>
                <ArrowRight className="w-3.5 h-3.5 text-faint" />
                <Badge variant="tag" size="xs" tone="ok">出口</Badge>
                <span className="font-medium text-brand-ink">{model.primaryProxy.label}</span>
              </>
            ) : null}
            {topDestLabels.length > 0 ? (
              <>
                <ArrowRight className="w-3.5 h-3.5 text-faint" />
                <span className="text-ink-2 truncate">{topDestLabels.join(' / ')}</span>
              </>
            ) : null}
          </div>
          <span className="text-2xs mono text-quiet tabular">
            代理 {model.proxyConns} · 直连 {model.directConns}
          </span>
        </div>
      ) : (
        <div className="grid grid-cols-1 xl:grid-cols-[minmax(0,1fr)_324px]">
          <Suspense
            fallback={
              <div className="h-[270px] sm:h-[330px] lg:h-[352px] radar-stage-bg grid place-items-center p-6">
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
          <RouteRadarSidebar
            model={model}
            activeRouteId={hoverRouteId}
            manualOrigin={manualOrigin}
            onChangeManualOrigin={handleChangeOrigin}
            onSelectRoute={handleSelectRoute}
            onHoverRouteId={setHoverRouteId}
          />
        </div>
      )}
    </section>
  );
});
