import { AlertTriangle, ArrowRight, Save, Trash2 } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Input } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { PillChip } from '@/components/ui/PillChip';
import type { SelectOptionItem } from '@/components/ui/Select';
import { Switch } from '@/components/ui/Switch';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import { ChainHopCard } from '@/features/proxies/ChainHopCard';
import {
  buildProfileCatalogOptions,
  cloneChainDraft,
  emptyChainDraft,
  hopSummaryText,
  pickDefaultChainTargets,
} from '@/features/proxies/chainHelpers';
import { protocolLabel } from '@/lib/proxyMatcher';
import type { ChainHop, ChainStatusItem, ProfileNodeCatalogEntry, ProxyChain } from '@/types/chains';
import type { GroupItemSummary, Inventory, ProxyItemSummary } from '@/types/glash';

interface ChainEditorDrawerProps {
  open: boolean;
  editing: ProxyChain | null;
  groups: GroupItemSummary[];
  nodes: ProxyItemSummary[];
  onClose: () => void;
  onSaved: (items: ChainStatusItem[], inv: Inventory) => Promise<void>;
}

export function ChainEditorDrawer({
  open,
  editing,
  groups,
  nodes,
  onClose,
  onSaved,
}: ChainEditorDrawerProps) {
  const confirm = useConfirm();
  const { push } = useToast();
  const [draft, setDraft] = useState<ProxyChain>(() => emptyChainDraft());
  const [initialSnap, setInitialSnap] = useState('');
  const [catalog, setCatalog] = useState<ProfileNodeCatalogEntry[]>([]);
  const [busy, setBusy] = useState(false);

  const entryGroups = useMemo(() => groups.filter((g) => g.name !== 'GLOBAL'), [groups]);
  const entryGroupNameSet = useMemo(() => new Set(entryGroups.map((g) => g.name)), [entryGroups]);

  const defaultTargets = useMemo(() => pickDefaultChainTargets(entryGroups, nodes), [entryGroups, nodes]);

  // Keep defaults in a ref so parent list refreshes never wipe in-progress edits while drawer is open.
  const defaultsRef = useRef(defaultTargets);
  defaultsRef.current = defaultTargets;

  useEffect(() => {
    if (!open) return;
    const { group, entry } = defaultsRef.current;
    const next = editing ? cloneChainDraft(editing) : emptyChainDraft(group, entry);
    setDraft(next);
    setInitialSnap(JSON.stringify(next));

    let cancelled = false;
    void opsApi
      .getProfileNodeCatalog()
      .then((res) => { if (!cancelled) setCatalog(res.items ?? []); })
      .catch(() => { if (!cancelled) setCatalog([]); });
    return () => { cancelled = true; };
  }, [open, editing]);

  const isDirty = useMemo(() => open && JSON.stringify(draft) !== initialSnap, [open, draft, initialSnap]);

  const hopNodeOptions = useMemo<SelectOptionItem[]>(() => {
    const out: SelectOptionItem[] = [];
    for (const n of nodes) {
      if (n.chainRole === 'internal' || n.name === editing?.name) continue;
      out.push({ value: n.name, label: `${n.name} (${protocolLabel(n.type)})`, group: '当前配置节点' });
    }
    return out;
  }, [nodes, editing?.name]);

  const entryExistingOptions = useMemo<SelectOptionItem[]>(() => {
    const groupOpts: SelectOptionItem[] = entryGroups.map((g) => ({
      value: g.name,
      label: g.name,
      group: '策略组（推荐，自动容灾）',
    }));
    return [...groupOpts, ...hopNodeOptions];
  }, [entryGroups, hopNodeOptions]);

  const profileOptions = useMemo<SelectOptionItem[]>(() => buildProfileCatalogOptions(catalog), [catalog]);

  const handleEntryChange = useCallback((entry: ChainHop) => setDraft((prev) => ({ ...prev, entry })), []);
  const handleRelayChange = useCallback((relay: ChainHop) => setDraft((prev) => ({ ...prev, relay })), []);
  const handleExitChange = useCallback((exit: ChainHop) => setDraft((prev) => ({ ...prev, exit })), []);

  const toggleGroup = (gName: string) =>
    setDraft((prev) => ({
      ...prev,
      addToGroups: prev.addToGroups.includes(gName)
        ? prev.addToGroups.filter((g) => g !== gName)
        : [...prev.addToGroups, gName],
    }));

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const res = await opsApi.saveChain(draft);
      await onSaved(res.items, res.inventory);
      push('ok', editing ? `链式代理「${draft.name}」已更新并热重载` : `链式代理「${draft.name}」已创建并热重载`);
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存链式代理失败');
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async () => {
    if (!editing) return;
    const ok = await confirm({
      title: `删除链式代理「${editing.name}」？`,
      description: '删除后将自动移除生成的出口节点和策略组引用，不会影响原始订阅节点。',
      confirmText: '确认删除',
      cancelText: '取消',
      tone: 'danger',
    });
    if (!ok) return;
    setBusy(true);
    try {
      const res = await opsApi.deleteChain(editing.id);
      await onSaved(res.items, res.inventory);
      push('ok', `已删除链式代理「${editing.name}」`);
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '删除失败');
    } finally {
      setBusy(false);
    }
  };

  const hasRelay = draft.relay.mode !== 'none';
  const entryTarget = (draft.entry.target ?? '').trim();
  const hasSelfLoopRisk =
    draft.entry.mode === 'existing' &&
    entryTarget !== '' &&
    entryGroupNameSet.has(entryTarget) &&
    draft.addToGroups.includes(entryTarget);

  return (
    <InspectorDrawer
      open={open}
      dirty={isDirty}
      title={editing ? `编辑链路：${editing.name}` : '新增链式代理'}
      onClose={onClose}
      footer={
        <div className="w-full flex items-center justify-between gap-2 flex-nowrap">
          <div className="shrink-0">
            {editing ? (
              <Button size="sm" variant="danger" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" disabled={busy} onClick={() => void handleDelete()}>
                <Trash2 className="w-3.5 h-3.5 shrink-0" />
                删除
              </Button>
            ) : null}
          </div>
          <div className="flex items-center gap-1.5 sm:gap-2 shrink-0 flex-nowrap">
            <Button size="sm" variant="ghost" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" onClick={onClose}>取消</Button>
            <Button size="sm" variant="primary" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" type="submit" form="chain-editor-form" disabled={busy}>
              <Save className="w-3.5 h-3.5 shrink-0" />
              {busy ? '保存中...' : '保存'}
            </Button>
          </div>
        </div>
      }
    >
      <form id="chain-editor-form" onSubmit={handleSave} className="space-y-4">
        <Field label="链路名称">
          <Input
            value={draft.name}
            onChange={(e) => setDraft((prev) => ({ ...prev, name: e.target.value }))}
            placeholder="例如：美国住宅出口"
            required
          />
        </Field>

        <div className="p-3.5 rounded-card bg-well space-y-2">
          <div className="text-2xs font-medium text-quiet">流量路径</div>
          <div className="flex flex-wrap items-center gap-1.5 text-xs">
            <Badge variant="tag" size="xs" tone="info" className="max-w-full">
              <span className="truncate">入口：{hopSummaryText(draft.entry, undefined, catalog)}</span>
            </Badge>
            <ArrowRight className="w-3.5 h-3.5 text-quiet shrink-0" />
            {hasRelay ? (
              <>
                <Badge variant="tag" size="xs" tone="warn" className="max-w-full">
                  <span className="truncate">中转：{hopSummaryText(draft.relay, undefined, catalog)}</span>
                </Badge>
                <ArrowRight className="w-3.5 h-3.5 text-quiet shrink-0" />
              </>
            ) : null}
            <Badge variant="tag" size="xs" tone="ok" className="max-w-full">
              <span className="truncate">出口：{hopSummaryText(draft.exit, undefined, catalog)}</span>
            </Badge>
          </div>
        </div>

        <ChainHopCard role="entry" hop={draft.entry} existingOptions={entryExistingOptions} profileOptions={profileOptions} catalog={catalog} onChange={handleEntryChange} />
        <ChainHopCard role="relay" hop={draft.relay} existingOptions={hopNodeOptions} profileOptions={profileOptions} catalog={catalog} onChange={handleRelayChange} />
        <ChainHopCard role="exit" hop={draft.exit} existingOptions={hopNodeOptions} profileOptions={profileOptions} catalog={catalog} onChange={handleExitChange} />

        {groups.length > 0 ? (
          <div className="space-y-2">
            <div className="text-xs font-medium text-ink">加入策略组</div>
            <div className="flex flex-wrap gap-1.5">
              {groups.map((g) => (
                <PillChip key={g.name} tone="brand" active={draft.addToGroups.includes(g.name)} onClick={() => toggleGroup(g.name)} className="max-w-full">
                  <span className="truncate">{g.name}</span>
                </PillChip>
              ))}
            </div>
            {hasSelfLoopRisk ? (
              <div className="flex items-start gap-2 text-xs px-3 py-2 rounded-card bg-st-warn-bg text-st-warn-tx">
                <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                <span>
                  入口策略组「{entryTarget}」同时在加入列表中：请勿在该组内直接选中本链路（会造成循环依赖），建议将入口改为其他地区/自动测速组，或仅加入独立分流组。
                </span>
              </div>
            ) : null}
          </div>
        ) : null}

        <Field label="备注">
          <Input value={draft.note ?? ''} onChange={(e) => setDraft((prev) => ({ ...prev, note: e.target.value }))} placeholder="可选说明" />
        </Field>

        <div className="rounded-card bg-well px-3.5 py-2">
          <Switch checked={draft.enabled} onChange={(enabled) => setDraft((prev) => ({ ...prev, enabled }))} label="启用此链路" />
        </div>
      </form>
    </InspectorDrawer>
  );
}
