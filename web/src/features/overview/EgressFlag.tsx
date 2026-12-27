import { Globe } from 'lucide-react';
import { useEffect, useState } from 'react';
import type { IPProfile } from '@/types/network';

export const MASK_IP_KEY = 'glash-overview-mask-ip';

export function readMaskPref(): boolean {
  try {
    return localStorage.getItem(MASK_IP_KEY) === '1';
  } catch {
    return false;
  }
}

export function formatIpLocation(p?: IPProfile | null): string {
  if (!p) return '';
  const list: string[] = [];
  for (const part of [p.country, p.region, p.city]) {
    if (part && !list.includes(part)) list.push(part);
  }
  return list.join(' · ');
}

export function FlagCircle({ code, size = 'md' }: { code?: string; size?: 'xs' | 'sm' | 'md' }) {
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    setFailed(false);
  }, [code]);
  const lower = (code || '').toLowerCase();
  const cls = size === 'md' ? 'w-8 h-8' : size === 'sm' ? 'w-5 h-5' : 'w-3.5 h-3.5';
  const iconCls = size === 'md' ? 'w-4 h-4' : size === 'sm' ? 'w-3 h-3' : 'w-2.5 h-2.5';
  if (/^[a-z]{2}$/.test(lower) && !failed) {
    return (
      <span className={`flag-avatar ${cls} rounded-full overflow-hidden shrink-0 inline-flex`}>
        <img
          src={`./flags/${lower}.svg`}
          alt={code}
          loading="lazy"
          onError={() => setFailed(true)}
          className="w-full h-full object-cover block"
        />
      </span>
    );
  }
  return (
    <span
      className={`${cls} rounded-full shrink-0 inline-flex items-center justify-center bg-well text-quiet`}
    >
      <Globe className={iconCls} />
    </span>
  );
}

export function FlagRect({ code, size = 'xs' }: { code?: string; size?: 'xs' | 'sm' | 'md' }) {
  const [stage, setStage] = useState<'rect' | 'circle' | 'fallback'>('rect');

  useEffect(() => {
    setStage('rect');
  }, [code]);

  const lower = (code || '').toLowerCase();
  const sizeCls =
    size === 'md' ? 'flag-rect-md' : size === 'sm' ? 'flag-rect-sm' : 'flag-rect-xs';

  if (/^[a-z]{2}$/.test(lower) && stage !== 'fallback') {
    const src = stage === 'rect' ? `./flags-rect/${lower}.svg` : `./flags/${lower}.svg`;
    return (
      <span className={`flag-rect ${sizeCls}`}>
        <img
          src={src}
          alt={code}
          loading="lazy"
          decoding="async"
          onError={() => setStage((s) => (s === 'rect' ? 'circle' : 'fallback'))}
          className="w-full h-full object-cover block"
        />
      </span>
    );
  }
  return (
    <span className={`flag-rect ${sizeCls} bg-well text-quiet`}>
      <Globe className="w-2.5 h-2.5" />
    </span>
  );
}
