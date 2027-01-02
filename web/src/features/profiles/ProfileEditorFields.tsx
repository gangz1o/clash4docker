import { Loader2, RefreshCw, Sparkles, Upload } from 'lucide-react';
import { useState, type DragEvent } from 'react';
import { Button } from '@/components/ui/Button';
import { Checkbox, Field, FilePickerInput, Input, Select, Textarea } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { SelfBuiltNodesFields } from '@/features/profiles/SelfBuiltNodesFields';
import type { Profile, ProxyStrategy } from '@/types/glash';

export type ProfileEditorKind = 'subscription' | 'nodes' | 'yaml' | 'composite';

interface ProfileEditorFieldsProps {
  kind: ProfileEditorKind;
  editing: Profile | null;
  url: string;
  onChangeUrl: (v: string) => void;
  cron: string;
  onChangeCron: (v: string) => void;
  userAgent: string;
  onChangeUserAgent: (v: string) => void;
  proxyStrategy: ProxyStrategy;
  onChangeProxyStrategy: (v: ProxyStrategy) => void;
  externalProxy: string;
  onChangeExternalProxy: (v: string) => void;
  refreshAfterSave: boolean;
  onChangeRefreshAfterSave: (v: boolean) => void;
  urlChanged: boolean;
  loadingContent: boolean;
  loadError: string;
  onRetryLoad: () => void;
  selectableSources: Profile[];
  sourceIds: string[];
  onToggleSource: (id: string) => void;
  rawYaml: string;
  onChangeRawYaml: (v: string) => void;
  pendingAppend: string;
  onChangePendingAppend: (v: string) => void;
  skipCertVerify: boolean;
  onChangeSkipCertVerify: (v: boolean) => void;
  busy: boolean;
  onUploadFile: (file?: File | null) => void;
  onParseLinks: () => void;
}

