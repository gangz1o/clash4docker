import { Eye, Plus, Save } from 'lucide-react';
import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { Switch } from '@/components/ui/Switch';
import { inferRuleSetFromUrl } from '@/features/rules/customRuleHelpers';
import type { RuleSetBinding, RuleSetCatalogEntry } from '@/types/rulesets';

const VALID_NAME_RE = /^[A-Za-z0-9_-]+$/;

interface RuleSetFormState {
  name: string;
  url: string;
  behavior: string;
  format: string;
  target: string;
  interval: string;
  noResolve: boolean;
  comment: string;
}

function buildInitialState(
  entry: RuleSetCatalogEntry | null,
  editing: RuleSetBinding | null | undefined,
  targetOptions: string[],
): RuleSetFormState {
  const defaultTarget = targetOptions.find((t) => t !== 'DIRECT' && t !== 'REJECT') || 'DIRECT';
  if (editing) {
    return {
      name: editing.name,
      url: editing.url,
      behavior: editing.behavior || 'domain',
      format: editing.format || 'mrs',
      target: editing.target || 'DIRECT',
      interval: String(editing.interval || 86400),
      noResolve: Boolean(editing.noResolve),
      comment: editing.comment ?? '',
    };
  }
  if (entry) {
    const suggested =
      entry.suggestedTarget === 'DIRECT' || entry.suggestedTarget === 'REJECT'
        ? entry.suggestedTarget
        : defaultTarget;
    return {
      name: entry.name,
      url: entry.url,
      behavior: entry.behavior || 'domain',
      format: entry.format || 'mrs',
      target: suggested,
      interval: '86400',
      noResolve: entry.behavior === 'ipcidr',
      comment: entry.title,
    };
  }
  return {
    name: 'custom_ruleset',
    url: '',
    behavior: 'classical',
    format: 'yaml',
    target: defaultTarget,
    interval: '86400',
    noResolve: false,
    comment: '自定义外部规则集',
  };
}

interface RuleSetImportDrawerProps {
  open: boolean;
  entry: RuleSetCatalogEntry | null;
  editing?: RuleSetBinding | null;
  targetOptions: string[];
  readOnly: boolean;
  saving: boolean;
  onClose: () => void;
  onImport: (binding: RuleSetBinding) => Promise<boolean>;
}

