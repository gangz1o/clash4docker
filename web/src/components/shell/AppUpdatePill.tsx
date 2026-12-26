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
        <span>正在切换新版本...</span>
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
      tooltip={`检测到 glash ${info.latestVersion}，点击前往系统维护更新`}
      className="shrink-0 hidden sm:inline-flex"
    >
      <ArrowUpCircle className="w-3 h-3" />
      <span>{info.latestVersion} 可更新</span>
    </Badge>
  );
}
