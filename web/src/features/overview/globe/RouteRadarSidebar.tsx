import { ArrowRight, MapPin, RotateCcw } from 'lucide-react';
import { useRef, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Popover } from '@/components/ui/Popover';
import { FlagRect } from '@/features/overview/EgressFlag';
import { ORIGIN_PRESETS, type GeoCoord } from '@/features/overview/globe/geoCatalog';
import { shortPlaceName, stripFlagEmojis } from '@/features/overview/globe/placeFormat';
import type { LiveRouteRow, RouteRadarModel } from '@/features/overview/globe/routeTypes';
import { formatSpeed } from '@/lib/format';

interface RouteRadarSidebarProps {
  model: RouteRadarModel;
  activeRouteId: string | null;
  manualOrigin: GeoCoord | null;
  onChangeManualOrigin: (coord: GeoCoord | null) => void;
  onSelectRoute: (route: LiveRouteRow) => void;
  onHoverRouteId: (routeId: string | null) => void;
}

export function RouteRadarSidebar({
  model,
  activeRouteId,
  manualOrigin,
  onChangeManualOrigin,
  onSelectRoute,
  onHoverRouteId,
}: RouteRadarSidebarProps) {
  const [originOpen, setOriginOpen] = useState(false);
  const originBtnRef = useRef<HTMLButtonElement | null>(null);

  return (
    <aside className="flex flex-col justify-between border-t xl:border-t-0 xl:border-l border-line bg-card min-w-0">
      {/* 1. Active 3-hop path summary */}
      <div className="px-4 py-3 border-b border-line space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs font-medium text-ink-2">当前路径锚点</span>
          <Button
            ref={originBtnRef}
            size="xs"
            variant="ghost"
            onClick={() => setOriginOpen((v) => !v)}
            className="text-2xs text-quiet hover:text-ink"
          >
            <MapPin className="w-3 h-3" />
            {manualOrigin ? `已锁定 ${manualOrigin.label}` : '设置本机城市'}
          </Button>
        </div>

        <div className="flex items-center gap-1.5 text-xs min-w-0">
          <span className="inline-flex items-center gap-1.5 px-2 py-1 rounded-sm bg-well text-ink font-medium truncate max-w-[44%]">
            <FlagRect code={model.origin.code} size="sm" />
            <span className="truncate">{model.origin.label}</span>
          </span>
          <ArrowRight className="w-3.5 h-3.5 text-faint shrink-0" />
          {model.primaryProxy ? (
            <span className="inline-flex items-center gap-1.5 px-2 py-1 rounded-sm bg-brand-wash border border-brand-bd text-brand-ink font-medium truncate flex-1 min-w-0">
              <FlagRect code={model.primaryProxy.code} size="sm" />
              <span className="truncate">{model.primaryProxy.label}</span>
            </span>
          ) : (
            <span className="px-2 py-1 rounded-sm bg-well text-quiet truncate flex-1">
              直连模式
            </span>
          )}
        </div>

        <div className="text-2xs text-quiet truncate">
          {model.origin.sublabel}
          {model.primaryProxy?.proxyName ? ` · 节点 ${stripFlagEmojis(model.primaryProxy.proxyName)}` : ''}
        </div>
      </div>

      {/* 2. Live top routes list (hover/click to spotlight & pan 3D globe) */}
      <div className="flex-1 min-h-0 flex flex-col">
        <div className="px-4 pt-2.5 pb-1.5 flex items-center justify-between gap-2">
          <span className="text-xs font-medium text-ink-2">
            {model.isStandby ? '连通基线路径' : '活跃地理链路'}
          </span>
          <span className="text-2xs mono text-quiet tabular">
            {model.isStandby ? '待机' : `${model.routes.length} 条`}
          </span>
        </div>

        <div className="px-2 pb-2 space-y-0.5 overflow-y-auto max-h-[196px]">
          {model.routes.length === 0 ? (
            <div className="px-2 py-6 text-center text-xs text-quiet">
              暂无跨区活跃路由，发起请求后自动点亮飞线
            </div>
          ) : (
            model.routes.map((row) => {
              const active = activeRouteId === row.id;
              const destShort = shortPlaceName(row.destLabel, row.destCode);
              const chainText =
                row.kind === 'direct'
                  ? `直连 → ${destShort}`
                  : row.exitOnly
                    ? `${row.hops.join(' → ')} · 出站`
                    : `${row.hops.join(' → ')} → ${destShort}`;
              return (
                <button
                  key={row.id}
                  type="button"
                  onMouseEnter={() => onHoverRouteId(row.id)}
                  onMouseLeave={() => onHoverRouteId(null)}
                  onClick={() => onSelectRoute(row)}
                  className={`w-full px-2.5 py-1.5 rounded-sm border text-left transition-colors cursor-pointer flex items-center justify-between gap-2 ${
                    active
                      ? 'bg-brand-wash border-brand-bd'
                      : 'bg-transparent border-transparent hover:bg-shell'
                  }`}
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5 min-w-0">
                      <FlagRect code={row.destCode || row.exitCode} size="xs" />
                      <span className="text-xs font-medium text-ink truncate">
                        {chainText}
                      </span>
                    </div>
                    {row.sampleHosts.length > 0 ? (
                      <div className="text-2xs mono text-quiet truncate pl-5 mt-0.5">
                        {row.sampleHosts[0]}
                        {row.sampleHosts.length > 1 ? ` +${row.sampleHosts.length - 1}` : ''}
                      </div>
                    ) : null}
                  </div>
                  <div className="shrink-0 text-right tabular">
                    {row.standby ? (
                      <Badge variant="tag" size="xs" tone="mute">基线</Badge>
                    ) : row.downSpeed + row.upSpeed > 128 ? (
                      <div className="text-2xs mono font-medium text-brand-ink">
                        ↓ {formatSpeed(row.downSpeed)}
                      </div>
                    ) : (
                      <div className="text-2xs mono text-ink-2">{row.count} 连接</div>
                    )}
                  </div>
                </button>
              );
            })
          )}
        </div>
      </div>

      {/* 3. Compact semantic legend */}
      <div className="px-4 py-2.5 border-t border-line bg-shell flex flex-wrap items-center justify-between gap-2 text-2xs text-quiet">
        <div className="flex items-center gap-3 flex-wrap">
          <span className="inline-flex items-center gap-1">
            <span className="status-dot is-ok" />代理
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="status-dot is-ai" />中转
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="status-dot is-info" />直连
          </span>
          {model.rejectCount > 0 ? (
            <span className="inline-flex items-center gap-1 text-st-err-tx font-medium tabular">
              <span className="status-dot is-err" />拦截 {model.rejectCount}
            </span>
          ) : null}
        </div>
        <span className="mono tabular text-ink-2">
          {model.proxyConns + model.directConns} 追踪
        </span>
      </div>

      <Popover
        open={originOpen}
        onClose={() => setOriginOpen(false)}
        anchorRef={originBtnRef}
        align="right"
        width={260}
        mobileTitle="设置本机起点城市"
      >
        <div className="space-y-2.5">
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-semibold text-ink">选择本机位置锚点</span>
            {manualOrigin ? (
              <Button
                size="xs"
                variant="ghost"
                onClick={() => {
                  onChangeManualOrigin(null);
                  setOriginOpen(false);
                }}
              >
                <RotateCcw className="w-3 h-3" />
                自动探测
              </Button>
            ) : null}
          </div>
          <p className="text-2xs text-quiet m-0">
            开启 TUN 透明接管时直连出口会被代理覆盖，可在此手动锁定本机所在城市。
          </p>
          <div className="grid grid-cols-3 gap-1.5">
            {ORIGIN_PRESETS.map((city) => {
              const selected = manualOrigin?.label === city.label;
              return (
                <button
                  key={city.label}
                  type="button"
                  onClick={() => {
                    onChangeManualOrigin(city);
                    setOriginOpen(false);
                  }}
                  className={`px-2.5 py-1.5 rounded-pill border text-xs cursor-pointer transition-colors ${
                    selected
                      ? 'bg-brand-wash border-brand-bd text-brand-ink font-medium'
                      : 'bg-well border-transparent text-ink hover:bg-well-hover'
                  }`}
                >
                  {city.label}
                </button>
              );
            })}
          </div>
        </div>
      </Popover>
    </aside>
  );
}