export function RuleSetImportDrawer({
  open, entry, editing, targetOptions, readOnly, saving, onClose, onImport,
}: RuleSetImportDrawerProps) {
  const [form, setForm] = useState<RuleSetFormState>(() => buildInitialState(entry, editing, targetOptions));
  const [baseline, setBaseline] = useState('');
  const [nameTouched, setNameTouched] = useState(false);
  const [preview, setPreview] = useState('');
  const [previewLines, setPreviewLines] = useState(0);
  const [loadingPreview, setLoadingPreview] = useState(false);
  const [previewError, setPreviewError] = useState('');

  const patch = (next: Partial<RuleSetFormState>) => setForm((prev) => ({ ...prev, ...next }));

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

  useEffect(() => {
    if (!open) return;
    setPreview('');
    setPreviewLines(0);
    setPreviewError('');
    const init = buildInitialState(entry, editing, targetOptions);
    setForm(init);
    setBaseline(JSON.stringify(init));
    setNameTouched(Boolean(editing || entry));
    const urlToPreview = editing?.url ?? entry?.previewUrl ?? entry?.url;
    if (urlToPreview) void fetchPreview(urlToPreview);
  }, [open, entry, editing, targetOptions]);

  const isDirty = useMemo(() => open && Boolean(baseline) && JSON.stringify(form) !== baseline, [open, baseline, form]);
  const nameInvalid = Boolean(form.name.trim() && !VALID_NAME_RE.test(form.name.trim()));

  const handleUrlChange = (nextUrl: string) => {
    const nextPatch: Partial<RuleSetFormState> = { url: nextUrl };
    if (!editing && !entry) {
      const inferred = inferRuleSetFromUrl(nextUrl);
      if (inferred.format) nextPatch.format = inferred.format;
      if (inferred.name && !nameTouched) nextPatch.name = inferred.name;
    }
    patch(nextPatch);
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (nameInvalid) return;
    const ok = await onImport({
      id: editing?.id ?? `rs-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      name: form.name.trim(),
      source: editing?.source ?? entry?.source ?? 'custom',
      behavior: form.behavior,
      format: form.format,
      url: form.url.trim(),
      target: form.target.trim(),
      noResolve: (form.behavior === 'ipcidr' || form.behavior === 'classical') ? form.noResolve : false,
      interval: Number(form.interval) || 86400,
      enabled: editing ? editing.enabled : true,
      comment: form.comment.trim(),
    });
    if (ok) onClose();
  };

  return (
    <InspectorDrawer
      open={open}
      dirty={isDirty}
      title={editing ? `编辑规则集：${editing.comment || editing.name}` : entry ? `引入规则集：${entry.title}` : '自定义外部规则集'}
      subtitle="自动注入 rule-providers 并在 rules 顶部加入 RULE-SET 绑定，订阅更新不丢失"
      onClose={onClose}
      footer={
        <>
          <Button size="sm" variant="ghost" onClick={onClose}>取消</Button>
          {!readOnly ? (
            <Button size="sm" variant="primary" type="submit" form="ruleset-import-form" disabled={saving || nameInvalid}>
              {editing ? <Save className="w-3.5 h-3.5" /> : <Plus className="w-3.5 h-3.5" />}
              {saving ? '校验热重载中...' : editing ? '保存并热重载' : '引入并热重载'}
            </Button>
          ) : null}
        </>
      }
    >
      <form id="ruleset-import-form" onSubmit={handleSubmit} className="space-y-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="出站策略（匹配后走哪个组）">
            <Select value={form.target} onChange={(e) => patch({ target: e.target.value })} disabled={readOnly}>
              {!targetOptions.includes(form.target) && form.target ? <option value={form.target}>{form.target}</option> : null}
              {targetOptions.map((opt) => <option key={opt} value={opt}>{opt}</option>)}
            </Select>
          </Field>
          <Field label="Provider 别名（英文/数字/_/-）">
            <Input
              value={form.name}
              onChange={(e) => { setNameTouched(true); patch({ name: e.target.value }); }}
              required
              disabled={readOnly}
            />
            {nameInvalid ? <span className="text-xs text-st-err-tx">仅支持字母、数字、下划线或连字符</span> : null}
          </Field>
        </div>

        <Field label="规则集远程 URL（输入后自动推断格式与默认名称）">
          <div className="flex gap-2">
            <Input
              type="url"
              className="mono text-xs"
              value={form.url}
              onChange={(e) => handleUrlChange(e.target.value)}
              placeholder="https://raw.githubusercontent.com/..."
              required
              disabled={readOnly}
            />
            <Button size="sm" variant="secondary" className="shrink-0" disabled={loadingPreview || !form.url.trim()} onClick={() => void fetchPreview(form.url)}>
              <Eye className="w-3.5 h-3.5" />
              预览
            </Button>
          </div>
        </Field>

        <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
          <Field label="Behavior">
            <Select value={form.behavior} onChange={(e) => patch({ behavior: e.target.value })} disabled={readOnly}>
              <option value="domain">domain</option>
              <option value="ipcidr">ipcidr</option>
              <option value="classical">classical</option>
            </Select>
          </Field>
          <Field label="格式">
            <Select value={form.format} onChange={(e) => patch({ format: e.target.value })} disabled={readOnly}>
              <option value="mrs">mrs</option>
              <option value="yaml">yaml</option>
              <option value="text">text</option>
            </Select>
          </Field>
          <Field label="更新间隔 (秒)" className="col-span-2 sm:col-span-1">
            <Input type="number" value={form.interval} onChange={(e) => patch({ interval: e.target.value })} disabled={readOnly} />
          </Field>
        </div>

        <Field label="显示备注（可选）">
          <Input value={form.comment} onChange={(e) => patch({ comment: e.target.value })} disabled={readOnly} />
        </Field>

        {form.behavior === 'ipcidr' || form.behavior === 'classical' ? (
          <Switch checked={form.noResolve} onChange={(noResolve) => patch({ noResolve })} disabled={readOnly} label="附加 no-resolve" description="IP 或包含 IP 条目的 classical 规则集推荐开启，避免提前触发本地 DNS 解析" />
        ) : null}

        <div className="space-y-1.5 pt-2 border-t border-line">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-ink">规则内容在线预览</span>
            {previewLines > 0 ? <Badge variant="tag" size="xs" tone="info">共 {previewLines} 行</Badge> : null}
          </div>
          {loadingPreview ? (
            <div className="p-4 rounded-md bg-well text-xs text-quiet">正在拉取规则内容预览...</div>
          ) : previewError ? (
            <div className="p-3 rounded-md bg-st-err-bg text-st-err-tx border border-st-err-bd text-xs">{previewError}</div>
          ) : preview ? (
            <pre className="m-0 p-3 rounded-md bg-well text-xs mono overflow-x-auto max-h-56 text-ink">{preview}</pre>
          ) : (
            <div className="p-3 rounded-md bg-well text-xs text-quiet">点击上方「预览」可查看该规则集包含的域名或 IP 条目</div>
          )}
        </div>
      </form>
    </InspectorDrawer>
  );
}
