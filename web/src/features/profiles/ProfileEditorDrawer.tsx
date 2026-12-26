import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { opsApi } from '@/api/ops';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { ProfileEditorFields } from '@/features/profiles/ProfileEditorFields';
import type { OverrideMode, Profile, ProfileType, ProxyStrategy } from '@/types/glash';

const TYPE_OPTIONS: { value: ProfileType; label: string }[] = [
  { value: 'subscription', label: '远程订阅' },
  { value: 'local', label: '本地 / 链接' },
  { value: 'composite', label: '多源融合' },
];

interface ProfileEditorDrawerProps {
  open: boolean;
  editing: Profile | null;
  availableSources: Profile[];
  onClose: () => void;
  onSaved: () => Promise<void>;
}

export function ProfileEditorDrawer({
  open,
  editing,
  availableSources,
  onClose,
  onSaved,
}: ProfileEditorDrawerProps) {
  const { push } = useToast();
  const [type, setType] = useState<ProfileType>('subscription');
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
  const [activate, setActivate] = useState(true);
  const [refreshAfterSave, setRefreshAfterSave] = useState(false);
  const [loadingContent, setLoadingContent] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [busy, setBusy] = useState(false);

  const selectableSources = availableSources.filter(
    (s) => s.type !== 'composite' && s.id !== editing?.id,
  );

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
    if (editing) {
      setType(editing.type); setName(editing.name); setUrl(editing.url ?? '');
      setCron(editing.cron ?? ''); setUserAgent(editing.userAgent ?? 'clash.meta');
      setProxyStrategy(editing.proxyStrategy ?? 'auto'); setExternalProxy(editing.externalProxy ?? '');
      setSourceIds(editing.sourceIds ?? []); setOverrideMode(editing.overrideMode ?? 'global');
      setActivate(false); setRawYaml(''); setInitialYaml('');
      if (editing.type === 'local' || editing.type === 'composite') void fetchContent(editing.id);
    } else {
      setType('subscription'); setName(''); setUrl(''); setCron('0 */6 * * *');
      setUserAgent('clash.meta'); setProxyStrategy('auto'); setExternalProxy('');
      setSourceIds([]); setOverrideMode('global'); setRawYaml(''); setInitialYaml(''); setActivate(true);
    }
  }, [open, editing, fetchContent]);

  const urlChanged = Boolean(editing && type === 'subscription' && url.trim() !== (editing.url ?? '').trim());
  useEffect(() => {
    if (urlChanged) setRefreshAfterSave(true);
  }, [urlChanged]);

  const isDirty = useMemo(() => {
    if (!open || loadingContent) return false;
    if (!editing) {
      return Boolean(name.trim() || url.trim() || rawYaml.trim() || sourceIds.length > 0);
    }
    return (
      name !== editing.name ||
      url !== (editing.url ?? '') ||
      cron !== (editing.cron ?? '') ||
      userAgent !== (editing.userAgent ?? 'clash.meta') ||
      proxyStrategy !== (editing.proxyStrategy ?? 'auto') ||
      externalProxy !== (editing.externalProxy ?? '') ||
      overrideMode !== (editing.overrideMode ?? 'global') ||
      JSON.stringify(sourceIds) !== JSON.stringify(editing.sourceIds ?? []) ||
      rawYaml !== initialYaml
    );
  }, [open, loadingContent, editing, name, url, cron, userAgent, proxyStrategy, externalProxy, overrideMode, sourceIds, rawYaml, initialYaml]);

  const toggleSource = (id: string) =>
    setSourceIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));

  const readUploadedFile = (file?: File | null) => {
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      const text = typeof reader.result === 'string' ? reader.result : '';
      setRawYaml(text);
      if (!name.trim()) setName(file.name.replace(/\.(ya?ml|txt)$/i, ''));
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
      push('ok', res.converted ? `已自动转换 ${res.count} 个分享节点为 Clash YAML` : '已是合法 Clash YAML');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '解析分享链接失败');
    } finally {
      setBusy(false);
    }
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (loadingContent || loadError) return;
    setBusy(true);
    try {
      const payload: Partial<Profile> = {
        name: name.trim() || (type === 'composite' ? '融合配置' : type === 'subscription' ? '新订阅' : '本地配置'),
        type,
        url: type === 'subscription' ? url.trim() : '',
        cron: type === 'subscription' ? cron.trim() : '',
        userAgent: type === 'subscription' ? userAgent.trim() : '',
        proxyStrategy: type === 'subscription' ? proxyStrategy : undefined,
        externalProxy: type === 'subscription' && proxyStrategy === 'external' ? externalProxy.trim() : '',
        sourceIds: type === 'composite' ? sourceIds : undefined,
        overrideMode,
      };
      if (editing) {
        await glashApi.updateProfile(editing.id, payload, rawYaml, activate);
        if (type === 'subscription' && refreshAfterSave) {
          await glashApi.refreshProfile(editing.id);
          push('ok', '配置源已更新并完成订阅拉取');
        } else {
          push('ok', '配置源已更新');
        }
      } else {
        await glashApi.createProfile(payload, rawYaml, activate);
        push('ok', '配置源已创建');
      }
      await onSaved();
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <InspectorDrawer
      open={open}
      dirty={isDirty}
      title={editing ? `编辑「${editing.name}」` : '新增配置源'}
      subtitle="支持标准 Clash YAML、Base64/单条分享链接自动解析以及多机场融合编排"
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>取消</Button>
          <Button type="submit" form="profile-editor-form" variant="primary" disabled={busy || loadingContent || Boolean(loadError)}>
            {busy ? '保存并校验中...' : '保存'}
          </Button>
        </>
      }
    >
      <form id="profile-editor-form" onSubmit={handleSubmit} className="space-y-4">
        {!editing ? (
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs font-medium text-ink">类型</span>
            <SegmentedControl options={TYPE_OPTIONS} value={type} onChange={setType} soft />
          </div>
        ) : null}

        <Field label="名称">
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="例如：主力机场 / 多机场融合" required />
        </Field>

        <ProfileEditorFields
          type={type}
          editing={editing}
          url={url}
          onChangeUrl={setUrl}
          cron={cron}
          onChangeCron={setCron}
          userAgent={userAgent}
          onChangeUserAgent={setUserAgent}
          proxyStrategy={proxyStrategy}
          onChangeProxyStrategy={setProxyStrategy}
          externalProxy={externalProxy}
          onChangeExternalProxy={setExternalProxy}
          refreshAfterSave={refreshAfterSave}
          onChangeRefreshAfterSave={setRefreshAfterSave}
          urlChanged={urlChanged}
          loadingContent={loadingContent}
          loadError={loadError}
          onRetryLoad={() => editing && void fetchContent(editing.id)}
          selectableSources={selectableSources}
          sourceIds={sourceIds}
          onToggleSource={toggleSource}
          rawYaml={rawYaml}
          onChangeRawYaml={setRawYaml}
          busy={busy}
          onUploadFile={readUploadedFile}
          onParseLinks={() => void handleParseLinks()}
        />

        <Field label="覆写规则作用域" hint="不同机场策略组命名差异大时，建议设为「独立隔离」避免切换冲突">
          <Select value={overrideMode} onChange={(e) => setOverrideMode(e.target.value as OverrideMode)}>
            <option value="global">继承全局覆写（默认）</option>
            <option value="isolated">仅使用此配置源专属覆写（隔离）</option>
            <option value="merged">全局覆写 + 此配置源专属覆写叠加</option>
          </Select>
        </Field>

        <Switch checked={activate} onChange={setActivate} label="保存后立即切换激活" description="启用后将编译并热重载 Mihomo" />
      </form>
    </InspectorDrawer>
  );
}
