import { AlertTriangle, Copy, QrCode } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { homeApi } from '@/api/home';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Input } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Skeleton } from '@/components/ui/Skeleton';
import { useToast } from '@/context/ToastContext';
import { encodeQrCode } from '@/lib/qrcode';
import { copyToClipboard } from '@/lib/theme';
import type { HomeEndpoint, HomeExportBundle, HomeExportChannel } from '@/types/home';

const CHANNELS: { value: HomeExportChannel; label: string }[] = [
  { value: 'auto', label: '自动' },
  { value: 'relay', label: '中继' },
  { value: 'ddns', label: 'DDNS' },
  { value: 'direct_v6', label: 'IPv6' },
  { value: 'tailscale', label: 'Tailscale' },
  { value: 'lan', label: '局域网' },
];

type SnippetTab = 'uri' | 'surge' | 'clash' | 'rules';

const TAB_OPTIONS: { value: SnippetTab; label: string }[] = [
  { value: 'uri', label: '分享链接' },
  { value: 'surge', label: 'Surge' },
  { value: 'clash', label: 'Clash YAML' },
  { value: 'rules', label: '内网分流规则' },
];

interface HomeExportDrawerProps {
  open: boolean;
  endpoint: HomeEndpoint | null;
  onClose: () => void;
}

