import { HardDrive, Plus, RefreshCw, RotateCcw, Save, Trash2 } from 'lucide-react';
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { Field, Input } from '@/components/ui/Field';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { formatBytes, formatRelativeTime } from '@/lib/format';
import type { DeviceAlias, TelemetrySnapshot } from '@/types/ops';

export function LanDevicesPanel() {
  const { overview, refreshAll } = useAppSession();
  const { push } = useToast();
  const [telemetry, setTelemetry] = useState<TelemetrySnapshot | null>(null);
  const [devices, setDevices] = useState<DeviceAlias[]>([]);
  const [ip, setIp] = useState('');
  const [name, setName] = useState('');
  const [target, setTarget] = useState('');
  const [busy, setBusy] = useState(false);
  const [confirmReset, setConfirmReset] = useState(false);

  const readOnly = Boolean(overview?.readOnly);
  const loadCtrlRef = useRef<AbortController | null>(null);

  const loadAll = useCallback(async () => {
    loadCtrlRef.current?.abort();
    const ctrl = new AbortController();
    loadCtrlRef.current = ctrl;
    try {
      const [tel, dev] = await Promise.all([opsApi.getTelemetry(ctrl.signal), opsApi.listDevices(ctrl.signal)]);
      if (ctrl.signal.aborted) return;
      setTelemetry(tel);
      setDevices(dev.items ?? []);
    } catch (err) {
      if (!ctrl.signal.aborted) push('err', err instanceof Error ? err.message : '加载设备与流量统计失败');
    }
  }, [push]);

  useEffect(() => { void loadAll(); return () => { loadCtrlRef.current?.abort(); }; }, [loadAll]);

  const aliasMap = new Map(devices.map((d) => [d.ip, d]));

  const handleSaveDevice = async (e: FormEvent) => {
    e.preventDefault();
    if (!ip.trim()) return;
    setBusy(true);
    try {
      const res = await opsApi.saveDevice({
        ip: ip.trim(),
        name: name.trim() || ip.trim(),
        target: target.trim(),
      });
      setDevices(res.items ?? []);
      setIp('');
      setName('');
      setTarget('');
      await refreshAll();
      push('ok', target.trim() ? '设备备注与 SRC-IP-CIDR 分流规则已生效' : '设备备注已保存');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存设备失败');
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteDevice = async (targetIp: string) => {
    setBusy(true);
    try {
      const res = await opsApi.deleteDevice(targetIp);
      setDevices(res.items ?? []);
      await refreshAll();
      push('ok', '已移除设备备注及关联快捷规则');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '删除失败');
    } finally {
      setBusy(false);
    }
  };

  const handleResetStats = async () => {
    setBusy(true);
    try {
      const next = await opsApi.resetTelemetry();
      setTelemetry(next);
      push('ok', '历史流量统计已归零');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '清空统计失败');
    } finally {
      setBusy(false);
      setConfirmReset(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 md:grid-cols-3 gap-3 sm:gap-4">
        <Card className="p-3.5 sm:p-4">
          <div className="text-xs text-quiet whitespace-nowrap truncate">历史累计下载</div>
          <div className="text-lg font-semibold tabular text-ink mt-1 whitespace-nowrap">
            {formatBytes(telemetry?.totalDownload ?? 0)}
          </div>
        </Card>
        <Card className="p-3.5 sm:p-4">
          <div className="text-xs text-quiet whitespace-nowrap truncate">历史累计上传</div>
          <div className="text-lg font-semibold tabular text-ink mt-1 whitespace-nowrap">
            {formatBytes(telemetry?.totalUpload ?? 0)}
          </div>
        </Card>
        <Card className="col-span-2 md:col-span-1 p-3.5 sm:p-4 flex items-center justify-between gap-2">
          <div className="min-w-0">
            <div className="text-xs text-quiet whitespace-nowrap truncate">已识别局域网终端</div>
            <div className="text-lg font-semibold tabular text-ink mt-1 whitespace-nowrap">
              {telemetry?.topClients.length ?? 0} 台
            </div>
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            <Button
              size="icon-sm"
              variant="ghost"
              aria-label="刷新统计"
              tooltip="刷新"
              onClick={() => void loadAll()}
            >
              <RefreshCw className="w-3.5 h-3.5" />
            </Button>
            {!readOnly ? (
              <Button
                size="icon-sm"
                variant="ghost"
                aria-label="清空统计"
                tooltip="清空统计"
                onClick={() => setConfirmReset(true)}
              >
                <RotateCcw className="w-3.5 h-3.5" />
              </Button>
            ) : null}
          </div>
        </Card>
      </div>

      {!readOnly ? (
        <Card>
          <CardHeader title="设备备注与分流" />
          <form onSubmit={handleSaveDevice} className="grid grid-cols-1 sm:grid-cols-4 gap-3 items-end">
            <Field label="源 IP">
              <Input className="mono text-xs" value={ip} onChange={(e) => setIp(e.target.value)} placeholder="192.168.1.50" required />
            </Field>
            <Field label="设备名">
              <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Apple TV / PS5" />
            </Field>
            <Field label="分流策略（可选）">
              <Input value={target} onChange={(e) => setTarget(e.target.value)} placeholder="DIRECT 或策略组" />
            </Field>
            <Button type="submit" size="sm" variant="primary" disabled={busy}>
              {ip && aliasMap.has(ip) ? <Save className="w-3.5 h-3.5" /> : <Plus className="w-3.5 h-3.5" />}
              保存设备
            </Button>
          </form>
        </Card>
      ) : null}

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <Card>
          <CardHeader title="局域网终端排行" />
          <div className="space-y-2">
            {(telemetry?.topClients ?? []).length === 0 ? (
              <div className="text-xs text-quiet">暂无记录</div>
            ) : (
              (telemetry?.topClients ?? []).map((item) => {
                const dev = aliasMap.get(item.key);
                return (
                  <div
                    key={item.key}
                    onClick={() => {
                      setIp(item.key);
                      setName(dev?.name ?? '');
                      setTarget(dev?.target ?? '');
                    }}
                    className="flex items-center justify-between gap-2 px-3.5 py-2.5 rounded-card bg-well hover:bg-well-hover/70 cursor-pointer text-xs transition-colors"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-1.5 min-w-0">
                        <HardDrive className="w-3.5 h-3.5 text-quiet shrink-0" />
                        <span className="font-medium text-ink truncate min-w-0">{dev?.name || item.key}</span>
                        {dev?.target ? <Badge variant="tag" size="xs" tone="brand" className="shrink-0">{dev.target}</Badge> : null}
                      </div>
                      <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar whitespace-nowrap text-2xs text-quiet mt-0.5 tabular">
                        {dev ? <span className="mono shrink-0">{item.key} ·</span> : null}
                        <span className="shrink-0">{item.connections} 连接 · {formatRelativeTime(item.lastSeen)}</span>
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5 shrink-0 tabular whitespace-nowrap">
                      <span className="font-medium text-ink">{formatBytes(item.upload + item.download)}</span>
                      {dev && !readOnly ? (
                        <Button
                          size="icon-sm"
                          variant="ghost"
                          aria-label="删除设备备注"
                          onClick={(ev) => {
                            ev.stopPropagation();
                            void handleDeleteDevice(item.key);
                          }}
                        >
                          <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
                        </Button>
                      ) : null}
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </Card>

        <Card>
          <CardHeader title="节点与规则排行" />
          <div className="space-y-4">
            <div className="space-y-1.5">
              <div className="text-2xs font-medium text-quiet">热门出口节点</div>
              {(telemetry?.topProxies ?? []).slice(0, 6).map((p) => (
                <div key={p.key} className="flex items-center justify-between gap-2 px-3 py-2 rounded-card bg-well text-xs">
                  <span className="text-ink truncate min-w-0">{p.key}</span>
                  <span className="tabular text-ink-2 shrink-0">{formatBytes(p.upload + p.download)}</span>
                </div>
              ))}
            </div>
            <div className="space-y-1.5">
              <div className="text-2xs font-medium text-quiet">热门命中规则</div>
              {(telemetry?.topRules ?? []).slice(0, 6).map((r) => (
                <div key={r.key} className="flex items-center justify-between gap-2 px-3 py-2 rounded-card bg-well text-xs">
                  <span className="mono text-ink truncate min-w-0">{r.key}</span>
                  <span className="tabular text-ink-2 shrink-0">{formatBytes(r.upload + r.download)}</span>
                </div>
              ))}
            </div>
          </div>
        </Card>
      </div>

      <ConfirmDialog
        open={confirmReset}
        title="清空历史统计？"
        description="清空全部历史流量与终端排行，无法撤销。"
        confirmText="确认清空"
        tone="danger"
        busy={busy}
        onCancel={() => setConfirmReset(false)}
        onConfirm={() => void handleResetStats()}
      />
    </div>
  );
}
