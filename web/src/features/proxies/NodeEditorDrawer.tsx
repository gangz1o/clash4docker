import { Link2, RotateCcw, Save, Trash2 } from 'lucide-react';
import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Input, Textarea } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { PillChip } from '@/components/ui/PillChip';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import {
  extractFirstProxyItemYAML,
  NODE_PROTOCOL_TEMPLATES,
  patchGroupYAML,
} from '@/features/proxies/groupYaml';
import type { GroupItemSummary, Inventory, ProxyItemSummary } from '@/types/glash';

const TEMPLATE_VALUES = new Set(Object.values(NODE_PROTOCOL_TEMPLATES));

interface NodeEditorDrawerProps {
  open: boolean;
  editing: ProxyItemSummary | null;
  groups: GroupItemSummary[];
  onClose: () => void;
  onUpdated: (inv: Inventory) => Promise<void>;
}

export function NodeEditorDrawer({ open, editing, groups, onClose, onUpdated }: NodeEditorDrawerProps) {
  const confirm = useConfirm();
  const { push } = useToast();
  const [yamlText, setYamlText] = useState('');
  const [shareLink, setShareLink] = useState('');
  const [parsingLink, setParsingLink] = useState(false);
  const [selectedGroups, setSelectedGroups] = useState<string[]>([]);
  const [initialGroups, setInitialGroups] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    setShareLink('');
    if (editing) {
      setYamlText(editing.yaml);
      const memberOf = groups.filter((g) => g.proxies.includes(editing.name)).map((g) => g.name);
      setSelectedGroups(memberOf);
      setInitialGroups(memberOf);
    } else {
      setYamlText(NODE_PROTOCOL_TEMPLATES.vless);
      const init = groups.filter((g) => g.name !== 'GLOBAL').slice(0, 1).map((g) => g.name);
      setSelectedGroups(init);
      setInitialGroups(init);
    }
  }, [open, editing, groups]);

  const isDirty = useMemo(() => {
    if (!open) return false;
    const baseYaml = editing ? editing.yaml : NODE_PROTOCOL_TEMPLATES.vless;
    return (
      yamlText !== baseYaml ||
      JSON.stringify([...selectedGroups].sort()) !== JSON.stringify([...initialGroups].sort())
    );
  }, [open, editing, yamlText, selectedGroups, initialGroups]);

  const toggleGroup = (name: string) =>
    setSelectedGroups((prev) => (prev.includes(name) ? prev.filter((item) => item !== name) : [...prev, name]));

  const applyTemplate = async (tpl: string) => {
    if (yamlText.trim() && !TEMPLATE_VALUES.has(yamlText) && yamlText !== tpl) {
      const ok = await confirm({
        title: '套用协议模板？',
        description: '当前编辑器内容已修改，套用模板将覆盖当前 YAML 内容。',
        confirmText: '确认覆盖',
        cancelText: '取消',
        tone: 'warn',
      });
      if (!ok) return;
    }
    setYamlText(tpl);
  };

  const handleParseShareLink = async () => {
    const raw = shareLink.trim();
    if (!raw) return;
    setParsingLink(true);
    try {
      const res = await opsApi.parseShareLinks(raw);
      setYamlText(extractFirstProxyItemYAML(res.yaml));
      setShareLink('');
      push('ok', '已解析分享链接并填入 YAML');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '解析分享链接失败');
    } finally {
      setParsingLink(false);
    }
  };

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const addedGroups = editing
        ? selectedGroups.filter((g) => !initialGroups.includes(g))
        : selectedGroups;
      let inv = await glashApi.saveProxy(editing?.name ?? '', yamlText, addedGroups);

      if (editing) {
        const removedGroups = initialGroups.filter((g) => !selectedGroups.includes(g));
        for (const gName of removedGroups) {
          const gItem = inv.groups.find((g) => g.name === gName);
          if (!gItem) continue;
          const patched = patchGroupYAML(gItem.yaml, {
            name: gItem.name,
            type: gItem.type,
            members: gItem.proxies.filter((m) => m !== editing.name),
            url: gItem.url ?? '',
            interval: gItem.interval ?? 300,
            tolerance: gItem.tolerance ?? 50,
            useProviders: gItem.use ?? [],
          });
          inv = await glashApi.saveGroup(gItem.name, patched);
        }
      }

      push('ok', editing ? `节点「${editing.name}」已保存并热重载` : '新节点已添加并热重载');
      await onUpdated(inv);
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存节点失败');
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async () => {
    if (!editing) return;
    const ok = await confirm({
      title: `删除节点「${editing.name}」？`,
      description: '将自动从策略组中移除引用，订阅自带节点可随时在列表中恢复。',
      confirmText: '确认删除',
      cancelText: '取消',
      tone: 'danger',
    });
    if (!ok) return;
    setBusy(true);
    try {
      const inv = await glashApi.deleteProxy(editing.name);
      push('ok', `已删除节点「${editing.name}」`);
      await onUpdated(inv);
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '删除节点失败');
    } finally {
      setBusy(false);
    }
  };

  const handleReset = async () => {
    if (!editing) return;
    setBusy(true);
    try {
      const inv = await glashApi.resetProxy(editing.name);
      push('ok', `已恢复节点「${editing.name}」为订阅默认`);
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
      title={editing ? `编辑节点：${editing.name}` : '新增节点'}
      onClose={onClose}
      footer={
        <div className="w-full flex items-center justify-between gap-2 flex-nowrap overflow-x-auto no-scrollbar">
          <div className="flex items-center gap-1.5 shrink-0 flex-nowrap">
            {editing ? (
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
            <Button size="sm" variant="primary" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" type="submit" form="node-editor-form" disabled={busy}>
              <Save className="w-3.5 h-3.5 shrink-0" />
              {busy ? '保存中...' : '保存'}
            </Button>
          </div>
        </div>
      }
    >
      <form id="node-editor-form" onSubmit={handleSave} className="space-y-4">
        {editing?.customized ? <Badge variant="tag" size="xs" tone="ai">已自定义 · 订阅更新保留</Badge> : null}

        {!editing ? (
          <>
            <Field label="分享链接解析">
              <div className="flex gap-2">
                <Input
                  className="mono text-xs min-w-0 flex-1"
                  value={shareLink}
                  onChange={(e) => setShareLink(e.target.value)}
                  placeholder="粘贴 vless:// / hy2:// / vmess:// / ss:// ..."
                />
                <Button size="sm" variant="secondary" className="shrink-0" disabled={!shareLink.trim() || parsingLink} onClick={() => void handleParseShareLink()}>
                  <Link2 className="w-3.5 h-3.5" />
                  {parsingLink ? '解析中...' : '解析'}
                </Button>
              </div>
            </Field>
            <div className="space-y-1.5">
              <div className="text-xs font-medium text-ink-2">协议模板</div>
              <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
                {Object.entries(NODE_PROTOCOL_TEMPLATES).map(([key, tpl]) => (
                  <PillChip key={key} tone="ink" className="shrink-0" active={yamlText === tpl} onClick={() => void applyTemplate(tpl)}>
                    {key.toUpperCase()}
                  </PillChip>
                ))}
              </div>
            </div>
          </>
        ) : null}

        <Field label="节点 YAML">
          <Textarea rows={12} className="mono text-xs" value={yamlText} onChange={(e) => setYamlText(e.target.value)} required />
        </Field>

        {groups.length > 0 ? (
          <div className="space-y-2">
            <div className="text-xs font-medium text-ink">
              {editing ? '所属策略组' : '加入策略组'}
            </div>
            <div className="flex flex-wrap gap-1.5">
              {groups.map((g) => (
                <PillChip key={g.name} tone="brand" active={selectedGroups.includes(g.name)} onClick={() => toggleGroup(g.name)} className="max-w-full">
                  <span className="truncate">{g.name}</span>
                </PillChip>
              ))}
            </div>
          </div>
        ) : null}
      </form>
    </InspectorDrawer>
  );
}
