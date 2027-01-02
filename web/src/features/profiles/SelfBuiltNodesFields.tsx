import { List, Plus, Upload } from 'lucide-react';
import { useCallback, useDeferredValue, useEffect, useMemo, useState, type DragEvent } from 'react';
import { opsApi } from '@/api/ops';
import { Button } from '@/components/ui/Button';
import { Field, FilePickerInput, Textarea } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { ResidentialQuickAdd } from '@/features/profiles/ResidentialQuickAdd';
import { SelfBuiltNodeListEditor } from '@/features/profiles/SelfBuiltNodeListEditor';
import { SelfBuiltNodePreviewBox } from '@/features/profiles/SelfBuiltNodePreviewBox';
import {
  applySkipCertVerifyToYaml,
  buildYamlFromProxyBlocks,
  mergeProxyYamlLists,
  parseProxyBlocksFromYaml,
  setProxyBlockSkipCertVerify,
  type YamlProxyBlock,
} from '@/features/profiles/nodeProfileYaml';
import { supportsSkipCertVerify } from '@/lib/proxyYaml';

const EMPTY_PARSED: { blocks: YamlProxyBlock[]; hasOtherTopLevelKeys: boolean } = {
  blocks: [],
  hasOtherTopLevelKeys: false,
};

interface SelfBuiltNodesFieldsProps {
  editing: boolean;
  rawYaml: string;
  onChangeRawYaml: (v: string) => void;
  pendingAppend: string;
  onChangePendingAppend: (v: string) => void;
  skipCertVerify: boolean;
  onChangeSkipCertVerify: (v: boolean) => void;
  busy: boolean;
  onUploadFile: (file?: File | null) => void;
}

export function SelfBuiltNodesFields({
  editing,
  rawYaml,
  onChangeRawYaml,
  pendingAppend,
  onChangePendingAppend,
  skipCertVerify,
  onChangeSkipCertVerify,
  busy,
  onUploadFile,
}: SelfBuiltNodesFieldsProps) {
  const { push } = useToast();
  const [viewMode, setViewMode] = useState<'visual' | 'yaml'>('visual');
  const [showQuickAdd, setShowQuickAdd] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [parsing, setParsing] = useState(false);

  // Defer parsing while typing in textareas (creation / YAML view) so large pastes never drop frames;
  // in visual edit mode rawYaml only mutates on discrete actions, so use it directly for instant toggles.
  const deferredRawYaml = useDeferredValue(rawYaml);
  const yamlForBlocks = editing && viewMode === 'visual' ? rawYaml : deferredRawYaml;
  const parsedBlocks = useMemo(
    () => (yamlForBlocks.trim() ? parseProxyBlocksFromYaml(yamlForBlocks) : EMPTY_PARSED),
    [yamlForBlocks],
  );
  const isYamlBlocksInput = parsedBlocks.blocks.length > 0 && !parsedBlocks.hasOtherTopLevelKeys;

  useEffect(() => {
    setShowQuickAdd(false);
    setViewMode('visual');
  }, [editing]);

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
      const incoming = skipCertVerify ? applySkipCertVerifyToYaml(res.yaml, true) : res.yaml;
      onChangeRawYaml(mergeProxyYamlLists(rawYaml, incoming));
      onChangePendingAppend('');
      push('ok', `已追加 ${res.count} 个节点（点击保存后生效）`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '解析追加节点失败');
    } finally {
      setParsing(false);
    }
  };

  const handleToggleNodeCert = useCallback(
    (idx: number, next: boolean) => {
      onChangeRawYaml(setProxyBlockSkipCertVerify(parsedBlocks.blocks, idx, next));
    },
    [onChangeRawYaml, parsedBlocks.blocks],
  );

  const handleRemoveExisting = useCallback(
    (idx: number) => {
      onChangeRawYaml(buildYamlFromProxyBlocks(parsedBlocks.blocks.filter((_, i) => i !== idx)));
    },
    [onChangeRawYaml, parsedBlocks.blocks],
  );

  const appendRawLine = (line: string) => {
    if (editing && viewMode === 'visual') {
      onChangePendingAppend(pendingAppend.trim() ? `${pendingAppend.trimEnd()}\n${line}` : line);
    } else {
      onChangeRawYaml(rawYaml.trim() ? `${rawYaml.trimEnd()}\n${line}` : line);
    }
    push('ok', '已填入住宅代理链接');
  };

  const creationYamlCertChecked = useMemo(() => {
    if (editing || !isYamlBlocksInput) return skipCertVerify;
    const eligible = parsedBlocks.blocks.filter((b) => supportsSkipCertVerify(b.type) || b.skipCertVerify);
    return eligible.length > 0 && eligible.every((b) => b.skipCertVerify);
  }, [editing, isYamlBlocksInput, parsedBlocks.blocks, skipCertVerify]);

  const handleCreationSkipCertChange = (checked: boolean) => {
    onChangeSkipCertVerify(checked);
    if (!editing && isYamlBlocksInput) {
      onChangeRawYaml(applySkipCertVerifyToYaml(rawYaml, checked));
    }
  };

  if (editing && viewMode === 'visual' && !parsedBlocks.hasOtherTopLevelKeys) {
    return (
      <SelfBuiltNodeListEditor
        blocks={parsedBlocks.blocks}
        appendText={pendingAppend}
        onChangeAppendText={onChangePendingAppend}
        appendSkipCertVerify={skipCertVerify}
        onChangeAppendSkipCertVerify={onChangeSkipCertVerify}
        showQuickAdd={showQuickAdd}
        onToggleQuickAdd={() => setShowQuickAdd((v) => !v)}
        onCloseQuickAdd={() => setShowQuickAdd(false)}
        onAddQuickLine={appendRawLine}
        onToggleSkipCertVerify={handleToggleNodeCert}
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
            {editing && !parsedBlocks.hasOtherTopLevelKeys ? (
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

      {!editing ? (
        <div className="rounded-card bg-well px-3.5 py-2">
          <Switch
            checked={creationYamlCertChecked}
            onChange={handleCreationSkipCertChange}
            label="跳过证书校验 (skip-cert-verify)"
            description="为自签证书节点写入 skip-cert-verify: true（即使链接未带 insecure=1）"
            disabled={busy}
          />
        </div>
      ) : null}

      {!editing && viewMode !== 'yaml' ? (
        <SelfBuiltNodePreviewBox rawText={rawYaml} forceSkipCertVerify={creationYamlCertChecked} />
      ) : null}
    </div>
  );
}
