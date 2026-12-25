import { Upload } from 'lucide-react';
import { useRef, useState, type DragEvent } from 'react';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select, Textarea } from '@/components/ui/Field';
import type { ProfileType } from '@/types/glash';

interface SetupSourceFieldsProps {
  profileType: ProfileType;
  subUrl: string;
  subCron: string;
  userAgent: string;
  externalProxy: string;
  rawYaml: string;
  onSubUrlChange: (v: string) => void;
  onSubCronChange: (v: string) => void;
  onUserAgentChange: (v: string) => void;
  onExternalProxyChange: (v: string) => void;
  onRawYamlChange: (v: string) => void;
  onLoadFile: (file: File) => void;
}

export function SetupSourceFields({
  profileType,
  subUrl,
  subCron,
  userAgent,
  externalProxy,
  rawYaml,
  onSubUrlChange,
  onSubCronChange,
  onUserAgentChange,
  onExternalProxyChange,
  onRawYamlChange,
  onLoadFile,
}: SetupSourceFieldsProps) {
  const [dragging, setDragging] = useState(false);
  const fileRef = useRef<HTMLInputElement | null>(null);

  if (profileType === 'subscription') {
    return (
      <>
        <Field label="订阅地址（Mihomo / Clash YAML）">
          <Input
            type="url"
            value={subUrl}
            onChange={(e) => onSubUrlChange(e.target.value)}
            placeholder="https://example.com/api/v1/client/subscribe?token=..."
            required
          />
        </Field>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label="自动更新周期">
            <Select value={subCron} onChange={(e) => onSubCronChange(e.target.value)}>
              <option value="">不自动更新</option>
              <option value="*/30 * * * *">每 30 分钟</option>
              <option value="0 */6 * * *">每 6 小时（推荐）</option>
              <option value="0 */12 * * *">每 12 小时</option>
              <option value="0 4 * * *">每天 04:00</option>
            </Select>
          </Field>
          <Field label="User-Agent">
            <Input value={userAgent} onChange={(e) => onUserAgentChange(e.target.value)} />
          </Field>
        </div>
        <Field label="首次拉取外部代理（可选）" hint="仅在容器无法直连订阅源时填写">
          <Input
            value={externalProxy}
            onChange={(e) => onExternalProxyChange(e.target.value)}
            placeholder="http://192.168.1.2:7890"
          />
        </Field>
      </>
    );
  }

  const handleDrop = (e: DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    setDragging(false);
    const file = e.dataTransfer.files?.[0];
    if (file) onLoadFile(file);
  };

  return (
    <Field
      label="Mihomo YAML 配置内容"
      hint="支持直接粘贴或将 .yaml / .yml 文件拖拽至下方输入框"
      actions={
        <>
          <Button size="sm" variant="secondary" onClick={() => fileRef.current?.click()}>
            <Upload className="w-3.5 h-3.5" />
            选择 .yaml 文件
          </Button>
          <input
            ref={fileRef}
            type="file"
            accept=".yaml,.yml,text/yaml,text/plain"
            className="hidden"
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (file) onLoadFile(file);
              e.target.value = '';
            }}
          />
        </>
      }
    >
      <div
        onDragOver={(e) => {
          e.preventDefault();
          setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={handleDrop}
        className={`rounded-md transition-colors ${dragging ? 'ring-2 ring-brand' : ''}`}
      >
        <Textarea
          rows={8}
          className="mono text-xs"
          value={rawYaml}
          onChange={(e) => onRawYamlChange(e.target.value)}
          placeholder={'mixed-port: 7892\nallow-lan: true\nmode: rule\nproxies: []\nrules:\n  - MATCH,DIRECT'}
          required
        />
      </div>
    </Field>
  );
}
