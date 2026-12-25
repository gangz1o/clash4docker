import { Check, Link2, RotateCcw, Search, X } from 'lucide-react';
import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { Button } from '@/components/ui/Button';
import { Field, Input } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { CATEGORY_ICONS, ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { EMOJI_OPTIONS, FLAG_OPTIONS, ICON_CATEGORY_OPTIONS } from '@/lib/iconCatalog';
import { stripLeadingDecorEmoji } from '@/lib/proxyMatcher';

type PickerTab = 'flag' | 'cat' | 'emoji' | 'url';

const TAB_OPTIONS: { value: PickerTab; label: string }[] = [
  { value: 'flag', label: '地区国旗' },
  { value: 'cat', label: '极简图标' },
  { value: 'emoji', label: 'Emoji' },
  { value: 'url', label: '图片链接' },
];

interface ProxyIconPickerDrawerProps {
  target: { name: string; nodeType?: string } | null;
  currentIcon: string;
  saving: boolean;
  onClose: () => void;
  onSelect: (iconValue: string) => Promise<void>;
}

const tileCls = (active: boolean) =>
  `rounded-md border transition-colors cursor-pointer ${
    active
      ? 'border-brand-bd bg-brand-wash'
      : 'border-line bg-card hover:bg-shell hover:border-line-strong'
  }`;

export function ProxyIconPickerDrawer({
  target,
  currentIcon,
  saving,
  onClose,
  onSelect,
}: ProxyIconPickerDrawerProps) {
  const [tab, setTab] = useState<PickerTab>('flag');
  const [query, setQuery] = useState('');
  const [customEmoji, setCustomEmoji] = useState('');
  const [customUrl, setCustomUrl] = useState('');

  useEffect(() => {
    if (!target) return;
    setQuery('');
    if (currentIcon.startsWith('cat:')) setTab('cat');
    else if (currentIcon.startsWith('emoji:')) {
      setTab('emoji');
      setCustomEmoji(currentIcon.slice(6));
    } else if (currentIcon.startsWith('url:')) {
      setTab('url');
      setCustomUrl(currentIcon.slice(4));
    } else {
      setTab('flag');
      setCustomEmoji('');
      setCustomUrl('');
    }
  }, [target, currentIcon]);

  const filteredFlags = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return FLAG_OPTIONS;
    return FLAG_OPTIONS.filter(
      (f) => f.label.toLowerCase().includes(q) || f.keywords.includes(q) || f.code === q,
    );
  }, [query]);

  const filteredCats = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return ICON_CATEGORY_OPTIONS;
    return ICON_CATEGORY_OPTIONS.filter(
      (c) => c.label.toLowerCase().includes(q) || c.keywords.toLowerCase().includes(q) || c.id.includes(q),
    );
  }, [query]);

  const handleApplyEmoji = (e: FormEvent) => {
    e.preventDefault();
    if (customEmoji.trim()) void onSelect(`emoji:${customEmoji.trim()}`);
  };

  const handleApplyUrl = (e: FormEvent) => {
    e.preventDefault();
    const val = customUrl.trim();
    if (/^https?:\/\/.+/.test(val)) void onSelect(`url:${val}`);
  };

  const displayName = target ? stripLeadingDecorEmoji(target.name) : '';
  const validUrl = /^https?:\/\/.+/.test(customUrl.trim());

  return (
    <InspectorDrawer
      open={Boolean(target)}
      title="更换图标"
      subtitle={target ? `为「${displayName}」挑选国旗、图标、Emoji 或自定义图片，即时生效且不断开代理` : undefined}
      onClose={onClose}
      footer={
        <div className="w-full flex items-center justify-between gap-2">
          {currentIcon ? (
            <Button size="sm" variant="ghost" disabled={saving} onClick={() => void onSelect('')}>
              <RotateCcw className="w-3.5 h-3.5" />
              恢复自动识别
            </Button>
          ) : <span />}
          <Button size="sm" variant="ghost" onClick={onClose}>关闭</Button>
        </div>
      }
    >
      {target ? (
        <div className="space-y-4">
          <div className="p-3 rounded-card bg-well flex items-center justify-between gap-3">
            <div className="flex items-center gap-2.5 min-w-0">
              <ProxyAvatar name={target.name} nodeType={target.nodeType} size="lg" />
              <div className="min-w-0">
                <div className="text-base font-medium text-ink truncate">{displayName}</div>
                <div className="text-xs text-quiet">
                  {currentIcon ? '已使用自定义图标' : '当前为按名称自动识别'}
                </div>
              </div>
            </div>
            {currentIcon ? (
              <div className="flex items-center gap-1.5 text-xs text-quiet shrink-0">
                <span>默认：</span>
                <ProxyAvatar name={target.name} nodeType={target.nodeType} size="sm" ignoreCustom />
              </div>
            ) : null}
          </div>

          <div className="overflow-x-auto">
            <SegmentedControl options={TAB_OPTIONS} value={tab} onChange={setTab} soft />
          </div>

          {tab === 'flag' || tab === 'cat' ? (
            <div className="relative">
              <Search className="w-3.5 h-3.5 text-quiet absolute left-3 top-1/2 -translate-y-1/2" />
              <Input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={tab === 'flag' ? '搜索国家 / 地区或两位代码（如 日本、jp、us）...' : '搜索功能图标（如 AI、家宽、直连）...'}
                className="pl-8 pr-8 h-9 text-sm"
              />
              {query ? (
                <button
                  type="button"
                  onClick={() => setQuery('')}
                  aria-label="清空搜索"
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 p-0.5 border-0 bg-transparent text-quiet hover:text-ink cursor-pointer"
                >
                  <X className="w-3.5 h-3.5" />
                </button>
              ) : null}
            </div>
          ) : null}

          {tab === 'flag' ? (
            <div className="grid grid-cols-3 sm:grid-cols-4 gap-2">
              {filteredFlags.map((flag) => {
                const val = `flag:${flag.code}`;
                const active = currentIcon === val;
                return (
                  <button key={flag.code} type="button" disabled={saving} onClick={() => void onSelect(val)} className={`p-2 text-left flex items-center gap-2 ${tileCls(active)}`}>
                    <span className="flag-avatar w-5 h-5 rounded-full overflow-hidden shrink-0 inline-flex">
                      <img src={`./flags/${flag.code}.svg`} alt="" loading="lazy" className="w-full h-full object-cover block" />
                    </span>
                    <span className="text-xs text-ink truncate flex-1">{flag.label}</span>
                    {active ? <Check className="w-3 h-3 text-brand-ink shrink-0" /> : null}
                  </button>
                );
              })}
            </div>
          ) : null}

          {tab === 'cat' ? (
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-2">
              {filteredCats.map((cat) => {
                const val = `cat:${cat.id}`;
                const active = currentIcon === val;
                const Icon = CATEGORY_ICONS[cat.id];
                return (
                  <button key={cat.id} type="button" disabled={saving} onClick={() => void onSelect(val)} className={`p-2.5 text-left flex items-center gap-2 ${tileCls(active)}`}>
                    <span className="w-6 h-6 rounded-xs bg-well text-ink-2 border border-line grid place-items-center shrink-0">
                      {Icon ? <Icon className="w-3.5 h-3.5" strokeWidth={1.9} /> : null}
                    </span>
                    <span className="text-xs text-ink truncate flex-1">{cat.label}</span>
                    {active ? <Check className="w-3 h-3 text-brand-ink shrink-0" /> : null}
                  </button>
                );
              })}
            </div>
          ) : null}

          {tab === 'emoji' ? (
            <div className="space-y-3.5">
              <div className="grid grid-cols-6 sm:grid-cols-8 gap-2">
                {EMOJI_OPTIONS.map((em) => {
                  const val = `emoji:${em}`;
                  return (
                    <button key={em} type="button" disabled={saving} onClick={() => void onSelect(val)} className={`h-10 text-lg grid place-items-center ${tileCls(currentIcon === val)}`}>
                      {em}
                    </button>
                  );
                })}
              </div>
              <form onSubmit={handleApplyEmoji} className="flex gap-2">
                <Input
                  value={customEmoji}
                  onChange={(e) => setCustomEmoji(e.target.value)}
                  placeholder="或直接输入 / 粘贴任意 Emoji..."
                  className="h-9 text-sm"
                />
                <Button size="sm" variant="primary" type="submit" disabled={!customEmoji.trim() || saving}>
                  应用
                </Button>
              </form>
            </div>
          ) : null}

          {tab === 'url' ? (
            <form onSubmit={handleApplyUrl} className="space-y-3">
              <Field label="图标图片 URL（支持 SVG / PNG / WebP，如 Qure / Orz-3 图标库）">
                <Input
                  type="url"
                  className="mono text-xs"
                  value={customUrl}
                  onChange={(e) => setCustomUrl(e.target.value)}
                  placeholder="https://raw.githubusercontent.com/.../icon.png"
                  required
                />
              </Field>
              {validUrl ? (
                <div className="p-3 rounded-md bg-well flex items-center gap-2.5">
                  <ProxyAvatar name={target.name} size="lg" overrideIcon={`url:${customUrl.trim()}`} />
                  <span className="text-xs text-ink-2">实时预览效果</span>
                </div>
              ) : null}
              <Button size="sm" variant="primary" type="submit" disabled={!validUrl || saving}>
                <Link2 className="w-3.5 h-3.5" />
                使用此图片图标
              </Button>
            </form>
          ) : null}
        </div>
      ) : null}
    </InspectorDrawer>
  );
}
