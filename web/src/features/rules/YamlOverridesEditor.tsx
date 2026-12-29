import { AlertTriangle, CheckCircle2, Eye, RotateCcw, Save } from 'lucide-react';
import { useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Textarea } from '@/components/ui/Field';
import { PillChip } from '@/components/ui/PillChip';
import { useToast } from '@/context/ToastContext';
import { validateYamlOverride, YAML_SNIPPETS } from '@/features/rules/customRuleHelpers';
import type { Overrides } from '@/types/glash';

interface YamlOverridesEditorProps {
  savedOverrides: Overrides;
  profileId: string;
  yaml: string;
  isDirty: boolean;
  readOnly: boolean;
  saving: boolean;
  onChangeYaml: (yaml: string) => void;
  onDiscard: () => void;
  onSave: () => void;
}

export function YamlOverridesEditor({
  savedOverrides,
  profileId,
  yaml,
  isDirty,
  readOnly,
  saving,
  onChangeYaml,
  onDiscard,
  onSave,
}: YamlOverridesEditorProps) {
  const { push } = useToast();
  const [previewYaml, setPreviewYaml] = useState('');
  const [checking, setChecking] = useState(false);
  const gutterRef = useRef<HTMLDivElement | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  const lineCount = useMemo(() => Math.max(12, yaml.split(/\r?\n/).length), [yaml]);
  const warnings = useMemo(() => validateYamlOverride(yaml), [yaml]);

  const handlePreview = async (validate: boolean) => {
    setChecking(true);
    try {
      const res = await glashApi.previewOverrides(
        { ...savedOverrides, yamlOverride: yaml },
        validate,
        profileId,
      );
      setPreviewYaml(res.yaml);
      push('ok', validate ? 'Mihomo -t 预校验通过' : '已生成编译预览');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '预览或校验失败');
    } finally {
      setChecking(false);
    }
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key !== 'Tab') return;
    e.preventDefault();
    const el = e.currentTarget;
    const start = el.selectionStart;
    const end = el.selectionEnd;

    if (e.shiftKey) {
      const lineStart = yaml.lastIndexOf('\n', start - 1) + 1;
      if (yaml.slice(lineStart, lineStart + 2) === '  ') {
        const next = yaml.slice(0, lineStart) + yaml.slice(lineStart + 2);
        onChangeYaml(next);
        window.requestAnimationFrame(() => {
          el.selectionStart = Math.max(lineStart, start - 2);
          el.selectionEnd = Math.max(lineStart, end - 2);
        });
      }
      return;
    }

    const next = `${yaml.slice(0, start)}  ${yaml.slice(end)}`;
    onChangeYaml(next);
    window.requestAnimationFrame(() => {
      el.selectionStart = start + 2;
      el.selectionEnd = start + 2;
    });
  };

  const insertSnippet = (content: string) => {
    const next = yaml.trim() ? `${yaml.replace(/\s+$/, '')}\n\n${content}\n` : `${content}\n`;
    onChangeYaml(next);
    textareaRef.current?.focus();
  };

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="高级 YAML Merge 覆写"
          description="深度合并到编译后的 Mihomo 配置中（支持 Tab 2 空格缩进、基础语法预检与快捷模板）"
          actions={
            !readOnly ? (
              <>
                {isDirty ? (
                  <Button size="sm" variant="ghost" disabled={saving} onClick={onDiscard}>
                    <RotateCcw className="w-3.5 h-3.5" />
                    放弃修改
                  </Button>
                ) : null}
                <Button size="sm" disabled={checking} onClick={() => void handlePreview(false)}>
                  <Eye className="w-3.5 h-3.5" />
                  编译预览
                </Button>
                <Button size="sm" disabled={checking} onClick={() => void handlePreview(true)}>
                  <CheckCircle2 className="w-3.5 h-3.5" />
                  预校验 (mihomo -t)
                </Button>
                <Button size="sm" variant="primary" disabled={saving} onClick={onSave}>
                  <Save className="w-3.5 h-3.5" />
                  {saving ? '保存中...' : '保存并热重载'}
                </Button>
              </>
            ) : null
          }
        />

        {isDirty && !readOnly ? (
          <div className="mb-3 px-3.5 py-2 rounded-sm bg-st-warn-bg border border-st-warn-bd flex items-center justify-between gap-2 text-xs text-st-warn-tx">
            <span>YAML 覆写存在未保存的改动</span>
            <Button size="xs" variant="ghost" onClick={onDiscard} className="text-st-warn-tx hover:text-st-warn-tx">
              还原至已保存版本
            </Button>
          </div>
        ) : null}

        {!readOnly ? (
          <div className="flex flex-wrap items-center gap-1.5 mb-2.5">
            <span className="text-xs text-quiet">快捷片段：</span>
            {YAML_SNIPPETS.map((s) => (
              <PillChip key={s.id} tone="brand" onClick={() => insertSnippet(s.content)}>
                {s.label}
              </PillChip>
            ))}
          </div>
        ) : null}

        <div className="flex rounded-md border border-line-strong bg-well overflow-hidden focus-within:border-brand focus-within:bg-card transition-colors">
          <div
            ref={gutterRef}
            aria-hidden="true"
            className="select-none py-2.5 px-2.5 text-right mono text-xs leading-relaxed text-quiet bg-well border-r border-line overflow-hidden tabular shrink-0"
            style={{ minWidth: '2.75rem', maxHeight: '22rem' }}
          >
            {Array.from({ length: lineCount }, (_, i) => (
              <div key={i + 1}>{i + 1}</div>
            ))}
          </div>
          <Textarea
            ref={textareaRef}
            rows={14}
            spellCheck={false}
            disabled={readOnly}
            value={yaml}
            onChange={(e) => onChangeYaml(e.target.value)}
            onKeyDown={handleKeyDown}
            onScroll={(e) => {
              if (gutterRef.current) gutterRef.current.scrollTop = e.currentTarget.scrollTop;
            }}
            placeholder={'# 可选：深度合并进最终配置（按 Tab 插入 2 空格）\nsniffer:\n  enable: true'}
            className="flex-1 bg-transparent border-0 rounded-none hover:border-transparent focus:border-transparent focus:ring-0 mono text-xs resize-y"
            style={{ maxHeight: '22rem' }}
          />
        </div>

        {warnings.length > 0 ? (
          <div className="mt-3 p-3 rounded-sm bg-st-warn-bg border border-st-warn-bd text-st-warn-tx text-xs space-y-1">
            <div className="font-medium flex items-center gap-1.5">
              <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
              YAML 语法预检提示（建议修正后再保存）：
            </div>
            {warnings.map((w, i) => (
              <div key={i} className="pl-5">{w}</div>
            ))}
          </div>
        ) : null}
      </Card>

      {previewYaml ? (
        <Card>
          <CardHeader title="编译后的最终 config.yaml 预览" />
          <pre className="m-0 p-3 rounded-md bg-well text-xs mono overflow-x-auto max-h-96 text-ink">
            {previewYaml}
          </pre>
        </Card>
      ) : null}
    </div>
  );
}
