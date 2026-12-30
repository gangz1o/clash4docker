import { AlertTriangle, Info, Plus } from 'lucide-react';
import { useRef, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Checkbox, Input, Select } from '@/components/ui/Field';
import { useToast } from '@/context/ToastContext';
import { NO_RESOLVE_TYPES, RULE_TYPES } from '@/features/rules/customRuleHelpers';
import {
  getRulePayloadPlaceholder,
  getRuleTypeHint,
  normalizeRulePayload,
  validateRulePayload,
} from '@/features/rules/customRuleMeta';
import type { CustomRule, DiagnosticsReport } from '@/types/glash';

interface CustomRuleAddFormProps {
  targetOptions: string[];
  diagnostics?: DiagnosticsReport;
  onAdd: (rule: CustomRule) => void;
}

export function CustomRuleAddForm({ targetOptions, diagnostics, onAdd }: CustomRuleAddFormProps) {
  const { push } = useToast();
  const [type, setType] = useState('DOMAIN-SUFFIX');
  const [payload, setPayload] = useState('');
  const [target, setTarget] = useState('DIRECT');
  const [customTarget, setCustomTarget] = useState(false);
  const [noResolve, setNoResolve] = useState(true);
  const [comment, setComment] = useState('');
  const payloadInputRef = useRef<HTMLInputElement | null>(null);
  const customTargetRef = useRef<HTMLInputElement | null>(null);

  const ruleHint = getRuleTypeHint(type, diagnostics);

  const addRule = () => {
    const normalizedPayload = normalizeRulePayload(type, payload);
    if (!normalizedPayload) {
      payloadInputRef.current?.focus();
      push('warn', '请先输入匹配内容（域名、IP、ASN 或端口）');
      return;
    }
    const payloadErr = validateRulePayload(type, normalizedPayload);
    if (payloadErr) {
      payloadInputRef.current?.focus();
      push('warn', payloadErr);
      return;
    }
    if (!target.trim()) {
      customTargetRef.current?.focus();
      push('warn', '请输入或选择目标策略');
      return;
    }
    onAdd({
      id: `rule-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      enabled: true,
      type,
      payload: normalizedPayload,
      target: target.trim(),
      noResolve: NO_RESOLVE_TYPES.has(type) ? noResolve : false,
      comment: comment.trim(),
    });
    setPayload('');
    setComment('');
    push('ok', '已添加到规则草稿，请点击右上角「保存」生效');
    payloadInputRef.current?.focus();
  };

  return (
    <div className="space-y-2 mb-4 p-3 rounded-card bg-well">
      <div className="grid grid-cols-1 sm:grid-cols-12 gap-2">
        <div className="sm:col-span-3">
          <Select value={type} onChange={(e) => setType(e.target.value)}>
            {RULE_TYPES.map((t) => <option key={t} value={t}>{t}</option>)}
          </Select>
        </div>
        <div className="sm:col-span-3">
          <Input
            ref={payloadInputRef}
            value={payload}
            onChange={(e) => setPayload(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addRule(); } }}
            placeholder={getRulePayloadPlaceholder(type)}
          />
        </div>
        <div className="sm:col-span-2">
          {customTarget ? (
            <div className="flex items-center gap-1">
              <Input
                ref={customTargetRef}
                value={target}
                onChange={(e) => setTarget(e.target.value)}
                onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addRule(); } }}
                placeholder="自定义策略名"
                className="flex-1 min-w-0"
              />
              <Button size="sm" variant="ghost" className="shrink-0" onClick={() => { setCustomTarget(false); setTarget('DIRECT'); }}>
                选组
              </Button>
            </div>
          ) : (
            <Select
              value={targetOptions.includes(target) ? target : '__custom__'}
              onChange={(e) => {
                if (e.target.value === '__custom__') {
                  setCustomTarget(true);
                  setTarget('');
                } else {
                  setTarget(e.target.value);
                }
              }}
            >
              {targetOptions.map((opt) => <option key={opt} value={opt}>{opt}</option>)}
              <option value="__custom__">自定义输入...</option>
            </Select>
          )}
        </div>
        <div className="sm:col-span-2">
          <Input
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addRule(); } }}
            placeholder="备注（可选）"
          />
        </div>
        <div className="sm:col-span-2">
          <Button variant="primary" className="w-full" onClick={addRule}>
            <Plus className="w-3.5 h-3.5" />
            添加
          </Button>
        </div>
      </div>
      {NO_RESOLVE_TYPES.has(type) ? (
        <Checkbox
          checked={noResolve}
          onCheckedChange={setNoResolve}
          label={<span className="text-ink-2">附加 <span className="mono text-ink">no-resolve</span>（跳过本地 DNS 解析）</span>}
        />
      ) : null}
      {ruleHint ? (
        <div className={`px-3 py-2 rounded-md text-xs flex items-start gap-2 ${ruleHint.tone === 'warn' ? 'bg-st-warn-bg text-st-warn-tx' : 'bg-st-info-bg text-st-info-tx'}`}>
          {ruleHint.tone === 'warn'
            ? <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
            : <Info className="w-3.5 h-3.5 shrink-0 mt-0.5" />}
          <span>{ruleHint.text}</span>
        </div>
      ) : null}
    </div>
  );
}
