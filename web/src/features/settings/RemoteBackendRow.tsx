import { Check, Loader2, Pencil, PlugZap, Trash2, X } from 'lucide-react';
import { Button } from '@/components/ui/Button';
import { Input, PasswordInput } from '@/components/ui/Field';
import type { RemoteBackend } from '@/types/glash';

interface RemoteBackendRowProps {
  backend: RemoteBackend;
  readOnly: boolean;
  editing: boolean;
  editDraft: RemoteBackend | null;
  testing: boolean;
  onEditDraftChange: (next: RemoteBackend) => void;
  onStartEdit: () => void;
  onCommitEdit: () => void;
  onCancelEdit: () => void;
  onTest: () => void;
  onRemove: () => void;
}

export function RemoteBackendRow({
  backend,
  readOnly,
  editing,
  editDraft,
  testing,
  onEditDraftChange,
  onStartEdit,
  onCommitEdit,
  onCancelEdit,
  onTest,
  onRemove,
}: RemoteBackendRowProps) {
  if (editing && editDraft) {
    return (
      <div className="grid grid-cols-1 sm:grid-cols-12 gap-2 px-3.5 py-2.5 rounded-card bg-well ring-2 ring-brand/25">
        <div className="sm:col-span-3">
          <Input
            value={editDraft.name}
            onChange={(e) => onEditDraftChange({ ...editDraft, name: e.target.value })}
            placeholder="实例名称"
          />
        </div>
        <div className="sm:col-span-4">
          <Input
            value={editDraft.url}
            onChange={(e) => onEditDraftChange({ ...editDraft, url: e.target.value })}
            placeholder="http://192.168.1.1:9090"
          />
        </div>
        <div className="sm:col-span-3">
          <PasswordInput
            value={editDraft.secret ?? ''}
            onChange={(e) => onEditDraftChange({ ...editDraft, secret: e.target.value })}
            placeholder="Secret"
          />
        </div>
        <div className="sm:col-span-2 flex items-center justify-end gap-1">
          <Button size="icon-sm" variant="primary" onClick={onCommitEdit} aria-label="确认编辑">
            <Check className="w-3.5 h-3.5" />
          </Button>
          <Button size="icon-sm" variant="ghost" onClick={onCancelEdit} aria-label="取消编辑">
            <X className="w-3.5 h-3.5" />
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="flex flex-nowrap items-center justify-between gap-2.5 sm:gap-3 px-3.5 py-2.5 rounded-card bg-well hover:bg-well-hover/70 transition-colors">
      <div className="min-w-0 flex-1">
        <div className="text-sm font-medium text-ink truncate">{backend.name}</div>
        <div className="text-xs mono text-quiet truncate">{backend.url}</div>
      </div>
      <div className="flex items-center gap-1 shrink-0 flex-nowrap">
        <Button size="sm" variant="secondary" disabled={testing} onClick={onTest} className="shrink-0">
          {testing ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <PlugZap className="w-3.5 h-3.5" />}
          测试
        </Button>
        {!readOnly ? (
          <>
            <Button size="icon-sm" variant="ghost" aria-label={`编辑 ${backend.name}`} onClick={onStartEdit}>
              <Pencil className="w-3.5 h-3.5" />
            </Button>
            <Button size="icon-sm" variant="ghost" aria-label={`删除 ${backend.name}`} onClick={onRemove}>
              <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
            </Button>
          </>
        ) : null}
      </div>
    </div>
  );
}
