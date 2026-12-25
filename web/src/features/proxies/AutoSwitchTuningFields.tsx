import { Field, Input } from '@/components/ui/Field';
import type { AutoSwitchPolicy } from '@/types/autoswitch';

export type AutoSwitchDraft = Omit<AutoSwitchPolicy, 'id'>;

export const REGION_PRESETS = [
  { label: '全部', value: '' },
  { label: '香港', value: '香港|HK|Hong' },
  { label: '日本', value: '日本|JP|Japan' },
  { label: '新加坡', value: '新加坡|狮城|SG|Singapore' },
  { label: '美国', value: '美国|US|United States' },
  { label: '台湾', value: '台湾|TW|Taiwan' },
];

export const DEFAULT_AUTOSWITCH_DRAFT: AutoSwitchDraft = {
  name: 'AI 出口智能优选',
  enabled: true,
  group: '',
  nodeFilter: '',
  mode: 'balanced',
  latencyWeight: 50,
  riskWeight: 50,
  enableRiskCheck: true,
  riskProvider: 'auto',
  riskTopK: 12,
  intervalMinutes: 15,
  minScoreDelta: 10,
  cooldownMinutes: 15,
  maxRiskScore: 70,
  maxLatencyMs: 1500,
  timeoutMs: 5000,
  testUrl: 'https://www.gstatic.com/generate_204',
};

export function makeAutoSwitchDraft(
  editing: AutoSwitchPolicy | null,
  defaultGroup: string,
): AutoSwitchDraft {
  if (!editing) {
    return {
      ...DEFAULT_AUTOSWITCH_DRAFT,
      name: defaultGroup ? `${defaultGroup} 智能优选` : DEFAULT_AUTOSWITCH_DRAFT.name,
      group: defaultGroup,
    };
  }
  const { id: _id, ...rest } = editing;
  return { ...DEFAULT_AUTOSWITCH_DRAFT, ...rest };
}

interface AutoSwitchTuningFieldsProps {
  draft: AutoSwitchDraft;
  onPatch: (next: Partial<AutoSwitchDraft>) => void;
}

export function AutoSwitchTuningFields({ draft, onPatch }: AutoSwitchTuningFieldsProps) {
  return (
    <>
      <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
        <Field label="评估周期 (分钟)">
          <Input
            type="number"
            min={1}
            value={draft.intervalMinutes}
            onChange={(e) => onPatch({ intervalMinutes: Number(e.target.value) || 1 })}
          />
        </Field>
        <Field label="切换阈值 (分差)">
          <Input
            type="number"
            min={0}
            max={100}
            value={draft.minScoreDelta}
            onChange={(e) => onPatch({ minScoreDelta: Number(e.target.value) || 0 })}
          />
        </Field>
        <Field label="冷却时间 (分钟)">
          <Input
            type="number"
            min={0}
            value={draft.cooldownMinutes}
            onChange={(e) => onPatch({ cooldownMinutes: Number(e.target.value) || 0 })}
          />
        </Field>
        <Field label="高风控熔断 (0关)">
          <Input
            type="number"
            min={0}
            max={100}
            value={draft.maxRiskScore}
            onChange={(e) => onPatch({ maxRiskScore: Number(e.target.value) || 0 })}
          />
        </Field>
        <Field label="超时 (ms)">
          <Input
            type="number"
            min={1000}
            value={draft.timeoutMs}
            onChange={(e) => onPatch({ timeoutMs: Number(e.target.value) || 5000 })}
          />
        </Field>
        <Field label="延迟上限 (ms)">
          <Input
            type="number"
            min={200}
            value={draft.maxLatencyMs}
            onChange={(e) => onPatch({ maxLatencyMs: Number(e.target.value) || 1500 })}
          />
        </Field>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <Field label="测速 URL" className="sm:col-span-2">
          <Input
            className="mono text-xs"
            value={draft.testUrl}
            onChange={(e) => onPatch({ testUrl: e.target.value })}
          />
        </Field>
        <Field label="风控剪枝 Top-K" hint="仅对延迟最快前 K 个测风控">
          <Input
            type="number"
            min={1}
            max={50}
            disabled={!draft.enableRiskCheck}
            value={draft.riskTopK ?? 12}
            onChange={(e) => onPatch({ riskTopK: Number(e.target.value) || 12 })}
          />
        </Field>
      </div>
    </>
  );
}
