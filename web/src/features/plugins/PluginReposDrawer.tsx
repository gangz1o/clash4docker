import { Plus, RefreshCw, Save, Trash2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { pluginsApi } from '@/api/plugins';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Input } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { Separator } from '@/components/ui/Separator';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { TRUST_META } from '@/features/plugins/pluginMeta';
import type { AllianceRepoEntry, PluginReposState, RepoConfig } from '@/types/plugins';

interface PluginReposDrawerProps {
  open: boolean;
  readOnly: boolean;
  state: PluginReposState | null;
  onClose: () => void;
  onSave: (repos: RepoConfig[]) => Promise<void>;
}

export function PluginReposDrawer({ open, readOnly, state, onClose, onSave }: PluginReposDrawerProps) {
  const { push } = useToast();
  const [repos, setRepos] = useState<RepoConfig[]>([]);
  const [alliance, setAlliance] = useState<AllianceRepoEntry[]>([]);
  const [loadingAlliance, setLoadingAlliance] = useState(false);
  const [newName, setNewName] = useState('');
  const [newUrl, setNewUrl] = useState('');
  const [newBranch, setNewBranch] = useState('main');
  const [saving, setSaving] = useState(false);
  const [dirty, setDirty] = useState(false);

  useEffect(() => {
    if (!open || !state) return;
    setRepos(state.repos.map((r) => ({ ...r })));
    setDirty(false);
  }, [open, state]);

  const loadAlliance = async (refresh = false) => {
    setLoadingAlliance(true);
    try {
      const res = await pluginsApi.allianceRepos(refresh);
      setAlliance(res.repos ?? []);
    } catch {
      setAlliance([]);
    } finally {
      setLoadingAlliance(false);
    }
  };

  useEffect(() => {
    if (open) void loadAlliance(false);
  }, [open]);

  const addCustomRepo = () => {
    const cleanUrl = newUrl.trim().replace(/\/+$/, '');
    if (!cleanUrl) { push('warn', '请输入仓库地址'); return; }
    if (repos.some((r) => r.url.toLowerCase() === cleanUrl.toLowerCase())) {
      push('warn', '该仓库源已存在');
      return;
    }
    const slug = cleanUrl.split('/').slice(-2).join('-').replace(/[^a-z0-9_-]/gi, '').toLowerCase() || 'custom';
    setRepos((prev) => [
      ...prev,
      {
        id: `custom-${slug.slice(0, 32)}`,
        name: newName.trim() || cleanUrl.split('/').slice(-1)[0] || '第三方插件仓',
        url: cleanUrl,
        branch: newBranch.trim() || 'main',
        trust: 'custom',
        enabled: true,
      },
    ]);
    setNewName('');
    setNewUrl('');
    setNewBranch('main');
    setDirty(true);
  };

  const subscribeAlliance = (entry: AllianceRepoEntry) => {
    if (repos.some((r) => r.url.toLowerCase() === entry.url.toLowerCase())) return;
    setRepos((prev) => [
      ...prev,
      {
        id: entry.id || `alliance-${prev.length + 1}`,
        name: entry.name,
        url: entry.url,
        branch: entry.branch || 'main',
        trust: 'alliance',
        enabled: true,
        description: entry.description,
        author: entry.author,
        authorUrl: entry.authorUrl,
      },
    ]);
    setDirty(true);
    push('info', `已加入联盟源「${entry.name}」，点击保存生效`);
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      await onSave(repos);
      setDirty(false);
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存仓库配置失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <InspectorDrawer
      open={open}
      title="插件仓库与联盟源管理"
      subtitle="支持官方仓、社区插件联盟源与任意第三方 GitHub / HTTPS 仓库"
      dirty={dirty}
      onClose={onClose}
      footer={
        <>
          <Button size="sm" variant="secondary" onClick={onClose} disabled={saving}>取消</Button>
          <Button size="sm" variant="primary" disabled={saving || readOnly} onClick={() => void handleSave()}>
            <Save className="w-3.5 h-3.5" />
            {saving ? '保存中...' : '保存并刷新商店'}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="space-y-2">
          <div className="text-xs font-semibold text-ink">已配置的插件仓库</div>
          {repos.map((repo, idx) => {
            const trust = TRUST_META[repo.trust] ?? TRUST_META.custom;
            return (
              <div key={repo.id} className="rounded-md border border-line bg-card p-3 flex items-start justify-between gap-3">
                <div className="min-w-0 flex-1 space-y-1">
                  <div className="flex items-center gap-1.5 flex-wrap">
                    <span className="text-xs font-semibold text-ink truncate">{repo.name}</span>
                    <Badge tone={trust.tone} size="xs">{trust.label}</Badge>
                    <span className="text-2xs mono text-quiet">@{repo.branch}</span>
                  </div>
                  <div className="text-2xs mono text-quiet break-all">{repo.url}</div>
                </div>
                <div className="flex items-center gap-2 shrink-0">
                  <Switch
                    checked={repo.enabled}
                    disabled={readOnly}
                    aria-label={`启用 ${repo.name}`}
                    onChange={(next) => {
                      setRepos((prev) => prev.map((r, i) => (i === idx ? { ...r, enabled: next } : r)));
                      setDirty(true);
                    }}
                  />
                  {repo.id !== 'official' ? (
                    <Button
                      size="icon-xs"
                      variant="ghost"
                      disabled={readOnly}
                      aria-label="删除仓库"
                      tooltip="移除仓库"
                      onClick={() => { setRepos((prev) => prev.filter((_, i) => i !== idx)); setDirty(true); }}
                      className="text-st-err-tx"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </Button>
                  ) : null}
                </div>
              </div>
            );
          })}
        </div>

        <Separator />

        <div className="space-y-2.5">
          <div className="text-xs font-semibold text-ink">添加第三方插件仓库</div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
            <Input value={newName} disabled={readOnly} placeholder="仓库名称（可选）" onChange={(e) => setNewName(e.target.value)} />
            <Input value={newBranch} disabled={readOnly} placeholder="分支名，默认 main" onChange={(e) => setNewBranch(e.target.value)} />
          </div>
          <div className="flex items-center gap-2">
            <Input
              value={newUrl}
              disabled={readOnly}
              placeholder="https://github.com/<作者>/<仓库名>"
              onChange={(e) => setNewUrl(e.target.value)}
              className="flex-1"
            />
            <Button size="sm" variant="secondary" disabled={readOnly} onClick={addCustomRepo}>
              <Plus className="w-3.5 h-3.5" />
              添加
            </Button>
          </div>
        </div>

        <Separator />

        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-ink">社区插件联盟推荐源</span>
            <Button size="xs" variant="ghost" disabled={loadingAlliance} onClick={() => void loadAlliance(true)}>
              <RefreshCw className={`w-3 h-3 ${loadingAlliance ? 'animate-spin' : ''}`} />
              同步名录
            </Button>
          </div>
          {alliance.length === 0 ? (
            <p className="text-xs text-quiet m-0">暂无额外联盟推荐源，欢迎开发者按规范提 PR 加入联盟名录。</p>
          ) : (
            <div className="space-y-2">
              {alliance.map((a) => {
                const exists = repos.some((r) => r.url.toLowerCase() === a.url.toLowerCase());
                return (
                  <div key={a.id} className="rounded-md border border-line bg-well p-2.5 flex items-center justify-between gap-2">
                    <div className="min-w-0">
                      <div className="text-xs font-medium text-ink truncate">{a.name}</div>
                      <div className="text-2xs text-quiet truncate">{a.description || a.url}</div>
                    </div>
                    <Button size="xs" variant={exists ? 'secondary' : 'primary'} disabled={exists || readOnly} onClick={() => subscribeAlliance(a)}>
                      {exists ? '已添加' : '订阅'}
                    </Button>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </InspectorDrawer>
  );
}
