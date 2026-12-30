import { ArrowLeft, ArrowRight, ChevronDown, Loader2, Upload } from 'lucide-react';
import { useState, type DragEvent, type FormEvent } from 'react';
import { Button } from '@/components/ui/Button';
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@/components/ui/Collapsible';
import { Field, FilePickerInput, Input, Select, Textarea } from '@/components/ui/Field';
import { SetupBackupDropzone } from '@/features/auth/SetupBackupDropzone';
import {
  CRON_OPTIONS,
  formatCronShort,
  type ParsedBackup,
  type SetupSourceMode,
} from '@/features/auth/setupHelpers';

interface SetupSourceFieldsProps {
  sourceMode: SetupSourceMode;
  profileName: string;
  subUrl: string;
  subCron: string;
  userAgent: string;
  externalProxy: string;
  rawYaml: string;
  backup: ParsedBackup | null;
  busy: boolean;
  onProfileNameChange: (v: string) => void;
  onSubUrlChange: (v: string) => void;
  onSubCronChange: (v: string) => void;
  onUserAgentChange: (v: string) => void;
  onExternalProxyChange: (v: string) => void;
  onRawYamlChange: (v: string) => void;
  onLoadYamlFile: (file: File) => void;
  onLoadBackupFile: (file: File) => void;
  onBack: () => void;
  onNext: () => void;
  onRestoreBackup: () => void;
}

