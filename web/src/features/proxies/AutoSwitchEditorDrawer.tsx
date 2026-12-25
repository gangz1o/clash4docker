import { Save, Trash2 } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import type {
  AutoSwitchMode,
  AutoSwitchPolicy,
  AutoSwitchStatus,
  RiskProvider,
} from '@/types/autoswitch';

const REGION_PRESETS = [
  { label: '全部', value: '' },
  { label: '香港', value: '香港|HK|Hong' },
  { label: '日本', value: '日本|JP|Japan' },
  { label: '新加坡', value: '新加坡|狮城|SG|Singapore' },
  { label: '美国', value: '美国|US|United States' },
  { label: '台湾', value: '台湾|TW|Taiwan' },
];

type Draft = Omit<AutoSwitchPolicy, 'id'>;

const DEFAULT_DRAFT: Draft = {
  name: 'AI 出口智能优选',
  enabled: true,
  group: '',
  nodeFilter: '',
  mode: 'balanced',
  latencyWeight: 50,
  riskWeight: 50,
  enableRiskCheck: true,
  riskProvider: 'auto',
  intervalMinutes: 15,
  minScoreDelta: 10,
  cooldownMinutes: 15,
  maxRiskScore: 70,
  maxLatencyMs: 1500,
  timeoutMs: 5000,
  testUrl: 'https://www.gstatic.com/generate_204',
};

function makeDraft(editing: AutoSwitchPolicy | null, defaultGroup: string): Draft {
  if (!editing) {
    return {
      ...DEFAULT_DRAFT,
      name: defaultGroup ? `${defaultGroup} 智能优选` : DEFAULT_DRAFT.name,
      group: defaultGroup,
    };
  }
  const { id: _id, ...rest } = editing;
  return { ...DEFAULT_DRAFT, ...rest };
}

interface AutoSwitchEditorDrawerProps {
  open: boolean;
  editing: AutoSwitchPolicy | null;
  selectorGroups: string[];
  onClose: () => void;
  onSaved: (status: AutoSwitchStatus) => void;
}

