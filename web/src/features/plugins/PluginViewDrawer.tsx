import { Play, RefreshCw } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { pluginsApi } from '@/api/plugins';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { Skeleton } from '@/components/ui/Skeleton';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/Table';
import { useToast } from '@/context/ToastContext';
import { formatDateTime } from '@/features/plugins/pluginMeta';
import type { InstalledPlugin, ViewSpec } from '@/types/plugins';

interface PluginViewDrawerProps {
  plugin: InstalledPlugin | null;
  readOnly: boolean;
  onClose: () => void;
}

const BADGE_MAP: Record<string, BadgeTone> = {
  ok: 'ok',
  info: 'info',
  warn: 'warn',
  err: 'err',
  muted: 'mute',
  neutral: 'mute',
};

const ALERT_CLASS: Record<string, string> = {
  ok: 'border-st-ok-bd bg-st-ok-bg text-st-ok-tx',
  warn: 'border-st-warn-bd bg-st-warn-bg text-st-warn-tx',
  err: 'border-st-err-bd bg-st-err-bg text-st-err-tx',
  info: 'border-st-info-bd bg-st-info-bg text-st-info-tx',
};

export function PluginViewDrawer({ plugin, readOnly, onClose }: PluginViewDrawerProps) {
  const { push } = useToast();
  const [view, setView] = useState<ViewSpec | null>(null);
  const [loading, setLoading] = useState(false);
  const [runningAction, setRunningAction] = useState<string | null>(null);
  const [errMsg, setErrMsg] = useState('');

  const loadView = useCallback(async () => {
    if (!plugin) return;
    setLoading(true);
    setErrMsg('');
    try {
      const res = await pluginsApi.getView(plugin.id);
      setView(res);
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : '加载状态页失败');
    } finally {
      setLoading(false);
    }
  }, [plugin]);

  useEffect(() => {
    if (plugin) {
      void loadView();
    } else {
      setView(null);
    }
  }, [plugin, loadView]);

  const runAction = async (actionId: string, label: string) => {
    if (!plugin) return;
    setRunningAction(actionId);
    try {
      const res = await pluginsApi.executeAction(plugin.id, actionId);
      push('ok', res.message || `「${label}」执行完成`);
      await loadView();
    } catch (err) {
      push('err', err instanceof Error ? err.message : `执行「${label}」失败`);
    } finally {
      setRunningAction(null);
    }
  };

  return (
    <InspectorDrawer
      open={plugin !== null}
      title={plugin ? `${plugin.manifest.name} · 状态面板` : '状态面板'}
      subtitle={view?.updatedAt ? `数据更新时间：${formatDateTime(view.updatedAt)}` : undefined}
      onClose={onClose}
      footer={
        <>
          <Button size="sm" variant="secondary" disabled={loading} onClick={() => void loadView()}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </Button>
          {(view?.actions ?? plugin?.manifest.actions ?? []).map((act) => (
            <Button
              key={act.id}
              size="sm"
              variant="primary"
              disabled={runningAction !== null || readOnly}
              onClick={() => void runAction(act.id, act.label)}
            >
              <Play className="w-3.5 h-3.5" />
              {runningAction === act.id ? '执行中...' : act.label}
            </Button>
          ))}
        </>
      }
    >
      {loading && !view ? (
        <div className="space-y-3">
          <div className="grid grid-cols-2 gap-2.5">
            <Skeleton className="h-16" />
            <Skeleton className="h-16" />
          </div>
          <Skeleton className="h-40 w-full" />
        </div>
      ) : errMsg ? (
        <div className="rounded-md border border-st-err-bd bg-st-err-bg text-st-err-tx p-3 text-xs">
          {errMsg}
        </div>
      ) : view ? (
        <div className="space-y-4">
          {(view.summary?.length ?? 0) > 0 ? (
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-2.5">
              {view.summary!.map((stat, idx) => (
                <Card key={idx} className="p-3 space-y-1">
                  <div className="text-2xs text-quiet truncate">{stat.label}</div>
                  <div className="text-md font-semibold text-ink tabular">{stat.value}</div>
                  {stat.hint ? <div className="text-2xs text-quiet truncate">{stat.hint}</div> : null}
                </Card>
              ))}
            </div>
          ) : null}

          {(view.alerts?.length ?? 0) > 0 ? (
            <div className="space-y-2">
              {view.alerts!.map((al, idx) => (
                <div
                  key={idx}
                  className={`rounded-md border px-3 py-2 text-xs ${ALERT_CLASS[al.tone ?? 'info'] ?? ALERT_CLASS.info}`}
                >
                  {al.text}
                </div>
              ))}
            </div>
          ) : null}

          {(view.tables?.length ?? 0) > 0 ? (
            <div className="space-y-4">
              {view.tables!.map((tbl, ti) => (
                <div key={ti} className="space-y-1.5">
                  {tbl.title ? <div className="text-xs font-semibold text-ink">{tbl.title}</div> : null}
                  <div className="rounded-md border border-line overflow-hidden">
                    <Table>
                      <TableHeader>
                        <TableRow>
                          {tbl.columns.map((col, ci) => (
                            <TableHead key={ci} className="whitespace-nowrap">{col}</TableHead>
                          ))}
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {tbl.rows.length === 0 ? (
                          <TableRow>
                            <TableCell colSpan={tbl.columns.length} className="text-center text-xs text-quiet py-6">
                              暂无检测记录，请点击底部按钮运行一次
                            </TableCell>
                          </TableRow>
                        ) : (
                          tbl.rows.map((row, ri) => (
                            <TableRow key={ri}>
                              {row.map((cell, ci) => (
                                <TableCell key={ci} className={`whitespace-nowrap ${cell.mono ? 'mono text-xs' : 'text-xs'}`}>
                                  {cell.badge ? (
                                    <Badge tone={BADGE_MAP[cell.badge] ?? 'mute'} size="xs">
                                      {cell.text}
                                    </Badge>
                                  ) : (
                                    cell.text
                                  )}
                                </TableCell>
                              ))}
                            </TableRow>
                          ))
                        )}
                      </TableBody>
                    </Table>
                  </div>
                </div>
              ))}
            </div>
          ) : null}
        </div>
      ) : null}
    </InspectorDrawer>
  );
}
