import { useCallback, useId, useMemo, useState } from 'react';
import type { TelemetryPoint } from '@/hooks/useMihomoTraffic';
import { formatBytes, formatSpeed } from '@/lib/format';

export type ChartMetric = 'traffic' | 'memory';

const SLOT_COUNT = 60;
const WIDTH = 720;
const HEIGHT = 180;
const PAD_TOP = 10;
const PAD_BOTTOM = 8;
const PLOT_H = HEIGHT - PAD_TOP - PAD_BOTTOM;

interface HeroTelemetryChartProps {
  history: TelemetryPoint[];
  metric: ChartMetric;
  connected: boolean;
}

function formatClock(ts: number): string {
  return ts ? new Date(ts).toLocaleTimeString('zh-CN', { hour12: false }) : '--:--:--';
}

function buildLine(points: TelemetryPoint[], maxVal: number, pick: (p: TelemetryPoint) => number) {
  const denom = Math.max(1, points.length - 1);
  return points
    .map((p, idx) => {
      const x = (idx / denom) * WIDTH;
      const y = PAD_TOP + PLOT_H - (Math.min(pick(p), maxVal) / maxVal) * PLOT_H;
      return `${idx === 0 ? 'M' : 'L'}${x.toFixed(1)},${y.toFixed(1)}`;
    })
    .join(' ');
}

function buildArea(line: string) {
  const baseline = (PAD_TOP + PLOT_H).toFixed(1);
  return `${line} L${WIDTH},${baseline} L0,${baseline} Z`;
}

