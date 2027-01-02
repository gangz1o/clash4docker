import { ChevronDown, ChevronUp, Code2, Plus, ShieldAlert, ShieldCheck, Sparkles, Trash2 } from 'lucide-react';
import { memo, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Checkbox, Field, Textarea } from '@/components/ui/Field';
import { Tooltip } from '@/components/ui/Tooltip';
import { ResidentialQuickAdd } from '@/features/profiles/ResidentialQuickAdd';
import type { YamlProxyBlock } from '@/features/profiles/nodeProfileYaml';
import { cn } from '@/lib/cn';
import { protocolBadgeTone, protocolLabel } from '@/lib/proxyMatcher';
import { supportsSkipCertVerify } from '@/lib/proxyYaml';

const COLLAPSED_LIMIT = 8;

interface SelfBuiltNodeRowProps {
  node: YamlProxyBlock;
  idx: number;
  busy: boolean;
  onToggleSkipCertVerify: (idx: number, next: boolean) => void;
  onRemoveNode: (idx: number) => void;
}

const SelfBuiltNodeRow = memo(function SelfBuiltNodeRow({
  node,
  idx,
  busy,
  onToggleSkipCertVerify,
  onRemoveNode,
}: SelfBuiltNodeRowProps) {
  const canToggleCert = supportsSkipCertVerify(node.type) || node.skipCertVerify;
  return (
    <div className="flex items-center justify-between gap-2 px-3 py-2 rounded-sm bg-card">
      <div className="flex items-center gap-2 min-w-0 flex-1">
        <Badge variant="tag" size="xs" tone={protocolBadgeTone(node.type)} className="shrink-0">
          {protocolLabel(node.type)}
        </Badge>
        <span className="text-xs font-medium text-ink truncate min-w-0 sm:max-w-[60%] sm:shrink-0">{node.name}</span>
        {node.server ? (
          <span className="text-2xs mono text-quiet truncate min-w-0 hidden sm:inline">
            {node.server}:{node.port}
          </span>
        ) : null}
      </div>
      <div className="flex items-center gap-1 shrink-0">
        {canToggleCert ? (
          <Tooltip
            content={
              node.skipCertVerify
                ? '已开启 skip-cert-verify: true（点击关闭跳过证书校验）'
                : '点击开启 skip-cert-verify: true（自签证书节点适用）'
            }
          >
            <button
              type="button"
              role="switch"
              aria-checked={node.skipCertVerify}
              aria-label={`${node.name} 跳过证书校验 (skip-cert-verify)`}
              disabled={busy}
              onClick={() => onToggleSkipCertVerify(idx, !node.skipCertVerify)}
              className={cn(
                'h-6 px-2 rounded-pill text-2xs font-medium inline-flex items-center gap-1 transition-colors cursor-pointer shrink-0 select-none disabled:opacity-50 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand',
                node.skipCertVerify
                  ? 'bg-st-warn-bg text-st-warn-tx hover:opacity-90'
                  : 'bg-well text-quiet hover:text-ink hover:bg-well-hover',
              )}
            >
              {node.skipCertVerify ? (
                <ShieldAlert className="w-3 h-3 shrink-0" aria-hidden="true" />
              ) : (
                <ShieldCheck className="w-3 h-3 shrink-0" aria-hidden="true" />
              )}
              <span>跳过证书</span>
            </button>
          </Tooltip>
        ) : null}
        <Button
          size="icon-xs"
          variant="ghost"
          aria-label={`移除节点 ${node.name}`}
          tooltip="移除"
          onClick={() => onRemoveNode(idx)}
        >
          <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
        </Button>
      </div>
    </div>
  );
});

interface SelfBuiltNodeListEditorProps {
  blocks: YamlProxyBlock[];
  appendText: string;
  onChangeAppendText: (v: string) => void;
  appendSkipCertVerify: boolean;
  onChangeAppendSkipCertVerify: (v: boolean) => void;
  showQuickAdd: boolean;
  onToggleQuickAdd: () => void;
  onCloseQuickAdd: () => void;
  onAddQuickLine: (line: string) => void;
  onToggleSkipCertVerify: (idx: number, next: boolean) => void;
  onRemoveNode: (idx: number) => void;
  onAppendLinks: () => void;
  onSwitchYamlView: () => void;
  parsing: boolean;
  busy: boolean;
}

