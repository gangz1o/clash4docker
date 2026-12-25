import { Eye, Plus } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { Switch } from '@/components/ui/Switch';
import type { RuleSetBinding, RuleSetCatalogEntry } from '@/types/rulesets';

interface RuleSetImportDrawerProps {
  open: boolean;
  entry: RuleSetCatalogEntry | null;
  targetOptions: string[];
  readOnly: boolean;
  saving: boolean;
  onClose: () => void;
  onImport: (binding: RuleSetBinding) => Promise<void>;
}

export function RuleSetImportDrawer({
  open,
  entry,
  targetOptions,
  readOnly,
  saving,
  onClose,
  onImport,
}: RuleSetImportDrawerProps) {
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [behavior, setBehavior] = useState('domain');
  const [format, setFormat] = useState('mrs');
  const [target, setTarget] = useState('DIRECT');
  const [interval, setInterval] = useState('86400');
  const [noResolve, setNoResolve] = useState(false);
  const [comment, setComment] = useState('');
  const [preview, setPreview] = useState('');
  const [previewLines, setPreviewLines] = useState(0);
  const [loadingPreview, setLoadingPreview] = useState(false);
  const [previewError, setPreviewError] = useState('');

  useEffect(() => {
    if (!open) return;
    setPreview('');
    setPreviewLines(0);
    setPreviewError('');
    if (entry) {
      setName(entry.name);
      setUrl(entry.url);
      setBehavior(entry.behavior || 'domain');
      setFormat(entry.format || 'mrs');
      const suggested =
        entry.suggestedTarget === 'DIRECT' || entry.suggestedTarget === 'REJECT'
          ? entry.suggestedTarget
          : targetOptions.find((t) => t !== 'DIRECT' && t !== 'REJECT') || 'DIRECT';
      setTarget(suggested);
      setNoResolve(entry.behavior === 'ipcidr');
      setComment(entry.title);
      setInterval('86400');
      void fetchPreview(entry.previewUrl || entry.url);
    } else {
      setName('custom_ruleset');
      setUrl('');
      setBehavior('classical');
      setFormat('yaml');
      setTarget(targetOptions.find((t) => t !== 'DIRECT' && t !== 'REJECT') || 'DIRECT');
      setNoResolve(false);
      setComment('自定义外部规则集');
      setInterval('86400');
    }
  }, [open, entry, targetOptions]);

  const fetchPreview = async (targetUrl: string) => {
    if (!targetUrl.trim()) return;
    setLoadingPreview(true);
    setPreviewError('');
    try {
      const res = await glashApi.previewRuleSet(targetUrl.trim());
      setPreview(res.content);
      setPreviewLines(res.totalLines);
    } catch (err) {
      setPreviewError(err instanceof Error ? err.message : '预览加载失败');
    } finally {
      setLoadingPreview(false);
    }
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    await onImport({
      id: `rs-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      name: name.trim(),
      source: entry?.source ?? 'custom',
      behavior,
      format,
      url: url.trim(),
      target: target.trim(),
      noResolve: behavior === 'ipcidr' ? noResolve : false,
      interval: Number(interval) || 86400,
      enabled: true,
      comment: comment.trim(),
    });
    onClose();
  };

  return (
    <InspectorDrawer
      open={open}
      title={entry ? `引入规则集：${entry.title}` : '自定义外部规则集'}
      subtitle="将自动注入 rule-providers 并在 rules 顶部加入 RULE-SET 绑定，订阅更新不丢失"
      onClose={onClose}
      footer={
        <>
          <Button size="sm" variant="ghost" onClick={onClose}>
            取消
          </Button>
          {!readOnly ? (
            <Button size="sm" variant="primary" type="submit" form="ruleset-import-form" disabled={saving}>
              <Plus className="w-3.5 h-3.5" />
              {saving ? '校验热重载中...' : '引入并热重载'}
            </Button>
          ) : null}
        </>
      }
    >
      <form id="ruleset-import-form" onSubmit={handleSubmit} className="space-y-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="出站策略（匹配后走哪个组）">
            <Select value={target} onChange={(e) => setTarget(e.target.value)} disabled={readOnly}>
              {targetOptions.map((opt) => (
                <option key={opt} value={opt}>
                  {opt}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Provider 别名（英文/数字/下划线）">
            <Input value={name} onChange={(e) => setName(e.target.value)} required disabled={readOnly} />
          </Field>
        </div>

        <Field label="规则集远程 URL">
          <div className="flex gap-2">
            <Input
              type="url"
              className="mono text-xs"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://raw.githubusercontent.com/..."
              required
              disabled={readOnly}
            />
            <Button
              size="sm"
              variant="secondary"
              disabled={loadingPreview || !url.trim()}
              onClick={() => void fetchPreview(url)}
            >
              <Eye className="w-3.5 h-3.5" />
              预览
            </Button>
          </div>
        </Field>

        <div className="grid grid-cols-3 gap-3">
          <Field label="Behavior">
            <Select value={behavior} onChange={(e) => setBehavior(e.target.value)} disabled={readOnly}>
              <option value="domain">domain</option>
              <option value="ipcidr">ipcidr</option>
              <option value="classical">classical</option>
            </Select>
          </Field>
          <Field label="格式">
            <Select value={format} onChange={(e) => setFormat(e.target.value)} disabled={readOnly}>
              <option value="mrs">mrs</option>
              <option value="yaml">yaml</option>
              <option value="text">text</option>
            </Select>
          </Field>
          <Field label="更新间隔 (秒)">
            <Input type="number" value={interval} onChange={(e) => setInterval(e.target.value)} disabled={readOnly} />
          </Field>
        </div>

        {behavior === 'ipcidr' ? (
          <Switch
            checked={noResolve}
            onChange={setNoResolve}
            disabled={readOnly}
            label="附加 no-resolve"
            description="IP 规则推荐开启，避免对域名提前触发本地 DNS 解析"
          />
        ) : null}

        <div className="space-y-1.5 pt-2 border-t border-line">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-ink">规则内容在线预览</span>
            {previewLines > 0 ? <Badge tone="info">共 {previewLines} 行</Badge> : null}
          </div>
          {loadingPreview ? (
            <div className="p-4 rounded-md bg-well text-xs text-quiet">正在拉取规则内容预览...</div>
          ) : previewError ? (
            <div className="p-3 rounded-md bg-st-err-bg text-st-err-tx border border-st-err-bd text-xs">
              {previewError}
            </div>
          ) : preview ? (
            <pre className="m-0 p-3 rounded-md bg-well text-xs mono overflow-x-auto max-h-60 text-ink">
              {preview}
            </pre>
          ) : (
            <div className="p-3 rounded-md bg-well text-xs text-quiet">
              点击上方「预览」可查看该规则集包含的域名或 IP 条目
            </div>
          )}
        </div>
      </form>
    </InspectorDrawer>
  );
}
