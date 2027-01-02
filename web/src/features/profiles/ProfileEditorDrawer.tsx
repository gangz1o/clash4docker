import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { opsApi } from '@/api/ops';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { ProfileEditorFields, type ProfileEditorKind } from '@/features/profiles/ProfileEditorFields';
import {
  createInitialProfileDraft,
  isProfileDraftDirty,
  PROFILE_KIND_OPTIONS,
  readUploadedTextFile,
  saveProfileEditorDraft,
  type ProfileEditorDraft,
} from '@/features/profiles/profileEditorHelpers';
import type { OverrideMode, Profile } from '@/types/glash';

interface ProfileEditorDrawerProps {
  open: boolean;
  editing: Profile | null;
  initialKind?: ProfileEditorKind;
  availableSources: Profile[];
  onClose: () => void;
  onSaved: () => Promise<void>;
}

export function ProfileEditorDrawer({
  open,
  editing,
  initialKind = 'subscription',
  availableSources,
  onClose,
  onSaved,
}: ProfileEditorDrawerProps) {
  const { push } = useToast();
  const hasExistingProfiles = availableSources.length > 0;
  const [draft, setDraft] = useState<ProfileEditorDraft>(() =>
    createInitialProfileDraft(null, initialKind, hasExistingProfiles),
  );
  const [loadingContent, setLoadingContent] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [busy, setBusy] = useState(false);

  const selectableSources = availableSources.filter(
    (s) => s.type !== 'composite' && s.id !== editing?.id,
  );
  const contentCtrlRef = useRef<AbortController | null>(null);

  const patchDraft = useCallback(
    (patch: Partial<ProfileEditorDraft>) => setDraft((prev) => ({ ...prev, ...patch })),
    [],
  );

  const fetchContent = useCallback(async (id: string) => {
    contentCtrlRef.current?.abort();
    const ctrl = new AbortController();
    contentCtrlRef.current = ctrl;
    setLoadingContent(true);
    setLoadError('');
    try {
      const res = await glashApi.getProfileContent(id, ctrl.signal);
      if (ctrl.signal.aborted) return;
      setDraft((prev) => ({ ...prev, rawYaml: res.content, initialYaml: res.content }));
    } catch (err) {
      if (!ctrl.signal.aborted) {
        setLoadError(err instanceof Error ? err.message : '加载配置原文失败');
      }
    } finally {
      if (contentCtrlRef.current === ctrl) {
        contentCtrlRef.current = null;
        setLoadingContent(false);
      }
    }
  }, []);

  useEffect(() => {
    contentCtrlRef.current?.abort();
    contentCtrlRef.current = null;
    setLoadError('');
    setLoadingContent(false);
    if (!open) {
      setDraft((prev) => ({ ...prev, rawYaml: '', initialYaml: '', pendingAppend: '' }));
      return;
    }
    setDraft(createInitialProfileDraft(editing, initialKind, hasExistingProfiles));
    if (editing && (editing.type === 'local' || editing.type === 'composite')) {
      void fetchContent(editing.id);
    }
    return () => {
      contentCtrlRef.current?.abort();
      contentCtrlRef.current = null;
    };
  }, [open, editing, initialKind, hasExistingProfiles, fetchContent]);

  const handleKindChange = (next: ProfileEditorKind) => {
    patchDraft({
      kind: next,
      ...(!editing && hasExistingProfiles ? { activate: next !== 'nodes' } : {}),
    });
  };

  const urlChanged = Boolean(
    editing && draft.kind === 'subscription' && draft.url.trim() !== (editing.url ?? '').trim(),
  );
  useEffect(() => {
    if (urlChanged) patchDraft({ refreshAfterSave: true });
  }, [urlChanged, patchDraft]);

  const isDirty = useMemo(
    () => (open && !loadingContent ? isProfileDraftDirty(editing, draft) : false),
    [open, loadingContent, editing, draft],
  );

  const toggleSource = (id: string) =>
    setDraft((prev) => ({
      ...prev,
      sourceIds: prev.sourceIds.includes(id)
        ? prev.sourceIds.filter((x) => x !== id)
        : [...prev.sourceIds, id],
    }));

  const readUploadedFile = (file?: File | null) => {
    if (!file) return;
    readUploadedTextFile(
      file,
      (text) => {
        setDraft((prev) => ({
          ...prev,
          rawYaml: text,
          name: prev.name.trim() ? prev.name : file.name.replace(/\.(ya?ml|txt|conf)$/i, ''),
        }));
        push('ok', `已导入文件「${file.name}」`);
      },
      () => push('err', '读取本地文件失败'),
    );
  };

  const handleParseLinks = async () => {
    if (!draft.rawYaml.trim()) return;
    setBusy(true);
    try {
      const res = await opsApi.parseShareLinks(draft.rawYaml);
      patchDraft({ rawYaml: res.yaml });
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
      const result = await saveProfileEditorDraft(editing, draft);
      if (result.mergedYaml !== undefined) {
        patchDraft({ rawYaml: result.mergedYaml, pendingAppend: '' });
      }
      push('ok', result.message);
      await onSaved();
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存失败');
    } finally {
      setBusy(false);
    }
  };

  const emptyNodesBlocked =
    draft.kind === 'nodes' && !draft.rawYaml.trim() && !draft.pendingAppend.trim();
  const activateDesc =
    draft.kind === 'nodes' && !editing && hasExistingProfiles ? '关闭则仅作链式或融合引用源' : undefined;

  return (
    <InspectorDrawer
      open={open}
      dirty={isDirty}
      title={editing ? `编辑「${editing.name}」` : draft.kind === 'nodes' ? '新增自建节点' : '新增配置源'}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>取消</Button>
          <Button
            type="submit"
            form="profile-editor-form"
            variant="primary"
            disabled={busy || loadingContent || Boolean(loadError) || emptyNodesBlocked}
          >
            {busy ? '保存中...' : '保存'}
          </Button>
        </>
      }
    >
      <form id="profile-editor-form" onSubmit={handleSubmit} className="space-y-4">
        {!editing ? (
          <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-1.5 sm:gap-2">
            <span className="text-xs font-medium text-ink shrink-0">类型</span>
            <SegmentedControl options={PROFILE_KIND_OPTIONS} value={draft.kind} onChange={handleKindChange} soft className="max-w-full" />
          </div>
        ) : null}
        <Field label="名称">
          <Input
            value={draft.name}
            onChange={(e) => patchDraft({ name: e.target.value })}
            placeholder={draft.kind === 'nodes' ? '例如：自建节点 / 美国家宽' : '例如：主力机场'}
            required
          />
        </Field>
        <ProfileEditorFields
          kind={draft.kind} editing={editing} url={draft.url} onChangeUrl={(url) => patchDraft({ url })}
          cron={draft.cron} onChangeCron={(cron) => patchDraft({ cron })}
          userAgent={draft.userAgent} onChangeUserAgent={(userAgent) => patchDraft({ userAgent })}
          proxyStrategy={draft.proxyStrategy} onChangeProxyStrategy={(proxyStrategy) => patchDraft({ proxyStrategy })}
          externalProxy={draft.externalProxy} onChangeExternalProxy={(externalProxy) => patchDraft({ externalProxy })}
          refreshAfterSave={draft.refreshAfterSave} onChangeRefreshAfterSave={(refreshAfterSave) => patchDraft({ refreshAfterSave })}
          urlChanged={urlChanged} loadingContent={loadingContent} loadError={loadError}
          onRetryLoad={() => editing && void fetchContent(editing.id)}
          selectableSources={selectableSources} sourceIds={draft.sourceIds} onToggleSource={toggleSource}
          rawYaml={draft.rawYaml} onChangeRawYaml={(rawYaml) => patchDraft({ rawYaml })}
          pendingAppend={draft.pendingAppend} onChangePendingAppend={(pendingAppend) => patchDraft({ pendingAppend })}
          skipCertVerify={draft.skipCertVerify} onChangeSkipCertVerify={(skipCertVerify) => patchDraft({ skipCertVerify })}
          busy={busy} onUploadFile={readUploadedFile} onParseLinks={() => void handleParseLinks()}
        />
        <Field label="覆写作用域" hint="多机场策略组差异大时可选独立隔离">
          <Select value={draft.overrideMode} onChange={(e) => patchDraft({ overrideMode: e.target.value as OverrideMode })}>
            <option value="global">继承全局（默认）</option>
            <option value="isolated">独立覆写（隔离）</option>
            <option value="merged">全局 + 独立叠加</option>
          </Select>
        </Field>
        <div className="rounded-card bg-well px-3.5 py-2">
          <Switch checked={draft.activate} onChange={(activate) => patchDraft({ activate })} label="保存后立即启用" description={activateDesc} />
        </div>
      </form>
    </InspectorDrawer>
  );
}
