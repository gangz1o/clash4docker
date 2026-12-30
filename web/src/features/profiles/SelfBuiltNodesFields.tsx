import { CheckCircle2, List, Plus, Upload } from 'lucide-react';
import { useEffect, useMemo, useRef, useState, type DragEvent } from 'react';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, FilePickerInput, Textarea } from '@/components/ui/Field';
import { useToast } from '@/context/ToastContext';
import { ResidentialQuickAdd } from '@/features/profiles/ResidentialQuickAdd';
import { SelfBuiltNodeListEditor } from '@/features/profiles/SelfBuiltNodeListEditor';
import {
  buildYamlFromProxyBlocks,
  mergeProxyYamlLists,
  parseProxyBlocksFromYaml,
  type YamlProxyBlock,
} from '@/features/profiles/nodeProfileYaml';
import { protocolBadgeTone, protocolLabel } from '@/lib/proxyMatcher';
import type { ParsedNodeSummary } from '@/types/chains';

const EMPTY_PARSED: { blocks: YamlProxyBlock[]; hasOtherTopLevelKeys: boolean } = {
  blocks: [],
  hasOtherTopLevelKeys: false,
};
const MAX_PREVIEW_TAGS = 10;

interface SelfBuiltNodesFieldsProps {
  editing: boolean;
  rawYaml: string;
  onChangeRawYaml: (v: string) => void;
  pendingAppend: string;
  onChangePendingAppend: (v: string) => void;
  busy: boolean;
  onUploadFile: (file?: File | null) => void;
}

