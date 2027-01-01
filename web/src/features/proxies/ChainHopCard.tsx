import { CheckCircle2, Sparkles } from 'lucide-react';
import { memo, useMemo, useState } from 'react';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Field, Select, Textarea } from '@/components/ui/Field';
import type { SelectOptionItem } from '@/components/ui/Select';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { ChainResidentialFields } from '@/features/proxies/ChainResidentialFields';
import { defaultResidentialSpec } from '@/features/proxies/chainHelpers';
import { protocolBadgeTone, protocolLabel } from '@/lib/proxyMatcher';
import type {
  ChainHop,
  ChainHopMode,
  ParsedNodeSummary,
  ProfileNodeCatalogEntry,
} from '@/types/chains';

type HopRole = 'entry' | 'relay' | 'exit';

const ROLE_META: Record<HopRole, { title: string; subtitle: string; allowNone: boolean; allowGroups: boolean }> = {
  entry: { title: '入口', subtitle: '推荐策略组防断链', allowNone: false, allowGroups: true },
  relay: { title: '中转', subtitle: '可选', allowNone: true, allowGroups: false },
  exit: { title: '出口', subtitle: '落地出口 IP', allowNone: false, allowGroups: false },
};

interface ChainHopCardProps {
  role: HopRole;
  hop: ChainHop;
  existingOptions: SelectOptionItem[];
  profileOptions: SelectOptionItem[];
  catalog: ProfileNodeCatalogEntry[];
  onChange: (next: ChainHop) => void;
}

