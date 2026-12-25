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

export function FlagCircle({ code, size = 'md' }: { code?: string; size?: 'sm' | 'md' }) {
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    setFailed(false);
  }, [code]);
  const lower = (code || '').toLowerCase();
  const cls = size === 'md' ? 'w-8 h-8' : 'w-5 h-5';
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
      <Globe className={size === 'md' ? 'w-4 h-4' : 'w-3 h-3'} />
    </span>
  );
}
