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
          title="YAML 覆写"
          actions={
            !readOnly ? (
              <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap overflow-x-auto no-scrollbar max-w-full">
                {isDirty ? (
                  <Button size="sm" variant="ghost" className="px-2.5 sm:px-3.5 shrink-0" disabled={saving} onClick={onDiscard}>
                    <RotateCcw className="w-3.5 h-3.5" />
                    放弃
                  </Button>
                ) : null}
                <Button size="sm" className="px-2.5 sm:px-3.5 shrink-0" disabled={checking} onClick={() => void handlePreview(false)}>
                  <Eye className="w-3.5 h-3.5" />
                  预览
                </Button>
                <Button size="sm" className="px-2.5 sm:px-3.5 shrink-0" disabled={checking} onClick={() => void handlePreview(true)}>
                  <CheckCircle2 className="w-3.5 h-3.5" />
                  校验 (-t)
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
          <div className="mb-3 px-3.5 py-2 rounded-card bg-st-warn-bg flex items-center justify-between gap-2 text-xs text-st-warn-tx">
            <span>有未保存改动</span>
            <Button size="xs" variant="ghost" onClick={onDiscard} className="text-st-warn-tx hover:text-st-warn-tx">
              还原
            </Button>
          </div>
        ) : null}

        {!readOnly ? (
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar mb-2.5">
            <span className="text-xs text-quiet shrink-0 whitespace-nowrap">片段：</span>
            {YAML_SNIPPETS.map((s) => (
              <PillChip key={s.id} tone="brand" className="shrink-0" onClick={() => insertSnippet(s.content)}>
                {s.label}
              </PillChip>
            ))}
          </div>
        ) : null}

        <div className="flex rounded-card bg-well overflow-hidden ring-1 ring-transparent focus-within:ring-brand focus-within:bg-canvas transition-colors">
          <div
            ref={gutterRef}
            aria-hidden="true"
            className="select-none py-2.5 px-2.5 text-right mono text-xs leading-relaxed text-quiet bg-well-hover/40 overflow-hidden tabular shrink-0"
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
            placeholder={'# 深度合并到 config.yaml（Tab = 2 空格）\nsniffer:\n  enable: true'}
            className="flex-1 bg-transparent shadow-none border-0 rounded-none hover:bg-transparent focus:bg-transparent focus:border-transparent focus:ring-0 mono text-xs resize-y"
            style={{ maxHeight: '22rem' }}
          />
        </div>

        {warnings.length > 0 ? (
          <div className="mt-3 p-3.5 rounded-card bg-st-warn-bg text-st-warn-tx text-xs space-y-1">
            <div className="font-medium flex items-center gap-1.5">
              <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
              YAML 语法提示
            </div>
            {warnings.map((w, i) => (
              <div key={i} className="pl-5">{w}</div>
            ))}
          </div>
        ) : null}
      </Card>

      {previewYaml ? (
        <Card>
          <CardHeader title="编译预览" />
          <pre className="m-0 p-3.5 rounded-card bg-well text-xs mono overflow-x-auto max-h-96 text-ink">
            {previewYaml}
          </pre>
        </Card>
      ) : null}
    </div>
  );
}
