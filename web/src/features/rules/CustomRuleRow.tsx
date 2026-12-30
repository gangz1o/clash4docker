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
import { policyTone } from '@/features/rules/RuleProviderSearchResults';
import type { CustomRule } from '@/types/glash';

export interface CustomRuleEditDraft {
  id: string;
  type: string;
  payload: string;
  target: string;
  customTarget: boolean;
  noResolve: boolean;
  comment: string;
}

export function createRuleEditDraft(
  rule: CustomRule,
  targetOptions: string[],
): CustomRuleEditDraft {
  return {
    id: rule.id,
    type: rule.type,
    payload: rule.payload,
    target: rule.target,
    customTarget: !targetOptions.includes(rule.target),
    noResolve: Boolean(rule.noResolve),
    comment: rule.comment ?? '',
  };
}

interface CustomRuleRowProps {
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

export function CustomRuleRow({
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
}: CustomRuleRowProps) {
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
      <tr>
        <td colSpan={readOnly ? 3 : 4}>
          <div className="grid grid-cols-1 sm:grid-cols-12 gap-2 py-1 items-center">
            <div className="sm:col-span-2">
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
            </div>
            <div className="sm:col-span-3">
              <Input
                value={draft.payload}
                onChange={(e) => onChangeDraft({ ...draft, payload: e.target.value })}
                onKeyDown={(e) => { if (e.key === 'Enter') commitEdit(); }}
                placeholder={getRulePayloadPlaceholder(draft.type)}
                className="h-8 text-xs mono"
              />
            </div>
            <div className="sm:col-span-3">
              {draft.customTarget ? (
                <Input
                  value={draft.target}
                  onChange={(e) => onChangeDraft({ ...draft, target: e.target.value })}
                  onKeyDown={(e) => { if (e.key === 'Enter') commitEdit(); }}
                  placeholder="输入自定义策略名"
                  className="h-8 text-xs"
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
            </div>
            <div className="sm:col-span-2 flex items-center gap-2">
              <Input
                value={draft.comment}
                onChange={(e) => onChangeDraft({ ...draft, comment: e.target.value })}
                onKeyDown={(e) => { if (e.key === 'Enter') commitEdit(); }}
                placeholder="备注"
                className="h-8 text-xs"
              />
            </div>
            <div className="sm:col-span-2 flex items-center justify-end gap-1">
              {NO_RESOLVE_TYPES.has(draft.type) ? (
                <Checkbox
                  checked={draft.noResolve}
                  onCheckedChange={(noResolve) => onChangeDraft({ ...draft, noResolve })}
                  label={<span className="text-2xs text-ink-2 whitespace-nowrap">no-resolve</span>}
                  className="mr-1"
                />
              ) : null}
              <Button size="icon-xs" variant="primary" onClick={commitEdit} aria-label="保存行修改" tooltip="保存">
                <Check className="w-3.5 h-3.5" />
              </Button>
              <Button size="icon-xs" variant="ghost" onClick={onCancelEdit} aria-label="取消行修改" tooltip="取消">
                <X className="w-3.5 h-3.5" />
              </Button>
            </div>
          </div>
        </td>
      </tr>
    );
  }

  return (
    <tr>
      <td>
        <Badge variant="pill" size="xs" dot tone={rule.enabled ? 'ok' : 'mute'} disabled={readOnly} onClick={onToggle}>
          {rule.enabled ? '已启用' : '已停用'}
        </Badge>
      </td>
      <td>
        <div className="flex items-center gap-1.5 flex-wrap">
          <Badge variant="tag" size="xs" tone="info">{rule.type}</Badge>
          <span className="mono text-sm text-ink break-all">{rule.payload}</span>
          <Badge variant="pill" size="xs" tone={policyTone(rule.target)}>{rule.target}</Badge>
          {rule.noResolve && NO_RESOLVE_TYPES.has(rule.type.toUpperCase()) ? (
            <Badge variant="tag" size="xs" tone="warn">no-resolve</Badge>
          ) : null}
        </div>
      </td>
      <td className="text-sm text-ink-2">{rule.comment || '-'}</td>
      {!readOnly ? (
        <td className="text-right">
          <div className="inline-flex items-center gap-0.5">
            <Button size="icon-xs" variant="ghost" disabled={index === 0} onClick={() => onMove(-1)} aria-label="上移规则" tooltip="上移">
              <ArrowUp className="w-3.5 h-3.5" />
            </Button>
            <Button size="icon-xs" variant="ghost" disabled={index === total - 1} onClick={() => onMove(1)} aria-label="下移规则" tooltip="下移">
              <ArrowDown className="w-3.5 h-3.5" />
            </Button>
            <Button size="icon-xs" variant="ghost" onClick={() => onStartEdit(rule)} aria-label="编辑规则" tooltip="编辑">
              <Pencil className="w-3.5 h-3.5" />
            </Button>
            <Button size="icon-xs" variant="ghost" onClick={onRemove} aria-label="删除规则" tooltip="删除">
              <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
            </Button>
          </div>
        </td>
      ) : null}
    </tr>
  );
}