export function SelfBuiltNodesFields({
  editing,
  rawYaml,
  onChangeRawYaml,
  pendingAppend,
  onChangePendingAppend,
  busy,
  onUploadFile,
}: SelfBuiltNodesFieldsProps) {
  const { push } = useToast();
  const [viewMode, setViewMode] = useState<'visual' | 'yaml'>('visual');
  const [showQuickAdd, setShowQuickAdd] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [parsing, setParsing] = useState(false);
  const [previewNodes, setPreviewNodes] = useState<ParsedNodeSummary[]>([]);
  const [previewWarnings, setPreviewWarnings] = useState<string[]>([]);
  const [previewError, setPreviewError] = useState('');
  const reqSeqRef = useRef(0);

  // Only parse existing YAML blocks in editing mode so typing in creation mode incurs zero regex overhead.
  const parsedExisting = useMemo(
    () => (editing ? parseProxyBlocksFromYaml(rawYaml) : EMPTY_PARSED),
    [editing, rawYaml],
  );

  useEffect(() => {
    setShowQuickAdd(false);
    setPreviewNodes([]);
    setPreviewWarnings([]);
    setPreviewError('');
    setViewMode('visual');
  }, [editing]);

  useEffect(() => {
    if (editing || viewMode === 'yaml') return;
    const text = rawYaml.trim();
    if (!text) {
      reqSeqRef.current += 1;
      setParsing(false);
      setPreviewNodes([]);
      setPreviewWarnings([]);
      setPreviewError('');
      return;
    }
    let cancelled = false;
    const seq = ++reqSeqRef.current;
    const timer = window.setTimeout(async () => {
      if (cancelled) return;
      setParsing(true);
      try {
        const res = await opsApi.parseShareLinks(text);
        if (cancelled || seq !== reqSeqRef.current) return;
        setPreviewNodes(res.nodes ?? []);
        setPreviewWarnings(res.warnings ?? []);
        setPreviewError('');
      } catch (err) {
        if (cancelled || seq !== reqSeqRef.current) return;
        setPreviewNodes([]);
        setPreviewWarnings([]);
        setPreviewError(err instanceof Error ? err.message : '暂未识别到有效节点');
      } finally {
        if (!cancelled && seq === reqSeqRef.current) setParsing(false);
      }
    }, 450);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [editing, viewMode, rawYaml]);

  const handleDrop = (e: DragEvent) => {
    e.preventDefault();
    setDragging(false);
    onUploadFile(e.dataTransfer.files?.[0]);
  };

  const handleAppendLinks = async () => {
    const raw = pendingAppend.trim();
    if (!raw) return;
    setParsing(true);
    try {
      const res = await opsApi.parseShareLinks(raw);
      onChangeRawYaml(mergeProxyYamlLists(rawYaml, res.yaml));
      onChangePendingAppend('');
      push('ok', `已追加 ${res.count} 个节点（点击保存后生效）`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '解析追加节点失败');
    } finally {
      setParsing(false);
    }
  };

  const handleRemoveExisting = (idx: number) => {
    const next = parsedExisting.blocks.filter((_, i) => i !== idx);
    onChangeRawYaml(buildYamlFromProxyBlocks(next));
  };

  const appendRawLine = (line: string) => {
    if (editing && viewMode === 'visual') {
      onChangePendingAppend(pendingAppend.trim() ? `${pendingAppend.trimEnd()}\n${line}` : line);
    } else {
      onChangeRawYaml(rawYaml.trim() ? `${rawYaml.trimEnd()}\n${line}` : line);
    }
    push('ok', '已填入住宅代理链接');
  };

  if (editing && viewMode === 'visual' && !parsedExisting.hasOtherTopLevelKeys) {
    return (
      <SelfBuiltNodeListEditor
        blocks={parsedExisting.blocks}
        appendText={pendingAppend}
        onChangeAppendText={onChangePendingAppend}
        showQuickAdd={showQuickAdd}
        onToggleQuickAdd={() => setShowQuickAdd((v) => !v)}
        onCloseQuickAdd={() => setShowQuickAdd(false)}
        onAddQuickLine={appendRawLine}
        onRemoveNode={handleRemoveExisting}
        onAppendLinks={() => void handleAppendLinks()}
        onSwitchYamlView={() => setViewMode('yaml')}
        parsing={parsing}
        busy={busy}
      />
    );
  }

  return (
    <div className="space-y-3">
      <Field
        label={editing ? '节点 YAML' : '节点链接 / WireGuard'}
        hint="支持分享链接、WireGuard 或 ip:port:user:pass，每行一条"
        actions={
          <div className="flex items-center gap-1 flex-nowrap shrink-0">
            {editing && !parsedExisting.hasOtherTopLevelKeys ? (
              <Button size="sm" variant="ghost" className="shrink-0" onClick={() => setViewMode('visual')}>
                <List className="w-3.5 h-3.5" />
                节点视图
              </Button>
            ) : null}
            {!editing ? (
              <Button size="sm" variant="ghost" className="shrink-0" onClick={() => setShowQuickAdd((v) => !v)}>
                <Plus className="w-3.5 h-3.5" />
                住宅节点
              </Button>
            ) : null}
            <FilePickerInput accept=".conf,.txt,.yaml,.yml" className="shrink-0" onSelectFile={(file) => onUploadFile(file)}>
              <Upload className="w-3.5 h-3.5" />
              导入
            </FilePickerInput>
          </div>
        }
      >
        {showQuickAdd && !editing ? (
          <div className="mb-2">
            <ResidentialQuickAdd onAddLine={appendRawLine} onClose={() => setShowQuickAdd(false)} />
          </div>
        ) : null}
        <div
          onDragOver={(e) => { e.preventDefault(); setDragging(true); }}
          onDragLeave={() => setDragging(false)}
          onDrop={handleDrop}
          className={dragging ? 'ring-2 ring-brand rounded-md' : ''}
        >
          <Textarea
            rows={8}
            className="mono text-xs"
            value={rawYaml}
            onChange={(e) => onChangeRawYaml(e.target.value)}
            placeholder="每行一条节点链接，或粘贴 WireGuard 配置..."
            required
          />
        </div>
      </Field>

      {!editing && (previewNodes.length > 0 || previewError || previewWarnings.length > 0) ? (
        <div className="p-3.5 rounded-card bg-well space-y-2 text-xs">
          {previewNodes.length > 0 ? (
            <>
              <div className="flex items-center gap-1.5 text-st-ok-tx font-medium">
                <CheckCircle2 className="w-3.5 h-3.5 shrink-0" />
                <span>识别到 {previewNodes.length} 个节点{parsing ? '（更新中...）' : ''}</span>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {previewNodes.slice(0, MAX_PREVIEW_TAGS).map((n, idx) => (
                  <Badge key={`${n.name}-${idx}`} variant="tag" size="xs" tone={protocolBadgeTone(n.type)} className="max-w-full">
                    <span className="truncate">{protocolLabel(n.type)} · {n.name}</span>
                  </Badge>
                ))}
                {previewNodes.length > MAX_PREVIEW_TAGS ? (
                  <Badge variant="tag" size="xs" tone="mute">+{previewNodes.length - MAX_PREVIEW_TAGS}</Badge>
                ) : null}
              </div>
            </>
          ) : null}
          {previewWarnings.map((w, i) => (
            <div key={i} className="text-st-warn-tx">{w}</div>
          ))}
          {previewError ? <div className="text-st-err-tx">{previewError}</div> : null}
        </div>
      ) : null}
    </div>
  );
}