export function SelfBuiltNodeListEditor({
  blocks,
  appendText,
  onChangeAppendText,
  appendSkipCertVerify,
  onChangeAppendSkipCertVerify,
  showQuickAdd,
  onToggleQuickAdd,
  onCloseQuickAdd,
  onAddQuickLine,
  onToggleSkipCertVerify,
  onRemoveNode,
  onAppendLinks,
  onSwitchYamlView,
  parsing,
  busy,
}: SelfBuiltNodeListEditorProps) {
  const [expanded, setExpanded] = useState(false);
  const visibleBlocks = expanded ? blocks : blocks.slice(0, COLLAPSED_LIMIT);
  const hiddenCount = blocks.length - visibleBlocks.length;

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-ink">节点列表（{blocks.length}）</span>
        <Button size="sm" variant="ghost" onClick={onSwitchYamlView}>
          <Code2 className="w-3.5 h-3.5" />
          YAML 视图
        </Button>
      </div>

      <div className="p-2.5 rounded-card bg-well space-y-1.5">
        {blocks.length === 0 ? (
          <div className="text-xs text-st-warn-tx p-2 text-center">
            列表为空，请在下方追加至少 1 个节点
          </div>
        ) : (
          <>
            <div
              className={cn(
                'space-y-1.5',
                expanded && blocks.length > COLLAPSED_LIMIT && 'max-h-[42vh] overflow-y-auto overscroll-contain pr-0.5',
              )}
            >
              {visibleBlocks.map((node, idx) => (
                <SelfBuiltNodeRow
                  key={`${node.name}-${idx}`}
                  node={node}
                  idx={idx}
                  busy={busy}
                  onToggleSkipCertVerify={onToggleSkipCertVerify}
                  onRemoveNode={onRemoveNode}
                />
              ))}
            </div>
            {blocks.length > COLLAPSED_LIMIT ? (
              <div className="pt-1 flex justify-center">
                <Button size="sm" variant="ghost" onClick={() => setExpanded((v) => !v)}>
                  {expanded ? <ChevronUp className="w-3.5 h-3.5" /> : <ChevronDown className="w-3.5 h-3.5" />}
                  {expanded ? '收起' : `展开其余 ${hiddenCount} 个`}
                </Button>
              </div>
            ) : null}
          </>
        )}
      </div>

      <Field
        label="追加节点"
        hint={appendText.trim() ? '保存时将自动解析并追加' : undefined}
        actions={
          <Button size="sm" variant="ghost" onClick={onToggleQuickAdd}>
            <Plus className="w-3.5 h-3.5" />
            住宅节点
          </Button>
        }
      >
        {showQuickAdd ? (
          <div className="mb-2">
            <ResidentialQuickAdd onAddLine={onAddQuickLine} onClose={onCloseQuickAdd} />
          </div>
        ) : null}
        <Textarea
          rows={4}
          className="mono text-xs"
          value={appendText}
          onChange={(e) => onChangeAppendText(e.target.value)}
          placeholder="每行一条节点链接，或粘贴 WireGuard 配置..."
        />
        <div className="flex items-center justify-between gap-2 pt-1.5 flex-wrap">
          <Checkbox
            checked={appendSkipCertVerify}
            onCheckedChange={onChangeAppendSkipCertVerify}
            label="跳过证书校验 (skip-cert-verify)"
            disabled={busy || parsing}
          />
          <Button
            size="sm"
            variant="secondary"
            disabled={!appendText.trim() || parsing || busy}
            onClick={onAppendLinks}
          >
            <Sparkles className="w-3.5 h-3.5" />
            {parsing ? '解析中...' : '解析追加'}
          </Button>
        </div>
      </Field>
    </div>
  );
}
