import { ChevronDown, ChevronUp, Code2, Plus, Sparkles, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Textarea } from '@/components/ui/Field';
import { ResidentialQuickAdd } from '@/features/profiles/ResidentialQuickAdd';
import type { YamlProxyBlock } from '@/features/profiles/nodeProfileYaml';
import { protocolBadgeTone, protocolLabel } from '@/lib/proxyMatcher';

const COLLAPSED_LIMIT = 8;

interface SelfBuiltNodeListEditorProps {
  blocks: YamlProxyBlock[];
  appendText: string;
  onChangeAppendText: (v: string) => void;
  showQuickAdd: boolean;
  onToggleQuickAdd: () => void;
  onCloseQuickAdd: () => void;
  onAddQuickLine: (line: string) => void;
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
  showQuickAdd,
  onToggleQuickAdd,
  onCloseQuickAdd,
  onAddQuickLine,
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

      <div className="space-y-1.5 p-2.5 rounded-card bg-well">
        {blocks.length === 0 ? (
          <div className="text-xs text-st-warn-tx p-2 text-center">
            列表为空，请在下方追加至少 1 个节点
          </div>
        ) : (
          <>
            {visibleBlocks.map((node, idx) => (
              <div
                key={`${node.name}-${idx}`}
                className="flex items-center justify-between gap-2 px-3 py-2 rounded-sm bg-card"
              >
                <div className="flex items-center gap-2 min-w-0">
                  <Badge variant="tag" size="xs" tone={protocolBadgeTone(node.type)}>
                    {protocolLabel(node.type)}
                  </Badge>
                  <span className="text-xs font-medium text-ink truncate">{node.name}</span>
                  {node.server ? (
                    <span className="text-2xs mono text-quiet truncate hidden sm:inline">
                      {node.server}:{node.port}
                    </span>
                  ) : null}
                </div>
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
            ))}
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
        <div className="flex justify-end pt-1">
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
