import { Suspense, lazy, useCallback, useEffect, useMemo, useState } from 'react';
import { glashApi } from '@/api/glash';
import { homeApi } from '@/api/home';
import { Card } from '@/components/ui/Card';
import { Skeleton } from '@/components/ui/Skeleton';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import { HomeAccessCard } from '@/features/settings/HomeAccessCard';
import { HomeEndpointsCard } from '@/features/settings/HomeEndpointsCard';
import {
  normalizeHomeGatewayStatus,
  useRelayConnectPoll,
} from '@/features/settings/homeGatewayHelpers';
import { HomeRelayCard } from '@/features/settings/HomeRelayCard';
import { HomeTailscaleCard } from '@/features/settings/HomeTailscaleCard';
import type { HomeEndpoint, HomeGatewayStatus, HomeRelayConfig, HomeTailscaleConfig } from '@/types/home';

const LazyEndpointDrawer = lazy(() =>
  import('@/features/settings/HomeEndpointDrawer').then((m) => ({ default: m.HomeEndpointDrawer })),
);
const LazyExportDrawer = lazy(() =>
  import('@/features/settings/HomeExportDrawer').then((m) => ({ default: m.HomeExportDrawer })),
);

interface HomeGatewayPanelProps {
  readOnly: boolean;
}

