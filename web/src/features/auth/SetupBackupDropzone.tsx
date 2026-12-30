import { CheckCircle2, Upload } from 'lucide-react';
import { useState, type DragEvent } from 'react';
import { FilePickerInput } from '@/components/ui/Field';
import type { ParsedBackup } from '@/features/auth/setupHelpers';

interface SetupBackupDropzoneProps {
  backup: ParsedBackup | null;
  busy: boolean;
  onLoadFile: (file: File) => void;
}

export function SetupBackupDropzone({ backup, busy, onLoadFile }: SetupBackupDropzoneProps) {
  const [dragging, setDragging] = useState(false);

  const handleDrop = (e: DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    setDragging(false);
    if (busy) return;
    const file = e.dataTransfer.files?.[0];
    if (file) onLoadFile(file);
  };

  return (
    <div
      onDragOver={(e) => { e.preventDefault(); setDragging(true); }}
      onDragLeave={() => setDragging(false)}
      onDrop={handleDrop}
      className={`rounded-card border-0 transition-colors p-5 ${
        dragging
          ? 'bg-brand-wash ring-2 ring-brand'
          : backup
            ? 'bg-well'
            : 'bg-well hover:bg-well-hover'
      }`}
    >
      {backup ? (
        <div className="space-y-3">
          <div className="flex items-start justify-between gap-3">
            <div className="flex items-center gap-2.5 min-w-0">
              <CheckCircle2 className="w-4 h-4 text-st-ok-tx shrink-0" />
              <span className="text-sm font-medium text-ink truncate mono">{backup.fileName}</span>
            </div>
            <FilePickerInput accept=".json,application/json" disabled={busy} onSelectFile={onLoadFile}>
              更换
            </FilePickerInput>
          </div>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-ink-2 tabular">
            <span>配置源 {backup.profileCount} 个</span>
            <span>·</span>
            <span>{backup.hasSecret ? '含访问密钥' : '免密访问'}</span>
            {backup.exportedAt ? (
              <>
                <span>·</span>
                <span>导出于 {backup.exportedAt}</span>
              </>
            ) : null}
          </div>
        </div>
      ) : (
        <div className="py-4 flex flex-col items-center justify-center gap-3 text-center">
          <span className="w-10 h-10 rounded-md bg-card shadow-card text-ink-2 grid place-items-center">
            <Upload className="w-4 h-4" />
          </span>
          <div className="space-y-0.5">
            <div className="text-sm font-medium text-ink">拖放备份文件至此</div>
            <div className="text-xs text-quiet">支持 v1 / v2 完整备份 JSON</div>
          </div>
          <FilePickerInput accept=".json,application/json" disabled={busy} onSelectFile={onLoadFile}>
            选择备份文件
          </FilePickerInput>
        </div>
      )}
    </div>
  );
}
