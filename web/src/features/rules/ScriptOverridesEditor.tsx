import { AlertTriangle, CheckCircle2, Eye, Info, RotateCcw, Save } from 'lucide-react';
import { useMemo, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Textarea } from '@/components/ui/Field';
import { PillChip } from '@/components/ui/PillChip';
import { Switch } from '@/components/ui/Switch';
import { Tooltip } from '@/components/ui/Tooltip';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import { ScriptPreviewCards } from '@/features/rules/ScriptPreviewCards';
import {
  DEFAULT_SCRIPT_TEMPLATE,
  extractScriptLogsFromError,
  handleCodeTabIndent,
  SCRIPT_TEMPLATES,
  validateScriptOverride,
  type ScriptTemplate,
} from '@/features/rules/scriptTemplates';
import type { Overrides } from '@/types/glash';

interface ScriptOverridesEditorProps {
  savedOverrides: Overrides;
  profileId: string;
  scopeLabel: string;
  enabled: boolean;
  script: string;
  isDirty: boolean;
  readOnly: boolean;
  saving: boolean;
  onChangeEnabled: (enabled: boolean) => void;
  onChangeScript: (script: string) => void;
  onDiscard: () => void;
  onSave: () => void;
}

export function ScriptOverridesEditor({
  savedOverrides,
  profileId,
  scopeLabel,
  enabled,
  script,
  isDirty,
  readOnly,
  saving,
  onChangeEnabled,
  onChangeScript,
  onDiscard,
  onSave,
}: ScriptOverridesEditorProps) {
  const confirm = useConfirm();
  const { push } = useToast();
  const [previewYaml, setPreviewYaml] = useState('');
  const [scriptLogs, setScriptLogs] = useState<string[]>([]);
  const [previewError, setPreviewError] = useState('');
  const [checking, setChecking] = useState(false);
  const gutterRef = useRef<HTMLDivElement | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  const lineCount = useMemo(() => Math.max(14, script.split(/\r?\n/).length), [script]);
  const warnings = useMemo(
    () => (enabled ? validateScriptOverride(script) : []),
    [enabled, script],
  );

  const handlePreview = async (validate: boolean) => {
    setChecking(true);
    setPreviewError('');
    try {
      const candidate: Overrides = { ...savedOverrides, scriptEnabled: enabled, script };
      const res = await glashApi.previewOverrides(candidate, validate, profileId);
      setPreviewYaml(res.yaml);
      setScriptLogs(res.scriptLogs ?? []);
      push('ok', validate ? '脚本执行及 Mihomo -t 预校验通过' : '已生成扩展脚本编译预览');
    } catch (err) {
      const msg = err instanceof Error ? err.message : '预览或校验失败';
      setPreviewError(msg);
      setScriptLogs(extractScriptLogsFromError(err));
      push('err', msg);
    } finally {
      setChecking(false);
    }
  };

  const applyTemplate = async (tpl: ScriptTemplate) => {
    const trimmed = script.trim();
    if (trimmed && trimmed !== DEFAULT_SCRIPT_TEMPLATE.trim() && trimmed !== tpl.content.trim()) {
      const ok = await confirm({
        title: `应用模板「${tpl.label}」？`,
        description: '当前编辑器中已有脚本内容，应用模板将替换现有草稿（保存前可随时放弃修改）。',
        confirmText: '替换草稿',
        cancelText: '取消',
        tone: 'warn',
      });
      if (!ok) return;
    }
    onChangeScript(tpl.content);
    if (tpl.id !== 'minimal' && !enabled) onChangeEnabled(true);
    textareaRef.current?.focus();
  };

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title={`${scopeLabel} · JS 扩展脚本`}
          description="兼容 Clash Verge Rev / Mihomo Party 的 function main(config, profileName)，纯内存沙箱执行（5s 超时保护）"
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
                  运行预览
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

        <div className="mb-3 px-3.5 py-2 rounded-md bg-well border border-line flex flex-wrap items-center justify-between gap-3">
          <div className="flex-1 min-w-60">
            <Switch
              checked={enabled}
              disabled={readOnly}
              onChange={(next) => {
                onChangeEnabled(next);
                if (next && !script.trim()) onChangeScript(DEFAULT_SCRIPT_TEMPLATE);
              }}
              label="启用 JS 扩展脚本"
              description="开启后在配置编译、订阅定时更新与热重载时自动执行 main(config, profileName)"
            />
          </div>
          <Badge tone={enabled ? 'ok' : 'mute'}>{enabled ? '已启用' : '未启用'}</Badge>
        </div>

        <div className="mb-3 px-3.5 py-2.5 rounded-sm bg-st-info-bg border border-st-info-bd text-st-info-tx text-xs space-y-1 leading-relaxed">
          <div className="font-medium flex items-center gap-1.5">
            <Info className="w-3.5 h-3.5 shrink-0" />
            执行顺序：订阅原文 → 规则 / 节点 / YAML 覆写 → 全局扩展脚本 → 订阅扩展脚本 → 应用设置回写 → mihomo -t 校验
          </div>
          <div className="pl-5 opacity-90">
            在「设置」中显式接管的端口、局域网共享、DNS、TUN、Sniffer 及 OpenWrt 透明网关字段会在脚本执行后自动回写；未开启接管的字段将保留脚本修改结果。
          </div>
        </div>

        {isDirty && !readOnly ? (
          <div className="mb-3 px-3.5 py-2 rounded-sm bg-st-warn-bg border border-st-warn-bd flex items-center justify-between gap-2 text-xs text-st-warn-tx">
            <span>扩展脚本存在未保存的改动</span>
            <Button size="xs" variant="ghost" onClick={onDiscard} className="text-st-warn-tx hover:text-st-warn-tx">
              还原至已保存版本
            </Button>
          </div>
        ) : null}

        {!readOnly ? (
          <div className="flex flex-wrap items-center gap-1.5 mb-2.5">
            <span className="text-xs text-quiet">开箱模板：</span>
            {SCRIPT_TEMPLATES.map((tpl) => (
              <Tooltip key={tpl.id} content={tpl.description}>
                <span>
                  <PillChip tone="brand" onClick={() => void applyTemplate(tpl)}>
                    {tpl.label}
                  </PillChip>
                </span>
              </Tooltip>
            ))}
          </div>
        ) : null}

        <div className="flex rounded-md border border-line-strong bg-well overflow-hidden focus-within:border-brand focus-within:bg-card transition-colors">
          <div
            ref={gutterRef}
            aria-hidden="true"
            className="select-none py-2.5 px-2.5 text-right mono text-xs leading-relaxed text-quiet bg-well border-r border-line overflow-hidden tabular shrink-0"
            style={{ minWidth: '2.75rem', maxHeight: '26rem' }}
          >
            {Array.from({ length: lineCount }, (_, i) => (
              <div key={i + 1}>{i + 1}</div>
            ))}
          </div>
          <Textarea
            ref={textareaRef}
            rows={16}
            spellCheck={false}
            disabled={readOnly}
            value={script}
            onChange={(e) => onChangeScript(e.target.value)}
            onKeyDown={(e) => handleCodeTabIndent(e, script, onChangeScript)}
            onScroll={(e) => {
              if (gutterRef.current) gutterRef.current.scrollTop = e.currentTarget.scrollTop;
            }}
            placeholder={DEFAULT_SCRIPT_TEMPLATE}
            className="flex-1 bg-transparent border-0 rounded-none hover:border-transparent focus:border-transparent focus:ring-0 mono text-xs resize-y"
            style={{ maxHeight: '26rem' }}
          />
        </div>

        {warnings.length > 0 ? (
          <div className="mt-3 p-3 rounded-sm bg-st-warn-bg border border-st-warn-bd text-st-warn-tx text-xs space-y-1">
            <div className="font-medium flex items-center gap-1.5">
              <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
              脚本静态预检提示：
            </div>
            {warnings.map((w, i) => (
              <div key={i} className="pl-5">{w}</div>
            ))}
          </div>
        ) : null}

        {previewError ? (
          <div className="mt-3 p-3 rounded-sm bg-st-err-bg border border-st-err-bd text-st-err-tx text-xs mono whitespace-pre-wrap break-all">
            {previewError}
          </div>
        ) : null}
      </Card>

      <ScriptPreviewCards scriptLogs={scriptLogs} previewYaml={previewYaml} />
    </div>
  );
}