export function HomeGatewayPanel({ readOnly }: HomeGatewayPanelProps) {
  const { push } = useToast();
  const confirm = useConfirm();
  const [status, setStatus] = useState<HomeGatewayStatus | null>(null);
  const [groupNames, setGroupNames] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);
  const [probing, setProbing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [publicHost, setPublicHost] = useState('');
  const [publicIpv6, setPublicIpv6] = useState('');
  const [editor, setEditor] = useState<{ open: boolean; item: HomeEndpoint | null; mounted?: boolean }>({ open: false, item: null });
  const [exporter, setExporter] = useState<{ open: boolean; item: HomeEndpoint | null; mounted?: boolean }>({ open: false, item: null });

  const syncFromStatus = useCallback((raw: HomeGatewayStatus, syncHosts = true) => {
    const normalized = normalizeHomeGatewayStatus(raw);
    setStatus(normalized);
    if (syncHosts) {
      setPublicHost(normalized.config.publicHost ?? '');
      setPublicIpv6(normalized.config.publicIpv6Host ?? '');
    }
  }, []);

  const load = useCallback(async (refresh = false) => {
    if (refresh) setProbing(true); else setLoading(true);
    try {
      const [st, inv] = await Promise.all([
        homeApi.getStatus(refresh),
        glashApi.getInventory().catch(() => null),
      ]);
      syncFromStatus(st);
      if (inv?.groups) setGroupNames(inv.groups.map((g) => g.name));
      if (refresh) push('ok', '已刷新公网 IP、Tailscale 与中继状态');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '加载回家网关失败');
    } finally {
      setLoading(false);
      setProbing(false);
    }
  }, [push, syncFromStatus]);

  useEffect(() => { void load(false); }, [load]);

  const onRelayPollStatus = useCallback(
    (st: HomeGatewayStatus) => syncFromStatus(st, false),
    [syncFromStatus],
  );
  useRelayConnectPoll(status?.relay.state === 'connecting', onRelayPollStatus);

  const runMutation = async (fn: () => Promise<HomeGatewayStatus>, okMsg: string): Promise<boolean> => {
    setSaving(true);
    try {
      const next = await fn();
      syncFromStatus(next);
      push('ok', okMsg);
      return true;
    } catch (err) {
      push('err', err instanceof Error ? err.message : '操作失败');
      return false;
    } finally {
      setSaving(false);
    }
  };

  const handleDeleteEndpoint = async (ep: HomeEndpoint) => {
    const ok = await confirm({
      title: `删除回家入口「${ep.name}」？`,
      description: '将从 Mihomo 运行配置移除该监听端口并清理关联中继映射。',
      confirmText: '确认删除',
      tone: 'danger',
    });
    if (!ok) return;
    await runMutation(() => homeApi.deleteEndpoint(ep.id), `已删除「${ep.name}」`);
  };

  const handleRotateEndpoint = async (ep: HomeEndpoint) => {
    const ok = await confirm({
      title: `轮换「${ep.name}」的密钥与证书？`,
      description: '旧密钥将立即失效，已导入手机的节点需重新扫码或更新凭证。',
      confirmText: '立即轮换',
      tone: 'warn',
    });
    if (!ok) return;
    await runMutation(() => homeApi.rotateEndpoint(ep.id), `已轮换「${ep.name}」凭证`);
  };

  const relayPortByEp = useMemo(
    () => new Map((status?.config?.relay?.mappings ?? []).map((m) => [m.endpointId, m.remotePort])),
    [status?.config?.relay?.mappings],
  );

  if (loading && !status) {
    return <Card className="p-6 space-y-3"><Skeleton className="h-5 w-40" /><Skeleton className="h-28 w-full" /></Card>;
  }
  if (!status) return null;

  const hostsDirty =
    publicHost.trim() !== (status.config.publicHost ?? '') ||
    publicIpv6.trim() !== (status.config.publicIpv6Host ?? '');
  const enabledCount = (status.config.endpoints ?? []).filter((e) => e.enabled).length;

  return (
    <div className="space-y-4">
      <HomeAccessCard
        status={status}
        enabledCount={enabledCount}
        publicHost={publicHost}
        publicIpv6={publicIpv6}
        hostsDirty={hostsDirty}
        readOnly={readOnly}
        probing={probing}
        saving={saving}
        onChangePublicHost={setPublicHost}
        onChangePublicIpv6={setPublicIpv6}
        onProbe={() => void load(true)}
        onSaveHosts={() => void runMutation(
          () => homeApi.saveConfig({ ...status.config, publicHost, publicIpv6Host: publicIpv6 }),
          '访问地址已保存',
        )}
      />

      <HomeEndpointsCard
        endpoints={status.config.endpoints}
        relayPortByEp={relayPortByEp}
        readOnly={readOnly}
        saving={saving}
        onCreate={() => setEditor({ open: true, item: null, mounted: true })}
        onEdit={(ep) => setEditor({ open: true, item: ep, mounted: true })}
        onExport={(ep) => setExporter({ open: true, item: ep, mounted: true })}
        onToggle={(ep, v) => void runMutation(() => homeApi.toggleEndpoint(ep.id, v), v ? `已启用「${ep.name}」` : `已停用「${ep.name}」`)}
        onRotate={(ep) => void handleRotateEndpoint(ep)}
        onDelete={(ep) => void handleDeleteEndpoint(ep)}
      />

      <HomeTailscaleCard
        config={status.config}
        status={status.tailscale}
        commands={status.tailscaleCommands}
        detectedSubnets={status.detectedLanSubnets}
        readOnly={readOnly}
        saving={saving}
        onSaveTailscale={async (ts: HomeTailscaleConfig) => {
          await runMutation(() => homeApi.saveConfig({ ...status.config, tailscale: ts }), 'Tailscale 设置已生效');
        }}
      />

      <HomeRelayCard
        config={status.config}
        status={status.relay}
        commands={status.relayCommands}
        readOnly={readOnly}
        saving={saving}
        onSaveRelay={async (relay: HomeRelayConfig) => {
          await runMutation(() => homeApi.saveConfig({ ...status.config, relay }), '中继穿透设置已生效');
        }}
        onRotateToken={async () => {
          await runMutation(() => homeApi.rotateRelayToken(), '中继令牌已轮换');
        }}
      />

      {editor.mounted ? (
        <Suspense fallback={null}>
          <LazyEndpointDrawer
            open={editor.open}
            initial={editor.item}
            groupNames={groupNames}
            saving={saving}
            onClose={() => setEditor((p) => ({ ...p, open: false }))}
            onSubmit={async (ep) => {
              const ok = await runMutation(() => homeApi.saveEndpoint(ep), '回家入口已保存并生效');
              if (ok) setEditor((p) => ({ ...p, open: false }));
            }}
          />
        </Suspense>
      ) : null}

      {exporter.mounted ? (
        <Suspense fallback={null}>
          <LazyExportDrawer
            open={exporter.open}
            endpoint={exporter.item}
            onClose={() => setExporter((p) => ({ ...p, open: false }))}
          />
        </Suspense>
      ) : null}
    </div>
  );
}
