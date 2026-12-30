import { Save } from 'lucide-react';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Skeleton } from '@/components/ui/Skeleton';
import { WebDAVBackupsCard } from '@/features/settings/WebDAVBackupsCard';
import { WebDAVConnectionCard } from '@/features/settings/WebDAVConnectionCard';
import { WebDAVScopeCard } from '@/features/settings/WebDAVScopeCard';
import { WebDAVStatusCard } from '@/features/settings/WebDAVStatusCard';
import { useWebDAVController } from '@/features/settings/useWebDAVController';

interface WebDAVPanelProps {
  readOnly: boolean;
  onReloadSettings?: () => void;
  onDirtyChange?: (dirty: boolean) => void;
}

export function WebDAVPanel({ readOnly, onReloadSettings, onDirtyChange }: WebDAVPanelProps) {
  const c = useWebDAVController(onReloadSettings, onDirtyChange);

  if (c.loading && !c.report) {
    return (
      <Card className="p-6 space-y-3">
        <Skeleton className="h-5 w-40" />
        <Skeleton className="h-28 w-full" />
      </Card>
    );
  }
  if (!c.report || !c.draft) return null;

  const ready = c.report.config.enabled && Boolean(c.report.config.url?.trim());

  return (
    <div className="space-y-4">
      <WebDAVStatusCard
        report={c.report}
        dirty={c.isDirty}
        readOnly={readOnly}
        probing={c.probing}
        busyAction={c.syncAction}
        onProbe={() => void c.load(true)}
        onSync={(act) => void c.handleSync(act)}
      />

      <WebDAVConnectionCard
        config={c.draft}
        dirty={c.isDirty}
        readOnly={readOnly}
        testing={c.testing}
        saving={c.saving}
        onChange={c.setDraft}
        onTest={() => void c.handleTest()}
        onSave={() => void c.handleSave()}
      />

      <WebDAVScopeCard config={c.draft} readOnly={readOnly} onChange={c.setDraft} />

      <WebDAVBackupsCard
        backups={c.backups}
        ready={ready}
        dirty={c.isDirty}
        readOnly={readOnly}
        hasSavedPass={Boolean(c.report.config.encryptionPass)}
        lastBackupAt={c.report.config.state?.lastBackupAt}
        loadingList={c.loadingBackups}
        creating={c.creatingBackup}
        restoringPath={c.restoringPath}
        deletingPath={c.deletingPath}
        onRefresh={() => void c.handleRefreshBackups()}
        onCreate={() => void c.handleCreateBackup()}
        onRestore={c.handleRestoreBackup}
        onDelete={(it) => void c.handleDeleteBackup(it)}
      />

      {c.isDirty && !readOnly ? (
        <div className="sticky bottom-[calc(5.25rem+var(--safe-bottom,env(safe-area-inset-bottom,0px)))] lg:bottom-5 z-20 flex justify-center pointer-events-none pt-1">
          <div className="pointer-events-auto inline-flex flex-nowrap items-center gap-2 sm:gap-2.5 pl-3.5 sm:pl-4 pr-1.5 py-1.5 max-w-full rounded-pill bg-card/96 shadow-dialog">
            <span className="inline-flex items-center gap-1.5 sm:gap-2 text-xs font-medium text-ink whitespace-nowrap shrink-0">
              <span className="w-2 h-2 rounded-full bg-st-warn-dot shrink-0" aria-hidden="true" />
              WebDAV 配置未保存
            </span>
            <Button size="xs" variant="ghost" disabled={c.saving} onClick={() => c.setDraft(c.report!.config)} className="shrink-0">
              放弃
            </Button>
            <Button variant="primary" size="xs" disabled={c.saving} onClick={() => void c.handleSave()} className="shrink-0">
              <Save className="w-3.5 h-3.5" />
              {c.saving ? '保存中...' : '保存配置'}
            </Button>
          </div>
        </div>
      ) : null}
    </div>
  );
}
