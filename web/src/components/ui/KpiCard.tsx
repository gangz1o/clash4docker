import type { ReactNode } from 'react';

interface KpiCardProps {
  label: string;
  value: string;
  meta?: string;
  badge?: ReactNode;
}

export function KpiCard({ label, value, meta, badge }: KpiCardProps) {
  return (
    <div className="surface-card px-4 py-3.5 flex flex-col gap-1.5">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-ink-2">{label}</span>
        {badge}
      </div>
      <div className="text-xl font-semibold tracking-[-0.03em] text-ink tabular">{value}</div>
      {meta ? <div className="text-xs text-quiet tabular truncate">{meta}</div> : null}
    </div>
  );
}
