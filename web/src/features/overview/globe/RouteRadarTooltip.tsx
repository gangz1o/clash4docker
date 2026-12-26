import type { HoverTarget } from '@/features/overview/globe/routeTypes';
import { formatSpeed } from '@/lib/format';

interface RouteRadarTooltipProps {
  hover: HoverTarget;
  canvasWidth: number;
  canvasHeight: number;
}

export function RouteRadarTooltip({
  hover,
  canvasWidth,
  canvasHeight,
}: RouteRadarTooltipProps) {
  const left = Math.max(10, Math.min(canvasWidth - 230, hover.x + 14));
  const top = Math.max(10, Math.min(canvasHeight - 110, hover.y - 24));
  const dotCls =
    hover.tone === 'brand'
      ? 'is-ok'
      : hover.tone === 'info'
        ? 'is-info'
        : hover.tone === 'relay'
          ? 'is-ai'
          : 'is-mute';

  return (
    <div
      className="pointer-events-none absolute z-20 w-[218px] px-3 py-2 rounded-md bg-card border border-line-strong shadow-popover text-xs space-y-1"
      style={{ left: `${left}px`, top: `${top}px` }}
    >
      <div className="flex items-center gap-1.5 min-w-0">
        <span className={`status-dot ${dotCls}`} />
        <span className="font-semibold text-ink truncate">{hover.title}</span>
      </div>
      <div className="text-2xs text-quiet truncate">{hover.subtitle}</div>
      {hover.detail ? (
        <div className="text-2xs mono text-ink-2 truncate">{hover.detail}</div>
      ) : null}
      {hover.count !== undefined && hover.count > 0 ? (
        <div className="flex items-center justify-between gap-2 pt-1 border-t border-line mono text-2xs tabular">
          <span className="text-ink-2">{hover.count} 连接</span>
          <span className="text-brand-ink">↓ {formatSpeed(hover.downSpeed ?? 0)}</span>
        </div>
      ) : null}
      {hover.hosts && hover.hosts.length > 0 ? (
        <div className="text-2xs mono text-quiet truncate pt-0.5">
          {hover.hosts.slice(0, 2).join(' · ')}
        </div>
      ) : null}
    </div>
  );
}
