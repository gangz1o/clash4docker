import { Plus, RefreshCw } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { EmptyState } from '@/components/ui/EmptyState';
import { useToast } from '@/context/ToastContext';
import { AutoSwitchEditorDrawer } from '@/features/proxies/AutoSwitchEditorDrawer';
import { AutoSwitchPolicyCard } from '@/features/proxies/AutoSwitchPolicyCard';
import { isAppVisible, subscribeAppVisibility } from '@/lib/appVisibility';
import type { AutoSwitchPolicy, AutoSwitchStatus } from '@/types/autoswitch';

interface AutoSwitchPanelProps {
  backendId: string;
  selectorGroups: string[];
  groupMembersMap: Record<string, string[]>;
  readOnly: boolean;
  onSwitched: () => Promise<void>;
}

export function AutoSwitchPanel({ backendId, selectorGroups, groupMembersMap, readOnly, onSwitched }: AutoSwitchPanelProps) {
  const { push } = useToast();
  const [status, setStatus] = useState<AutoSwitchStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [runningMap, setRunningMap] = useState<Record<string, boolean>>({});
  const [togglingId, setTogglingId] = useState('');
  const [selectingNode, setSelectingNode] = useState('');
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const [drawer, setDrawer] = useState<{ open: boolean; item: AutoSwitchPolicy | null }>({ open: false, item: null });
  const pollInflightRef = useRef(false);

  const load = useCallback(async (silent = false, signal?: AbortSignal) => {
    if (silent && pollInflightRef.current) return;
    if (silent) pollInflightRef.current = true;
    else setLoading(true);
    try {
      const next = await glashApi.getAutoSwitch(signal);
      if (!signal?.aborted) setStatus(next);
    } catch (err) {
      if (!silent && !signal?.aborted) push('err', err instanceof Error ? err.message : '加载智能选路配置失败');
    } finally {
      if (silent) pollInflightRef.current = false;
      else if (!signal?.aborted) setLoading(false);
    }
  }, [push]);

  useEffect(() => {
    const ctrl = new AbortController();
    void load(false, ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  const hasRunning = (status?.runningPolicyIds?.length ?? 0) > 0;
  useEffect(() => {
    if (!hasRunning) return;
    let timer: number | null = null;
    let ctrl: AbortController | null = null;
    const stop = () => {
      if (timer !== null) {
        window.clearInterval(timer);
        timer = null;
      }
      ctrl?.abort();
      ctrl = null;
    };
    const tick = () => {
      if (!isAppVisible() || pollInflightRef.current) return;
      ctrl = new AbortController();
      void load(true, ctrl.signal);
    };
    const start = () => {
      if (timer === null) {
        timer = window.setInterval(tick, 3000);
      }
    };
    if (isAppVisible()) start();
    const unsub = subscribeAppVisibility((vis) => {
      if (vis) {
        tick();
        start();
      } else {
        stop();
      }
    });
    return () => {
      unsub();
      stop();
    };
  }, [hasRunning, load]);

  const handleRun = async (policy: AutoSwitchPolicy, dryRun: boolean) => {
    setRunningMap((prev) => ({ ...prev, [policy.id]: true }));
    try {
      const res = await glashApi.runAutoSwitchPolicy(policy.id, dryRun);
      setExpanded((prev) => ({ ...prev, [policy.id]: true }));
      await load();
      if (res.switched) {
        await onSwitched();
        push('ok', `策略「${policy.name}」已切换至 ${res.state.currentNode}`);
      } else {
        push('info', res.state.lastReason || '评估完成');
      }
    } catch (err) {
      push('err', err instanceof Error ? err.message : '评估失败');
    } finally {
      setRunningMap((prev) => ({ ...prev, [policy.id]: false }));
    }
  };

  const handleQuickToggle = async (policy: AutoSwitchPolicy) => {
    if (readOnly || togglingId) return;
    setTogglingId(policy.id);
    try {
      const res = await glashApi.saveAutoSwitchPolicy({ ...policy, enabled: !policy.enabled });
      setStatus(res.status);
      push('ok', `策略「${policy.name}」已${res.policy.enabled ? '启用' : '停用'}`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '更新状态失败');
    } finally {
      setTogglingId('');
    }
  };

  const handleManualSelect = async (group: string, nodeName: string) => {
    setSelectingNode(nodeName);
    try {
      await mihomoApi.selectProxy(backendId, group, nodeName);
      await Promise.all([onSwitched(), load(true)]);
      push('ok', `${group} → ${nodeName}`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '切换节点失败');
    } finally {
      setSelectingNode('');
    }
  };

  const policies = status?.config.policies ?? [];
  const states = status?.config.states ?? {};

  return (
    <div className="space-y-4">
      <Card className="p-3.5 sm:p-5">
        <CardHeader
          title="智能选路"
          actions={
            <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap shrink-0">
              {!readOnly ? (
                <Button size="sm" variant="primary" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" onClick={() => setDrawer({ open: true, item: null })}>
                  <Plus className="w-3.5 h-3.5 shrink-0" />
                  新建策略
                </Button>
              ) : null}
              <Button size="sm" variant="secondary" className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5" disabled={loading} onClick={() => void load()}>
                <RefreshCw className={`w-3.5 h-3.5 shrink-0 ${loading ? 'animate-spin' : ''}`} />
                刷新
              </Button>
            </div>
          }
        />
        <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar text-xs text-ink-2">
          <Badge variant="pill" size="xs" dot tone={status?.probeEnabled ? 'ok' : 'mute'} className="shrink-0 whitespace-nowrap">
            {status?.probeEnabled ? `隔离探测 :${status.probePort}` : '未启用风控探测'}
          </Badge>
          {hasRunning ? (
            <Badge variant="pill" size="xs" tone="info" dot className="shrink-0 whitespace-nowrap">
              评估运行中
            </Badge>
          ) : null}
        </div>
      </Card>

      {!loading && policies.length === 0 ? (
        <EmptyState title="暂无选路策略" description="选择目标 select 策略组，按延迟与 IP 风控自动择优" />
      ) : null}

      <div className="space-y-3">
        {policies.map((p) => {
          const st = states[p.id];
          const isRunning = Boolean(runningMap[p.id] || status?.runningPolicyIds.includes(p.id));
          const isOpen = expanded[p.id] ?? Boolean(st?.scores?.length);
          return (
            <AutoSwitchPolicyCard
              key={p.id}
              policy={p}
              state={st}
              isRunning={isRunning}
              isOpen={isOpen}
              readOnly={readOnly}
              toggling={togglingId === p.id}
              selectingNode={selectingNode}
              onToggleOpen={(next) => setExpanded((prev) => ({ ...prev, [p.id]: next }))}
              onQuickToggle={() => void handleQuickToggle(p)}
              onRun={(dryRun) => void handleRun(p, dryRun)}
              onEdit={() => setDrawer({ open: true, item: p })}
              onManualSelect={(nodeName) => void handleManualSelect(p.group, nodeName)}
            />
          );
        })}
      </div>

      <AutoSwitchEditorDrawer
        open={drawer.open}
        editing={drawer.item}
        selectorGroups={selectorGroups}
        groupMembersMap={groupMembersMap}
        onClose={() => setDrawer({ open: false, item: null })}
        onSaved={setStatus}
      />
    </div>
  );
}
