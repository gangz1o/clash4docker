import { useId, useMemo, useState } from 'react';
import type { TelemetryPoint } from '@/hooks/useMihomoTraffic';
import { formatBytes, formatSpeed } from '@/lib/format';

export type ChartMetric = 'traffic' | 'memory';

const SLOT_COUNT = 60;

interface HeroTelemetryChartProps {
  history: TelemetryPoint[];
  metric: ChartMetric;
  connected: boolean;
}

function formatClock(ts: number): string {
  if (!ts) return '--:--:--';
  return new Date(ts).toLocaleTimeString('zh-CN', { hour12: false });
}

export function HeroTelemetryChart({
  history,
  metric,
  connected,
}: HeroTelemetryChartProps) {
  const uid = useId().replace(/:/g, '');
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const width = 720;
  const height = 180;
  const padTop = 10;
  const padBottom = 8;
  const plotH = height - padTop - padBottom;

  const points: TelemetryPoint[] = useMemo(() => {
    const trimmed = history.slice(-SLOT_COUNT);
    const padLen = Math.max(0, SLOT_COUNT - trimmed.length);
    const lastTs = trimmed[trimmed.length - 1]?.ts ?? Date.now();
    const firstTs = trimmed[0]?.ts ?? lastTs;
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

  const xOf = (idx: number) => (idx / Math.max(1, points.length - 1)) * width;
  const yOf = (val: number) => padTop + plotH - (Math.min(val, maxVal) / maxVal) * plotH;

  const linePath = (pick: (p: TelemetryPoint) => number) =>
    points
      .map((p, idx) => `${idx === 0 ? 'M' : 'L'}${xOf(idx).toFixed(1)},${yOf(pick(p)).toFixed(1)}`)
      .join(' ');

  const areaPath = (pick: (p: TelemetryPoint) => number) => {
    const line = linePath(pick);
    const baseline = (padTop + plotH).toFixed(1);
    return `${line} L${width},${baseline} L0,${baseline} Z`;
  };

  const activePoint =
    hoverIdx !== null && hoverIdx >= 0 && hoverIdx < points.length ? points[hoverIdx] : null;
  const activeX = hoverIdx !== null ? xOf(hoverIdx) : 0;
  const formatY = (v: number) => (metric === 'traffic' ? formatSpeed(v) : formatBytes(v));

  return (
    <div>
      <div className="grid grid-cols-[58px_minmax(0,1fr)] gap-2.5 items-stretch">
        <div className="flex flex-col justify-between text-right text-2xs mono text-quiet py-1 select-none">
          <span>{formatY(maxVal)}</span>
          <span>{formatY(maxVal / 2)}</span>
          <span>0</span>
        </div>

        <div
          className="relative w-full"
          onMouseLeave={() => setHoverIdx(null)}
          onMouseMove={(e) => {
            const rect = e.currentTarget.getBoundingClientRect();
            const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
            setHoverIdx(Math.round(ratio * (points.length - 1)));
          }}
        >
          <svg
            viewBox={`0 0 ${width} ${height}`}
            className="w-full h-[180px] block overflow-visible"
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

            {[padTop, padTop + plotH / 2, padTop + plotH].map((y, idx) => (
              <line
                key={idx}
                x1="0"
                y1={y}
                x2={width}
                y2={y}
                stroke="var(--line)"
                strokeDasharray={idx === 2 ? undefined : '2 3'}
                strokeWidth="1"
              />
            ))}

            {metric === 'traffic' ? (
              <>
                <path d={areaPath((p) => p.down)} fill={`url(#area-${uid})`} />
                <path
                  d={linePath((p) => p.down)}
                  fill="none"
                  stroke="var(--brand)"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
                <path
                  d={linePath((p) => p.up)}
                  fill="none"
                  stroke="var(--st-info-tx)"
                  strokeWidth="1.6"
                  strokeDasharray="4 3"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </>
            ) : (
              <>
                <path d={areaPath((p) => p.memory)} fill={`url(#mem-${uid})`} />
                <path
                  d={linePath((p) => p.memory)}
                  fill="none"
                  stroke="var(--st-info-tx)"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </>
            )}

            {hoverIdx !== null ? (
              <line
                x1={activeX}
                y1={padTop}
                x2={activeX}
                y2={padTop + plotH}
                stroke="var(--line-strong)"
                strokeWidth="1"
              />
            ) : null}
          </svg>

          {activePoint ? (
            <div
              className="pointer-events-none absolute top-1.5 px-2.5 py-1.5 rounded-xs bg-card border border-line-strong shadow-popover text-xs tabular z-10"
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
                  内存 {formatBytes(activePoint.memory)}
                </div>
              )}
            </div>
          ) : null}
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-ink-2 mt-2 pl-[68px] tabular">
        <div className="flex items-center gap-4">
          {metric === 'traffic' ? (
            <>
              <span className="inline-flex items-center gap-1.5">
                <span className="w-2.5 h-[2px] rounded-full bg-brand" />
                <span>下行</span>
                <span className="mono text-quiet">峰值 {formatSpeed(peakDown)}</span>
              </span>
              <span className="inline-flex items-center gap-1.5">
                <span className="w-2.5 h-[2px] rounded-full bg-st-info-tx" />
                <span>上行</span>
                <span className="mono text-quiet">峰值 {formatSpeed(peakUp)}</span>
              </span>
            </>
          ) : (
            <span className="inline-flex items-center gap-1.5">
              <span className="w-2.5 h-[2px] rounded-full bg-st-info-tx" />
              <span>内核内存</span>
              <span className="mono text-quiet">峰值 {formatBytes(peakMem)}</span>
            </span>
          )}
        </div>
        <span className="text-2xs text-quiet">{connected ? '最近 60 秒实时流' : '离线'}</span>
      </div>
    </div>
  );
}