export function HomeExportDrawer({ open, endpoint, onClose }: HomeExportDrawerProps) {
  const { push } = useToast();
  const [channel, setChannel] = useState<HomeExportChannel>('auto');
  const [customHost, setCustomHost] = useState('');
  const [customPort, setCustomPort] = useState('');
  const [debouncedOverride, setDebouncedOverride] = useState({ host: '', port: '' });
  const [tab, setTab] = useState<SnippetTab>('clash');
  const [bundle, setBundle] = useState<HomeExportBundle | null>(null);
  const [loading, setLoading] = useState(false);
  const prevEpKeyRef = useRef('');

  // Reset form synchronously when opening for a new endpoint so the fetch effect runs only once.
  const epKey = open && endpoint ? `${endpoint.id}:${endpoint.protocol}` : '';
  if (epKey && epKey !== prevEpKeyRef.current) {
    prevEpKeyRef.current = epKey;
    setChannel('auto');
    setCustomHost('');
    setCustomPort('');
    setDebouncedOverride({ host: '', port: '' });
    setTab(endpoint?.protocol === 'snell' ? 'surge' : 'uri');
    setBundle(null);
  } else if (!open && prevEpKeyRef.current !== '') {
    prevEpKeyRef.current = '';
  }

  // Debounce manual host/port typing (250ms) so QR encoding & API fetches never stutter per keystroke.
  useEffect(() => {
    if (!open) return;
    if (customHost === debouncedOverride.host && customPort === debouncedOverride.port) return;
    const timer = window.setTimeout(() => {
      setDebouncedOverride({ host: customHost, port: customPort });
    }, 250);
    return () => window.clearTimeout(timer);
  }, [open, customHost, customPort, debouncedOverride.host, debouncedOverride.port]);

  useEffect(() => {
    if (!open || !endpoint) return;
    const ctrl = new AbortController();
    setLoading(true);
    const portNum = Number(debouncedOverride.port) || 0;
    void homeApi
      .exportEndpoint(endpoint.id, channel, debouncedOverride.host, portNum, ctrl.signal)
      .then((res) => {
        if (!ctrl.signal.aborted) setBundle(res);
      })
      .catch((err: unknown) => {
        if (ctrl.signal.aborted) return;
        push('err', err instanceof Error ? err.message : '生成导出配置失败');
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setLoading(false);
      });
    return () => ctrl.abort();
  }, [open, endpoint, channel, debouncedOverride.host, debouncedOverride.port, push]);

  const qr = useMemo(
    () => (bundle?.qrPayload ? encodeQrCode(bundle.qrPayload) : null),
    [bundle?.qrPayload],
  );

  const handleCopy = async (text: string, label: string) => {
    if (!text) return;
    const ok = await copyToClipboard(text);
    push(ok ? 'ok' : 'err', ok ? `已复制${label}` : '复制失败');
  };

  const snippetContent = useMemo(() => {
    if (!bundle) return '';
    switch (tab) {
      case 'uri':
        return bundle.shareUri || bundle.surgeLine || bundle.clashYaml;
      case 'surge':
        return bundle.surgeLine || bundle.surgeNote || '';
      case 'clash':
        return bundle.clashYaml;
      case 'rules':
        return ['# Clash / Mihomo rules:', ...(bundle.clashRules ?? []), '', '# Surge [Rule]:', ...(bundle.surgeRules ?? [])].join('\n');
    }
  }, [bundle, tab]);

  return (
    <InspectorDrawer
      open={open}
      title={endpoint ? `导出与扫码 · ${endpoint.name}` : '导出回家节点'}
      subtitle="纯前端离线生成二维码，密钥绝不经由第三方服务"
      onClose={onClose}
      footer={<Button size="sm" variant="secondary" onClick={onClose}>完成</Button>}
    >
      <Field label="连接通道">
        <SegmentedControl options={CHANNELS} value={channel} onChange={setChannel} />
      </Field>

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
        <Field label="临时覆盖域名 / IP" className="sm:col-span-2">
          <Input
            value={customHost}
            onChange={(e) => setCustomHost(e.target.value)}
            placeholder="留空按所选通道自动填充"
          />
        </Field>
        <Field label="覆盖端口">
          <Input
            type="number"
            value={customPort}
            onChange={(e) => setCustomPort(e.target.value)}
            placeholder={String(endpoint?.port ?? '')}
            className="mono"
          />
        </Field>
      </div>

      {loading && !bundle ? (
        <Skeleton className="h-48 w-full" />
      ) : bundle ? (
        <div className="space-y-4">
          {bundle.warnings && bundle.warnings.length > 0 ? (
            <div className="space-y-1.5">
              {bundle.warnings.map((w, i) => (
                <div key={i} className="flex items-start gap-2 rounded-card bg-st-warn-bg text-st-warn-tx px-3 py-2 text-xs">
                  <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                  <span>{w}</span>
                </div>
              ))}
            </div>
          ) : null}

          <div className="flex flex-col items-center gap-2.5 rounded-card bg-well p-4">
            <div className="flex items-center gap-2 text-xs text-ink-2">
              <QrCode className="w-3.5 h-3.5 text-brand-ink" />
              <span className="mono">{bundle.host}:{bundle.port}</span>
              <Badge size="xs" tone="info">{bundle.channel}</Badge>
            </div>
            {qr ? (
              <div
                className="p-3 rounded-card shadow-card"
                style={{ background: 'var(--qr-bg)', color: 'var(--qr-fg)' }}
              >
                <svg
                  width={184}
                  height={184}
                  viewBox={`-2 -2 ${qr.size + 4} ${qr.size + 4}`}
                  shapeRendering="crispEdges"
                  aria-label="回家节点离线二维码"
                >
                  <path d={qr.svgPath} fill="currentColor" />
                </svg>
              </div>
            ) : (
              <div className="text-xs text-quiet py-6">内容过长，请直接复制下方配置文本</div>
            )}
            <div className="text-2xs text-quiet text-center">{bundle.qrLabel}</div>
          </div>

          <div className="space-y-2">
            <SegmentedControl options={TAB_OPTIONS} value={tab} onChange={setTab} />
            {tab === 'surge' && bundle.surgeNote ? (
              <div className="text-xs text-st-warn-tx bg-st-warn-bg rounded-card px-3 py-2">
                {bundle.surgeNote}
              </div>
            ) : null}
            <div className="rounded-card bg-well p-3 space-y-2">
              <pre className="text-2xs mono text-ink whitespace-pre-wrap break-all m-0">
                {snippetContent || '无内容'}
              </pre>
              <div className="flex justify-end">
                <Button size="xs" variant="primary" onClick={() => void handleCopy(snippetContent, '配置片段')}>
                  <Copy className="w-3 h-3" />一键复制
                </Button>
              </div>
            </div>
          </div>
        </div>
      ) : null}
    </InspectorDrawer>
  );
}
