import { ArrowDown, ArrowUp, Check, Pencil, Trash2, X } from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Checkbox, Input, Select } from '@/components/ui/Field';
import { useToast } from '@/context/ToastContext';
import {
  NO_RESOLVE_TYPES,
  RULE_TYPES,
} from '@/features/rules/customRuleHelpers';
import { getRulePayloadPlaceholder, normalizeRulePayload, validateRulePayload } from '@/features/rules/customRuleMeta';
import { policyTone } from '@/features/rules/RuleProviderSearchResults';
import type { CustomRule } from '@/types/glash';

interface CustomRuleRowProps {
  rule: CustomRule;
  index: number;
  total: number;
  targetOptions: string[];
  readOnly: boolean;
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
  onToggle,
  onMove,
  onUpdate,
  onRemove,
}: CustomRuleRowProps) {
  const { push } = useToast();
  const [editing, setEditing] = useState(false);
  const [type, setType] = useState(rule.type);
  const [payload, setPayload] = useState(rule.payload);
  const [target, setTarget] = useState(rule.target);
  const [customTarget, setCustomTarget] = useState(false);
  const [noResolve, setNoResolve] = useState(Boolean(rule.noResolve));
  const [comment, setComment] = useState(rule.comment ?? '');

  const startEdit = () => {
    setType(rule.type);
    setPayload(rule.payload);
    setTarget(rule.target);
    setCustomTarget(!targetOptions.includes(rule.target));
    setNoResolve(Boolean(rule.noResolve));
    setComment(rule.comment ?? '');
    setEditing(true);
  };

  const commitEdit = () => {
    const normalizedPayload = normalizeRulePayload(type, payload);
    if (!normalizedPayload) {
      push('warn', '匹配内容不能为空');
      return;
    }
    const payloadErr = validateRulePayload(type, normalizedPayload);
    if (payloadErr) {
      push('warn', payloadErr);
      return;
    }
    if (!target.trim()) {
      push('warn', '请输入或选择目标策略');
      return;
    }
    onUpdate({
      ...rule,
      type,
      payload: normalizedPayload,
      target: target.trim(),
      noResolve: NO_RESOLVE_TYPES.has(type) ? noResolve : false,
      comment: comment.trim(),
    });
    setEditing(false);
  };

  if (editing) {
    return (
      <tr>
        <td colSpan={readOnly ? 3 : 4}>
          <div className="grid grid-cols-1 sm:grid-cols-12 gap-2 py-1 items-center">
            <div className="sm:col-span-2">
              <Select variant="compact" value={type} onChange={(e) => setType(e.target.value)}>
                {!RULE_TYPES.includes(type) ? <option value={type}>{type}</option> : null}
                {RULE_TYPES.map((t) => (
                  <option key={t} value={t}>{t}</option>
                ))}
              </Select>
            </div>
            <div className="sm:col-span-3">
              <Input
                value={payload}
                onChange={(e) => setPayload(e.target.value)}
                onKeyDown={(e) => { if (e.key === 'Enter') commitEdit(); }}
                placeholder={getRulePayloadPlaceholder(type)}
                className="h-8 text-xs mono"
              />
            </div>
            <div className="sm:col-span-3">
              {customTarget ? (
                <Input
                  value={target}
                  onChange={(e) => setTarget(e.target.value)}
                  onKeyDown={(e) => { if (e.key === 'Enter') commitEdit(); }}
                  placeholder="输入自定义策略名"
                  className="h-8 text-xs"
                />
              ) : (
                <Select
                  variant="compact"
                  value={target}
                  onChange={(e) => {
                    if (e.target.value === '__custom__') {
                      setCustomTarget(true);
                      setTarget('');
                    } else {
                      setTarget(e.target.value);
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
                value={comment}
                onChange={(e) => setComment(e.target.value)}
                onKeyDown={(e) => { if (e.key === 'Enter') commitEdit(); }}
                placeholder="备注"
                className="h-8 text-xs"
              />
            </div>
            <div className="sm:col-span-2 flex items-center justify-end gap-1">
              {NO_RESOLVE_TYPES.has(type) ? (
                <Checkbox
                  checked={noResolve}
                  onCheckedChange={setNoResolve}
                  label={<span className="text-2xs text-ink-2 whitespace-nowrap">no-resolve</span>}
                  className="mr-1"
                />
              ) : null}
              <Button size="icon-xs" variant="primary" onClick={commitEdit} aria-label="保存行修改" tooltip="保存">
                <Check className="w-3.5 h-3.5" />
              </Button>
              <Button size="icon-xs" variant="ghost" onClick={() => setEditing(false)} aria-label="取消行修改" tooltip="取消">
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
            <Button size="icon-xs" variant="ghost" onClick={startEdit} aria-label="编辑规则" tooltip="编辑">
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
