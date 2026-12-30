import { ChevronDown, Copy, Plus, Server, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@/components/ui/Collapsible';
import { Input, Select } from '@/components/ui/Field';
import type { HomeEndpoint, HomeRelayMapping } from '@/types/home';

interface HomeRelayMappingsProps {
  endpoints?: HomeEndpoint[];
  mappings?: HomeRelayMapping[];
  commands?: Record<string, string>;
  readOnly: boolean;
  onChangeMappings: (next: HomeRelayMapping[]) => void;
  onCopy: (text: string, label: string) => void;
}

export function HomeRelayMappings({
  endpoints,
  mappings,
  commands,
  readOnly,
  onChangeMappings,
  onCopy,
}: HomeRelayMappingsProps) {
  const [cmdOpen, setCmdOpen] = useState(false);
  const safeEndpoints = endpoints ?? [];
  const safeMappings = mappings ?? [];
  const safeCommands = commands ?? {};
  const unmapped = safeEndpoints.filter((ep) => !safeMappings.some((m) => m.endpointId === ep.id));

  const addMapping = () => {
    const first = unmapped[0];
    if (!first) return;
    onChangeMappings([...safeMappings, { endpointId: first.id, remotePort: 20000 + (first.port % 9000) }]);
  };

  const updateMapping = (idx: number, patch: Partial<HomeRelayMapping>) => {
    onChangeMappings(safeMappings.map((m, i) => (i === idx ? { ...m, ...patch } : m)));
  };

  const removeMapping = (idx: number) => {
    onChangeMappings(safeMappings.filter((_, i) => i !== idx));
  };

  return (
    <div className="space-y-3">
      <div className="space-y-2">
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs font-medium text-ink">端口映射（本地回家入口 → VPS 公网端口）</span>
          {!readOnly ? (
            <Button size="xs" variant="secondary" disabled={unmapped.length === 0} onClick={addMapping}>
              <Plus className="w-3.5 h-3.5" />添加映射
            </Button>
          ) : null}
        </div>
        {safeMappings.length === 0 ? (
          <div className="text-xs text-quiet rounded-card bg-well px-3.5 py-2.5">
            {safeEndpoints.length === 0
              ? '请先在上方 A 区创建一个回家入口，再将其映射到 VPS 端口。'
              : '尚未添加端口映射，点击「添加映射」将回家入口暴露到 VPS 公网端口。'}
          </div>
        ) : (
          <div className="space-y-2">
            {safeMappings.map((m, idx) => (
              <div key={`${m.endpointId}-${idx}`} className="flex flex-col sm:flex-row sm:items-center gap-2 rounded-card bg-well p-2.5">
                <div className="flex-1 min-w-0">
                  <Select
                    disabled={readOnly}
                    value={m.endpointId}
                    onChange={(e) => updateMapping(idx, { endpointId: e.target.value })}
                    options={safeEndpoints.map((ep) => ({
                      value: ep.id,
                      label: `${ep.name} (${ep.protocol}:${ep.port})`,
                    }))}
                  />
                </div>
                <div className="flex items-center gap-2 flex-nowrap shrink-0">
                  <span className="text-xs text-quiet whitespace-nowrap shrink-0">→ VPS 端口</span>
                  <div className="w-24 sm:w-28 shrink-0">
                    <Input
                      disabled={readOnly}
                      type="number"
                      min={1}
                      max={65535}
                      value={m.remotePort || ''}
                      onChange={(e) => updateMapping(idx, { remotePort: Number(e.target.value) || 0 })}
                      className="mono"
                    />
                  </div>
                  {!readOnly ? (
                    <Button size="icon-sm" variant="ghost" aria-label="删除映射" onClick={() => removeMapping(idx)}>
                      <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
                    </Button>
                  ) : null}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      <Collapsible open={cmdOpen} onOpenChange={setCmdOpen}>
        <CollapsibleTrigger className="w-full flex items-center justify-between gap-2 rounded-card bg-well px-3.5 py-2 text-xs font-medium text-ink-2 hover:text-ink transition-colors cursor-pointer">
          <span>VPS 中继服务端一键启动命令</span>
          <ChevronDown className={`w-3.5 h-3.5 transition-transform ${cmdOpen ? 'rotate-180' : ''}`} />
        </CollapsibleTrigger>
        <CollapsiblePanel>
          <div className="space-y-2.5 pt-2.5">
            {[
              { key: 'docker', title: 'Docker 一键运行（复用 glash 官方镜像）' },
              { key: 'cli', title: '独立轻量二进制（glash-relay）' },
            ].map((item) => {
              const cmd = safeCommands[item.key];
              if (!cmd) return null;
              return (
                <div key={item.key} className="rounded-card bg-well p-3 space-y-1.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-medium text-ink inline-flex items-center gap-1.5">
                      <Server className="w-3.5 h-3.5 text-quiet" />{item.title}
                    </span>
                    <Button size="xs" variant="secondary" onClick={() => onCopy(cmd, item.title)}>
                      <Copy className="w-3 h-3" />复制
                    </Button>
                  </div>
                  <pre className="text-2xs mono text-ink-2 whitespace-pre-wrap break-all m-0">{cmd}</pre>
                </div>
              );
            })}
          </div>
        </CollapsiblePanel>
      </Collapsible>
    </div>
  );
}
