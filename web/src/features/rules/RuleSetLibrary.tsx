import { CloudDownload, Eye, Plus } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { SearchInput } from '@/components/ui/Field';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useToast } from '@/context/ToastContext';
import { InstalledRuleSetsCard } from '@/features/rules/InstalledRuleSetsCard';
import { RuleSetImportDrawer } from '@/features/rules/RuleSetImportDrawer';
import { usePersistedSearch } from '@/hooks/usePersistedState';
import type {
  RuleSetBinding,
  RuleSetBrowseResult,
  RuleSetCatalogEntry,
} from '@/types/rulesets';

const SOURCE_TABS = [
  { value: 'curated', label: '精选推荐' },
  { value: 'metacubex', label: 'MetaCubeX (.mrs)' },
  { value: 'blackmatrix7', label: 'blackmatrix7' },
  { value: 'loyalsoldier', label: 'Loyalsoldier' },
];

interface RuleSetLibraryProps {
  installed: RuleSetBinding[];
  targetOptions: string[];
  readOnly: boolean;
  saving: boolean;
  onSaveRuleSets: (next: RuleSetBinding[]) => Promise<boolean>;
}

export function RuleSetLibrary({
  installed,
  targetOptions,
  readOnly,
  saving,
  onSaveRuleSets,
}: RuleSetLibraryProps) {
  const { push } = useToast();
  const [source, setSource] = useState('curated');
  const [query, setQuery] = usePersistedSearch('glash-search-ruleset-library');
  const [result, setResult] = useState<RuleSetBrowseResult>({
    source: 'curated',
    synced: true,
    total: 0,
    items: [],
  });
  const [loading, setLoading] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [drawer, setDrawer] = useState<{
    open: boolean;
    entry: RuleSetCatalogEntry | null;
    editing: RuleSetBinding | null;
  }>({
    open: false,
    entry: null,
    editing: null,
  });

  const ctrlRef = useRef<AbortController | null>(null);

  const loadCatalog = useCallback(
    async (src: string, q: string, refresh = false) => {
      ctrlRef.current?.abort();
      const ctrl = new AbortController();
      ctrlRef.current = ctrl;
      if (refresh) {
        setSyncing(true);
      } else {
        setSyncing(false);
        setLoading(true);
      }
      try {
        const res = await glashApi.browseRuleSets(src, q, refresh, 90, ctrl.signal);
        if (ctrl.signal.aborted) return;
        setResult(res);
        if (refresh) {
          push('ok', `已从 GitHub 同步 ${res.total} 条规则集索引`);
        }
      } catch (err) {
        if (!ctrl.signal.aborted) {
          push('err', err instanceof Error ? err.message : '加载规则库失败');
        }
      } finally {
        if (ctrlRef.current === ctrl) {
          ctrlRef.current = null;
          setLoading(false);
          setSyncing(false);
        }
      }
    },
    [push],
  );

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void loadCatalog(source, query, false);
    }, 150);
    return () => {
      window.clearTimeout(timer);
      ctrlRef.current?.abort();
      ctrlRef.current = null;
    };
  }, [source, query, loadCatalog]);

  const installedUrls = new Set(installed.map((i) => i.url));

  const handleImport = async (binding: RuleSetBinding): Promise<boolean> => {
    if (drawer.editing) {
      return onSaveRuleSets(installed.map((i) => (i.id === binding.id ? binding : i)));
    }
    const filtered = installed.filter((i) => i.name !== binding.name);
    return onSaveRuleSets([binding, ...filtered]);
  };

  const handleMove = (id: string, delta: number) => {
    const idx = installed.findIndex((i) => i.id === id);
    const nextIdx = idx + delta;
    if (idx < 0 || nextIdx < 0 || nextIdx >= installed.length) return;
    const next = [...installed];
    [next[idx], next[nextIdx]] = [next[nextIdx], next[idx]];
    void onSaveRuleSets(next);
  };

  return (
    <div className="space-y-4">
      <InstalledRuleSetsCard
        items={installed}
        targetOptions={targetOptions}
        readOnly={readOnly}
        saving={saving}
        onToggle={(id) =>
          void onSaveRuleSets(
            installed.map((i) => (i.id === id ? { ...i, enabled: !i.enabled } : i)),
          )
        }
        onChangeTarget={(id, target) =>
          void onSaveRuleSets(installed.map((i) => (i.id === id ? { ...i, target } : i)))
        }
        onMove={handleMove}
        onEdit={(item) => setDrawer({ open: true, entry: null, editing: item })}
        onRemove={(id) => void onSaveRuleSets(installed.filter((i) => i.id !== id))}
      />

      <Card className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="max-w-full overflow-x-auto no-scrollbar">
            <SegmentedControl options={SOURCE_TABS} value={source} onChange={setSource} soft />
          </div>

          <div className="flex flex-col sm:flex-row sm:items-center gap-2 w-full sm:w-auto">
            <SearchInput
              compact
              value={query}
              onValueChange={setQuery}
              placeholder="搜索 openai / steam / ads..."
              aria-label="搜索规则库"
              wrapperClassName="w-full sm:w-52"
            />

            {source !== 'curated' || !readOnly ? (
              <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap overflow-x-auto no-scrollbar shrink-0">
                {source !== 'curated' ? (
                  <Button
                    size="sm"
                    variant="secondary"
                    className="shrink-0"
                    disabled={syncing}
                    onClick={() => void loadCatalog(source, query, true)}
                  >
                    <CloudDownload className={`w-3.5 h-3.5 ${syncing ? 'animate-pulse' : ''}`} />
                    {syncing ? '同步中...' : result.synced ? '刷新索引' : '同步全量索引'}
                  </Button>
                ) : null}

                {!readOnly ? (
                  <Button size="sm" variant="primary" className="shrink-0" onClick={() => setDrawer({ open: true, entry: null, editing: null })}>
                    <Plus className="w-3.5 h-3.5" />
                    自定义 URL
                  </Button>
                ) : null}
              </div>
            ) : null}
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-1 text-xs text-quiet tabular">
          <span>
            {result.total} 条规则集
            {result.total > result.items.length ? `（前 ${result.items.length} 条）` : ''}
          </span>
          {source !== 'curated' && !result.synced ? (
            <span>点击「同步全量索引」获取完整目录</span>
          ) : null}
        </div>

        {loading && result.items.length === 0 ? (
          <div className="py-10 text-center text-sm text-quiet">加载中...</div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4 gap-2.5">
            {result.items.map((item) => {
              const added = installedUrls.has(item.url);
              return (
                <div
                  key={item.id}
                  className="rounded-card bg-well hover:bg-well-hover/70 p-3.5 flex flex-col justify-between gap-3 transition-colors"
                >
                  <div className="space-y-1.5 min-w-0">
                    <div className="flex items-center justify-between gap-2 min-w-0">
                      <span className="text-base font-medium text-ink truncate min-w-0">
                        {item.title}
                      </span>
                      {added ? <Badge variant="pill" size="xs" dot tone="ok" className="shrink-0">已引入</Badge> : null}
                    </div>
                    <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
                      <Badge variant="tag" size="xs" tone="mute" className="shrink-0">{item.category}</Badge>
                      <Badge variant="tag" size="xs" tone="info" className="shrink-0">{item.format}</Badge>
                      <Badge variant="tag" size="xs" tone="mute" className="shrink-0">{item.behavior}</Badge>
                    </div>
                    {item.description ? (
                      <p className="text-xs text-ink-2 m-0 leading-relaxed">{item.description}</p>
                    ) : null}
                  </div>

                  <div className="flex items-center justify-between gap-2 pt-1">
                    <span className="mono text-2xs text-quiet truncate min-w-0">{item.name}</span>
                    <Button
                      size="sm"
                      variant={added ? 'secondary' : 'primary'}
                      className="shrink-0"
                      onClick={() => setDrawer({ open: true, entry: item, editing: null })}
                    >
                      <Eye className="w-3.5 h-3.5" />
                      {added ? '配置' : '引入'}
                    </Button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </Card>

      <RuleSetImportDrawer
        open={drawer.open}
        entry={drawer.entry}
        editing={drawer.editing}
        targetOptions={targetOptions}
        readOnly={readOnly}
        saving={saving}
        onClose={() => setDrawer({ open: false, entry: null, editing: null })}
        onImport={handleImport}
      />
    </div>
  );
}