export function AutoSwitchEditorDrawer({
  open,
  editing,
  selectorGroups,
  onClose,
  onSaved,
}: AutoSwitchEditorDrawerProps) {
  const { push } = useToast();
  const [draft, setDraft] = useState<Draft>(() => makeDraft(editing, selectorGroups[0] || ''));
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open) setDraft(makeDraft(editing, selectorGroups[0] || ''));
  }, [open, editing, selectorGroups]);

  const patch = (next: Partial<Draft>) => setDraft((prev) => ({ ...prev, ...next }));

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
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
    if (!editing || !window.confirm(`确认删除策略「${editing.name}」吗？`)) return;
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
      title={editing ? `编辑策略：${editing.name}` : '新建智能选路策略'}
      subtitle="综合节点延迟与出口 IP 风控值自动择优，风控探测走独立隔离通道，不影响业务代理组"
      onClose={onClose}
      footer={
        <div className="w-full flex items-center justify-between gap-2">
          <div>
            {editing ? (
              <Button size="sm" variant="danger" disabled={busy} onClick={() => void handleDelete()}>
                <Trash2 className="w-3.5 h-3.5" />
                删除
              </Button>
            ) : null}
          </div>
          <div className="flex items-center gap-2">
            <Button size="sm" variant="ghost" onClick={onClose}>
              取消
            </Button>
            <Button size="sm" variant="primary" type="submit" form="autoswitch-form" disabled={busy}>
              <Save className="w-3.5 h-3.5" />
              {busy ? '保存中...' : '保存策略'}
            </Button>
          </div>
        </div>
      }
    >
      <form id="autoswitch-form" onSubmit={handleSave} className="space-y-4">
        <Switch
          checked={draft.enabled}
          onChange={(enabled) => patch({ enabled })}
          label="启用定时智能切换"
          description="开启后按周期自动评估并在重启容器后自动恢复上次选中的节点"
        />
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="策略名称">
            <Input value={draft.name} onChange={(e) => patch({ name: e.target.value })} required />
          </Field>
          <Field label="目标策略组（仅 select 组）">
            {selectorGroups.length > 0 ? (
              <Select value={draft.group} onChange={(e) => patch({ group: e.target.value })} required>
                {selectorGroups.map((g) => (
                  <option key={g} value={g}>{g}</option>
                ))}
              </Select>
            ) : (
              <Input value={draft.group} onChange={(e) => patch({ group: e.target.value })} required />
            )}
          </Field>
        </div>

        <Field label="节点范围正则过滤（可选，限制同地区优选）">
          <Input
            className="mono text-xs"
            value={draft.nodeFilter}
            onChange={(e) => patch({ nodeFilter: e.target.value })}
            placeholder="留空评估组内全部节点，例如 香港|日本|SG"
          />
          <div className="flex flex-wrap gap-1.5 mt-2">
            {REGION_PRESETS.map((p) => (
              <Button key={p.label} type="button" size="sm" variant="ghost" onClick={() => patch({ nodeFilter: p.value })}>
                {p.label}
              </Button>
            ))}
          </div>
        </Field>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="综合评分模式">
            <Select value={draft.mode} onChange={(e) => patch({ mode: e.target.value as AutoSwitchMode })}>
              <option value="balanced">均衡（延迟 50% + 风控 50%）</option>
              <option value="risk_first">风控优先（风控 75% + 延迟 25%）</option>
              <option value="latency_first">延迟优先（延迟 80% + 风控 20%）</option>
              <option value="custom">自定义权重</option>
            </Select>
          </Field>
          <Field label="风控数据源">
            <Select
              value={draft.riskProvider}
              disabled={!draft.enableRiskCheck}
              onChange={(e) => patch({ riskProvider: e.target.value as RiskProvider })}
            >
              <option value="auto">内置纯净度（ipquery.io / ip-api）</option>
              <option value="ping0">ping0.cc（iprisk，失败自动回退）</option>
            </Select>
          </Field>
        </div>

        {draft.mode === 'custom' ? (
          <div className="grid grid-cols-2 gap-3">
            <Field label="延迟权重">
              <Input type="number" value={draft.latencyWeight} onChange={(e) => patch({ latencyWeight: Number(e.target.value) || 0 })} />
            </Field>
            <Field label="风控权重">
              <Input type="number" value={draft.riskWeight} onChange={(e) => patch({ riskWeight: Number(e.target.value) || 0 })} />
            </Field>
          </div>
        ) : null}

        <Switch
          checked={draft.enableRiskCheck}
          onChange={(enableRiskCheck) => patch({ enableRiskCheck })}
          label="启用出口 IP 风控评分"
          description="关闭时仅按并发延迟评分，不请求第三方风控接口"
        />

        <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
          <Field label="评估周期 (分钟)">
            <Input type="number" min={1} value={draft.intervalMinutes} onChange={(e) => patch({ intervalMinutes: Number(e.target.value) || 1 })} />
          </Field>
          <Field label="切换阈值 (分差)">
            <Input type="number" min={0} max={100} value={draft.minScoreDelta} onChange={(e) => patch({ minScoreDelta: Number(e.target.value) || 0 })} />
          </Field>
          <Field label="冷却时间 (分钟)">
            <Input type="number" min={0} value={draft.cooldownMinutes} onChange={(e) => patch({ cooldownMinutes: Number(e.target.value) || 0 })} />
          </Field>
          <Field label="高风控熔断 (0关)">
            <Input type="number" min={0} max={100} value={draft.maxRiskScore} onChange={(e) => patch({ maxRiskScore: Number(e.target.value) || 0 })} />
          </Field>
          <Field label="超时 (ms)">
            <Input type="number" min={1000} value={draft.timeoutMs} onChange={(e) => patch({ timeoutMs: Number(e.target.value) || 5000 })} />
          </Field>
          <Field label="延迟上限 (ms)">
            <Input type="number" min={200} value={draft.maxLatencyMs} onChange={(e) => patch({ maxLatencyMs: Number(e.target.value) || 1500 })} />
          </Field>
        </div>
        <Field label="测速 URL">
          <Input className="mono text-xs" value={draft.testUrl} onChange={(e) => patch({ testUrl: e.target.value })} />
        </Field>
      </form>
    </InspectorDrawer>
  );
}
