import { ArrowRight } from 'lucide-react';
import { Tooltip } from '@/components/ui/Tooltip';
import { FlagRect } from '@/features/overview/EgressFlag';

export interface RouteChipNode {
  label: string;
  code?: string;
}

interface RoutePathRibbonProps {
  origin: RouteChipNode;
  proxy?: RouteChipNode | null;
  dests: RouteChipNode[];
  /** Compact header variant hides the 2nd destination chip below xl to guard bar width. */
  responsiveHeader?: boolean;
}

export function RoutePathRibbon({
  origin,
  proxy,
  dests,
  responsiveHeader = false,
}: RoutePathRibbonProps) {
  const visible = dests.slice(0, 2);
  const extraCount = Math.max(0, dests.length - visible.length);

  return (
    <div className={responsiveHeader ? 'hidden md:flex items-center gap-1.5 min-w-0' : 'flex items-center gap-1.5 min-w-0 flex-wrap'}>
      <span className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-sm bg-well border border-line text-2xs font-medium text-ink shrink-0">
        <FlagRect code={origin.code} size="xs" />
        <span className="max-w-[72px] truncate">{origin.label}</span>
      </span>

      {proxy ? (
        <>
          <ArrowRight className="w-3 h-3 text-faint shrink-0" />
          <span className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-sm bg-brand-wash border border-brand-bd text-2xs font-medium text-brand-ink shrink-0">
            <FlagRect code={proxy.code} size="xs" />
            <span className="max-w-[80px] truncate">{proxy.label}</span>
          </span>
        </>
      ) : null}

      {visible.length > 0 ? (
        <>
          <ArrowRight className="w-3 h-3 text-faint shrink-0" />
          <div className="flex items-center gap-1 min-w-0">
            {visible.map((d, idx) => (
              <span
                key={d.label}
                className={`items-center gap-1.5 px-2 py-0.5 rounded-sm border border-line text-2xs text-ink-2 shrink-0 ${
                  responsiveHeader ? 'bg-shell' : 'bg-card'
                } ${responsiveHeader && idx === 1 ? 'hidden xl:inline-flex' : 'inline-flex'}`}
              >
                <FlagRect code={d.code} size="xs" />
                <span className="max-w-[76px] truncate">{d.label}</span>
              </span>
            ))}
            {extraCount > 0 ? (
              <Tooltip content={`其余目的地：${dests.slice(2).map((d) => d.label).join('、')}`}>
                <span className="inline-flex items-center px-1.5 py-0.5 rounded-sm bg-well text-2xs mono text-quiet shrink-0">
                  +{extraCount}
                </span>
              </Tooltip>
            ) : null}
          </div>
        </>
      ) : null}
    </div>
  );
}
