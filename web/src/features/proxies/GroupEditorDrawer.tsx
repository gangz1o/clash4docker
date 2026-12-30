import { Info, RotateCcw, Save, Trash2 } from 'lucide-react';
import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Textarea } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import {
  GroupVisualFields,
  createGroupDraft,
  type GroupVisualDraft,
} from '@/features/proxies/GroupVisualFields';
import { detectAdvancedGroupFields, patchGroupYAML } from '@/features/proxies/groupYaml';
import type { GroupItemSummary, Inventory } from '@/types/glash';

type EditMode = 'visual' | 'yaml';
const MODE_OPTIONS: { value: EditMode; label: string }[] = [
  { value: 'visual', label: '可视化' },
  { value: 'yaml', label: 'YAML' },
];

interface GroupEditorDrawerProps {
  open: boolean;
  editing: GroupItemSummary | null;
  availableMembers: string[];
  onClose: () => void;
  onUpdated: (inv: Inventory) => Promise<void>;
}

export function GroupEditorDrawer({ open, editing, availableMembers, onClose, onUpdated }: GroupEditorDrawerProps) {
  const { overview } = useAppSession();
  const confirm = useConfirm();
  const { push } = useToast();
  const [mode, setMode] = useState<EditMode>('visual');
  const [draft, setDraft] = useState<GroupVisualDraft>(() => createGroupDraft(null));
  const [yamlText, setYamlText] = useState('');
  const [yamlBaseline, setYamlBaseline] = useState('');
  const [busy, setBusy] = useState(false);

  const isSmartCore =
    overview?.mihomo.variant === 'smart' ||
    (overview?.mihomo.version ?? '').toLowerCase().includes('smart');

  const initialDraft = useMemo(() => createGroupDraft(editing), [editing]);

  useEffect(() => {
    if (!open) return;
    setMode('visual');
    setDraft(createGroupDraft(editing));
    setYamlText(editing?.yaml ?? '');
    setYamlBaseline(editing?.yaml ?? '');
  }, [open, editing]);

  const isBuiltinGlobal = editing?.name === 'GLOBAL';
  const baseYaml = editing?.yaml ?? '';
  const advancedFields = useMemo(() => detectAdvancedGroupFields(baseYaml), [baseYaml]);

  const buildPatched = () =>
    patchGroupYAML(baseYaml, {
      name: draft.name.trim(),
      type: draft.type,
      strategy: draft.strategy,
      members: draft.members,
      url: draft.url.trim(),
      interval: Number(draft.interval),
      tolerance: Number(draft.tolerance),
      useProviders: draft.useProviders,
    });

  const yamlManuallyEdited = mode === 'yaml' && yamlText !== yamlBaseline;

  const isDirty = useMemo(() => {
    if (!open) return false;
    if (mode === 'yaml') return yamlText !== (editing?.yaml ?? '');
    return JSON.stringify(draft) !== JSON.stringify(initialDraft);
  }, [open, mode, yamlText, editing, draft, initialDraft]);

  const switchMode = async (next: EditMode) => {
    if (next === mode) return;
    if (next === 'yaml') {
      const generated = buildPatched();
      setYamlText(generated);
      setYamlBaseline(generated);
      setMode('yaml');
      return;
    }
    if (yamlManuallyEdited) {
      const ok = await confirm({
        title: '切回可视化模式？',
        description: '您在 YAML 模式中进行了手动修改，切换回可视化模式将丢弃未同步的 YAML 改动。',
        confirmText: '丢弃并切换',
        cancelText: '继续编辑',
        tone: 'warn',
      });
      if (!ok) return;
    }
    setMode('visual');
  };

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const payloadYAML = mode === 'yaml' ? yamlText : buildPatched();
      const inv = await glashApi.saveGroup(editing?.name ?? '', payloadYAML);
      push('ok', `策略组「${draft.name || editing?.name}」已保存并热重载`);
      await onUpdated(inv);
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存策略组失败');
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async () => {
    if (!editing) return;
    const ok = await confirm({
      title: `删除策略组「${editing.name}」？`,
      description: '删除后将热重载配置，订阅自带策略组可随时在页面底部恢复区还原。',
      confirmText: '确认删除',
      cancelText: '取消',
      tone: 'danger',
    });
    if (!ok) return;
    setBusy(true);
    try {
      const inv = await glashApi.deleteGroup(editing.name);
      push('ok', `已删除策略组「${editing.name}」`);
      await onUpdated(inv);
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '删除失败');
    } finally {
      setBusy(false);
    }
  };

  const handleReset = async () => {
    if (!editing) return;
    setBusy(true);
    try {
      const inv = await glashApi.resetGroup(editing.name);
      push('ok', isBuiltinGlobal ? '已恢复策略组「GLOBAL」为默认配置' : `已恢复策略组「${editing.name}」为订阅默认`);
      await onUpdated(inv);
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '恢复默认失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <InspectorDrawer
      open={open}
      dirty={isDirty}
      title={editing ? `编辑组：${editing.name}` : '新增策略组'}
      onClose={onClose}
      footer={
        <div className="w-full flex items-center justify-between gap-2 flex-nowrap overflow-x-auto no-scrollbar">
          <div className="flex items-center gap-1.5 shrink-0 flex-nowrap">
            {editing && !isBuiltinGlobal ? (
              <Button size="sm" variant="danger" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" disabled={busy} onClick={() => void handleDelete()}>
                <Trash2 className="w-3.5 h-3.5 shrink-0" />
                删除
              </Button>
            ) : null}
            {editing?.customized ? (
              <Button size="sm" variant="ghost" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" disabled={busy} onClick={() => void handleReset()}>
                <RotateCcw className="w-3.5 h-3.5 shrink-0" />
                恢复默认
              </Button>
            ) : null}
          </div>
          <div className="flex items-center gap-1.5 sm:gap-2 shrink-0 flex-nowrap">
            <Button size="sm" variant="ghost" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" onClick={onClose}>取消</Button>
            <Button size="sm" variant="primary" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" type="submit" form="group-editor-form" disabled={busy}>
              <Save className="w-3.5 h-3.5 shrink-0" />
              {busy ? '保存中...' : '保存'}
            </Button>
          </div>
        </div>
      }
    >
      <form id="group-editor-form" onSubmit={handleSave} className="space-y-4">
        <div className="flex items-center justify-between gap-2 flex-nowrap">
          {editing?.customized ? <Badge variant="tag" size="xs" tone="ai" className="shrink-0 whitespace-nowrap">自定义覆写</Badge> : <span />}
          <SegmentedControl options={MODE_OPTIONS} value={mode} onChange={(next) => void switchMode(next)} soft className="proxies-view-tabs shrink-0" />
        </div>

        {isBuiltinGlobal ? (
          <div className="p-3 rounded-card bg-st-info-bg text-st-info-tx text-xs flex items-start gap-2">
            <Info className="w-3.5 h-3.5 shrink-0 mt-0.5" />
            <div>
              GLOBAL 为内核内置全局策略组，名称固定；保存后将覆盖默认自动列表，可随时恢复默认。
            </div>
          </div>
        ) : null}

        {mode === 'visual' && advancedFields.length > 0 ? (
          <div className="p-3 rounded-card bg-st-info-bg text-st-info-tx text-xs flex items-start gap-2">
            <Info className="w-3.5 h-3.5 shrink-0 mt-0.5" />
            <div>
              保存时保留高级字段（<span className="mono">{advancedFields.join(', ')}</span>），修改请切 YAML。
            </div>
          </div>
        ) : null}

        {mode === 'yaml' ? (
          <Field label="策略组 YAML">
            <Textarea rows={15} className="mono text-xs" value={yamlText} onChange={(e) => setYamlText(e.target.value)} required />
          </Field>
        ) : (
          <GroupVisualFields
            draft={draft}
            availableMembers={availableMembers}
            isSmartCore={isSmartCore}
            lockName={isBuiltinGlobal}
            onPatch={(patch) => setDraft((prev) => ({ ...prev, ...patch }))}
          />
        )}
      </form>
    </InspectorDrawer>
  );
}
