import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { opsApi } from '@/api/ops';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { ProfileEditorFields, type ProfileEditorKind } from '@/features/profiles/ProfileEditorFields';
import { mergeProxyYamlLists } from '@/features/profiles/nodeProfileYaml';
import type { OverrideMode, Profile, ProfileType, ProxyStrategy } from '@/types/glash';

const KIND_OPTIONS: { value: ProfileEditorKind; label: string }[] = [
  { value: 'subscription', label: '远程订阅' },
  { value: 'nodes', label: '自建节点' },
  { value: 'yaml', label: '本地 YAML' },
  { value: 'composite', label: '多源融合' },
];

function kindOfProfile(p: Profile): ProfileEditorKind {
  if (p.type === 'subscription') return 'subscription';
  if (p.type === 'composite') return 'composite';
  return p.sourceFormat === 'nodes' ? 'nodes' : 'yaml';
}

interface ProfileEditorDrawerProps {
  open: boolean;
  editing: Profile | null;
  initialKind?: ProfileEditorKind;
  availableSources: Profile[];
  onClose: () => void;
  onSaved: () => Promise<void>;
}

export function ProfileEditorDrawer({
  open, editing, initialKind = 'subscription', availableSources, onClose, onSaved,
}: ProfileEditorDrawerProps) {
  const { push } = useToast();
  const [kind, setKind] = useState<ProfileEditorKind>('subscription');
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [cron, setCron] = useState('0 */6 * * *');
  const [userAgent, setUserAgent] = useState('clash.meta');
  const [proxyStrategy, setProxyStrategy] = useState<ProxyStrategy>('auto');
  const [externalProxy, setExternalProxy] = useState('');
  const [sourceIds, setSourceIds] = useState<string[]>([]);
  const [overrideMode, setOverrideMode] = useState<OverrideMode>('global');
  const [rawYaml, setRawYaml] = useState('');
  const [initialYaml, setInitialYaml] = useState('');
  const [pendingAppend, setPendingAppend] = useState('');
  const [activate, setActivate] = useState(true);
  const [refreshAfterSave, setRefreshAfterSave] = useState(false);
  const [loadingContent, setLoadingContent] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [busy, setBusy] = useState(false);

  const selectableSources = availableSources.filter((s) => s.type !== 'composite' && s.id !== editing?.id);
  const hasExistingProfiles = availableSources.length > 0;

  const fetchContent = useCallback(async (id: string) => {
    setLoadingContent(true);
    setLoadError('');
    try {
      const res = await glashApi.getProfileContent(id);
      setRawYaml(res.content);
      setInitialYaml(res.content);
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : '加载配置原文失败');
    } finally {
      setLoadingContent(false);
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    setLoadError('');
    setLoadingContent(false);
    setRefreshAfterSave(false);
    setPendingAppend('');
    if (editing) {
      setKind(kindOfProfile(editing)); setName(editing.name); setUrl(editing.url ?? '');
      setCron(editing.cron ?? ''); setUserAgent(editing.userAgent ?? 'clash.meta');
      setProxyStrategy(editing.proxyStrategy ?? 'auto'); setExternalProxy(editing.externalProxy ?? '');
      setSourceIds(editing.sourceIds ?? []); setOverrideMode(editing.overrideMode ?? 'global');
      setActivate(false); setRawYaml(''); setInitialYaml('');
      if (editing.type === 'local' || editing.type === 'composite') void fetchContent(editing.id);
    } else {
      setKind(initialKind); setName(''); setUrl(''); setCron('0 */6 * * *');
      setUserAgent('clash.meta'); setProxyStrategy('auto'); setExternalProxy('');
      setSourceIds([]); setOverrideMode('global'); setRawYaml(''); setInitialYaml('');
      setActivate(initialKind === 'nodes' ? !hasExistingProfiles : true);
    }
  }, [open, editing, initialKind, hasExistingProfiles, fetchContent]);

  const handleKindChange = (next: ProfileEditorKind) => {
    setKind(next);
    if (!editing && hasExistingProfiles) setActivate(next !== 'nodes');
  };

  const urlChanged = Boolean(editing && kind === 'subscription' && url.trim() !== (editing.url ?? '').trim());
  useEffect(() => { if (urlChanged) setRefreshAfterSave(true); }, [urlChanged]);

  const isDirty = useMemo(() => {
    if (!open || loadingContent) return false;
    if (!editing) return Boolean(name.trim() || url.trim() || rawYaml.trim() || sourceIds.length > 0);
    return (
      name !== editing.name || url !== (editing.url ?? '') || cron !== (editing.cron ?? '') ||
      userAgent !== (editing.userAgent ?? 'clash.meta') || proxyStrategy !== (editing.proxyStrategy ?? 'auto') ||
      externalProxy !== (editing.externalProxy ?? '') || overrideMode !== (editing.overrideMode ?? 'global') ||
      JSON.stringify(sourceIds) !== JSON.stringify(editing.sourceIds ?? []) ||
      rawYaml !== initialYaml || Boolean(pendingAppend.trim())
    );
  }, [open, loadingContent, editing, name, url, cron, userAgent, proxyStrategy, externalProxy, overrideMode, sourceIds, rawYaml, initialYaml, pendingAppend]);

  const toggleSource = (id: string) =>
    setSourceIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));

  const readUploadedFile = (file?: File | null) => {
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      setRawYaml(typeof reader.result === 'string' ? reader.result : '');
      if (!name.trim()) setName(file.name.replace(/\.(ya?ml|txt|conf)$/i, ''));
      push('ok', `已导入文件「${file.name}」`);
    };
    reader.onerror = () => push('err', '读取本地文件失败');
    reader.readAsText(file);
  };

  const handleParseLinks = async () => {
    if (!rawYaml.trim()) return;
    setBusy(true);
    try {
      const res = await opsApi.parseShareLinks(rawYaml);
      setRawYaml(res.yaml);
      push('ok', res.converted ? `已自动转换 ${res.count} 个节点为 Clash YAML` : '已是合法 Clash YAML');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '解析节点链接失败');
    } finally {
      setBusy(false);
    }
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (loadingContent || loadError) return;
    setBusy(true);
    try {
      let effectiveYaml = rawYaml;
      if (kind === 'nodes' && editing && pendingAppend.trim()) {
        const parsed = await opsApi.parseShareLinks(pendingAppend);
        effectiveYaml = mergeProxyYamlLists(rawYaml, parsed.yaml);
        setRawYaml(effectiveYaml);
        setPendingAppend('');
      }
      if (kind === 'nodes' && !effectiveYaml.trim()) {
        push('err', '自建节点订阅至少需要包含 1 个有效节点');
        return;
      }
      const profileType: ProfileType = kind === 'nodes' || kind === 'yaml' ? 'local' : kind;
      const defaultName =
        kind === 'composite' ? '融合配置' : kind === 'subscription' ? '新订阅' : kind === 'nodes' ? '自建订阅' : '本地配置';
      const payload: Partial<Profile> = {
        name: name.trim() || defaultName, type: profileType,
        sourceFormat: profileType === 'local' ? (kind === 'nodes' ? 'nodes' : 'yaml') : '',
        url: profileType === 'subscription' ? url.trim() : '',
        cron: profileType === 'subscription' ? cron.trim() : '',
        userAgent: profileType === 'subscription' ? userAgent.trim() : '',
        proxyStrategy: profileType === 'subscription' ? proxyStrategy : undefined,
        externalProxy: profileType === 'subscription' && proxyStrategy === 'external' ? externalProxy.trim() : '',
        sourceIds: profileType === 'composite' ? sourceIds : undefined, overrideMode,
      };
      if (editing) {
        await glashApi.updateProfile(editing.id, payload, effectiveYaml, activate);
        if (profileType === 'subscription' && refreshAfterSave) {
          await glashApi.refreshProfile(editing.id);
          push('ok', '配置源已更新并完成订阅拉取');
        } else {
          push('ok', '配置源已更新');
        }
      } else {
        await glashApi.createProfile(payload, effectiveYaml, activate);
        push('ok', kind === 'nodes' ? '自建节点订阅已创建' : '配置源已创建');
      }
      await onSaved();
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存失败');
    } finally {
      setBusy(false);
    }
  };

  const emptyNodesBlocked = kind === 'nodes' && !rawYaml.trim() && !pendingAppend.trim();
  const activateDesc =
    kind === 'nodes' && !editing && hasExistingProfiles
      ? '关闭则仅作链式或融合引用源'
      : undefined;

  return (
    <InspectorDrawer
      open={open} dirty={isDirty}
      title={editing ? `编辑「${editing.name}」` : kind === 'nodes' ? '新增自建节点' : '新增配置源'}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>取消</Button>
          <Button type="submit" form="profile-editor-form" variant="primary" disabled={busy || loadingContent || Boolean(loadError) || emptyNodesBlocked}>
            {busy ? '保存中...' : '保存'}
          </Button>
        </>
      }
    >
      <form id="profile-editor-form" onSubmit={handleSubmit} className="space-y-4">
        {!editing ? (
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs font-medium text-ink">类型</span>
            <SegmentedControl options={KIND_OPTIONS} value={kind} onChange={handleKindChange} soft />
          </div>
        ) : null}
        <Field label="名称">
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={kind === 'nodes' ? '例如：自建节点 / 美国家宽' : '例如：主力机场'} required />
        </Field>
        <ProfileEditorFields
          kind={kind} editing={editing} url={url} onChangeUrl={setUrl} cron={cron} onChangeCron={setCron}
          userAgent={userAgent} onChangeUserAgent={setUserAgent} proxyStrategy={proxyStrategy} onChangeProxyStrategy={setProxyStrategy}
          externalProxy={externalProxy} onChangeExternalProxy={setExternalProxy} refreshAfterSave={refreshAfterSave}
          onChangeRefreshAfterSave={setRefreshAfterSave} urlChanged={urlChanged} loadingContent={loadingContent}
          loadError={loadError} onRetryLoad={() => editing && void fetchContent(editing.id)}
          selectableSources={selectableSources} sourceIds={sourceIds} onToggleSource={toggleSource}
          rawYaml={rawYaml} onChangeRawYaml={setRawYaml} pendingAppend={pendingAppend} onChangePendingAppend={setPendingAppend}
          busy={busy} onUploadFile={readUploadedFile} onParseLinks={() => void handleParseLinks()}
        />
        <Field label="覆写作用域" hint="多机场策略组差异大时可选独立隔离">
          <Select value={overrideMode} onChange={(e) => setOverrideMode(e.target.value as OverrideMode)}>
            <option value="global">继承全局（默认）</option>
            <option value="isolated">独立覆写（隔离）</option>
            <option value="merged">全局 + 独立叠加</option>
          </Select>
        </Field>
        <div className="rounded-card bg-well px-3.5 py-2">
          <Switch checked={activate} onChange={setActivate} label="保存后立即启用" description={activateDesc} />
        </div>
      </form>
    </InspectorDrawer>
  );
}
