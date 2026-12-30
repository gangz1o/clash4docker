import { ArrowRight, ChevronUp, Compass, MapPin, Plus, Power, RefreshCw, Settings } from 'lucide-react';
import { useRef, useState } from 'react';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { FlagRect } from '@/features/overview/EgressFlag';
import type { GeoCoord } from '@/features/overview/globe/geoCatalog';
import { OriginAnchorPopover } from '@/features/overview/globe/OriginAnchorPopover';
import { shortPlaceName } from '@/features/overview/globe/placeFormat';
import type { RadarViewMode, RouteRadarModel } from '@/features/overview/globe/routeTypes';
import { maskIP } from '@/lib/format';
import type { MihomoStatus, NavSection, Profile } from '@/types/glash';
import type { EgressReport, PurityReport } from '@/types/network';

const PURITY_SHORT: Record<PurityReport['ipType'], string> = {
  residential: '住宅 ISP',
  business: '商宽',
  datacenter: '机房',
  education: '教育网',
  government: '政务',
  unknown: '未知',
};

const RISK_TONE: Record<PurityReport['riskLevel'], BadgeTone> = {
  low: 'ok',
  medium: 'warn',
  high: 'err',
  unknown: 'mute',
};

interface RouteRadarOverlaysProps {
  isLocal: boolean;
  proxyRunning: boolean;
  readOnly: boolean;
  activeProfile?: Profile | null;
  mihomo: MihomoStatus;
  egress: EgressReport | null;
  purity: PurityReport | null;
  model: RouteRadarModel;
  viewMode: RadarViewMode;
  manualOrigin: GeoCoord | null;
  maskedIp: boolean;
  busyPower: boolean;
  onModeChange: (mode: RadarViewMode) => void;
  onRecenter: () => void;
  onCollapse: () => void;
  onChangeOrigin: (coord: GeoCoord | null) => void;
  onStartProxy: () => void;
  onNavigate: (section: NavSection) => void;
  onRefreshProbe?: () => void;
  refreshingProbe?: boolean;
}

