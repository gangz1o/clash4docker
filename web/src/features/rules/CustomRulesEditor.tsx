import { Plus, Save, Sparkles, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Input, Select } from '@/components/ui/Field';
import type { CustomRule } from '@/types/glash';

const RULE_TYPES = [
  'DOMAIN-SUFFIX',
  'DOMAIN',
  'DOMAIN-KEYWORD',
  'IP-CIDR',
  'SRC-IP-CIDR',
  'DST-PORT',
  'SRC-PORT',
  'GEOIP',
  'GEOSITE',
];

interface CustomRulesEditorProps {
  rules: CustomRule[];
  readOnly: boolean;
  saving: boolean;
  onChange: (rules: CustomRule[]) => void;
  onSave: () => void;
}

export function CustomRulesEditor({
  rules,
  readOnly,
  saving,
  onChange,
  onSave,
}: CustomRulesEditorProps) {
  const [type, setType] = useState('DOMAIN-SUFFIX');
  const [payload, setPayload] = useState('');
  const [target, setTarget] = useState('DIRECT');
  const [comment, setComment] = useState('');

  const addRule = () => {
    if (!payload.trim() || !target.trim()) return;
    const next: CustomRule = {
      id: `rule-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      enabled: true,
      type,
      payload: payload.trim(),
      target: target.trim(),
      comment: comment.trim(),
    };
    onChange([...rules, next]);
    setPayload('');
    setComment('');
  };

  const applyPTPreset = () => {
    const preset: CustomRule[] = [
      { id: `pt-${Date.now()}-1`, enabled: true, type: 'SRC-PORT', payload: '6881', target: 'DIRECT', comment: 'PT/BT 端口直连' },
      { id: `pt-${Date.now()}-2`, enabled: true, type: 'DST-PORT', payload: '6881', target: 'DIRECT', comment: 'PT/BT 端口直连' },
      { id: `pt-${Date.now()}-3`, enabled: true, type: 'SRC-PORT', payload: '51413', target: 'DIRECT', comment: 'Transmission 直连' },
    ];
    onChange([...rules, ...preset]);
  };

  const toggleRule = (id: string) => {
    onChange(rules.map((r) => (r.id === id ? { ...r, enabled: !r.enabled } : r)));
  };

  const removeRule = (id: string) => {
    onChange(rules.filter((r) => r.id !== id));
  };

  return (
    <Card>
      <CardHeader
        title="可视化置顶规则"
        description="按顺序插入最终 config.yaml 的 rules 顶部，订阅更新时自动保留，彻底替代 awk Hook 脚本"
        actions={
          !readOnly ? (
            <>
              <Button size="sm" variant="secondary" onClick={applyPTPreset}>
                <Sparkles className="w-3.5 h-3.5" />
                一键加入 PT 直连模板
              </Button>
              <Button size="sm" variant="primary" disabled={saving} onClick={onSave}>
                <Save className="w-3.5 h-3.5" />
                {saving ? '校验并生效中...' : '保存并热重载'}
              </Button>
            </>
          ) : null
        }
      />

      {!readOnly ? (
        <div className="grid grid-cols-1 sm:grid-cols-12 gap-2 mb-4 p-3 rounded-card bg-well">
          <div className="sm:col-span-3">
            <Select value={type} onChange={(e) => setType(e.target.value)}>
              {RULE_TYPES.map((t) => (
                <option key={t} value={t}>
                  {t}
                </option>
              ))}
            </Select>
          </div>
          <div className="sm:col-span-4">
            <Input
              value={payload}
              onChange={(e) => setPayload(e.target.value)}
              placeholder="例如：example.com / 192.168.1.50/32 / 6881"
            />
          </div>
          <div className="sm:col-span-2">
            <Input
              value={target}
              onChange={(e) => setTarget(e.target.value)}
              placeholder="DIRECT / REJECT / 代理组名"
            />
          </div>
          <div className="sm:col-span-2">
            <Input
              value={comment}
              onChange={(e) => setComment(e.target.value)}
              placeholder="备注（可选）"
            />
          </div>
          <div className="sm:col-span-1">
            <Button variant="primary" className="w-full" onClick={addRule}>
              <Plus className="w-4 h-4" />
            </Button>
          </div>
        </div>
      ) : null}

      {rules.length === 0 ? (
        <div className="text-sm text-quiet py-6 text-center border border-dashed border-line-strong rounded-md">
          暂无自定义置顶规则
        </div>
      ) : (
        <div className="overflow-x-auto">
          <table className="data-table">
            <thead>
              <tr>
                <th>状态</th>
                <th>规则表达式</th>
                <th>备注</th>
                {!readOnly ? <th className="text-right">操作</th> : null}
              </tr>
            </thead>
            <tbody>
              {rules.map((r) => (
                <tr key={r.id}>
                  <td>
                    <Badge
                      tone={r.enabled ? 'ok' : 'mute'}
                      disabled={readOnly}
                      onClick={() => toggleRule(r.id)}
                    >
                      {r.enabled ? '已启用' : '已停用'}
                    </Badge>
                  </td>
                  <td className="mono text-sm">
                    {r.type},{r.payload},{r.target}
                  </td>
                  <td className="text-sm text-ink-2">{r.comment || '-'}</td>
                  {!readOnly ? (
                    <td className="text-right">
                      <Button size="sm" variant="ghost" onClick={() => removeRule(r.id)}>
                        <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
                      </Button>
                    </td>
                  ) : null}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}