export function ProfileEditorFields({
  kind,
  editing,
  url,
  onChangeUrl,
  cron,
  onChangeCron,
  userAgent,
  onChangeUserAgent,
  proxyStrategy,
  onChangeProxyStrategy,
  externalProxy,
  onChangeExternalProxy,
  refreshAfterSave,
  onChangeRefreshAfterSave,
  urlChanged,
  loadingContent,
  loadError,
  onRetryLoad,
  selectableSources,
  sourceIds,
  onToggleSource,
  rawYaml,
  onChangeRawYaml,
  pendingAppend,
  onChangePendingAppend,
  skipCertVerify,
  onChangeSkipCertVerify,
  busy,
  onUploadFile,
  onParseLinks,
}: ProfileEditorFieldsProps) {
  const [dragging, setDragging] = useState(false);

  const handleDrop = (e: DragEvent) => {
    e.preventDefault();
    setDragging(false);
    onUploadFile(e.dataTransfer.files?.[0]);
  };

  if (kind === 'subscription') {
    return (
      <>
        <Field label="订阅地址">
          <Input type="url" value={url} onChange={(e) => onChangeUrl(e.target.value)} placeholder="https://...（Clash YAML / Base64）" required />
        </Field>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="定时 Cron">
            <Input className="mono" value={cron} onChange={(e) => onChangeCron(e.target.value)} placeholder="0 */6 * * *（留空关闭）" />
          </Field>
          <Field label="User-Agent">
            <Input value={userAgent} onChange={(e) => onChangeUserAgent(e.target.value)} />
          </Field>
        </div>
        <Field label="下载通道">
          <Select value={proxyStrategy} onChange={(e) => onChangeProxyStrategy(e.target.value as ProxyStrategy)}>
            <option value="auto">自动（本地代理 → 直连）</option>
            <option value="local">本地代理</option>
            <option value="direct">直连</option>
            <option value="external">外部代理</option>
          </Select>
        </Field>
        {proxyStrategy === 'external' ? (
          <Field label="外部代理地址">
            <Input
              value={externalProxy}
              onChange={(e) => onChangeExternalProxy(e.target.value)}
              placeholder="http://192.168.1.2:7890"
              required
            />
          </Field>
        ) : null}
        {editing ? (
          <div className="rounded-card bg-well px-3.5 py-2">
            <Switch
              checked={refreshAfterSave}
              onChange={onChangeRefreshAfterSave}
              label="保存后立即拉取"
              description={urlChanged ? '地址已变更，建议立即拉取' : undefined}
            />
          </div>
        ) : null}
      </>
    );
  }

  if (loadingContent) {
    return (
      <div className="p-6 rounded-card bg-well text-center text-xs text-quiet flex items-center justify-center gap-2">
        <Loader2 className="w-4 h-4 animate-spin" />
        读取配置中...
      </div>
    );
  }

  if (loadError) {
    return (
      <div className="p-3.5 rounded-card bg-st-err-bg text-st-err-tx space-y-2 text-xs">
        <div>读取配置失败：{loadError}</div>
        {editing ? (
          <Button size="sm" variant="secondary" onClick={onRetryLoad}>
            <RefreshCw className="w-3.5 h-3.5" />
            重试
          </Button>
        ) : null}
      </div>
    );
  }

  if (kind === 'composite') {
    return (
      <>
        <Field label="上游配置源">
          <div className="space-y-1.5 max-h-44 overflow-y-auto overscroll-contain p-2.5 rounded-card bg-well">
            {selectableSources.length === 0 ? (
              <div className="text-xs text-quiet p-2">请先创建远程订阅或自建节点</div>
            ) : (
              selectableSources.map((src) => (
                <div key={src.id} className="flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-sm bg-card/70 hover:bg-card text-xs text-ink transition-colors">
                  <Checkbox
                    checked={sourceIds.includes(src.id)}
                    onCheckedChange={() => onToggleSource(src.id)}
                    label={<span className="font-medium truncate">{src.name}</span>}
                    className="min-w-0 flex-1"
                  />
                  <span className="text-quiet shrink-0">
                    {src.type === 'subscription' ? '订阅' : src.sourceFormat === 'nodes' ? '自建节点' : '本地'}
                  </span>
                </div>
              ))
            )}
          </div>
        </Field>
        <Field label="融合模板 YAML（可选）">
          <Textarea
            rows={6}
            className="mono text-xs"
            value={rawYaml}
            onChange={(e) => onChangeRawYaml(e.target.value)}
            placeholder="留空自动生成标准分组与分流..."
          />
        </Field>
      </>
    );
  }

  if (kind === 'nodes') {
    return (
      <SelfBuiltNodesFields
        editing={Boolean(editing)}
        rawYaml={rawYaml}
        onChangeRawYaml={onChangeRawYaml}
        pendingAppend={pendingAppend}
        onChangePendingAppend={onChangePendingAppend}
        skipCertVerify={skipCertVerify}
        onChangeSkipCertVerify={onChangeSkipCertVerify}
        busy={busy}
        onUploadFile={onUploadFile}
      />
    );
  }

  return (
    <Field
      label="YAML 或分享链接"
      actions={
        <div className="flex items-center gap-1 flex-nowrap shrink-0">
          <FilePickerInput accept=".yaml,.yml,.txt" className="shrink-0" onSelectFile={(file) => onUploadFile(file)}>
            <Upload className="w-3.5 h-3.5" />
            上传
          </FilePickerInput>
          <Button type="button" size="sm" variant="ghost" className="shrink-0" disabled={busy} onClick={onParseLinks}>
            <Sparkles className="w-3.5 h-3.5" />
            转换链接
          </Button>
        </div>
      }
    >
      <div
        onDragOver={(e) => { e.preventDefault(); setDragging(true); }}
        onDragLeave={() => setDragging(false)}
        onDrop={handleDrop}
        className={dragging ? 'ring-2 ring-brand rounded-md' : ''}
      >
        <Textarea
          rows={10}
          className="mono text-xs"
          value={rawYaml}
          onChange={(e) => onChangeRawYaml(e.target.value)}
          placeholder="粘贴 Clash YAML、分享链接，或拖入 .yaml 文件..."
          required
        />
      </div>
    </Field>
  );
}