export function RouteRadarOverlays({
  isLocal, proxyRunning, readOnly, activeProfile, mihomo, egress, purity, model,
  viewMode, manualOrigin, maskedIp, busyPower, onModeChange, onRecenter, onCollapse,
  onChangeOrigin, onStartProxy, onNavigate, onRefreshProbe, refreshingProbe,
}: RouteRadarOverlaysProps) {
  const [originOpen, setOriginOpen] = useState(false);
  const originBtnRef = useRef<HTMLButtonElement | null>(null);

  const originLabel = shortPlaceName(model.origin.label, model.origin.code);
  const proxyLabel = model.primaryProxy
    ? shortPlaceName(model.primaryProxy.label, model.primaryProxy.code)
    : '';
  const proxyMain = egress?.proxy.ipv4 ?? egress?.proxy.ipv6 ?? null;
  const liveActive = !model.isStandby && (model.proxyConns > 0 || model.directConns > 0);
  const noProfile = isLocal && !proxyRunning && !activeProfile && !readOnly;
  const stopped = isLocal && !proxyRunning && !noProfile;

  const statusDot = mihomo.lastError && !proxyRunning
    ? 'is-err'
    : !proxyRunning && isLocal
      ? 'is-warn'
      : liveActive
        ? 'is-ok'
        : 'is-info';

  return (
    <>
      <div className="absolute top-3 left-3.5 sm:top-4 sm:left-4 z-10 flex items-center gap-1.5 max-w-[calc(100%-208px)] lg:max-w-[calc(100%-188px)]">
        <div className="inline-flex items-center gap-1.5 sm:gap-2 px-2.5 sm:px-3 py-1.5 rounded-pill bg-card/95 shadow-card text-xs min-w-0 max-w-full">
          <span className={`status-dot ${statusDot}`} />
          {proxyRunning || !isLocal ? (
            <div className="inline-flex items-center gap-1 sm:gap-1.5 min-w-0">
              <FlagRect code={model.origin.code} size="xs" />
              <span className="font-medium text-ink truncate max-w-[44px] sm:max-w-[68px]">{originLabel}</span>
              {model.primaryProxy ? (
                <>
                  <ArrowRight className="w-3 h-3 text-quiet shrink-0" />
                  <FlagRect code={model.primaryProxy.code} size="xs" />
                  <span className="font-semibold text-brand-ink truncate max-w-[48px] sm:max-w-[78px]">{proxyLabel}</span>
                </>
              ) : null}
              {proxyMain?.latencyMs ? (
                <span className="hidden sm:inline mono text-2xs text-quiet tabular shrink-0">
                  · {proxyMain.latencyMs} ms
                </span>
              ) : null}
            </div>
          ) : (
            <span className="font-medium text-ink-2 truncate">
              {noProfile ? '待机中' : '已关闭'}
            </span>
          )}
          <Button
            ref={originBtnRef}
            size="icon-xs"
            variant="ghost"
            onClick={() => setOriginOpen((v) => !v)}
            tooltip={manualOrigin ? `锚点：${manualOrigin.label}` : '设置起点城市'}
            aria-label="设置起点城市"
            className="h-5 w-5 -mr-1 shrink-0 text-quiet hover:text-ink"
          >
            <MapPin className="w-3 h-3" />
          </Button>
        </div>
      </div>

      <div className="absolute top-3 right-3.5 sm:top-4 sm:right-4 z-10 inline-flex items-center gap-1.5">
        {onRefreshProbe ? (
          <button
            type="button"
            onClick={onRefreshProbe}
            disabled={refreshingProbe}
            aria-label={refreshingProbe ? '探测中' : '刷新探测'}
            className="lg:hidden inline-flex items-center justify-center w-7 h-7 rounded-pill bg-card/95 shadow-card text-ink-2 hover:text-ink active:scale-95 transition-colors cursor-pointer disabled:opacity-60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${refreshingProbe ? 'animate-spin' : ''}`} />
          </button>
        ) : null}
        <div className="inline-flex items-center gap-1 p-1 rounded-pill bg-card/95 shadow-card">
          <div className="inline-flex items-center rounded-pill bg-well/80 p-0.5" role="group" aria-label="地图视图">
            {(['3d', '2d'] as const).map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => onModeChange(m)}
                className={`px-2.5 py-0.5 rounded-pill border-0 text-2xs font-semibold uppercase transition-colors cursor-pointer ${
                  viewMode === m ? 'bg-card text-ink shadow-card' : 'bg-transparent text-quiet hover:text-ink'
                }`}
              >
                {m}
              </button>
            ))}
          </div>
          {viewMode === '3d' ? (
            <Button size="icon-xs" variant="ghost" onClick={onRecenter} tooltip="归位视角" aria-label="归位视角" className="h-6 w-6 text-quiet hover:text-ink">
              <Compass className="w-3.5 h-3.5" />
            </Button>
          ) : null}
          <Button size="icon-xs" variant="ghost" onClick={onCollapse} tooltip="收起雷达" aria-label="收起雷达" className="h-6 w-6 text-quiet hover:text-ink">
            <ChevronUp className="w-3.5 h-3.5" />
          </Button>
        </div>
      </div>

      <div className="absolute bottom-3 right-3.5 sm:bottom-4 sm:right-4 z-10 flex justify-end max-w-[calc(100%-28px)] sm:max-w-[300px]">
        {noProfile ? (
          <div className="rounded-card bg-card/95 shadow-popover px-3.5 py-3 space-y-2.5">
            <div className="flex items-center gap-2">
              <span className={`status-dot ${mihomo.lastError ? 'is-err' : 'is-warn'}`} />
              <span className="text-xs font-semibold text-ink">尚未添加配置源</span>
            </div>
            {mihomo.lastError ? (
              <div className="text-2xs mono text-st-err-tx truncate">{mihomo.lastError}</div>
            ) : null}
            <div className="flex items-center gap-1.5">
              <Button size="xs" variant="primary" onClick={() => onNavigate('profiles')}>
                <Plus className="w-3 h-3" />
                添加配置
              </Button>
              <Button size="xs" variant="ghost" onClick={() => onNavigate('settings')}>
                <Settings className="w-3 h-3" />
                系统设置
              </Button>
            </div>
          </div>
        ) : stopped ? (
          <div className="rounded-card bg-card/95 shadow-popover px-3.5 py-3 space-y-2">
            <div className="flex items-center justify-between gap-3">
              <div className="flex items-center gap-2 min-w-0">
                <span className={`status-dot ${mihomo.lastError ? 'is-err' : 'is-warn'}`} />
                <span className="text-xs font-semibold text-ink truncate">代理已关闭</span>
              </div>
              <Button size="xs" variant="primary" disabled={busyPower} onClick={onStartProxy}>
                <Power className="w-3 h-3" />
                {busyPower ? '开启中' : '开启代理'}
              </Button>
            </div>
            {mihomo.lastError ? (
              <div className="text-2xs mono text-st-err-tx truncate">{mihomo.lastError}</div>
            ) : null}
          </div>
        ) : proxyMain ? (
          <div className="android-solid-surface inline-flex items-center gap-1.5 h-7 px-2.5 rounded-pill bg-card/90 backdrop-blur-sm shadow-card text-2xs tabular max-w-full">
            <FlagRect code={proxyMain.countryCode} size="xs" />
            <span className="mono font-medium text-ink truncate">
              {maskedIp ? maskIP(proxyMain.ip) : proxyMain.ip}
            </span>
            {purity && !purity.error ? (
              <Badge variant="tag" size="xs" tone={RISK_TONE[purity.riskLevel]} className="shrink-0">
                {PURITY_SHORT[purity.ipType]}
              </Badge>
            ) : null}
          </div>
        ) : (
          <div className="android-solid-surface inline-flex items-center gap-1.5 h-7 px-2.5 rounded-pill bg-card/90 backdrop-blur-sm shadow-card text-2xs tabular text-ink-2">
            <span className={`status-dot ${liveActive ? 'is-ok' : 'is-info'}`} />
            <span className="whitespace-nowrap">
              {liveActive ? `${model.routes.length} 条链路 · 代理 ${model.proxyConns}` : '监听中'}
            </span>
          </div>
        )}
      </div>

      <OriginAnchorPopover
        open={originOpen}
        onClose={() => setOriginOpen(false)}
        anchorRef={originBtnRef}
        manualOrigin={manualOrigin}
        onChangeOrigin={onChangeOrigin}
      />
    </>
  );
}
