import { Server } from 'lucide-react';
import { Select } from '@/components/ui/Select';
import { useAppSession } from '@/context/AppSessionContext';

export function BackendSwitcher() {
  const { overview, activeBackendId, setActiveBackendId } = useAppSession();
  const backends = overview?.remoteBackends ?? [];

  if (backends.length <= 1) return null;

  return (
    <Select
      variant="pill"
      align="right"
      aria-label="切换 Mihomo 后端"
      leadingIcon={<Server className="w-3.5 h-3.5 text-brand-ink shrink-0" />}
      value={activeBackendId}
      onChange={(e) => setActiveBackendId(e.target.value)}
      className="max-w-[180px]"
    >
      {backends.map((b) => (
        <option key={b.id} value={b.id}>
          {b.name}
        </option>
      ))}
    </Select>
  );
}
