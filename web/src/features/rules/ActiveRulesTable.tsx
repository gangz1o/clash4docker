import { RefreshCw } from 'lucide-react';
import { useMemo, useState, type MutableRefObject } from 'react';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { SearchInput } from '@/components/ui/Field';
import { useAppSession } from '@/context/AppSessionContext';
import { ActiveRulesDesktopTable } from '@/features/rules/ActiveRulesDesktopTable';
import { ActiveRulesMobileList } from '@/features/rules/ActiveRulesMobileList';
import { RuleProviderDrawer } from '@/features/rules/RuleProviderDrawer';
import { RuleProvidersCard } from '@/features/rules/RuleProvidersCard';
import { useActiveRulesData, type ActiveRulesCache } from '@/features/rules/useActiveRulesData';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import type { RuleProvider } from '@/types/mihomo';

export type { ActiveRulesCache };

const DESKTOP_RULES_LIMIT = 200;
const MOBILE_RULES_LIMIT = 60;
const DESKTOP_PAGE_STEP = 300;
const MOBILE_PAGE_STEP = 100;

interface ActiveRulesTableProps {
  cacheRef?: MutableRefObject<ActiveRulesCache | null>;
}

export function ActiveRulesTable({ cacheRef }: ActiveRulesTableProps) {
  const { activeBackendId } = useAppSession();
  const isDesktop = useMediaQuery('(min-width: 768px)', true);
  const initialLimit = isDesktop ? DESKTOP_RULES_LIMIT : MOBILE_RULES_LIMIT;
  const pageStep = isDesktop ? DESKTOP_PAGE_STEP : MOBILE_PAGE_STEP;

  const {
    rules,
    providers,
    query,
    setQuery,
    visibleLimit,
    setVisibleLimit,
    loading,
    busyProvider,
    updatingAll,
    updateProgress,
    load,
    updateProvider,
    updateAllProviders,
  } = useActiveRulesData(activeBackendId, initialLimit, cacheRef);

  const [inspectedName, setInspectedName] = useState<string | null>(null);
  const [drawerQuery, setDrawerQuery] = useState('');
  const isLocalBackend = !activeBackendId || activeBackendId === 'local';

  const providerMap = useMemo(() => {
    const map = new Map<string, RuleProvider>();
    for (const p of providers) map.set(p.name, p);
    return map;
  }, [providers]);

  const policiesByProvider = useMemo(() => {
    const map = new Map<string, string[]>();
    for (const r of rules) {
      const t = r.type.toLowerCase();
      if (t !== 'ruleset' && t !== 'rule-set') continue;
      const list = map.get(r.payload) ?? [];
      if (r.proxy && !list.includes(r.proxy)) list.push(r.proxy);
      map.set(r.payload, list);
    }
    return map;
  }, [rules]);

  const matchedRules = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return rules;
    return rules.filter(
      (r) =>
        r.type.toLowerCase().includes(q) ||
        r.payload.toLowerCase().includes(q) ||
        r.proxy.toLowerCase().includes(q),
    );
  }, [rules, query]);

  const visibleRules = matchedRules.slice(0, visibleLimit);
  const inspectedProvider = inspectedName ? providerMap.get(inspectedName) ?? null : null;

  const handleOpenProvider = (provider: RuleProvider, initialQ = '') => {
    setDrawerQuery(initialQ);
    setInspectedName(provider.name);
  };

  return (
    <div className="space-y-4">
      {providers.length > 0 ? (
        <RuleProvidersCard
          providers={providers}
          policiesByProvider={policiesByProvider}
          isLocalBackend={isLocalBackend}
          busyProvider={busyProvider}
          updatingAll={updatingAll}
          updateProgress={updateProgress}
          onInspect={handleOpenProvider}
          onUpdateProvider={updateProvider}
          onUpdateAll={updateAllProviders}
        />
      ) : null}

      <Card className="p-0 overflow-hidden">
        <div className="px-4 pt-4 pb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="text-base font-medium text-ink tabular whitespace-nowrap">
            生效规则（{query.trim() ? `${matchedRules.length} / ${rules.length}` : rules.length}
            {matchedRules.length > visibleRules.length ? ` · 前 ${visibleRules.length} 条` : ''}）
          </div>
          <div className="flex items-center gap-2 flex-nowrap w-full sm:w-auto">
            <SearchInput
              compact
              aria-label="筛选规则"
              value={query}
              onValueChange={(next) => {
                setQuery(next);
                setVisibleLimit(initialLimit);
              }}
              placeholder="筛选类型 / 域名 / 策略..."
              wrapperClassName="flex-1 min-w-0 sm:flex-none sm:w-60"
            />
            <Button
              size="icon-sm"
              className="shrink-0"
              tooltip="刷新规则"
              aria-label="刷新规则"
              onClick={() => void load()}
              disabled={loading}
            >
              <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
            </Button>
          </div>
        </div>
        {!isDesktop ? (
          <ActiveRulesMobileList
            rules={visibleRules}
            providerMap={providerMap}
            onInspectProvider={(p) => handleOpenProvider(p)}
          />
        ) : (
          <ActiveRulesDesktopTable
            rules={visibleRules}
            providerMap={providerMap}
            onInspectProvider={(p) => handleOpenProvider(p)}
          />
        )}
        {matchedRules.length > visibleRules.length ? (
          <div className="px-4 py-3 flex justify-center">
            <Button size="sm" variant="secondary" onClick={() => setVisibleLimit((n) => n + pageStep)}>
              加载更多（剩余 {(matchedRules.length - visibleRules.length).toLocaleString()} 条）
            </Button>
          </div>
        ) : null}
      </Card>

      <RuleProviderDrawer
        provider={inspectedProvider}
        policies={inspectedProvider ? policiesByProvider.get(inspectedProvider.name) ?? [] : []}
        initialQuery={drawerQuery}
        isLocalBackend={isLocalBackend}
        updating={Boolean(inspectedProvider && busyProvider === inspectedProvider.name)}
        onClose={() => setInspectedName(null)}
        onRefreshProvider={updateProvider}
      />
    </div>
  );
}