export function HeroTelemetryChart({ history, metric, connected }: HeroTelemetryChartProps) {
  const uid = useId().replace(/:/g, '');
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const points: TelemetryPoint[] = useMemo(() => {
    const trimmed = history.slice(-SLOT_COUNT);
    const padLen = Math.max(0, SLOT_COUNT - trimmed.length);
    const firstTs = trimmed[0]?.ts ?? Date.now();
    const baseMem = trimmed[0]?.memory ?? 0;
    const padded: TelemetryPoint[] = [];
    for (let i = 0; i < padLen; i++) {
      padded.push({
        ts: firstTs - (padLen - i) * 1000,
        up: 0,
        down: 0,
        memory: metric === 'memory' ? baseMem : 0,
      });
    }
    return [...padded, ...trimmed];
  }, [history, metric]);

  const { maxVal, peakDown, peakUp, peakMem } = useMemo(() => {
    let pDown = 0;
    let pUp = 0;
    let pMem = 0;
    for (const p of points) {
      if (p.down > pDown) pDown = p.down;
      if (p.up > pUp) pUp = p.up;
      if (p.memory > pMem) pMem = p.memory;
    }
    const ceiling =
      metric === 'traffic'
        ? Math.max(1024, Math.ceil(Math.max(pDown, pUp) * 1.18))
        : Math.max(1024 * 1024, Math.ceil(pMem * 1.2));
    return { maxVal: ceiling, peakDown: pDown, peakUp: pUp, peakMem: pMem };
  }, [metric, points]);

  const paths = useMemo(() => {
    if (metric === 'traffic') {
      const downLine = buildLine(points, maxVal, (p) => p.down);
      const upLine = buildLine(points, maxVal, (p) => p.up);
      return { downLine, downArea: buildArea(downLine), upLine, memLine: '', memArea: '' };
    }
    const memLine = buildLine(points, maxVal, (p) => p.memory);
    return { downLine: '', downArea: '', upLine: '', memLine, memArea: buildArea(memLine) };
  }, [metric, points, maxVal]);

  const setFromX = useCallback(
    (clientX: number, rect: DOMRect) => {
      if (rect.width <= 0) return;
      const ratio = Math.max(0, Math.min(1, (clientX - rect.left) / rect.width));
      setHoverIdx(Math.round(ratio * (points.length - 1)));
    },
    [points.length],
  );

  const activePoint =
    hoverIdx !== null && hoverIdx >= 0 && hoverIdx < points.length ? points[hoverIdx] : null;
  const activeX = hoverIdx !== null ? (hoverIdx / Math.max(1, points.length - 1)) * WIDTH : 0;
  const formatY = (v: number) => (metric === 'traffic' ? formatSpeed(v) : formatBytes(v));

  return (
    <div>
      <div className="grid grid-cols-[46px_minmax(0,1fr)] sm:grid-cols-[56px_minmax(0,1fr)] gap-1.5 sm:gap-2.5 items-stretch">
        <div className="flex flex-col justify-between text-right text-2xs mono text-quiet py-1 select-none">
          <span>{formatY(maxVal)}</span>
          <span>{formatY(maxVal / 2)}</span>
          <span>0</span>
        </div>

        <div
          className="relative w-full touch-pan-y"
          onMouseLeave={() => setHoverIdx(null)}
          onMouseMove={(e) => setFromX(e.clientX, e.currentTarget.getBoundingClientRect())}
          onTouchStart={(e) => {
            const t = e.touches[0];
            if (t) setFromX(t.clientX, e.currentTarget.getBoundingClientRect());
          }}
          onTouchMove={(e) => {
            const t = e.touches[0];
            if (t) setFromX(t.clientX, e.currentTarget.getBoundingClientRect());
          }}
          onTouchEnd={() => setHoverIdx(null)}
        >
          <svg
            viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
            className="w-full h-[148px] sm:h-[176px] block overflow-visible"
            preserveAspectRatio="none"
            aria-label="实时遥测曲线"
          >
            <defs>
              <linearGradient id={`area-${uid}`} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="var(--brand)" stopOpacity="0.2" />
                <stop offset="100%" stopColor="var(--brand)" stopOpacity="0.01" />
              </linearGradient>
              <linearGradient id={`mem-${uid}`} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="var(--st-info-tx)" stopOpacity="0.18" />
                <stop offset="100%" stopColor="var(--st-info-tx)" stopOpacity="0.01" />
              </linearGradient>
            </defs>

            {[PAD_TOP, PAD_TOP + PLOT_H / 2, PAD_TOP + PLOT_H].map((y, idx) => (
              <line
                key={idx}
                x1="0"
                y1={y}
                x2={WIDTH}
                y2={y}
                stroke="var(--line)"
                strokeDasharray={idx === 2 ? undefined : '2 3'}
                strokeWidth="1"
                vectorEffect="non-scaling-stroke"
              />
            ))}

            {metric === 'traffic' ? (
              <>
                <path d={paths.downArea} fill={`url(#area-${uid})`} />
                <path
                  d={paths.downLine}
                  fill="none"
                  stroke="var(--brand)"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  vectorEffect="non-scaling-stroke"
                />
                <path
                  d={paths.upLine}
                  fill="none"
                  stroke="var(--st-info-tx)"
                  strokeWidth="1.6"
                  strokeDasharray="4 3"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  vectorEffect="non-scaling-stroke"
                />
              </>
            ) : (
              <>
                <path d={paths.memArea} fill={`url(#mem-${uid})`} />
                <path
                  d={paths.memLine}
                  fill="none"
                  stroke="var(--st-info-tx)"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  vectorEffect="non-scaling-stroke"
                />
              </>
            )}

            {hoverIdx !== null ? (
              <line
                x1={activeX}
                y1={PAD_TOP}
                x2={activeX}
                y2={PAD_TOP + PLOT_H}
                stroke="var(--line-strong)"
                strokeWidth="1"
                vectorEffect="non-scaling-stroke"
              />
            ) : null}
          </svg>

          {activePoint ? (
            <div
              className="android-solid-surface pointer-events-none absolute top-1.5 px-2.5 py-1.5 rounded-card bg-card/95 backdrop-blur-md shadow-popover text-xs tabular z-10"
              style={{
                left: hoverIdx !== null && hoverIdx > points.length * 0.65 ? undefined : '10px',
                right: hoverIdx !== null && hoverIdx > points.length * 0.65 ? '10px' : undefined,
              }}
            >
              <div className="mono text-2xs text-quiet mb-0.5">{formatClock(activePoint.ts)}</div>
              {metric === 'traffic' ? (
                <div className="flex items-center gap-3 mono font-medium">
                  <span className="text-brand-ink">↓ {formatSpeed(activePoint.down)}</span>
                  <span className="text-st-info-tx">↑ {formatSpeed(activePoint.up)}</span>
                </div>
              ) : (
                <div className="mono font-medium text-st-info-tx">
                  {formatBytes(activePoint.memory)}
                </div>
              )}
            </div>
          ) : null}
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-ink-2 mt-2 sm:pl-[66px] tabular">
        <div className="flex items-center gap-4 flex-wrap">
          {metric === 'traffic' ? (
            <>
              <span className="inline-flex items-center gap-1.5">
                <span className="w-2.5 h-[2px] rounded-full bg-brand" />
                <span>下行</span>
                <span className="mono text-quiet">{formatSpeed(peakDown)}</span>
              </span>
              <span className="inline-flex items-center gap-1.5">
                <span className="w-2.5 h-[2px] rounded-full bg-st-info-tx" />
                <span>上行</span>
                <span className="mono text-quiet">{formatSpeed(peakUp)}</span>
              </span>
            </>
          ) : (
            <span className="inline-flex items-center gap-1.5">
              <span className="w-2.5 h-[2px] rounded-full bg-st-info-tx" />
              <span>峰值</span>
              <span className="mono text-quiet">{formatBytes(peakMem)}</span>
            </span>
          )}
        </div>
        <span className="text-2xs mono text-quiet">{connected ? '60s' : '--'}</span>
      </div>
    </div>
  );
}
