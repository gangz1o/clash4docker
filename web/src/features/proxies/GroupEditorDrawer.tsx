import { Info, RotateCcw, Save, Trash2 } from 'lucide-react';
import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select, Textarea } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import { GroupMembersPicker } from '@/features/proxies/GroupMembersPicker';
import { detectAdvancedGroupFields, patchGroupYAML } from '@/features/proxies/groupYaml';
import type { GroupItemSummary, Inventory } from '@/types/glash';

type EditMode = 'visual' | 'yaml';
const MODE_OPTIONS: { value: EditMode; label: string }[] = [
  { value: 'visual', label: '可视化编排' },
  { value: 'yaml', label: 'YAML 编辑' },
];

interface GroupEditorDrawerProps {
  open: boolean;
  editing: GroupItemSummary | null;
  availableMembers: string[];
  onClose: () => void;
  onUpdated: (inv: Inventory) => Promise<void>;
}

export function GroupEditorDrawer({ open, editing, availableMembers, onClose, onUpdated }: GroupEditorDrawerProps) {
  const confirm = useConfirm();
  const { push } = useToast();
  const [mode, setMode] = useState<EditMode>('visual');
  const [name, setName] = useState('');
  const [type, setType] = useState('select');
  const [url, setUrl] = useState('https://www.gstatic.com/generate_204');
  const [interval, setInterval] = useState('300');
  const [tolerance, setTolerance] = useState('50');
  const [members, setMembers] = useState<string[]>([]);
  const [useProviders, setUseProviders] = useState<string[]>([]);
  const [yamlText, setYamlText] = useState('');
  const [yamlBaseline, setYamlBaseline] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    setMode('visual');
    setName(editing?.name ?? '自定义分组');
    setType(editing?.type || 'select');
    setUrl(editing?.url || 'https://www.gstatic.com/generate_204');
    setInterval(String(editing?.interval || 300));
    setTolerance(String(editing?.tolerance || 50));
    setMembers(editing?.proxies ?? ['DIRECT']);
    setUseProviders(editing?.use ?? []);
    setYamlText(editing?.yaml ?? '');
    setYamlBaseline(editing?.yaml ?? '');
  }, [open, editing]);

  const baseYaml = editing?.yaml ?? '';
  const advancedFields = useMemo(() => detectAdvancedGroupFields(baseYaml), [baseYaml]);

  const buildPatched = () =>
    patchGroupYAML(baseYaml, {
      name: name.trim(),
      type,
      members,
      url: url.trim(),
      interval: Number(interval),
      tolerance: Number(tolerance),
      useProviders,
    });

  const yamlManuallyEdited = mode === 'yaml' && yamlText !== yamlBaseline;

  const isDirty = useMemo(() => {
    if (!open) return false;
    if (mode === 'yaml') return yamlText !== (editing?.yaml ?? '');
    if (!editing) return name !== '自定义分组' || type !== 'select' || members.join(',') !== 'DIRECT';
    return (
      name !== editing.name ||
      type !== (editing.type || 'select') ||
      url !== (editing.url || 'https://www.gstatic.com/generate_204') ||
      interval !== String(editing.interval || 300) ||
      tolerance !== String(editing.tolerance || 50) ||
      JSON.stringify(members) !== JSON.stringify(editing.proxies ?? []) ||
      JSON.stringify(useProviders) !== JSON.stringify(editing.use ?? [])
    );
  }, [open, mode, yamlText, editing, name, type, url, interval, tolerance, members, useProviders]);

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
      push('ok', `策略组「${name || editing?.name}」已保存并热重载`);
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
      push('ok', `已恢复策略组「${editing.name}」为订阅默认`);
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
      title={editing ? `编辑策略组：${editing.name}` : '新增策略组'}
      subtitle="可视化保存自动保留高级动态字段，持久化生效且支持恢复订阅默认"
      onClose={onClose}
      footer={
        <div className="w-full flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-1.5">
            {editing ? (
              <Button size="sm" variant="danger" disabled={busy} onClick={() => void handleDelete()}>
                <Trash2 className="w-3.5 h-3.5" />
                删除
              </Button>
            ) : null}
            {editing?.customized ? (
              <Button size="sm" variant="ghost" disabled={busy} onClick={() => void handleReset()}>
                <RotateCcw className="w-3.5 h-3.5" />
                恢复默认
              </Button>
            ) : null}
          </div>
          <div className="flex items-center gap-2">
            <Button size="sm" variant="ghost" onClick={onClose}>取消</Button>
            <Button size="sm" variant="primary" type="submit" form="group-editor-form" disabled={busy}>
              <Save className="w-3.5 h-3.5" />
              {busy ? '校验生效中...' : '保存并热重载'}
            </Button>
          </div>
        </div>
      }
    >
      <form id="group-editor-form" onSubmit={handleSave} className="space-y-4">
        <div className="flex items-center justify-between gap-2">
          {editing?.customized ? <Badge variant="tag" size="xs" tone="ai">已自定义覆写</Badge> : <span />}
          <SegmentedControl options={MODE_OPTIONS} value={mode} onChange={(next) => void switchMode(next)} soft />
        </div>

        {mode === 'visual' && advancedFields.length > 0 ? (
          <div className="p-3 rounded-sm bg-st-info-bg border border-st-info-bd text-st-info-tx text-xs flex items-start gap-2">
            <Info className="w-3.5 h-3.5 shrink-0 mt-0.5" />
            <div>
              检测到高级动态字段（<span className="mono">{advancedFields.join(', ')}</span>
              ），可视化保存时将完整保留这些字段；如需修改请切换至「YAML 编辑」模式。
            </div>
          </div>
        ) : null}

        {mode === 'yaml' ? (
          <Field label="策略组完整 YAML">
            <Textarea rows={15} className="mono text-xs" value={yamlText} onChange={(e) => setYamlText(e.target.value)} required />
          </Field>
        ) : (
          <>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field label="策略组名称">
                <Input value={name} onChange={(e) => setName(e.target.value)} required />
              </Field>
              <Field label="策略类型">
                <Select value={type} onChange={(e) => setType(e.target.value)}>
                  <option value="select">select（手动选择）</option>
                  <option value="url-test">url-test（自动测速）</option>
                  <option value="fallback">fallback（故障转移）</option>
                  <option value="load-balance">load-balance（负载均衡）</option>
                  <option value="smart">smart（Smart 内核智能选路）</option>
                </Select>
              </Field>
            </div>

            {type !== 'select' ? (
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <Field label="测速 URL"><Input value={url} onChange={(e) => setUrl(e.target.value)} /></Field>
                <Field label="间隔 (秒)"><Input type="number" value={interval} onChange={(e) => setInterval(e.target.value)} /></Field>
                <Field label="容差 (ms)"><Input type="number" value={tolerance} onChange={(e) => setTolerance(e.target.value)} /></Field>
              </div>
            ) : null}

            <GroupMembersPicker groupName={name} members={members} availableMembers={availableMembers} onChange={setMembers} />
          </>
        )}
      </form>
    </InspectorDrawer>
  );
}