export function SetupSourceFields({
  sourceMode,
  profileName,
  subUrl,
  subCron,
  userAgent,
  externalProxy,
  rawYaml,
  backup,
  busy,
  onProfileNameChange,
  onSubUrlChange,
  onSubCronChange,
  onUserAgentChange,
  onExternalProxyChange,
  onRawYamlChange,
  onLoadYamlFile,
  onLoadBackupFile,
  onBack,
  onNext,
  onRestoreBackup,
}: SetupSourceFieldsProps) {
  const [dragging, setDragging] = useState(false);
  const [moreOpen, setMoreOpen] = useState(false);

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (sourceMode === 'backup') onRestoreBackup();
    else onNext();
  };

  const handleDropYaml = (e: DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    setDragging(false);
    if (busy) return;
    const file = e.dataTransfer.files?.[0];
    if (file) onLoadYamlFile(file);
  };

  const subSummary = [
    profileName.trim() || '默认订阅',
    formatCronShort(subCron),
    userAgent.trim() || 'clash.meta',
    externalProxy.trim() ? '外部代理' : null,
  ]
    .filter(Boolean)
    .join(' · ');

  return (
    <form onSubmit={handleSubmit} className="space-y-5">
      <div>
        <h1 className="text-xl font-semibold tracking-[-0.025em] text-ink m-0">
          {sourceMode === 'subscription'
            ? '填写订阅链接'
            : sourceMode === 'local'
              ? '导入配置或节点'
              : '从备份恢复'}
        </h1>
        <p className="text-sm text-ink-2 mt-1 mb-0">
          {sourceMode === 'subscription'
            ? '支持 Clash / Mihomo YAML 与 Base64 节点列表'
            : sourceMode === 'local'
              ? '上传 .yaml 文件，或粘贴配置与分享链接'
              : '导入此前导出的 glash-backup.json 文件'}
        </p>
      </div>

      {sourceMode === 'subscription' ? (
        <div className="space-y-3.5">
          <Field label="订阅链接 *">
            <Input
              type="text"
              inputMode="url"
              autoFocus
              disabled={busy}
              value={subUrl}
              onChange={(e) => onSubUrlChange(e.target.value)}
              placeholder="https://example.com/api/v1/client/subscribe?token=..."
            />
          </Field>

          <Collapsible open={moreOpen} onOpenChange={setMoreOpen}>
            <CollapsibleTrigger className="w-full flex items-center justify-between gap-2 px-3.5 py-2.5 rounded-card border-0 bg-well hover:bg-well-hover text-left transition-colors cursor-pointer">
              <span className="inline-flex items-center gap-1.5 text-xs font-medium text-ink shrink-0">
                <ChevronDown className={`w-3.5 h-3.5 text-quiet transition-transform ${moreOpen ? 'rotate-180' : ''}`} />
                更多选项
              </span>
              <span className="text-xs text-quiet truncate">{subSummary}</span>
            </CollapsibleTrigger>
            <CollapsiblePanel>
              <div className="pt-3 space-y-3">
                <Field label="配置名称">
                  <Input disabled={busy} value={profileName} onChange={(e) => onProfileNameChange(e.target.value)} placeholder="默认订阅" />
                </Field>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <Field label="自动更新">
                    <Select disabled={busy} value={subCron} onChange={(e) => onSubCronChange(e.target.value)}>
                      {CRON_OPTIONS.map((opt) => (
                        <option key={opt.value || 'none'} value={opt.value}>{opt.label}</option>
                      ))}
                    </Select>
                  </Field>
                  <Field label="User-Agent">
                    <Input disabled={busy} value={userAgent} onChange={(e) => onUserAgentChange(e.target.value)} placeholder="clash.meta" />
                  </Field>
                </div>
                <Field label="拉取代理（可选）" hint="仅在无法直连订阅源时填写">
                  <Input
                    disabled={busy}
                    value={externalProxy}
                    onChange={(e) => onExternalProxyChange(e.target.value)}
                    placeholder="http://192.168.1.2:7890"
                  />
                </Field>
              </div>
            </CollapsiblePanel>
          </Collapsible>
        </div>
      ) : null}

      {sourceMode === 'local' ? (
        <div className="space-y-3.5">
          <Field
            label="配置内容 *"
            actions={
              <FilePickerInput accept=".yaml,.yml,.txt,text/yaml,text/plain" disabled={busy} onSelectFile={onLoadYamlFile}>
                <Upload className="w-3.5 h-3.5" />
                选择文件
              </FilePickerInput>
            }
          >
            <div
              onDragOver={(e) => { e.preventDefault(); setDragging(true); }}
              onDragLeave={() => setDragging(false)}
              onDrop={handleDropYaml}
              className={`rounded-md transition-colors ${dragging ? 'ring-2 ring-brand' : ''}`}
            >
              <Textarea
                rows={7}
                autoFocus
                disabled={busy}
                className="mono text-xs"
                value={rawYaml}
                onChange={(e) => onRawYamlChange(e.target.value)}
                placeholder={'粘贴 Clash YAML 或 vless / vmess / hy2 / ss 链接，\n或直接将 .yaml 文件拖入此处...'}
              />
            </div>
          </Field>

          <Collapsible open={moreOpen} onOpenChange={setMoreOpen}>
            <CollapsibleTrigger className="w-full flex items-center justify-between gap-2 px-3.5 py-2.5 rounded-card border-0 bg-well hover:bg-well-hover text-left transition-colors cursor-pointer">
              <span className="inline-flex items-center gap-1.5 text-xs font-medium text-ink shrink-0">
                <ChevronDown className={`w-3.5 h-3.5 text-quiet transition-transform ${moreOpen ? 'rotate-180' : ''}`} />
                配置名称
              </span>
              <span className="text-xs text-quiet truncate">{profileName.trim() || '本地配置'}</span>
            </CollapsibleTrigger>
            <CollapsiblePanel>
              <div className="pt-3">
                <Input disabled={busy} value={profileName} onChange={(e) => onProfileNameChange(e.target.value)} placeholder="本地配置" />
              </div>
            </CollapsiblePanel>
          </Collapsible>
        </div>
      ) : null}

      {sourceMode === 'backup' ? (
        <SetupBackupDropzone backup={backup} busy={busy} onLoadFile={onLoadBackupFile} />
      ) : null}

      <div className="flex items-center justify-between gap-3 pt-2">
        <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={onBack}>
          <ArrowLeft className="w-3.5 h-3.5" />
          返回
        </Button>
        {sourceMode === 'backup' ? (
          <Button type="submit" variant="primary" disabled={busy || !backup} className="px-5">
            {busy ? (
              <>
                <Loader2 className="w-3.5 h-3.5 animate-spin" />
                正在恢复备份...
              </>
            ) : (
              '恢复并启动'
            )}
          </Button>
        ) : (
          <Button type="submit" variant="primary" disabled={busy} className="px-5">
            下一步
            <ArrowRight className="w-3.5 h-3.5" />
          </Button>
        )}
      </div>
    </form>
  );
}
