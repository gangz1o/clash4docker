import { Loader2, RefreshCw, Sparkles, Upload } from 'lucide-react';
import { useRef, useState, type DragEvent } from 'react';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select, Textarea } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import type { Profile, ProfileType, ProxyStrategy } from '@/types/glash';

interface ProfileEditorFieldsProps {
  type: ProfileType;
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
  busy: boolean;
  onUploadFile: (file?: File | null) => void;
  onParseLinks: () => void;
}

export function ProfileEditorFields({
  type,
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
  busy,
  onUploadFile,
  onParseLinks,
}: ProfileEditorFieldsProps) {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [dragging, setDragging] = useState(false);

  const handleDrop = (e: DragEvent) => {
    e.preventDefault();
    setDragging(false);
    onUploadFile(e.dataTransfer.files?.[0]);
  };

  if (type === 'subscription') {
    return (
      <>
        <Field label="订阅地址（支持 Clash YAML 或 Base64 节点列表）">
          <Input type="url" value={url} onChange={(e) => onChangeUrl(e.target.value)} placeholder="https://..." required />
        </Field>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="自动更新 Cron（留空关闭）">
            <Input className="mono" value={cron} onChange={(e) => onChangeCron(e.target.value)} placeholder="0 */6 * * *" />
          </Field>
          <Field label="User-Agent">
            <Input value={userAgent} onChange={(e) => onChangeUserAgent(e.target.value)} />
          </Field>
        </div>
        <Field label="下载通道">
          <Select value={proxyStrategy} onChange={(e) => onChangeProxyStrategy(e.target.value as ProxyStrategy)}>
            <option value="auto">自动（优先本地代理 → 直连）</option>
            <option value="local">仅本地 Mihomo 代理</option>
            <option value="direct">仅直连</option>
            <option value="external">外部代理</option>
          </Select>
        </Field>
        {proxyStrategy === 'external' ? (
          <Field label="外部下载代理地址">
            <Input
              value={externalProxy}
              onChange={(e) => onChangeExternalProxy(e.target.value)}
              placeholder="http://192.168.1.2:7890"
              required
            />
          </Field>
        ) : null}
        {editing ? (
          <Switch
            checked={refreshAfterSave}
            onChange={onChangeRefreshAfterSave}
            label="保存后立即拉取刷新订阅"
            description={urlChanged ? '检测到订阅地址已变更，建议立即拉取生效' : '勾选后将立即重新下载订阅内容'}
          />
        ) : null}
      </>
    );
  }

  if (loadingContent) {
    return (
      <div className="p-6 rounded-card bg-well text-center text-xs text-quiet flex items-center justify-center gap-2">
        <Loader2 className="w-4 h-4 animate-spin" />
        正在读取配置原文，请稍候...
      </div>
    );
  }

  if (loadError) {
    return (
      <div className="p-3.5 rounded-card bg-st-err-bg text-st-err-tx border border-st-err-bd space-y-2 text-xs">
        <div>读取配置原文失败：{loadError}（已禁用保存以防覆盖丢失）</div>
        {editing ? (
          <Button size="sm" variant="secondary" onClick={onRetryLoad}>
            <RefreshCw className="w-3.5 h-3.5" />
            重试读取
          </Button>
        ) : null}
      </div>
    );
  }

  if (type === 'composite') {
    return (
      <>
        <Field label="选择要融合的上游配置源（自动防重名并生成分源策略组）">
          <div className="space-y-1.5 max-h-44 overflow-y-auto p-2 rounded-sm bg-well border border-line">
            {selectableSources.length === 0 ? (
              <div className="text-xs text-quiet p-2">请先创建至少一个远程订阅或本地节点配置。</div>
            ) : (
              selectableSources.map((src) => (
                <label key={src.id} className="flex items-center gap-2 px-2 py-1.5 rounded-xs hover:bg-canvas cursor-pointer text-xs text-ink">
                  <input type="checkbox" checked={sourceIds.includes(src.id)} onChange={() => onToggleSource(src.id)} />
                  <span className="font-medium truncate">{src.name}</span>
                  <span className="text-quiet ml-auto">{src.type === 'subscription' ? '订阅' : '本地'}</span>
                </label>
              ))
            )}
          </div>
        </Field>
        <Field label="自定义融合策略模板 YAML（可选，留空自动生成标准分组与 CN 分流规则）">
          <Textarea
            rows={6}
            className="mono text-xs"
            value={rawYaml}
            onChange={(e) => onChangeRawYaml(e.target.value)}
            placeholder="留空将自动生成标准分组与分源组..."
          />
        </Field>
      </>
    );
  }

  return (
    <Field
      label="YAML 配置或分享链接（支持拖拽 .yaml 文件）"
      actions={
        <div className="flex items-center gap-1">
          <input
            ref={fileInputRef}
            type="file"
            accept=".yaml,.yml,.txt"
            className="hidden"
            onChange={(e) => onUploadFile(e.target.files?.[0])}
          />
          <Button type="button" size="sm" variant="ghost" onClick={() => fileInputRef.current?.click()}>
            <Upload className="w-3.5 h-3.5" />
            上传文件
          </Button>
          <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={onParseLinks}>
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
          placeholder="粘贴完整 Clash YAML、分享链接，或将本地 .yaml 文件拖入此处..."
          required
        />
      </div>
    </Field>
  );
}
