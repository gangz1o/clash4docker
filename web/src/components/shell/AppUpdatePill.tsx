import { ArrowUpCircle, Loader2 } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { useAppSession } from '@/context/AppSessionContext';
import { useAppUpdate } from '@/context/AppUpdateContext';

interface AppUpdatePillProps {
  onOpenMaintenance?: () => void;
}

export function AppUpdatePill({ onOpenMaintenance }: AppUpdatePillProps) {
  const { activeBackendId } = useAppSession();
  const { info, restarting } = useAppUpdate();

  if (activeBackendId !== 'local') return null;

  if (restarting) {
    return (
      <Badge tone="info" size="xs" className="shrink-0">
        <Loader2 className="w-3 h-3 animate-spin" />
        <span>更新重启中...</span>
      </Badge>
    );
  }

  if (!info?.updateAvailable) return null;

  return (
    <Badge
      tone="info"
      size="xs"
      dot
      onClick={onOpenMaintenance}
      tooltip={`glash ${info.latestVersion} 可用，点击前往更新`}
      className="shrink-0 hidden sm:inline-flex"
    >
      <ArrowUpCircle className="w-3 h-3" />
      <span>{info.latestVersion}</span>
    </Badge>
  );
}
