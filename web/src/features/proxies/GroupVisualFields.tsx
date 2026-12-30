import { Field, Input, Select } from '@/components/ui/Field';
import { GroupMembersPicker } from '@/features/proxies/GroupMembersPicker';
import {
  GROUP_TYPE_OPTIONS,
  STANDARD_GROUP_TYPES,
  defaultStrategyForType,
  getGroupTypeHint,
  getStrategyHint,
  getStrategyOptions,
  groupUsesHealthCheck,
  groupUsesTolerance,
  normalizeStrategyForType,
} from '@/features/proxies/groupMeta';
import { extractGroupStrategy } from '@/features/proxies/groupYaml';
import type { GroupItemSummary } from '@/types/glash';

export interface GroupVisualDraft {
  name: string;
  type: string;
  strategy: string;
  url: string;
  interval: string;
  tolerance: string;
  members: string[];
  useProviders: string[];
}

export function createGroupDraft(editing: GroupItemSummary | null): GroupVisualDraft {
  const type = editing?.type || 'select';
  return {
    name: editing?.name ?? '自定义分组',
    type,
    strategy: extractGroupStrategy(editing?.yaml ?? '') || defaultStrategyForType(type),
    url: editing?.url || 'https://www.gstatic.com/generate_204',
    interval: String(editing?.interval || 300),
    tolerance: String(editing?.tolerance || 50),
    members: editing?.proxies ?? ['DIRECT'],
    useProviders: editing?.use ?? [],
  };
}

interface GroupVisualFieldsProps {
  draft: GroupVisualDraft;
  availableMembers: string[];
  isSmartCore: boolean;
  lockName?: boolean;
  onPatch: (patch: Partial<GroupVisualDraft>) => void;
}

export function GroupVisualFields({
  draft,
  availableMembers,
  isSmartCore,
  lockName = false,
  onPatch,
}: GroupVisualFieldsProps) {
  const { name, type, strategy, url, interval, tolerance, members } = draft;
  const typeHint = getGroupTypeHint(type, isSmartCore);
  const strategyOptions = getStrategyOptions(type);
  const strategyHint = getStrategyHint(type, strategy);
  const usesHealthCheck = groupUsesHealthCheck(type);
  const usesTolerance = groupUsesTolerance(type);
  const hasCustomType = Boolean(type) && !STANDARD_GROUP_TYPES.has(type);
  const hasCustomStrategy =
    Boolean(strategy) && Boolean(strategyOptions) && !strategyOptions!.some((o) => o.value === strategy);

  const handleTypeChange = (nextType: string) => {
    onPatch({
      type: nextType,
      strategy: normalizeStrategyForType(nextType, strategy),
    });
  };

  return (
    <>
      <div className="space-y-1.5">
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="名称">
            <Input value={name} disabled={lockName} onChange={(e) => onPatch({ name: e.target.value })} required />
          </Field>
          <Field label="类型">
            <Select value={type} onChange={(e) => handleTypeChange(e.target.value)}>
              {GROUP_TYPE_OPTIONS.map((opt) => {
                const blocked = Boolean(opt.requiresSmartCore && !isSmartCore);
                return (
                  <option key={opt.value} value={opt.value} disabled={blocked && type !== opt.value}>
                    {blocked ? `${opt.label}（需 Smart 内核）` : opt.label}
                  </option>
                );
              })}
              {hasCustomType ? <option value={type}>{type} · 自定义</option> : null}
            </Select>
          </Field>
        </div>
        <p className={`text-xs leading-relaxed ${typeHint.warn ? 'text-st-warn-tx' : 'text-quiet'}`}>
          {typeHint.text}
        </p>
      </div>

      {strategyOptions ? (
        <Field label={type === 'smart' ? '调度策略' : '均衡策略'} hint={strategyHint}>
          <Select value={strategy} onChange={(e) => onPatch({ strategy: e.target.value })}>
            {strategyOptions.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
            {hasCustomStrategy ? <option value={strategy}>{strategy}</option> : null}
          </Select>
        </Field>
      ) : null}

      {usesHealthCheck ? (
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <Field label="测速 URL" className={usesTolerance ? undefined : 'sm:col-span-2'}>
            <Input value={url} onChange={(e) => onPatch({ url: e.target.value })} />
          </Field>
          <Field label="间隔 (秒)">
            <Input type="number" value={interval} onChange={(e) => onPatch({ interval: e.target.value })} />
          </Field>
          {usesTolerance ? (
            <Field label="容差 (ms)">
              <Input type="number" value={tolerance} onChange={(e) => onPatch({ tolerance: e.target.value })} />
            </Field>
          ) : null}
        </div>
      ) : null}

      <GroupMembersPicker
        groupName={name}
        members={members}
        availableMembers={availableMembers}
        onChange={(next) => onPatch({ members: next })}
      />
    </>
  );
}
