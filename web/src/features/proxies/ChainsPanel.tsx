import { AlertTriangle, ArrowRight, Pencil, Plus, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { DelayPill } from '@/components/ui/DelayPill';
import { EmptyState } from '@/components/ui/EmptyState';
import { Switch } from '@/components/ui/Switch';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import { hopModeLabel, hopSummaryText } from '@/features/proxies/chainHelpers';
import { latestNodeHistoryDelay } from '@/lib/proxyHistory';
import type { ChainStatusItem, ProxyChain } from '@/types/chains';
import type { Inventory } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';

interface ChainsPanelProps {
  chains: ChainStatusItem[];
  allProxies: Record<string, ProxyNode>;
  delays: Record<string, number>;
  testUrl?: string;
  testingNodes: Record<string, boolean>;
  canEdit: boolean;
  onCreate: () => void;
  onEdit: (chain: ProxyChain) => void;
  onTestNode: (name: string) => void;
  onUpdated: (items: ChainStatusItem[], inv: Inventory) => Promise<void>;
}

export function ChainsPanel({
  chains,
  allProxies,
  delays,
  testUrl,
  testingNodes,
  canEdit,
  onCreate,
  onEdit,
  onTestNode,
  onUpdated,
}: ChainsPanelProps) {
  const confirm = useConfirm();
  const { push } = useToast();
  const [busyId, setBusyId] = useState('');

  const handleToggle = async (item: ChainStatusItem, nextEnabled: boolean) => {
    setBusyId(item.chain.id);
    try {
      const res = await opsApi.toggleChain(item.chain.id, nextEnabled);
      await onUpdated(res.items, res.inventory);
      push('ok', nextEnabled ? `已启用链式代理「${item.chain.name}」` : `已停用链式代理「${item.chain.name}」`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '切换链式代理状态失败');
    } finally {
      setBusyId('');
    }
  };

  const handleDelete = async (item: ChainStatusItem) => {
    const ok = await confirm({
      title: `删除链式代理「${item.chain.name}」？`,
      description: '将从运行态移除该链生成的出口节点，不影响原始节点或订阅。',
      confirmText: '确认删除',
      cancelText: '取消',
      tone: 'danger',
    });
    if (!ok) return;
    setBusyId(item.chain.id);
    try {
      const res = await opsApi.deleteChain(item.chain.id);
      await onUpdated(res.items, res.inventory);
      push('ok', `已删除链式代理「${item.chain.name}」`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '删除失败');
    } finally {
      setBusyId('');
    }
  };

  if (chains.length === 0) {
    return (
      <EmptyState
        title="暂无链式代理"
        description="串联策略组与住宅 IP 或自建节点，生成独立可分流出口"
        action={
          canEdit ? (
            <Button size="sm" variant="primary" onClick={onCreate}>
              <Plus className="w-3.5 h-3.5" />
              新增链路
            </Button>
          ) : undefined
        }
      />
    );
  }

  return (
    <div className="space-y-3">
      {chains.map((item) => {
        const { chain } = item;
        const rt = allProxies[chain.name];
        const lastHist = latestNodeHistoryDelay(rt, testUrl);
        const delay = delays[chain.name] !== undefined ? delays[chain.name] : lastHist;
        const isTesting = Boolean(testingNodes[chain.name]);
        const hasRelay = chain.relay.mode !== 'none';
        const isBusy = busyId === chain.id;

        const statusBadge =
          item.status === 'active' ? (
            <Badge variant="pill" size="xs" dot tone="ok" className="shrink-0 whitespace-nowrap">运行中</Badge>
          ) : item.status === 'degraded' ? (
            <Badge variant="pill" size="xs" dot tone="err" className="shrink-0 whitespace-nowrap">已降级</Badge>
          ) : (
            <Badge variant="pill" size="xs" tone="mute" className="shrink-0 whitespace-nowrap">已停用</Badge>
          );

        return (
          <Card key={chain.id} className="p-3.5 sm:p-4 space-y-2.5 sm:space-y-3">
            <div className="flex items-center justify-between gap-2 flex-nowrap">
              <div className="flex items-center gap-2 min-w-0 flex-1 flex-nowrap">
                {canEdit ? (
                  <Switch
                    checked={chain.enabled}
                    disabled={isBusy}
                    onChange={(v) => void handleToggle(item, v)}
                    aria-label={`启停链式代理 ${chain.name}`}
                  />
                ) : null}
                <h3 className="text-sm font-semibold text-ink m-0 truncate min-w-0">{chain.name}</h3>
                <span className="hidden sm:inline-flex items-center gap-2 shrink-0">
                  {statusBadge}
                  {chain.note ? <span className="text-xs text-quiet truncate max-w-[240px]">{chain.note}</span> : null}
                </span>
              </div>

              <div className="flex items-center gap-1 sm:gap-1.5 shrink-0 flex-nowrap">
                {item.status === 'active' ? (
                  <DelayPill
                    delay={delay}
                    testing={isTesting}
                    className="shrink-0"
                    onClick={() => onTestNode(chain.name)}
                  />
                ) : null}
                {canEdit ? (
                  <>
                    <Button size="icon-sm" variant="ghost" className="h-7 w-7 sm:h-8 sm:w-8 shrink-0" disabled={isBusy} tooltip="编辑链式代理" aria-label="编辑链式代理" onClick={() => onEdit(chain)}>
                      <Pencil className="w-3.5 h-3.5" />
                    </Button>
                    <Button size="icon-sm" variant="danger" className="h-7 w-7 sm:h-8 sm:w-8 shrink-0" disabled={isBusy} tooltip="删除链式代理" aria-label="删除链式代理" onClick={() => void handleDelete(item)}>
                      <Trash2 className="w-3.5 h-3.5" />
                    </Button>
                  </>
                ) : null}
              </div>
            </div>

            <div className="flex items-center gap-2 min-w-0 sm:hidden">
              {statusBadge}
              {chain.note ? <span className="text-xs text-quiet truncate min-w-0 flex-1">{chain.note}</span> : null}
            </div>

            <div className="grid grid-cols-1 md:grid-cols-[1fr_auto_1fr_auto_1fr] items-center gap-2">
              <div className="p-3 rounded-card bg-well min-w-0">
                <div className="flex items-center justify-between gap-2 flex-nowrap text-2xs text-quiet mb-1">
                  <span className="whitespace-nowrap shrink-0">入口</span>
                  <Badge variant="tag" size="xs" tone="info" className="shrink-0 whitespace-nowrap">
                    {chain.entry.mode === 'existing' && item.resolvedEntry?.startsWith('策略组 · ')
                      ? '策略组'
                      : hopModeLabel(chain.entry.mode)}
                  </Badge>
                </div>
                <div className="text-xs font-medium text-ink break-words md:truncate">
                  {hopSummaryText(chain.entry, item.resolvedEntry)}
                </div>
              </div>

              <ArrowRight className="w-4 h-4 text-quiet hidden md:block shrink-0" />

              <div className={`p-3 rounded-card min-w-0 ${hasRelay ? 'bg-well' : 'bg-well/45 opacity-75'}`}>
                <div className="flex items-center justify-between gap-2 flex-nowrap text-2xs text-quiet mb-1">
                  <span className="whitespace-nowrap shrink-0">中转</span>
                  <Badge variant="tag" size="xs" tone={hasRelay ? 'warn' : 'mute'} className="shrink-0 whitespace-nowrap">{hopModeLabel(chain.relay.mode)}</Badge>
                </div>
                <div className={`text-xs break-words md:truncate ${hasRelay ? 'font-medium text-ink' : 'text-quiet'}`}>
                  {hasRelay ? hopSummaryText(chain.relay, item.resolvedRelay) : '跳过（直连出口）'}
                </div>
              </div>

              <ArrowRight className="w-4 h-4 text-quiet hidden md:block shrink-0" />

              <div className="p-3 rounded-card bg-well min-w-0">
                <div className="flex items-center justify-between gap-2 flex-nowrap text-2xs text-quiet mb-1">
                  <span className="whitespace-nowrap shrink-0">出口</span>
                  <Badge variant="tag" size="xs" tone="ok" className="shrink-0 whitespace-nowrap">{hopModeLabel(chain.exit.mode)}</Badge>
                </div>
                <div className="text-xs font-medium text-ink break-words md:truncate">
                  {hopSummaryText(chain.exit, item.resolvedExit)}
                </div>
              </div>
            </div>

            {item.issue ? (
              <div className="flex items-start gap-2 text-xs px-3.5 py-2.5 rounded-card bg-st-err-bg text-st-err-tx">
                <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                <span>{item.issue}（已跳过，请编辑修复）</span>
              </div>
            ) : null}

            {item.warnings && item.warnings.length > 0 ? (
              <div className="space-y-1.5">
                {item.warnings.map((w, idx) => (
                  <div key={idx} className="text-xs px-3.5 py-2 rounded-card bg-st-warn-bg text-st-warn-tx">
                    {w}
                  </div>
                ))}
              </div>
            ) : null}

            <div className="flex items-center gap-1.5 text-xs text-quiet pt-0.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
              <span className="whitespace-nowrap shrink-0">策略组</span>
              {chain.addToGroups && chain.addToGroups.length > 0 ? (
                chain.addToGroups.map((g) => (
                  <Badge key={g} variant="tag" size="xs" tone="mute" className="shrink-0 whitespace-nowrap">
                    {g}
                  </Badge>
                ))
              ) : (
                <span className="whitespace-nowrap shrink-0">未加入</span>
              )}
            </div>
          </Card>
        );
      })}
    </div>
  );
}
