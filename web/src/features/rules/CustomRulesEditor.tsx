import { FileText, RotateCcw, Save, Sparkles } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Textarea } from '@/components/ui/Field';
import { Table, TableBody, TableHead, TableHeader, TableRow } from '@/components/ui/Table';
import { useToast } from '@/context/ToastContext';
import { CustomRuleAddForm } from '@/features/rules/CustomRuleAddForm';
import {
  createRuleEditDraft,
  CustomRuleRow,
  type CustomRuleEditDraft,
} from '@/features/rules/CustomRuleRow';
import { CustomRulesMobileList } from '@/features/rules/CustomRulesMobileList';
import { parseBatchRules, ruleDedupKey } from '@/features/rules/customRuleHelpers';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import type { CustomRule, DiagnosticsReport } from '@/types/glash';

interface CustomRulesEditorProps {
  rules: CustomRule[];
  targetOptions: string[];
  diagnostics?: DiagnosticsReport;
  isDirty: boolean;
  readOnly: boolean;
  saving: boolean;
  onChange: (rules: CustomRule[]) => void;
  onDiscard: () => void;
  onSave: () => void;
}

export function CustomRulesEditor({
  rules, targetOptions, diagnostics, isDirty, readOnly, saving, onChange, onDiscard, onSave,
}: CustomRulesEditorProps) {
  const { push } = useToast();
  const isDesktop = useMediaQuery('(min-width: 768px)', true);
  const [batchOpen, setBatchOpen] = useState(false);
  const [batchText, setBatchText] = useState('');
  const [editDraft, setEditDraft] = useState<CustomRuleEditDraft | null>(null);

  const handleStartEdit = (rule: CustomRule) => {
    setEditDraft(createRuleEditDraft(rule, targetOptions));
  };
  const handleCancelEdit = () => setEditDraft(null);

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
        title="自定义置顶规则"
        actions={
          !readOnly ? (
            <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap overflow-x-auto no-scrollbar max-w-full">
              <Button size="sm" variant="secondary" className="px-2.5 sm:px-3.5 shrink-0" onClick={() => setBatchOpen((v) => !v)}>
                <FileText className="w-3.5 h-3.5" />
                批量导入
              </Button>
              <Button size="sm" variant="secondary" className="px-2.5 sm:px-3.5 shrink-0" onClick={applyPTPreset}>
                <Sparkles className="w-3.5 h-3.5" />
                PT 直连模板
              </Button>
              <Button size="sm" variant="primary" className="px-2.5 sm:px-3.5 shrink-0" disabled={saving} onClick={onSave}>
                <Save className="w-3.5 h-3.5" />
                {saving ? '保存中...' : '保存'}
              </Button>
            </div>
          ) : null
        }
      />

      {isDirty && !readOnly ? (
        <div className="mb-4 px-3.5 py-2.5 rounded-card bg-st-warn-bg flex items-center justify-between gap-2 text-xs text-st-warn-tx">
          <span className="whitespace-nowrap">有未保存改动</span>
          <div className="flex items-center gap-1.5 flex-nowrap shrink-0">
            <Button size="sm" variant="ghost" className="shrink-0" disabled={saving} onClick={onDiscard}>
              <RotateCcw className="w-3.5 h-3.5" />
              放弃
            </Button>
            <Button size="sm" variant="primary" className="shrink-0" disabled={saving} onClick={onSave}>
              <Save className="w-3.5 h-3.5" />
              保存
            </Button>
          </div>
        </div>
      ) : null}

      {batchOpen && !readOnly ? (
        <div className="mb-4 p-3.5 rounded-card bg-well space-y-2.5">
          <div className="text-xs font-medium text-ink">批量粘贴（每行：TYPE,PAYLOAD,TARGET[,no-resolve]）</div>
          <Textarea
            rows={5}
            className="mono text-xs"
            value={batchText}
            onChange={(e) => setBatchText(e.target.value)}
            placeholder={'DOMAIN-SUFFIX,openai.com,Proxy\nIP-CIDR,192.168.0.0/16,DIRECT,no-resolve\nIP-ASN,13335,DIRECT,no-resolve'}
          />
          <div className="flex justify-end gap-2">
            <Button size="sm" variant="ghost" onClick={() => setBatchOpen(false)}>取消</Button>
            <Button size="sm" variant="primary" onClick={handleBatchImport}>导入草稿</Button>
          </div>
        </div>
      ) : null}

      {!readOnly ? (
        <CustomRuleAddForm
          targetOptions={targetOptions}
          diagnostics={diagnostics}
          onAdd={(rule) => onChange([...rules, rule])}
        />
      ) : null}

      {rules.length === 0 ? (
        <div className="text-sm text-quiet py-8 text-center rounded-card bg-well">暂无自定义规则</div>
      ) : !isDesktop ? (
        <CustomRulesMobileList
          rules={rules}
          targetOptions={targetOptions}
          readOnly={readOnly}
          editDraft={editDraft}
          onStartEdit={handleStartEdit}
          onChangeDraft={setEditDraft}
          onCancelEdit={handleCancelEdit}
          onToggle={(id) => onChange(rules.map((x) => (x.id === id ? { ...x, enabled: !x.enabled } : x)))}
          onMove={moveRule}
          onUpdate={(next) => onChange(rules.map((x) => (x.id === next.id ? next : x)))}
          onRemove={(id) => {
            if (editDraft?.id === id) setEditDraft(null);
            onChange(rules.filter((x) => x.id !== id));
          }}
        />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>状态</TableHead><TableHead>规则表达式</TableHead><TableHead>备注</TableHead>
              {!readOnly ? <TableHead className="text-right">操作</TableHead> : null}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rules.map((r, idx) => (
              <CustomRuleRow
                key={r.id} rule={r} index={idx} total={rules.length}
                targetOptions={targetOptions} readOnly={readOnly}
                editDraft={editDraft}
                onStartEdit={handleStartEdit}
                onChangeDraft={setEditDraft}
                onCancelEdit={handleCancelEdit}
                onToggle={() => onChange(rules.map((x) => (x.id === r.id ? { ...x, enabled: !x.enabled } : x)))}
                onMove={(delta) => moveRule(idx, delta)}
                onUpdate={(next) => onChange(rules.map((x) => (x.id === r.id ? next : x)))}
                onRemove={() => {
                  if (editDraft?.id === r.id) setEditDraft(null);
                  onChange(rules.filter((x) => x.id !== r.id));
                }}
              />
            ))}
          </TableBody>
        </Table>
      )}
    </Card>
  );
}
