import { RotateCcw, Save, Trash2 } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select, Textarea } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useToast } from '@/context/ToastContext';
import { GroupMembersPicker } from '@/features/proxies/GroupMembersPicker';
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

function buildGroupYAML(
  name: string,
  type: string,
  members: string[],
  url: string,
  interval: number,
  tolerance: number,
  useProviders: string[],
): string {
  const lines = [`name: ${JSON.stringify(name)}`, `type: ${type}`];
  if (type !== 'select') {
    lines.push(`url: ${JSON.stringify(url || 'https://www.gstatic.com/generate_204')}`);
    lines.push(`interval: ${interval || 300}`);
    if (type === 'url-test' && tolerance > 0) lines.push(`tolerance: ${tolerance}`);
    if (type === 'smart') lines.push('uselightgbm: true');
  }
  if (useProviders.length > 0) {
    lines.push('use:');
    for (const u of useProviders) lines.push(`  - ${JSON.stringify(u)}`);
  }
  if (members.length > 0) {
    lines.push('proxies:');
    for (const m of members) lines.push(`  - ${JSON.stringify(m)}`);
  }
  return lines.join('\n');
}

export function GroupEditorDrawer({
  open,
  editing,
  availableMembers,
  onClose,
  onUpdated,
}: GroupEditorDrawerProps) {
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
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    setMode('visual');
    if (editing) {
      setName(editing.name);
      setType(editing.type || 'select');
      setUrl(editing.url || 'https://www.gstatic.com/generate_204');
      setInterval(String(editing.interval || 300));
      setTolerance(String(editing.tolerance || 50));
      setMembers(editing.proxies ?? []);
      setUseProviders(editing.use ?? []);
      setYamlText(editing.yaml);
    } else {
      setName('自定义分组');
      setType('select');
      setUrl('https://www.gstatic.com/generate_204');
      setInterval('300');
      setTolerance('50');
      setMembers(['DIRECT']);
      setUseProviders([]);
      setYamlText('');
    }
  }, [open, editing]);

  const switchMode = (next: EditMode) => {
    if (next === 'yaml' && mode === 'visual') {
      setYamlText(
        buildGroupYAML(name.trim(), type, members, url.trim(), Number(interval), Number(tolerance), useProviders),
      );
    }
    setMode(next);
  };

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const payloadYAML =
        mode === 'yaml'
          ? yamlText
          : buildGroupYAML(name.trim(), type, members, url.trim(), Number(interval), Number(tolerance), useProviders);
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
    if (!editing || !window.confirm(`确认删除策略组「${editing.name}」吗？`)) return;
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
      title={editing ? `编辑策略组：${editing.name}` : '新增策略组'}
      subtitle="可视化调整成员顺序与测速参数，持久化保留且支持一键恢复订阅默认"
      onClose={onClose}
      footer={
        <div className="w-full flex items-center justify-between gap-2">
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
            <Button size="sm" variant="ghost" onClick={onClose}>
              取消
            </Button>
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
          {editing?.customized ? <Badge tone="ai">已自定义覆写</Badge> : <span />}
          <SegmentedControl options={MODE_OPTIONS} value={mode} onChange={switchMode} soft />
        </div>

        {mode === 'yaml' ? (
          <Field label="策略组完整 YAML">
            <Textarea
              rows={15}
              className="mono text-xs"
              value={yamlText}
              onChange={(e) => setYamlText(e.target.value)}
              required
            />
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
                <Field label="测速 URL">
                  <Input value={url} onChange={(e) => setUrl(e.target.value)} />
                </Field>
                <Field label="间隔 (秒)">
                  <Input type="number" value={interval} onChange={(e) => setInterval(e.target.value)} />
                </Field>
                <Field label="容差 (ms)">
                  <Input type="number" value={tolerance} onChange={(e) => setTolerance(e.target.value)} />
                </Field>
              </div>
            ) : null}

            <GroupMembersPicker
              groupName={name}
              members={members}
              availableMembers={availableMembers}
              onChange={setMembers}
            />
          </>
        )}
      </form>
    </InspectorDrawer>
  );
}
