import { ArrowDown, ArrowUp, Check, Pencil, Trash2, X } from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Checkbox, Input, Select } from '@/components/ui/Field';
import { useToast } from '@/context/ToastContext';
import { NO_RESOLVE_TYPES, RULE_TYPES } from '@/features/rules/customRuleHelpers';
import { getRulePayloadPlaceholder, normalizeRulePayload, validateRulePayload } from '@/features/rules/customRuleMeta';
import { policyTone } from '@/features/rules/RuleProviderSearchResults';
import type { CustomRule } from '@/types/glash';

interface CustomRuleMobileCardProps {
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

function CustomRuleMobileCard({
  rule,
  index,
  total,
  targetOptions,
  readOnly,
  onToggle,
  onMove,
  onUpdate,
  onRemove,
}: CustomRuleMobileCardProps) {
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
      <div className="p-3.5 rounded-card bg-well ring-1 ring-brand/40 space-y-2.5">
        <Select variant="compact" value={type} onChange={(e) => setType(e.target.value)}>
          {!RULE_TYPES.includes(type) ? <option value={type}>{type}</option> : null}
          {RULE_TYPES.map((t) => (
            <option key={t} value={t}>{t}</option>
          ))}
        </Select>
        <Input value={payload} onChange={(e) => setPayload(e.target.value)} className="h-9 text-xs mono" placeholder={getRulePayloadPlaceholder(type)} />
        {customTarget ? (
          <Input value={target} onChange={(e) => setTarget(e.target.value)} className="h-9 text-xs" placeholder="自定义策略名" />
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
        <Input value={comment} onChange={(e) => setComment(e.target.value)} className="h-9 text-xs" placeholder="备注（可选）" />
        <div className="flex items-center justify-between gap-2 pt-1">
          {NO_RESOLVE_TYPES.has(type) ? (
            <Checkbox
              checked={noResolve}
              onCheckedChange={setNoResolve}
              label={<span className="text-ink-2">no-resolve</span>}
            />
          ) : <span />}
          <div className="flex items-center gap-1.5">
            <Button size="sm" variant="ghost" onClick={() => setEditing(false)}>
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
    <div className="p-3.5 rounded-card bg-well space-y-2">
      <div className="flex items-center justify-between gap-2 flex-wrap">
        <div className="flex items-center gap-1.5 flex-wrap">
          <Badge variant="pill" size="xs" dot tone={rule.enabled ? 'ok' : 'mute'} disabled={readOnly} onClick={onToggle}>
            {rule.enabled ? '已启用' : '已停用'}
          </Badge>
          <Badge variant="tag" size="xs" tone="info">{rule.type}</Badge>
          {rule.noResolve && NO_RESOLVE_TYPES.has(rule.type.toUpperCase()) ? (
            <Badge variant="tag" size="xs" tone="warn">no-resolve</Badge>
          ) : null}
        </div>
        <Badge variant="pill" size="xs" tone={policyTone(rule.target)}>{rule.target}</Badge>
      </div>
      <div className="mono text-xs text-ink break-all">{rule.payload}</div>
      {rule.comment ? <div className="text-xs text-ink-2">{rule.comment}</div> : null}
      {!readOnly ? (
        <div className="flex items-center justify-end gap-1 pt-0.5">
          <Button size="icon-xs" variant="ghost" disabled={index === 0} onClick={() => onMove(-1)} aria-label="上移规则">
            <ArrowUp className="w-3.5 h-3.5" />
          </Button>
          <Button size="icon-xs" variant="ghost" disabled={index === total - 1} onClick={() => onMove(1)} aria-label="下移规则">
            <ArrowDown className="w-3.5 h-3.5" />
          </Button>
          <Button size="icon-xs" variant="ghost" onClick={startEdit} aria-label="编辑规则">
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
  onToggle: (id: string) => void;
  onMove: (idx: number, delta: number) => void;
  onUpdate: (next: CustomRule) => void;
  onRemove: (id: string) => void;
}

export function CustomRulesMobileList({
  rules,
  targetOptions,
  readOnly,
  onToggle,
  onMove,
  onUpdate,
  onRemove,
}: CustomRulesMobileListProps) {
  return (
    <div className="md:hidden space-y-2">
      {rules.map((r, idx) => (
        <CustomRuleMobileCard
          key={r.id}
          rule={r}
          index={idx}
          total={rules.length}
          targetOptions={targetOptions}
          readOnly={readOnly}
          onToggle={() => onToggle(r.id)}
          onMove={(delta) => onMove(idx, delta)}
          onUpdate={onUpdate}
          onRemove={() => onRemove(r.id)}
        />
      ))}
    </div>
  );
}
