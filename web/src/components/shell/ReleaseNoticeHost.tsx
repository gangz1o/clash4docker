import { Laptop } from 'lucide-react';
import { Suspense, lazy, useEffect, useRef, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { useAppSession } from '@/context/AppSessionContext';
import { useAppUpdate } from '@/context/AppUpdateContext';
import {
  consumeJustInitialized,
  detectCurrentPlatform,
  markReleaseVersionSeen,
  normalizeDisplayVersion,
  shouldShowReleaseNotice,
} from '@/lib/platformRelease';

const LazyReleasePlatformsDialog = lazy(() =>
  import('@/components/shell/ReleasePlatformsDialog').then((m) => ({
    default: m.ReleasePlatformsDialog,
  })),
);

interface MountedDialogProps {
  open: boolean;
  version?: string;
  readOnly: boolean;
  freshInstall?: boolean;
  showOnceHint?: boolean;
  onClose: () => void;
  onAfterClose: () => void;
  onDownloadClick?: () => void;
  onOpenWebDAV?: () => void;
}

function MountedReleaseDialog(props: MountedDialogProps) {
  const { info: appUpdateInfo } = useAppUpdate();
  return (
    <Suspense fallback={null}>
      <LazyReleasePlatformsDialog
        {...props}
        currentPlatform={detectCurrentPlatform(appUpdateInfo)}
      />
    </Suspense>
  );
}

export function ReleaseNoticeHost({ onOpenWebDAV }: { onOpenWebDAV?: () => void }) {
  const { auth, overview } = useAppSession();
  const [mounted, setMounted] = useState(false);
  const [open, setOpen] = useState(false);
  const [freshInstall, setFreshInstall] = useState(false);
  const checkedVersionRef = useRef('');

  const version = normalizeDisplayVersion(auth?.version || overview?.version);
  const ready = Boolean(
    auth?.authenticated && (auth.initialized || auth.mode === 'readonly') && version,
  );

  useEffect(() => {
    if (!ready || checkedVersionRef.current === version) return;
    checkedVersionRef.current = version;
    if (!shouldShowReleaseNotice(version)) return;
    setFreshInstall(consumeJustInitialized());
    setMounted(true);
    setOpen(true);
  }, [ready, version]);

  if (!mounted) return null;

  const dismiss = () => {
    markReleaseVersionSeen(version);
    setOpen(false);
  };

  return (
    <MountedReleaseDialog
      open={open}
      version={version}
      readOnly={Boolean(overview?.readOnly)}
      freshInstall={freshInstall}
      showOnceHint
      onClose={dismiss}
      onAfterClose={() => setMounted(false)}
      onDownloadClick={() => markReleaseVersionSeen(version)}
      onOpenWebDAV={onOpenWebDAV}
    />
  );
}

export function ReleasePlatformsButton({
  readOnly,
  onOpenWebDAV,
}: {
  readOnly: boolean;
  onOpenWebDAV?: () => void;
}) {
  const { auth, overview } = useAppSession();
  const [mounted, setMounted] = useState(false);
  const [open, setOpen] = useState(false);

  return (
    <>
      <Button
        size="sm"
        variant="secondary"
        onClick={() => {
          setMounted(true);
          setOpen(true);
        }}
      >
        <Laptop className="w-3.5 h-3.5" />
        全平台客户端
      </Button>
      {mounted ? (
        <MountedReleaseDialog
          open={open}
          version={auth?.version || overview?.version}
          readOnly={readOnly}
          onClose={() => setOpen(false)}
          onAfterClose={() => setMounted(false)}
          onOpenWebDAV={onOpenWebDAV}
        />
      ) : null}
    </>
  );
}
