import { FileText, Plus, RotateCcw, Save, Sparkles } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Checkbox, Input, Select, Textarea } from '@/components/ui/Field';
import { Table, TableBody, TableHead, TableHeader, TableRow } from '@/components/ui/Table';
import { useToast } from '@/context/ToastContext';
import { CustomRuleRow } from '@/features/rules/CustomRuleRow';
import { CustomRulesMobileList } from '@/features/rules/CustomRulesMobileList';
import {
  NO_RESOLVE_TYPES,
  parseBatchRules,
  RULE_TYPES,
  ruleDedupKey,
} from '@/features/rules/customRuleHelpers';
import type { CustomRule } from '@/types/glash';

interface CustomRulesEditorProps {
  rules: CustomRule[];
  targetOptions: string[];
  isDirty: boolean;
  readOnly: boolean;
  saving: boolean;
  onChange: (rules: CustomRule[]) => void;
  onDiscard: () => void;
  onSave: () => void;
}

export function CustomRulesEditor({
  rules, targetOptions, isDirty, readOnly, saving, onChange, onDiscard, onSave,
}: CustomRulesEditorProps) {
  const { push } = useToast();
  const [type, setType] = useState('DOMAIN-SUFFIX');
  const [payload, setPayload] = useState('');
  const [target, setTarget] = useState('DIRECT');
  const [customTarget, setCustomTarget] = useState(false);
  const [noResolve, setNoResolve] = useState(true);
  const [comment, setComment] = useState('');
  const [batchOpen, setBatchOpen] = useState(false);
  const [batchText, setBatchText] = useState('');

  const addRule = () => {
    if (!payload.trim() || !target.trim()) return;
    const next: CustomRule = {
      id: `rule-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      enabled: true,
      type,
      payload: payload.trim(),
      target: target.trim(),
      noResolve: NO_RESOLVE_TYPES.has(type) ? noResolve : false,
      comment: comment.trim(),
    };
    onChange([...rules, next]);
    setPayload('');
    setComment('');
  };

  const applyPTPreset = () => {
    const existingKeys = new Set(rules.map((r) => ruleDedupKey(r.type, r.payload)));
    const preset: CustomRule[] = [
      { id: `pt-${Date.now()}-1`, enabled: true, type: 'SRC-PORT', payload: '6881', target: 'DIRECT', comment: 'PT/BT 端口直连' },
      { id: `pt-${Date.now()}-2`, enabled: true, type: 'DST-PORT', payload: '6881', target: 'DIRECT', comment: 'PT/BT 端口直连' },
      { id: `pt-${Date.now()}-3`, enabled: true, type: 'SRC-PORT', payload: '51413', target: 'DIRECT', comment: 'Transmission 直连' },
    ].filter((r) => !existingKeys.has(ruleDedupKey(r.type, r.payload)));
    if (preset.length === 0) {
      push('info', 'PT 直连规则已全部存在，无需重复添加');
      return;
    }
    onChange([...rules, ...preset]);
    push('ok', `已加入 ${preset.length} 条 PT 直连规则（请点击保存生效）`);
  };

  const handleBatchImport = () => {
    const { added, skipped } = parseBatchRules(batchText, rules);
    if (added.length === 0) {
      push('warn', '未解析到新的有效规则（格式：TYPE,PAYLOAD,TARGET[,no-resolve]）');
      return;
    }
    onChange([...rules, ...added]);
    setBatchText('');
    setBatchOpen(false);
    push('ok', `已导入 ${added.length} 条规则${skipped > 0 ? `（跳过 ${skipped} 条重复或无效行）` : ''}`);
  };

  const moveRule = (idx: number, delta: number) => {
    const nextIdx = idx + delta;
    if (nextIdx < 0 || nextIdx >= rules.length) return;
    const next = [...rules];
    [next[idx], next[nextIdx]] = [next[nextIdx], next[idx]];
    onChange(next);
  };

  return (
    <Card>
      <CardHeader
        title="可视化置顶规则"
        description="按顺序插入最终 config.yaml 的 rules 顶部，订阅更新时自动保留"
        actions={
          !readOnly ? (
            <>
              <Button size="sm" variant="secondary" onClick={() => setBatchOpen((v) => !v)}>
                <FileText className="w-3.5 h-3.5" />
                批量导入
              </Button>
              <Button size="sm" variant="secondary" onClick={applyPTPreset}>
                <Sparkles className="w-3.5 h-3.5" />
                PT 直连模板
              </Button>
              <Button size="sm" variant="primary" disabled={saving} onClick={onSave}>
                <Save className="w-3.5 h-3.5" />
                {saving ? '校验并生效中...' : '保存并热重载'}
              </Button>
            </>
          ) : null
        }
      />

      {isDirty && !readOnly ? (
        <div className="mb-4 px-3.5 py-2.5 rounded-sm bg-st-warn-bg border border-st-warn-bd flex flex-wrap items-center justify-between gap-2 text-xs text-st-warn-tx">
          <span>自定义规则有未保存的改动（不影响其他标签页）</span>
          <div className="flex items-center gap-1.5">
            <Button size="sm" variant="ghost" disabled={saving} onClick={onDiscard}>
              <RotateCcw className="w-3.5 h-3.5" />
              放弃修改
            </Button>
            <Button size="sm" variant="primary" disabled={saving} onClick={onSave}>
              <Save className="w-3.5 h-3.5" />
              保存生效
            </Button>
          </div>
        </div>
      ) : null}

      {batchOpen && !readOnly ? (
        <div className="mb-4 p-3 rounded-card bg-well border border-line space-y-2">
          <div className="text-xs font-medium text-ink">批量粘贴导入（每行一条：TYPE,PAYLOAD,TARGET[,no-resolve]，自动去重）</div>
          <Textarea
            rows={5}
            className="mono text-xs"
            value={batchText}
            onChange={(e) => setBatchText(e.target.value)}
            placeholder={'DOMAIN-SUFFIX,openai.com,Proxy\nIP-CIDR,192.168.0.0/16,DIRECT,no-resolve\nPROCESS-NAME,qbittorrent,DIRECT'}
          />
          <div className="flex justify-end gap-2">
            <Button size="sm" variant="ghost" onClick={() => setBatchOpen(false)}>取消</Button>
            <Button size="sm" variant="primary" onClick={handleBatchImport}>解析并加入草稿</Button>
          </div>
        </div>
      ) : null}

      {!readOnly ? (
        <div className="space-y-2 mb-4 p-3 rounded-card bg-well">
          <div className="grid grid-cols-1 sm:grid-cols-12 gap-2">
            <div className="sm:col-span-3">
              <Select value={type} onChange={(e) => setType(e.target.value)}>
                {RULE_TYPES.map((t) => <option key={t} value={t}>{t}</option>)}
              </Select>
            </div>
            <div className="sm:col-span-4">
              <Input
                value={payload}
                onChange={(e) => setPayload(e.target.value)}
                onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addRule(); } }}
                placeholder="例如：example.com / 192.168.1.50/32 / 6881"
              />
            </div>
            <div className="sm:col-span-2">
              {customTarget ? (
                <div className="flex gap-1">
                  <Input
                    value={target}
                    onChange={(e) => setTarget(e.target.value)}
                    onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addRule(); } }}
                    placeholder="自定义策略名"
                  />
                  <Button size="sm" variant="ghost" onClick={() => { setCustomTarget(false); setTarget('DIRECT'); }}>选组</Button>
                </div>
              ) : (
                <Select
                  value={targetOptions.includes(target) ? target : '__custom__'}
                  onChange={(e) => {
                    if (e.target.value === '__custom__') { setCustomTarget(true); setTarget(''); }
                    else setTarget(e.target.value);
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
            <div className="sm:col-span-1">
              <Button variant="primary" className="w-full" onClick={addRule} aria-label="添加规则">
                <Plus className="w-4 h-4" />
                <span className="sm:hidden">添加规则</span>
              </Button>
            </div>
          </div>
          {NO_RESOLVE_TYPES.has(type) ? (
            <Checkbox
              checked={noResolve}
              onCheckedChange={setNoResolve}
              label={<span className="text-ink-2">附加 <span className="mono text-ink">no-resolve</span>（推荐：IP/ASN/GEOIP 规则避免提前触发本地 DNS 解析）</span>}
            />
          ) : null}
        </div>
      ) : null}

      {rules.length === 0 ? (
        <div className="text-sm text-quiet py-6 text-center border border-dashed border-line-strong rounded-md">暂无自定义置顶规则</div>
      ) : (
        <>
          <CustomRulesMobileList
            rules={rules}
            targetOptions={targetOptions}
            readOnly={readOnly}
            onToggle={(id) => onChange(rules.map((x) => (x.id === id ? { ...x, enabled: !x.enabled } : x)))}
            onMove={moveRule}
            onUpdate={(next) => onChange(rules.map((x) => (x.id === next.id ? next : x)))}
            onRemove={(id) => onChange(rules.filter((x) => x.id !== id))}
          />
          <Table wrapperClassName="hidden md:block">
            <TableHeader>
              <TableRow>
                <TableHead>状态</TableHead><TableHead>规则表达式</TableHead><TableHead>备注</TableHead>
                {!readOnly ? <TableHead className="text-right">操作</TableHead> : null}
              </TableRow>
            </TableHeader>
            <TableBody>
              {rules.map((r, idx) => (
                <CustomRuleRow
                  key={r.id}
                  rule={r}
                  index={idx}
                  total={rules.length}
                  targetOptions={targetOptions}
                  readOnly={readOnly}
                  onToggle={() => onChange(rules.map((x) => (x.id === r.id ? { ...x, enabled: !x.enabled } : x)))}
                  onMove={(delta) => moveRule(idx, delta)}
                  onUpdate={(next) => onChange(rules.map((x) => (x.id === r.id ? next : x)))}
                  onRemove={() => onChange(rules.filter((x) => x.id !== r.id))}
                />
              ))}
            </TableBody>
          </Table>
        </>
      )}
    </Card>
  );
}
