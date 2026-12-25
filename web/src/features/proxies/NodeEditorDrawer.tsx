import { RotateCcw, Save, Trash2 } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Textarea } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { PillChip } from '@/components/ui/PillChip';
import { useToast } from '@/context/ToastContext';
import type { GroupItemSummary, Inventory, ProxyItemSummary } from '@/types/glash';

const TEMPLATES: Record<string, string> = {
  vless: `name: 新节点-VLESS\ntype: vless\nserver: example.com\nport: 443\nuuid: 00000000-0000-0000-0000-000000000000\nudp: true\ntls: true\nnetwork: tcp\nservername: example.com`,
  hysteria2: `name: 新节点-HY2\ntype: hysteria2\nserver: example.com\nport: 443\npassword: your-password\nsni: example.com\nskip-cert-verify: false`,
  ss: `name: 新节点-SS\ntype: ss\nserver: example.com\nport: 8388\ncipher: aes-256-gcm\npassword: your-password\nudp: true`,
  trojan: `name: 新节点-Trojan\ntype: trojan\nserver: example.com\nport: 443\npassword: your-password\nsni: example.com\nudp: true`,
  socks5: `name: 新节点-SOCKS5\ntype: socks5\nserver: 127.0.0.1\nport: 1080\nudp: true`,
};

interface NodeEditorDrawerProps {
  open: boolean;
  editing: ProxyItemSummary | null;
  groups: GroupItemSummary[];
  onClose: () => void;
  onUpdated: (inv: Inventory) => Promise<void>;
}

export function NodeEditorDrawer({
  open,
  editing,
  groups,
  onClose,
  onUpdated,
}: NodeEditorDrawerProps) {
  const { push } = useToast();
  const [yamlText, setYamlText] = useState('');
  const [selectedGroups, setSelectedGroups] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    if (editing) {
      setYamlText(editing.yaml);
      setSelectedGroups([]);
    } else {
      setYamlText(TEMPLATES.vless);
      setSelectedGroups(groups.slice(0, 1).map((g) => g.name));
    }
  }, [open, editing, groups]);

  const toggleGroup = (name: string) => {
    setSelectedGroups((prev) =>
      prev.includes(name) ? prev.filter((item) => item !== name) : [...prev, name],
    );
  };

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const inv = await glashApi.saveProxy(editing?.name ?? '', yamlText, selectedGroups);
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
    if (!editing || !window.confirm(`确认删除节点「${editing.name}」？会自动从策略组中移除引用。`)) {
      return;
    }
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
      title={editing ? `编辑节点：${editing.name}` : '新增代理节点'}
      subtitle="修改将持久化保存并在订阅更新时自动保留，保存前自动执行 mihomo -t 校验"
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
            <Button size="sm" variant="primary" type="submit" form="node-editor-form" disabled={busy}>
              <Save className="w-3.5 h-3.5" />
              {busy ? '校验生效中...' : '保存并热重载'}
            </Button>
          </div>
        </div>
      }
    >
      <form id="node-editor-form" onSubmit={handleSave} className="space-y-4">
        {editing?.customized ? (
          <Badge tone="ai">该节点已有自定义覆写，订阅更新时不会丢失</Badge>
        ) : null}

        {!editing ? (
          <div className="space-y-1.5">
            <div className="text-xs font-medium text-ink-2">快捷协议模板</div>
            <div className="flex flex-wrap gap-1.5">
              {Object.entries(TEMPLATES).map(([key, tpl]) => (
                <Button key={key} size="sm" variant="secondary" onClick={() => setYamlText(tpl)}>
                  {key.toUpperCase()}
                </Button>
              ))}
            </div>
          </div>
        ) : null}

        <Field
          label="节点完整 YAML 配置"
          hint="支持所有 Mihomo 协议与扩展字段（server / port / sni / dialer-proxy / reality-opts / ws-opts 等）"
        >
          <Textarea
            rows={14}
            className="mono text-xs"
            value={yamlText}
            onChange={(e) => setYamlText(e.target.value)}
            required
          />
        </Field>

        {!editing && groups.length > 0 ? (
          <div className="space-y-2">
            <div className="text-xs font-medium text-ink">同时加入到以下策略组（可选）</div>
            <div className="flex flex-wrap gap-1.5">
              {groups.map((g) => (
                <PillChip
                  key={g.name}
                  tone="brand"
                  active={selectedGroups.includes(g.name)}
                  onClick={() => toggleGroup(g.name)}
                >
                  {g.name}
                </PillChip>
              ))}
            </div>
          </div>
        ) : null}
      </form>
    </InspectorDrawer>
  );
}