export const ChainHopCard = memo(function ChainHopCard({
  role,
  hop,
  existingOptions,
  profileOptions,
  catalog,
  onChange,
}: ChainHopCardProps) {
  const meta = ROLE_META[role];
  const [parsingUri, setParsingUri] = useState(false);
  const [uriPreview, setUriPreview] = useState<ParsedNodeSummary | null>(null);
  const [uriError, setUriError] = useState('');

  const modeOptions = useMemo<{ value: ChainHopMode; label: string }[]>(() => {
    const base: { value: ChainHopMode; label: string }[] = [
      { value: 'existing', label: meta.allowGroups ? '现有节点/组' : '现有节点' },
      { value: 'profile', label: '自建订阅' },
      { value: 'residential', label: '住宅代理' },
      { value: 'uri', label: '自定义链接' },
    ];
    return meta.allowNone ? [{ value: 'none', label: '不使用' }, ...base] : base;
  }, [meta.allowGroups, meta.allowNone]);

  const selectedCatalogEntry = useMemo(
    () => catalog.find((c) => c.profileId === hop.profileId) ?? null,
    [catalog, hop.profileId],
  );

  const profileNodeOptions = useMemo<SelectOptionItem[]>(
    () =>
      (selectedCatalogEntry?.nodes ?? []).map((n) => ({
        value: n.name,
        label: `${n.name} (${protocolLabel(n.type)} · ${n.server}:${n.port})`,
      })),
    [selectedCatalogEntry],
  );

  const switchMode = (nextMode: ChainHopMode) => {
    setUriPreview(null);
    setUriError('');
    if (nextMode === 'none') {
      onChange({ mode: 'none' });
    } else if (nextMode === 'existing') {
      onChange({ mode: 'existing', target: hop.target || existingOptions[0]?.value || '' });
    } else if (nextMode === 'profile') {
      const firstProf = catalog[0];
      onChange({
        mode: 'profile',
        profileId: hop.profileId || firstProf?.profileId || '',
        nodeName: hop.nodeName || firstProf?.nodes[0]?.name || '',
      });
    } else if (nextMode === 'residential') {
      onChange({ mode: 'residential', residential: hop.residential ?? defaultResidentialSpec() });
    } else {
      onChange({ mode: 'uri', rawUri: hop.rawUri ?? '', parsedYaml: hop.parsedYaml ?? '' });
    }
  };

  const handleParseUri = async () => {
    const raw = (hop.rawUri ?? '').trim();
    if (!raw) return;
    setParsingUri(true);
    setUriError('');
    try {
      const res = await opsApi.parseShareLinks(raw);
      const first = res.nodes?.[0] ?? null;
      setUriPreview(first);
      if (!first) setUriError('未能识别节点信息');
    } catch (err) {
      setUriPreview(null);
      setUriError(err instanceof Error ? err.message : '解析失败');
    } finally {
      setParsingUri(false);
    }
  };

  return (
    <div className="p-3.5 rounded-card bg-well space-y-3">
      <div className="flex items-center justify-between gap-2 flex-nowrap">
        <span className="text-sm font-semibold text-ink whitespace-nowrap shrink-0">{meta.title}</span>
        <span className="text-xs text-quiet truncate">{meta.subtitle}</span>
      </div>

      <div className="max-w-full overflow-x-auto no-scrollbar">
        <SegmentedControl options={modeOptions} value={hop.mode} onChange={switchMode} soft className="proxies-view-tabs shrink-0" />
      </div>

      {hop.mode === 'existing' ? (
        <Select
          searchable
          value={hop.target ?? ''}
          options={existingOptions}
          placeholder={meta.allowGroups ? '选择策略组或节点...' : '选择代理节点...'}
          searchPlaceholder={meta.allowGroups ? '搜索策略组或节点...' : '搜索节点...'}
          onChange={(e) => onChange({ mode: 'existing', target: e.target.value })}
        />
      ) : null}

      {hop.mode === 'profile' ? (
        catalog.length === 0 ? (
          <div className="text-xs text-quiet p-3 rounded-sm bg-card">
            暂无其他订阅节点，请先在订阅页添加自建节点
          </div>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
            <Field label="订阅">
              <Select
                searchable
                value={hop.profileId ?? ''}
                options={profileOptions}
                placeholder="选择配置源..."
                onChange={(e) => {
                  const nextProf = catalog.find((c) => c.profileId === e.target.value);
                  onChange({
                    mode: 'profile',
                    profileId: e.target.value,
                    nodeName: nextProf?.nodes[0]?.name ?? '',
                  });
                }}
              />
            </Field>
            <Field label="节点">
              <Select
                searchable
                value={hop.nodeName ?? ''}
                options={profileNodeOptions}
                placeholder="选择节点..."
                onChange={(e) => onChange({ mode: 'profile', profileId: hop.profileId, nodeName: e.target.value })}
              />
            </Field>
          </div>
        )
      ) : null}

      {hop.mode === 'residential' ? (
        <ChainResidentialFields
          spec={hop.residential}
          onChange={(next) => onChange({ mode: 'residential', residential: next })}
        />
      ) : null}

      {hop.mode === 'uri' ? (
        <div className="space-y-2">
          <Textarea
            rows={4}
            className="mono text-xs"
            value={hop.rawUri ?? ''}
            onChange={(e) => {
              setUriPreview(null);
              setUriError('');
              onChange({ mode: 'uri', rawUri: e.target.value, parsedYaml: '' });
            }}
            placeholder="粘贴单条节点链接或 WireGuard 配置..."
          />
          <div className="flex items-center justify-between gap-2 flex-nowrap">
            <div className="min-w-0 flex-1">
              {uriPreview ? (
                <div className="flex items-center gap-1.5 text-xs text-st-ok-tx min-w-0">
                  <CheckCircle2 className="w-3.5 h-3.5 shrink-0" />
                  <Badge variant="tag" size="xs" tone={protocolBadgeTone(uriPreview.type)} className="shrink-0 whitespace-nowrap">
                    {protocolLabel(uriPreview.type)}
                  </Badge>
                  <span className="truncate">{uriPreview.name} ({uriPreview.server}:{uriPreview.port})</span>
                </div>
              ) : uriError ? (
                <span className="text-xs text-st-err-tx break-words">{uriError}</span>
              ) : (
                <span className="text-xs text-quiet whitespace-nowrap">保存时自动解析</span>
              )}
            </div>
            <Button size="sm" variant="secondary" className="shrink-0 whitespace-nowrap" disabled={!(hop.rawUri ?? '').trim() || parsingUri} onClick={() => void handleParseUri()}>
              <Sparkles className="w-3.5 h-3.5 shrink-0" />
              {parsingUri ? '识别中...' : '检查'}
            </Button>
          </div>
        </div>
      ) : null}
    </div>
  );
});
