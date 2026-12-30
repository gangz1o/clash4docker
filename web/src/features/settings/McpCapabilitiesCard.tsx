import { ChevronDown, ChevronRight, RefreshCw } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { opsApi } from '@/api/ops';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@/components/ui/Collapsible';
import { formatRelativeTime } from '@/lib/format';
import type { MCPAccessMode, MCPInfoSummary, MCPSettings } from '@/types/ops';

function tierBadgeTone(tier: MCPAccessMode): BadgeTone {
  if (tier === 'full') return 'warn';
  if (tier === 'standard') return 'info';
  return 'ok';
}

function tierLabel(tier: MCPAccessMode): string {
  if (tier === 'full') return '完全控制';
  if (tier === 'standard') return '标准运维';
  return '只读';
}

interface McpCapabilitiesCardProps {
  savedMcp: MCPSettings;
  refreshSignal: number;
  onInfoLoaded?: (info: MCPInfoSummary) => void;
}

export function McpCapabilitiesCard({
  savedMcp,
  refreshSignal,
  onInfoLoaded,
}: McpCapabilitiesCardProps) {
  const [info, setInfo] = useState<MCPInfoSummary | null>(null);
  const [loadingInfo, setLoadingInfo] = useState(false);
  const [toolsOpen, setToolsOpen] = useState(false);
  const [eventsOpen, setEventsOpen] = useState(false);

  const savedFingerprint = `${savedMcp.enabled}|${savedMcp.accessMode}|${savedMcp.exposePlugins}|${savedMcp.token}`;

  const fetchInfo = useCallback(async () => {
    setLoadingInfo(true);
    try {
      const data = await opsApi.getMcpInfo();
      setInfo(data);
      onInfoLoaded?.(data);
    } catch {
      // ignore transient load failure
    } finally {
      setLoadingInfo(false);
    }
  }, [onInfoLoaded]);

  useEffect(() => {
    let cancelled = false;
    setLoadingInfo(true);
    opsApi
      .getMcpInfo()
      .then((data) => {
        if (cancelled) return;
        setInfo(data);
        onInfoLoaded?.(data);
      })
      .catch(() => {
        // ignore transient load failure
      })
      .finally(() => {
        if (!cancelled) setLoadingInfo(false);
      });
    return () => {
      cancelled = true;
    };
  }, [refreshSignal, savedFingerprint, onInfoLoaded]);

  return (
    <Card>
      <CardHeader
        title="开放能力与审计"
        actions={
          <Button size="xs" variant="secondary" disabled={loadingInfo} onClick={() => void fetchInfo()}>
            <RefreshCw className={`w-3.5 h-3.5 ${loadingInfo ? 'animate-spin' : ''}`} />
            刷新
          </Button>
        }
      />

      {info ? (
        <div className="space-y-3">
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
            <Badge tone={info.enabled ? 'ok' : 'mute'} dot className="whitespace-nowrap shrink-0">
              {info.enabled ? '已就绪' : '未启用'}
            </Badge>
            <Badge tone="info" className="whitespace-nowrap shrink-0">工具 {info.toolCount}</Badge>
            <Badge tone="ai" className="whitespace-nowrap shrink-0">模板 {info.promptCount}</Badge>
            <Badge tone="mute" className="whitespace-nowrap shrink-0">资源 {info.resourceCount}</Badge>
            <Badge tone="mute" className="whitespace-nowrap shrink-0">会话 {info.activeSessions}</Badge>
          </div>

          <Collapsible open={toolsOpen} onOpenChange={setToolsOpen}>
            <CollapsibleTrigger className="w-full flex items-center justify-between px-3.5 py-2.5 rounded-card bg-well hover:bg-well-hover text-xs font-medium text-ink cursor-pointer transition-colors">
              <span>工具清单（{info.tools.length}）</span>
              {toolsOpen ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
            </CollapsibleTrigger>
            <CollapsiblePanel className="pt-2">
              <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                {info.tools.map((t) => (
                  <div
                    key={t.name}
                    className="px-3.5 py-2.5 rounded-card bg-well flex items-start justify-between gap-2"
                  >
                    <div className="min-w-0">
                      <div className="text-xs font-medium mono text-ink break-all">{t.name}</div>
                      <div className="text-xs text-quiet mt-0.5 leading-relaxed">{t.description}</div>
                    </div>
                    <div className="flex items-center gap-1 shrink-0">
                      {t.plugin ? <Badge size="xs" tone="ai">插件</Badge> : null}
                      <Badge size="xs" tone={tierBadgeTone(t.tier)}>{tierLabel(t.tier)}</Badge>
                    </div>
                  </div>
                ))}
              </div>
            </CollapsiblePanel>
          </Collapsible>

          <Collapsible open={eventsOpen} onOpenChange={setEventsOpen}>
            <CollapsibleTrigger className="w-full flex items-center justify-between px-3.5 py-2.5 rounded-card bg-well hover:bg-well-hover text-xs font-medium text-ink cursor-pointer transition-colors">
              <span>审计记录（{info.recentEvents.length}）</span>
              {eventsOpen ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
            </CollapsibleTrigger>
            <CollapsiblePanel className="pt-2">
              {info.recentEvents.length === 0 ? (
                <div className="rounded-card bg-well px-3.5 py-3 text-xs text-quiet">暂无调用记录</div>
              ) : (
                <div className="space-y-1.5">
                  {info.recentEvents.map((evt, idx) => (
                    <div
                      key={`${evt.time}-${idx}`}
                      className="px-3.5 py-2.5 rounded-card bg-well flex items-center justify-between gap-2 text-xs"
                    >
                      <span className="text-ink min-w-0 truncate">{evt.message}</span>
                      <span className="text-quiet mono shrink-0">{formatRelativeTime(evt.time)}</span>
                    </div>
                  ))}
                </div>
              )}
            </CollapsiblePanel>
          </Collapsible>
        </div>
      ) : (
        <div className="text-xs text-quiet">加载中...</div>
      )}
    </Card>
  );
}
