import { useEffect, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Field, Input, LinesTextarea, Select } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Switch } from '@/components/ui/Switch';
import { HomeProtocolFields } from '@/features/settings/HomeProtocolFields';
import type { HomeEndpoint, HomeProtocol, HomeRouteMode } from '@/types/home';

const PROTOCOLS: { value: HomeProtocol; label: string }[] = [
  { value: 'snell', label: 'Snell' },
  { value: 'shadowsocks', label: 'Shadowsocks' },
  { value: 'vless', label: 'VLESS-Reality' },
  { value: 'hysteria2', label: 'Hysteria2' },
];

const ROUTE_MODES: { value: HomeRouteMode; label: string }[] = [
  { value: 'lan_only', label: '仅访问内网' },
  { value: 'home_direct', label: '家宽直出' },
  { value: 'full_rules', label: '全屋规则' },
  { value: 'custom_group', label: '指定策略组' },
];

const LISTEN_OPTIONS = [
  { value: '0.0.0.0', label: '0.0.0.0（IPv4 全网卡）' },
  { value: '::', label: '::（IPv4 + IPv6 双栈）' },
  { value: '127.0.0.1', label: '127.0.0.1（仅本机 / 中继专用）' },
];

function defaultDraft(protocol: HomeProtocol = 'snell'): Partial<HomeEndpoint> {
  const defaultPorts: Record<HomeProtocol, number> = {
    snell: 10815,
    shadowsocks: 10816,
    vless: 10817,
    hysteria2: 18443,
  };
  return {
    name: `Home-${protocol.toUpperCase()}`,
    enabled: true,
    protocol,
    listen: '0.0.0.0',
    port: defaultPorts[protocol],
    routeMode: 'lan_only',
    udp: true,
    snellVersion: 4,
    cipher: 'aes-256-gcm',
    flow: 'xtls-rprx-vision',
    realityDest: 'www.apple.com:443',
    realitySni: 'www.apple.com',
    hy2Sni: 'home.glash.local',
    hy2Obfs: '',
  };
}

interface HomeEndpointDrawerProps {
  open: boolean;
  initial: HomeEndpoint | null;
  groupNames: string[];
  saving: boolean;
  onClose: () => void;
  onSubmit: (ep: Partial<HomeEndpoint>) => Promise<void>;
}

export function HomeEndpointDrawer({
  open,
  initial,
  groupNames,
  saving,
  onClose,
  onSubmit,
}: HomeEndpointDrawerProps) {
  const [draft, setDraft] = useState<Partial<HomeEndpoint>>(() => initial ?? defaultDraft());

  useEffect(() => {
    if (open) setDraft(initial ? { ...initial } : defaultDraft());
  }, [open, initial]);

  const proto = (draft.protocol ?? 'snell') as HomeProtocol;
  const routeMode = (draft.routeMode ?? 'lan_only') as HomeRouteMode;
  const patch = (p: Partial<HomeEndpoint>) => setDraft((d) => ({ ...d, ...p }));

  const handleProtocolChange = (next: HomeProtocol) => {
    if (initial) { patch({ protocol: next }); return; }
    const base = defaultDraft(next);
    setDraft((d) => ({
      ...base,
      listen: d.listen || base.listen,
      routeMode: d.routeMode || base.routeMode,
      allowedLans: d.allowedLans,
    }));
  };

  return (
    <InspectorDrawer
      open={open}
      title={initial ? `编辑回家入口 · ${initial.name}` : '新增回家入口'}
      subtitle="基于 Mihomo 原生 listeners，密钥与证书留空保存时自动安全生成"
      onClose={onClose}
      footer={
        <>
          <Button size="sm" variant="ghost" disabled={saving} onClick={onClose}>取消</Button>
          <Button size="sm" variant="primary" disabled={saving} onClick={() => void onSubmit(draft)}>
            {saving ? '预检并生效中...' : '保存并热重载'}
          </Button>
        </>
      }
    >
      <Field label="入站协议">
        <SegmentedControl options={PROTOCOLS} value={proto} onChange={handleProtocolChange} />
      </Field>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <Field label="入口名称">
          <Input
            value={draft.name ?? ''}
            onChange={(e) => patch({ name: e.target.value })}
            placeholder="例如：家里Snell"
          />
        </Field>
        <Field label="监听端口" hint="不可与 7890-7894 等核心端口冲突">
          <Input
            type="number"
            min={1}
            max={65535}
            value={draft.port ?? ''}
            onChange={(e) => patch({ port: Number(e.target.value) || 0 })}
            className="mono"
          />
        </Field>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 items-end">
        <Field label="监听地址" hint="IPv6 直连请选 ::，仅走中继可选 127.0.0.1">
          <Select
            value={draft.listen || '0.0.0.0'}
            onChange={(e) => patch({ listen: e.target.value })}
            options={LISTEN_OPTIONS}
          />
        </Field>
        <Switch
          checked={Boolean(draft.enabled)}
          onChange={(enabled) => patch({ enabled })}
          label="启用该入站"
          className="rounded-card bg-well px-3.5 py-2.5"
        />
      </div>

      <div className="space-y-2.5">
        <Field label="回家路由策略">
          <SegmentedControl options={ROUTE_MODES} value={routeMode} onChange={(m) => patch({ routeMode: m })} />
        </Field>
        {routeMode === 'lan_only' ? (
          <Field
            label="允许访问的内网 CIDR（留空默认常见私网）"
            hint="通过 Mihomo 隐藏 sub-rules 拦截非内网请求，杜绝开放代理风险"
          >
            <LinesTextarea
              rows={2}
              values={draft.allowedLans}
              onChangeValues={(allowedLans) => patch({ allowedLans })}
              placeholder={'192.168.1.0/24\n10.0.0.0/8'}
            />
          </Field>
        ) : null}
        {routeMode === 'custom_group' ? (
          <Field label="目标策略组">
            <Select
              value={draft.targetGroup ?? ''}
              onChange={(e) => patch({ targetGroup: e.target.value })}
              placeholder="请选择策略组"
              options={groupNames.map((g) => ({ value: g, label: g }))}
            />
          </Field>
        ) : null}
      </div>

      <HomeProtocolFields protocol={proto} draft={draft} onPatch={patch} />
    </InspectorDrawer>
  );
}
