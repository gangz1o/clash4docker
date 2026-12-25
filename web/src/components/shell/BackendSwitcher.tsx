import { Server } from 'lucide-react';
import { useAppSession } from '@/context/AppSessionContext';

export function BackendSwitcher() {
  const { overview, activeBackendId, setActiveBackendId } = useAppSession();
  const backends = overview?.remoteBackends ?? [];

  if (backends.length <= 1) return null;

  return (
    <div className="inline-flex items-center gap-1.5 h-[var(--h-ctrl-bar)] px-3 rounded-full bg-well border border-line text-xs text-ink">
      <Server className="w-3.5 h-3.5 text-brand-ink shrink-0" />
      <select
        aria-label="切换 Mihomo 后端"
        value={activeBackendId}
        onChange={(e) => setActiveBackendId(e.target.value)}
        className="bg-transparent border-0 text-xs font-medium text-ink outline-none cursor-pointer pr-1"
      >
        {backends.map((b) => (
          <option key={b.id} value={b.id}>
            {b.name}
          </option>
        ))}
      </select>
    </div>
  );
}
