import { History, Link2, Plus, RefreshCw } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { EmptyState } from '@/components/ui/EmptyState';
import { PageHeader } from '@/components/ui/PageHeader';
import { Skeleton } from '@/components/ui/Skeleton';
import { useAppSession } from '@/context/AppSessionContext';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import { ProfileCard } from '@/features/profiles/ProfileCard';
import { ProfileEditorDrawer } from '@/features/profiles/ProfileEditorDrawer';
import type { ProfileEditorKind } from '@/features/profiles/ProfileEditorFields';
import { ProfileYamlDrawer } from '@/features/profiles/ProfileYamlDrawer';
import { SnapshotsDrawer } from '@/features/profiles/SnapshotsDrawer';
import type { Profile, ProfilesState } from '@/types/glash';

export function ProfilesPage() {
  const { overview, refreshAll } = useAppSession();
  const confirm = useConfirm();
  const { push } = useToast();
  const [state, setState] = useState<ProfilesState>({ activeId: '', items: [] });
  const [loading, setLoading] = useState(true);
  const [refreshingId, setRefreshingId] = useState('');
  const [refreshingAll, setRefreshingAll] = useState(false);
  const [activatingId, setActivatingId] = useState('');
  const [editorOpen, setEditorOpen] = useState(false);
  const [editorInitialKind, setEditorInitialKind] = useState<ProfileEditorKind>('subscription');
  const [editing, setEditing] = useState<Profile | null>(null);
  const [viewingYaml, setViewingYaml] = useState<Profile | null>(null);
  const [snapshotsOpen, setSnapshotsOpen] = useState(false);

  const readOnly = Boolean(overview?.readOnly);

  const loadProfiles = useCallback(async () => {
    setLoading(true);
    try {
      const res = await glashApi.getProfiles();
      setState(res);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '加载订阅列表失败');
    } finally {
      setLoading(false);
    }
  }, [push]);

  useEffect(() => {
    void loadProfiles();
  }, [loadProfiles]);

  const handleActivate = async (id: string) => {
    if (activatingId) return;
    setActivatingId(id);
    try {
      await glashApi.activateProfile(id);
      await Promise.all([loadProfiles(), refreshAll()]);
      push('ok', '已切换并热重载配置');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '切换失败');
    } finally {
      setActivatingId('');
    }
  };

  const handleRefresh = async (id: string) => {
    setRefreshingId(id);
    try {
      const next = await glashApi.refreshProfile(id);
      setState(next);
      await refreshAll();
      push('ok', '订阅更新并热加载完成');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '订阅更新失败');
      await loadProfiles();
    } finally {
      setRefreshingId('');
    }
  };

  const handleRefreshAll = async () => {
    const targets = state.items.filter(
      (p) => p.type === 'subscription' || p.type === 'composite',
    );
    if (targets.length === 0 || refreshingAll) return;
    setRefreshingAll(true);
    let okCount = 0;
    let failCount = 0;
    try {
      for (const item of targets) {
        setRefreshingId(item.id);
        try {
          const next = await glashApi.refreshProfile(item.id);
          setState(next);
          okCount += 1;
        } catch {
          failCount += 1;
        }
      }
      await Promise.all([loadProfiles(), refreshAll()]);
      if (failCount === 0) {
        push('ok', `全部 ${okCount} 个订阅已更新完成`);
      } else {
        push('warn', `已更新 ${okCount} 个订阅，${failCount} 个失败`);
      }
    } finally {
      setRefreshingId('');
      setRefreshingAll(false);
    }
  };

  const handleDelete = async (profile: Profile) => {
    const ok = await confirm({
      title: `删除「${profile.name}」？`,
      description: '将移除该配置源及本地缓存，无法撤销。',
      confirmText: '确认删除',
      cancelText: '取消',
      tone: 'danger',
    });
    if (!ok) return;
    try {
      await glashApi.deleteProfile(profile.id);
      await loadProfiles();
      push('ok', '已删除配置源');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '删除失败');
    }
  };

  const hasRefreshable = state.items.some(
    (p) => p.type === 'subscription' || p.type === 'composite',
  );

  const openEditor = (kind: ProfileEditorKind, target: Profile | null = null) => {
    setEditing(target);
    setEditorInitialKind(kind);
    setEditorOpen(true);
  };

  return (
    <div className="space-y-4">
      <PageHeader
        title="订阅配置"
        subtitle={state.items.length > 0 ? `${state.items.length} 个配置源` : undefined}
        actions={
          <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap overflow-x-auto no-scrollbar max-w-full">
            {!readOnly && hasRefreshable ? (
              <Button size="sm" className="px-2.5 sm:px-3.5 shrink-0" disabled={refreshingAll} onClick={() => void handleRefreshAll()}>
                <RefreshCw className={`w-3.5 h-3.5 ${refreshingAll ? 'animate-spin' : ''}`} />
                {refreshingAll ? '更新中...' : '全部更新'}
              </Button>
            ) : null}
            <Button size="sm" className="px-2.5 sm:px-3.5 shrink-0" onClick={() => setSnapshotsOpen(true)}>
              <History className="w-3.5 h-3.5" />
              快照
            </Button>
            {!readOnly ? (
              <>
                <Button size="sm" variant="secondary" className="px-2.5 sm:px-3.5 shrink-0" onClick={() => openEditor('nodes')}>
                  <Link2 className="w-3.5 h-3.5" />
                  自建节点
                </Button>
                <Button size="sm" variant="primary" className="px-2.5 sm:px-3.5 shrink-0" onClick={() => openEditor('subscription')}>
                  <Plus className="w-3.5 h-3.5" />
                  新增配置
                </Button>
              </>
            ) : null}
          </div>
        }
      />

      {loading && state.items.length === 0 ? (
        <div className="space-y-3" aria-label="加载订阅列表">
          {[0, 1, 2].map((i) => (
            <Card key={i} className="p-4 space-y-3">
              <div className="flex items-center justify-between gap-3">
                <div className="space-y-2 flex-1">
                  <Skeleton className="h-4 w-44" />
                  <Skeleton className="h-3 w-72 max-w-full" />
                </div>
                <Skeleton className="h-8 w-24" />
              </div>
              <Skeleton className="h-1.5 w-full" />
            </Card>
          ))}
        </div>
      ) : state.items.length === 0 ? (
        <EmptyState
          title="暂无配置源"
          description={
            readOnly
              ? '只读挂载模式，使用外部 config.yaml'
              : '添加远程订阅或本地 YAML 即可启动'
          }
          action={
            !readOnly ? (
              <Button variant="primary" size="sm" onClick={() => openEditor('subscription')}>
                <Plus className="w-3.5 h-3.5" />
                新增配置
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className="space-y-3">
          {state.items.map((item) => (
            <ProfileCard
              key={item.id}
              profile={item}
              active={item.id === state.activeId}
              readOnly={readOnly}
              refreshing={refreshingId === item.id}
              activating={activatingId === item.id}
              onActivate={() => void handleActivate(item.id)}
              onRefresh={() => void handleRefresh(item.id)}
              onEdit={() => {
                setEditing(item);
                setEditorOpen(true);
              }}
              onViewYaml={() => setViewingYaml(item)}
              onDelete={() => void handleDelete(item)}
            />
          ))}
        </div>
      )}

      <ProfileEditorDrawer
        open={editorOpen}
        editing={editing}
        initialKind={editorInitialKind}
        availableSources={state.items}
        onClose={() => setEditorOpen(false)}
        onSaved={async () => {
          await Promise.all([loadProfiles(), refreshAll()]);
        }}
      />

      <ProfileYamlDrawer
        profile={viewingYaml}
        onClose={() => setViewingYaml(null)}
      />

      <SnapshotsDrawer
        open={snapshotsOpen}
        readOnly={readOnly}
        onClose={() => setSnapshotsOpen(false)}
        onRolledBack={refreshAll}
      />
    </div>
  );
}
