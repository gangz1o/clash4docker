import { ArrowDown, ArrowUp, Check, Pencil, Trash2, X } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Checkbox, Input, Select } from '@/components/ui/Field';
import { useToast } from '@/context/ToastContext';
import { NO_RESOLVE_TYPES, RULE_TYPES } from '@/features/rules/customRuleHelpers';
import {
  getRulePayloadPlaceholder,
  normalizeRulePayload,
  validateRulePayload,
} from '@/features/rules/customRuleMeta';
import type { CustomRuleEditDraft } from '@/features/rules/CustomRuleRow';
import { policyTone } from '@/features/rules/RuleProviderSearchResults';
import type { CustomRule } from '@/types/glash';

interface CustomRuleMobileCardProps {
  rule: CustomRule;
  index: number;
  total: number;
  targetOptions: string[];
  readOnly: boolean;
  editDraft: CustomRuleEditDraft | null;
  onStartEdit: (rule: CustomRule) => void;
  onChangeDraft: (next: CustomRuleEditDraft) => void;
  onCancelEdit: () => void;
  onToggle: () => void;
  onMove: (delta: number) => void;
  onUpdate: (next: CustomRule) => void;
  onRemove: () => void;
}

function CustomRuleMobileCard({
  rule,
  index,
  total,
  targetOptions,
  readOnly,
  editDraft,
  onStartEdit,
  onChangeDraft,
  onCancelEdit,
  onToggle,
  onMove,
  onUpdate,
  onRemove,
}: CustomRuleMobileCardProps) {
  const { push } = useToast();
  const draft = editDraft?.id === rule.id ? editDraft : null;

  const commitEdit = () => {
    if (!draft) return;
    const normalizedPayload = normalizeRulePayload(draft.type, draft.payload);
    if (!normalizedPayload) {
      push('warn', '匹配内容不能为空');
      return;
    }
    const payloadErr = validateRulePayload(draft.type, normalizedPayload);
    if (payloadErr) {
      push('warn', payloadErr);
      return;
    }
    if (!draft.target.trim()) {
      push('warn', '请输入或选择目标策略');
      return;
    }
    onUpdate({
      ...rule,
      type: draft.type,
      payload: normalizedPayload,
      target: draft.target.trim(),
      noResolve: NO_RESOLVE_TYPES.has(draft.type) ? draft.noResolve : false,
      comment: draft.comment.trim(),
    });
    onCancelEdit();
  };

  if (draft) {
    return (
      <div className="p-3.5 rounded-card bg-well ring-1 ring-brand/40 space-y-2.5">
        <Select
          variant="compact"
          value={draft.type}
          onChange={(e) => onChangeDraft({ ...draft, type: e.target.value })}
        >
          {!RULE_TYPES.includes(draft.type) ? (
            <option value={draft.type}>{draft.type}</option>
          ) : null}
          {RULE_TYPES.map((t) => (
            <option key={t} value={t}>{t}</option>
          ))}
        </Select>
        <Input
          value={draft.payload}
          onChange={(e) => onChangeDraft({ ...draft, payload: e.target.value })}
          className="h-9 text-xs mono"
          placeholder={getRulePayloadPlaceholder(draft.type)}
        />
        {draft.customTarget ? (
          <Input
            value={draft.target}
            onChange={(e) => onChangeDraft({ ...draft, target: e.target.value })}
            className="h-9 text-xs"
            placeholder="自定义策略名"
          />
        ) : (
          <Select
            variant="compact"
            value={draft.target}
            onChange={(e) => {
              if (e.target.value === '__custom__') {
                onChangeDraft({ ...draft, customTarget: true, target: '' });
              } else {
                onChangeDraft({ ...draft, target: e.target.value });
              }
            }}
          >
            {targetOptions.map((opt) => (
              <option key={opt} value={opt}>{opt}</option>
            ))}
            <option value="__custom__">自定义输入...</option>
          </Select>
        )}
        <Input
          value={draft.comment}
          onChange={(e) => onChangeDraft({ ...draft, comment: e.target.value })}
          className="h-9 text-xs"
          placeholder="备注（可选）"
        />
        <div className="flex items-center justify-between gap-2 pt-1">
          {NO_RESOLVE_TYPES.has(draft.type) ? (
            <Checkbox
              checked={draft.noResolve}
              onCheckedChange={(noResolve) => onChangeDraft({ ...draft, noResolve })}
              label={<span className="text-ink-2">no-resolve</span>}
            />
          ) : <span />}
          <div className="flex items-center gap-1.5">
            <Button size="sm" variant="ghost" onClick={onCancelEdit}>
              <X className="w-3.5 h-3.5" />
              取消
            </Button>
            <Button size="sm" variant="primary" onClick={commitEdit}>
              <Check className="w-3.5 h-3.5" />
              保存
            </Button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="mobile-list-card p-3.5 rounded-card bg-well space-y-2">
      <div className="flex items-center justify-between gap-1.5 min-w-0">
        <div className="flex items-center gap-1.5 flex-wrap min-w-0">
          <Badge variant="pill" size="xs" dot tone={rule.enabled ? 'ok' : 'mute'} disabled={readOnly} onClick={onToggle} className="shrink-0">
            {rule.enabled ? '已启用' : '已停用'}
          </Badge>
          <Badge variant="tag" size="xs" tone="info" className="shrink-0">{rule.type}</Badge>
          {rule.noResolve && NO_RESOLVE_TYPES.has(rule.type.toUpperCase()) ? (
            <Badge variant="tag" size="xs" tone="warn" className="shrink-0">no-resolve</Badge>
          ) : null}
        </div>
        <Badge variant="pill" size="xs" tone={policyTone(rule.target)} className="shrink-0 max-w-[45%]">
          <span className="truncate">{rule.target}</span>
        </Badge>
      </div>
      <div className="mono text-xs text-ink break-all">{rule.payload}</div>
      {rule.comment ? <div className="text-xs text-ink-2">{rule.comment}</div> : null}
      {!readOnly ? (
        <div className="flex items-center justify-end gap-1 flex-nowrap pt-0.5">
          <Button size="icon-xs" variant="ghost" disabled={index === 0} onClick={() => onMove(-1)} aria-label="上移规则">
            <ArrowUp className="w-3.5 h-3.5" />
          </Button>
          <Button size="icon-xs" variant="ghost" disabled={index === total - 1} onClick={() => onMove(1)} aria-label="下移规则">
            <ArrowDown className="w-3.5 h-3.5" />
          </Button>
          <Button size="icon-xs" variant="ghost" onClick={() => onStartEdit(rule)} aria-label="编辑规则">
            <Pencil className="w-3.5 h-3.5" />
          </Button>
          <Button size="icon-xs" variant="ghost" onClick={onRemove} aria-label="删除规则">
            <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
          </Button>
        </div>
      ) : null}
    </div>
  );
}

interface CustomRulesMobileListProps {
  rules: CustomRule[];
  targetOptions: string[];
  readOnly: boolean;
  editDraft: CustomRuleEditDraft | null;
  onStartEdit: (rule: CustomRule) => void;
  onChangeDraft: (next: CustomRuleEditDraft) => void;
  onCancelEdit: () => void;
  onToggle: (id: string) => void;
  onMove: (idx: number, delta: number) => void;
  onUpdate: (next: CustomRule) => void;
  onRemove: (id: string) => void;
}

export function CustomRulesMobileList({
  rules,
  targetOptions,
  readOnly,
  editDraft,
  onStartEdit,
  onChangeDraft,
  onCancelEdit,
  onToggle,
  onMove,
  onUpdate,
  onRemove,
}: CustomRulesMobileListProps) {
  return (
    <div className="space-y-2">
      {rules.map((r, idx) => (
        <CustomRuleMobileCard
          key={r.id}
          rule={r}
          index={idx}
          total={rules.length}
          targetOptions={targetOptions}
          readOnly={readOnly}
          editDraft={editDraft}
          onStartEdit={onStartEdit}
          onChangeDraft={onChangeDraft}
          onCancelEdit={onCancelEdit}
          onToggle={() => onToggle(r.id)}
          onMove={(delta) => onMove(idx, delta)}
          onUpdate={onUpdate}
          onRemove={() => onRemove(r.id)}
        />
      ))}
    </div>
  );
}
