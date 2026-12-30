import { AlertTriangle, Save, Trash2 } from 'lucide-react';
import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { PillChip } from '@/components/ui/PillChip';
import { Switch } from '@/components/ui/Switch';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import {
  AutoSwitchTuningFields,
  makeAutoSwitchDraft,
  REGION_PRESETS,
  type AutoSwitchDraft,
} from '@/features/proxies/AutoSwitchTuningFields';
import type {
  AutoSwitchMode,
  AutoSwitchPolicy,
  AutoSwitchStatus,
  RiskProvider,
} from '@/types/autoswitch';

interface AutoSwitchEditorDrawerProps {
  open: boolean;
  editing: AutoSwitchPolicy | null;
  selectorGroups: string[];
  groupMembersMap: Record<string, string[]>;
  onClose: () => void;
  onSaved: (status: AutoSwitchStatus) => void;
}

export function AutoSwitchEditorDrawer({
  open,
  editing,
  selectorGroups,
  groupMembersMap,
  onClose,
  onSaved,
}: AutoSwitchEditorDrawerProps) {
  const confirm = useConfirm();
  const { push } = useToast();
  const [draft, setDraft] = useState<AutoSwitchDraft>(() => makeAutoSwitchDraft(editing, selectorGroups[0] || ''));
  const [baseline, setBaseline] = useState<AutoSwitchDraft>(() => makeAutoSwitchDraft(editing, selectorGroups[0] || ''));
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    const init = makeAutoSwitchDraft(editing, selectorGroups[0] || '');
    setDraft(init);
    setBaseline(init);
  }, [open, editing, selectorGroups]);

  const patch = (next: Partial<AutoSwitchDraft>) => setDraft((prev) => ({ ...prev, ...next }));
  const isDirty = useMemo(() => open && JSON.stringify(draft) !== JSON.stringify(baseline), [open, draft, baseline]);
  const groupMissing = Boolean(selectorGroups.length > 0 && draft.group && !selectorGroups.includes(draft.group));

  const filterAnalysis = useMemo(() => {
    const members = groupMembersMap[draft.group] ?? [];
    const pattern = draft.nodeFilter.trim();
    if (!pattern) return { error: '', matched: members.length, total: members.length };
    try {
      const re = new RegExp(pattern, 'i');
      return { error: '', matched: members.filter((m) => re.test(m)).length, total: members.length };
    } catch (err) {
      return { error: err instanceof Error ? err.message : '正则表达式语法有误', matched: 0, total: members.length };
    }
  }, [draft.group, draft.nodeFilter, groupMembersMap]);

  const weightSum = draft.latencyWeight + draft.riskWeight;
  const customWeightInvalid =
    draft.mode === 'custom' &&
    (draft.latencyWeight <= 0 || draft.riskWeight <= 0 || weightSum <= 0);
  const latPct = weightSum > 0 ? Math.round((draft.latencyWeight / weightSum) * 100) : 0;
  const riskPct = weightSum > 0 ? 100 - latPct : 0;

  const canSubmit = !busy && !filterAnalysis.error && !customWeightInvalid && !groupMissing;

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    if (!canSubmit) return;
    setBusy(true);
    try {
      const res = await glashApi.saveAutoSwitchPolicy({
        id: editing?.id || '',
        ...draft,
        name: draft.name.trim(),
        group: draft.group.trim(),
        nodeFilter: draft.nodeFilter.trim(),
        testUrl: draft.testUrl.trim(),
      });
      push('ok', `智能选路策略「${res.policy.name}」已保存`);
      onSaved(res.status);
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存智能选路策略失败');
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async () => {
    if (!editing) return;
    const ok = await confirm({ title: `删除策略「${editing.name}」？`, description: '删除后将停止该策略的定时评估与自动切换。', confirmText: '确认删除', tone: 'danger' });
    if (!ok) return;
    setBusy(true);
    try {
      const status = await glashApi.deleteAutoSwitchPolicy(editing.id);
      push('ok', `已删除策略「${editing.name}」`);
      onSaved(status);
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '删除失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <InspectorDrawer
      open={open}
      dirty={isDirty}
      title={editing ? `编辑：${editing.name}` : '新建选路策略'}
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
            <Button size="sm" variant="primary" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" type="submit" form="autoswitch-form" disabled={!canSubmit}>
              <Save className="w-3.5 h-3.5 shrink-0" />
              {busy ? '保存中...' : '保存'}
            </Button>
          </div>
        </div>
      }
    >
      <form id="autoswitch-form" onSubmit={handleSave} className="space-y-4">
        <div className="rounded-card bg-well px-3.5 py-2">
          <Switch
            checked={draft.enabled}
            onChange={(enabled) => patch({ enabled })}
            label="启用定时切换"
            description="按周期评估，重启自动恢复"
          />
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="策略名称">
            <Input value={draft.name} onChange={(e) => patch({ name: e.target.value })} required />
          </Field>
          <Field label="目标策略组">
            {selectorGroups.length > 0 ? (
              <Select value={draft.group} onChange={(e) => patch({ group: e.target.value })} required>
                {groupMissing ? (
                  <option value={draft.group}>{draft.group}（当前不存在）</option>
                ) : null}
                {selectorGroups.map((g) => (
                  <option key={g} value={g}>{g}</option>
                ))}
              </Select>
            ) : (
              <Input value={draft.group} onChange={(e) => patch({ group: e.target.value })} required />
            )}
          </Field>
        </div>

        {groupMissing ? (
          <div className="p-3 rounded-card bg-st-err-bg text-st-err-tx text-xs flex items-center gap-1.5">
            <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
            策略组「{draft.group}」不存在，请重新选择有效的 select 策略组
          </div>
        ) : null}

        <Field
          label="节点过滤正则"
          hint={
            filterAnalysis.error
              ? undefined
              : filterAnalysis.total > 0
                ? `命中 ${filterAnalysis.matched} / ${filterAnalysis.total} 个成员`
                : '留空评估组内全部节点'
          }
        >
          <Input
            className="mono text-xs"
            value={draft.nodeFilter}
            onChange={(e) => patch({ nodeFilter: e.target.value })}
            placeholder="例如 香港|日本|SG"
          />
          {filterAnalysis.error ? (
            <div className="text-xs text-st-err-tx mt-1">正则错误：{filterAnalysis.error}</div>
          ) : null}
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap mt-2">
            {REGION_PRESETS.map((p) => (
              <PillChip key={p.label} tone="brand" className="shrink-0" active={draft.nodeFilter === p.value} onClick={() => patch({ nodeFilter: p.value })}>
                {p.label}
              </PillChip>
            ))}
          </div>
        </Field>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="评分模式">
            <Select value={draft.mode} onChange={(e) => patch({ mode: e.target.value as AutoSwitchMode })}>
              <option value="balanced">均衡 (50/50)</option>
              <option value="risk_first">风控优先 (75/25)</option>
              <option value="latency_first">延迟优先 (80/20)</option>
              <option value="custom">自定义权重</option>
            </Select>
          </Field>
          <Field label="风控源">
            <Select value={draft.riskProvider} disabled={!draft.enableRiskCheck} onChange={(e) => patch({ riskProvider: e.target.value as RiskProvider })}>
              <option value="auto">内置纯净度 (ipquery / ip-api)</option>
              <option value="ping0">ping0.cc（自动回退）</option>
            </Select>
          </Field>
        </div>

        {draft.mode === 'custom' ? (
          <div className="space-y-1.5">
            <div className="grid grid-cols-2 gap-3">
              <Field label="延迟权重">
                <Input type="number" min={1} value={draft.latencyWeight} onChange={(e) => patch({ latencyWeight: Number(e.target.value) || 0 })} />
              </Field>
              <Field label="风控权重">
                <Input type="number" min={1} value={draft.riskWeight} onChange={(e) => patch({ riskWeight: Number(e.target.value) || 0 })} />
              </Field>
            </div>
            {customWeightInvalid ? (
              <div className="text-xs text-st-err-tx">权重均须大于 0</div>
            ) : (
              <div className="text-xs text-quiet tabular">
                归一化占比：延迟 <strong className="text-ink">{latPct}%</strong> · 风控 <strong className="text-ink">{riskPct}%</strong>
              </div>
            )}
          </div>
        ) : null}

        <div className="rounded-card bg-well px-3.5 py-2">
          <Switch
            checked={draft.enableRiskCheck}
            onChange={(enableRiskCheck) => patch({ enableRiskCheck })}
            label="启用 IP 风控评分"
            description="关闭则仅按延迟评分"
          />
        </div>

        <AutoSwitchTuningFields draft={draft} onPatch={patch} />
      </form>
    </InspectorDrawer>
  );
}
