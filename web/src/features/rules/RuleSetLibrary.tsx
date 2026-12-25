import { CloudDownload, Eye, Plus, Search } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Input } from '@/components/ui/Field';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useToast } from '@/context/ToastContext';
import { InstalledRuleSetsCard } from '@/features/rules/InstalledRuleSetsCard';
import { RuleSetImportDrawer } from '@/features/rules/RuleSetImportDrawer';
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
  readOnly: boolean;
  saving: boolean;
  onSaveRuleSets: (next: RuleSetBinding[]) => Promise<void>;
}

export function RuleSetLibrary({
  installed,
  readOnly,
  saving,
  onSaveRuleSets,
}: RuleSetLibraryProps) {
  const { push } = useToast();
  const [source, setSource] = useState('curated');
  const [query, setQuery] = useState('');
  const [result, setResult] = useState<RuleSetBrowseResult>({
    source: 'curated',
    synced: true,
    total: 0,
    items: [],
  });
  const [loading, setLoading] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [targetOptions, setTargetOptions] = useState<string[]>(['DIRECT', 'REJECT']);
  const [drawer, setDrawer] = useState<{ open: boolean; entry: RuleSetCatalogEntry | null }>({
    open: false,
    entry: null,
  });

  useEffect(() => {
    void glashApi
      .getInventory()
      .then((inv) => {
        const names = inv.groups.map((g) => g.name);
        setTargetOptions([...names, 'DIRECT', 'REJECT']);
      })
      .catch(() => {});
  }, []);

  const loadCatalog = useCallback(
    async (src: string, q: string, refresh = false) => {
      if (refresh) setSyncing(true);
      else setLoading(true);
      try {
        const res = await glashApi.browseRuleSets(src, q, refresh, 90);
        setResult(res);
        if (refresh) {
          push('ok', `已从 GitHub 同步 ${res.total} 条规则集索引`);
        }
      } catch (err) {
        push('err', err instanceof Error ? err.message : '加载规则库失败');
      } finally {
        setLoading(false);
        setSyncing(false);
      }
    },
    [push],
  );

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void loadCatalog(source, query, false);
    }, 150);
    return () => window.clearTimeout(timer);
  }, [source, query, loadCatalog]);

  const installedUrls = new Set(installed.map((i) => i.url));

  const handleImport = async (binding: RuleSetBinding) => {
    const filtered = installed.filter((i) => i.name !== binding.name);
    await onSaveRuleSets([binding, ...filtered]);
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
        onRemove={(id) => void onSaveRuleSets(installed.filter((i) => i.id !== id))}
      />

      <Card className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="overflow-x-auto">
            <SegmentedControl options={SOURCE_TABS} value={source} onChange={setSource} soft />
          </div>

          <div className="flex items-center gap-2 flex-wrap">
            <div className="relative w-52">
              <Search className="w-3.5 h-3.5 text-quiet absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
              <Input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="搜索 openai / steam / ads..."
                className="pl-8 h-8 text-xs"
              />
            </div>

            {source !== 'curated' ? (
              <Button
                size="sm"
                variant="secondary"
                disabled={syncing}
                onClick={() => void loadCatalog(source, query, true)}
              >
                <CloudDownload className={`w-3.5 h-3.5 ${syncing ? 'animate-pulse' : ''}`} />
                {syncing ? '同步 GitHub 中...' : result.synced ? '刷新全量索引' : '同步仓库全量索引'}
              </Button>
            ) : null}

            {!readOnly ? (
              <Button size="sm" variant="primary" onClick={() => setDrawer({ open: true, entry: null })}>
                <Plus className="w-3.5 h-3.5" />
                自定义 URL
              </Button>
            ) : null}
          </div>
        </div>

        <div className="flex items-center justify-between text-xs text-quiet tabular">
          <span>
            匹配 {result.total} 条规则集
            {result.total > result.items.length ? `（展示前 ${result.items.length} 条，可输入关键词精确筛选）` : ''}
          </span>
          {source !== 'curated' && !result.synced ? (
            <span>当前展示精选子集，点击「同步仓库全量索引」可浏览该仓库全部开源规则</span>
          ) : null}
        </div>

        {loading && result.items.length === 0 ? (
          <div className="py-10 text-center text-sm text-quiet">正在加载规则库...</div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-2.5">
            {result.items.map((item) => {
              const added = installedUrls.has(item.url);
              return (
                <div
                  key={item.id}
                  className="rounded-card border border-line bg-card hover:border-line-strong p-3.5 flex flex-col justify-between gap-3 transition-colors"
                >
                  <div className="space-y-1.5">
                    <div className="flex items-start justify-between gap-2">
                      <span className="text-base font-medium text-ink break-all">
                        {item.title}
                      </span>
                      {added ? <Badge tone="ok">已引入</Badge> : null}
                    </div>
                    <div className="flex items-center gap-1.5 flex-wrap">
                      <Badge tone="mute">{item.category}</Badge>
                      <Badge variant="tag" size="xs" tone="info">{item.format}</Badge>
                      <Badge variant="tag" size="xs" tone="mute">{item.behavior}</Badge>
                    </div>
                    {item.description ? (
                      <p className="text-xs text-ink-2 m-0 leading-relaxed">{item.description}</p>
                    ) : null}
                  </div>

                  <div className="flex items-center justify-between gap-2 pt-2 border-t border-line">
                    <span className="mono text-2xs text-quiet truncate">{item.name}</span>
                    <Button
                      size="sm"
                      variant={added ? 'secondary' : 'primary'}
                      onClick={() => setDrawer({ open: true, entry: item })}
                    >
                      <Eye className="w-3.5 h-3.5" />
                      {added ? '预览 / 再配' : '预览 / 引入'}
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
        targetOptions={targetOptions}
        readOnly={readOnly}
        saving={saving}
        onClose={() => setDrawer({ open: false, entry: null })}
        onImport={handleImport}
      />
    </div>
  );
}
