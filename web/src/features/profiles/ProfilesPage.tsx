import { History, Plus } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { EmptyState } from '@/components/ui/EmptyState';
import { PageHeader } from '@/components/ui/PageHeader';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { ProfileCard } from '@/features/profiles/ProfileCard';
import { ProfileEditorDrawer } from '@/features/profiles/ProfileEditorDrawer';
import { SnapshotsDrawer } from '@/features/profiles/SnapshotsDrawer';
import type { Profile, ProfilesState } from '@/types/glash';

export function ProfilesPage() {
  const { overview, refreshAll } = useAppSession();
  const { push } = useToast();
  const [state, setState] = useState<ProfilesState>({ activeId: '', items: [] });
  const [loading, setLoading] = useState(true);
  const [refreshingId, setRefreshingId] = useState('');
  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<Profile | null>(null);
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
    try {
      await glashApi.activateProfile(id);
      await Promise.all([loadProfiles(), refreshAll()]);
      push('ok', '已切换并热重载配置');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '切换失败');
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

  const handleDelete = async (profile: Profile) => {
    if (!window.confirm(`确认删除配置源「${profile.name}」吗？`)) return;
    try {
      await glashApi.deleteProfile(profile.id);
      await loadProfiles();
      push('ok', '已删除配置源');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '删除失败');
    }
  };

  return (
    <div className="space-y-4">
      <PageHeader
        title="订阅与配置源"
        subtitle="管理多个 Mihomo 订阅或本地 YAML 配置，支持定时拉取、校验与历史回滚"
        actions={
          <>
            <Button size="sm" onClick={() => setSnapshotsOpen(true)}>
              <History className="w-3.5 h-3.5" />
              历史快照
            </Button>
            {!readOnly ? (
              <Button
                size="sm"
                variant="primary"
                onClick={() => {
                  setEditing(null);
                  setEditorOpen(true);
                }}
              >
                <Plus className="w-3.5 h-3.5" />
                新增配置源
              </Button>
            ) : null}
          </>
        }
      />

      {!loading && state.items.length === 0 ? (
        <EmptyState
          title="还没有配置源"
          description={
            readOnly
              ? '当前为只读单文件挂载模式，直接使用挂载的 config.yaml。'
              : '添加一个远程订阅链接或本地 YAML 配置即可启动 Mihomo。'
          }
          action={
            !readOnly ? (
              <Button
                variant="primary"
                size="sm"
                onClick={() => {
                  setEditing(null);
                  setEditorOpen(true);
                }}
              >
                <Plus className="w-3.5 h-3.5" />
                新增配置源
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
              onActivate={() => void handleActivate(item.id)}
              onRefresh={() => void handleRefresh(item.id)}
              onEdit={() => {
                setEditing(item);
                setEditorOpen(true);
              }}
              onDelete={() => void handleDelete(item)}
            />
          ))}
        </div>
      )}

      <ProfileEditorDrawer
        open={editorOpen}
        editing={editing}
        onClose={() => setEditorOpen(false)}
        onSaved={async () => {
          await Promise.all([loadProfiles(), refreshAll()]);
        }}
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
