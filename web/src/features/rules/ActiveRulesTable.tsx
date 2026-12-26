import { ChevronRight, RefreshCw } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { SearchInput } from '@/components/ui/Field';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/Table';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { ActiveRulesMobileList } from '@/features/rules/ActiveRulesMobileList';
import { RuleProviderDrawer } from '@/features/rules/RuleProviderDrawer';
import { RuleProvidersCard } from '@/features/rules/RuleProvidersCard';
import { policyTone } from '@/features/rules/RuleProviderSearchResults';
import type { RuleEntry, RuleProvider } from '@/types/mihomo';

const INITIAL_RULES_LIMIT = 200;

export function ActiveRulesTable() {
  const { activeBackendId } = useAppSession();
  const { push } = useToast();
  const [rules, setRules] = useState<RuleEntry[]>([]);
  const [providers, setProviders] = useState<RuleProvider[]>([]);
  const [query, setQuery] = useState('');
  const [visibleLimit, setVisibleLimit] = useState(INITIAL_RULES_LIMIT);
  const [loading, setLoading] = useState(true);
  const [busyProvider, setBusyProvider] = useState('');
  const [updatingAll, setUpdatingAll] = useState(false);
  const [updateProgress, setUpdateProgress] = useState<{ done: number; total: number } | null>(null);
  const [inspectedName, setInspectedName] = useState<string | null>(null);
  const [drawerQuery, setDrawerQuery] = useState('');

  const isLocalBackend = !activeBackendId || activeBackendId === 'local';

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [rulesRes, provRes] = await Promise.all([
        mihomoApi.getRules(activeBackendId),
        mihomoApi.getRuleProviders(activeBackendId).catch(() => ({ providers: {} })),
      ]);
      setRules(rulesRes.rules ?? []);
      setProviders(Object.values(provRes.providers ?? {}).sort((a, b) => a.name.localeCompare(b.name)));
    } catch (err) {
      push('err', err instanceof Error ? err.message : '加载规则失败');
    } finally {
      setLoading(false);
    }
  }, [activeBackendId, push]);

  useEffect(() => { void load(); }, [load]);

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
      (r) => r.type.toLowerCase().includes(q) || r.payload.toLowerCase().includes(q) || r.proxy.toLowerCase().includes(q),
    );
  }, [rules, query]);

  const visibleRules = matchedRules.slice(0, visibleLimit);
  const inspectedProvider = inspectedName ? providerMap.get(inspectedName) ?? null : null;

  const handleOpenProvider = (provider: RuleProvider, initialQ = '') => {
    setDrawerQuery(initialQ);
    setInspectedName(provider.name);
  };

  const handleUpdateProvider = async (name: string) => {
    setBusyProvider(name);
    try {
      await mihomoApi.updateRuleProvider(activeBackendId, name);
      await load();
      push('ok', `规则集「${name}」已刷新`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '刷新失败');
    } finally {
      setBusyProvider('');
    }
  };

  const handleUpdateAllProviders = async () => {
    if (providers.length === 0 || updatingAll) return;
    setUpdatingAll(true);
    const total = providers.length;
    setUpdateProgress({ done: 0, total });
    let okCount = 0;
    let failCount = 0;
    let cursor = 0;
    try {
      const worker = async () => {
        while (cursor < total) {
          const item = providers[cursor++];
          try {
            await mihomoApi.updateRuleProvider(activeBackendId, item.name);
            okCount += 1;
          } catch {
            failCount += 1;
          } finally {
            setUpdateProgress({ done: okCount + failCount, total });
          }
        }
      };
      await Promise.all(Array.from({ length: Math.min(4, total) }, worker));
      await load();
      push(failCount === 0 ? 'ok' : 'warn', failCount === 0 ? `全部 ${okCount} 个规则集已刷新` : `已刷新 ${okCount} 个规则集，${failCount} 个刷新失败`);
    } finally {
      setUpdatingAll(false);
      setUpdateProgress(null);
    }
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
          onUpdateProvider={handleUpdateProvider}
          onUpdateAll={handleUpdateAllProviders}
        />
      ) : null}

      <Card className="p-0 overflow-hidden">
        <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-2">
          <div className="text-base font-medium text-ink tabular">
            当前生效规则（
            {query.trim() ? `匹配 ${matchedRules.length} / 共 ${rules.length} 条` : `共 ${rules.length} 条`}
            {matchedRules.length > visibleRules.length ? `，当前展示前 ${visibleRules.length} 条` : ''}）
          </div>
          <div className="flex items-center gap-2 w-full sm:w-auto">
            <SearchInput
              compact
              aria-label="筛选规则"
              value={query}
              onValueChange={(next) => { setQuery(next); setVisibleLimit(INITIAL_RULES_LIMIT); }}
              placeholder="筛选类型 / 域名 / 规则集 / 策略..."
              wrapperClassName="flex-1 sm:flex-none sm:w-60"
            />
            <Button size="icon-sm" tooltip="刷新规则" aria-label="刷新规则" onClick={() => void load()} disabled={loading}>
              <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
            </Button>
          </div>
        </div>
        <ActiveRulesMobileList
          rules={visibleRules}
          providerMap={providerMap}
          onInspectProvider={(p) => handleOpenProvider(p)}
        />
        <Table wrapperClassName="hidden md:block">
          <TableHeader>
            <TableRow>
              <TableHead>类型</TableHead>
              <TableHead>匹配内容</TableHead>
              <TableHead>出站策略</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {visibleRules.map((rule, idx) => {
              const linkedProvider =
                rule.type.toLowerCase() === 'ruleset' || rule.type.toLowerCase() === 'rule-set'
                  ? providerMap.get(rule.payload)
                  : undefined;
              return (
                <TableRow key={`${rule.type}-${rule.payload}-${idx}`}>
                  <TableCell><Badge variant="tag" size="xs" tone={linkedProvider ? 'info' : 'mute'}>{rule.type}</Badge></TableCell>
                  <TableCell className="mono text-sm">
                    {linkedProvider ? (
                      <Button
                        size="xs"
                        variant="ghost"
                        onClick={() => handleOpenProvider(linkedProvider)}
                        className="h-auto px-1.5 py-0.5 mono text-sm text-brand-ink hover:text-brand-ink"
                      >
                        <span>{rule.payload}</span>
                        <span className="text-2xs text-quiet tabular">({linkedProvider.ruleCount.toLocaleString()} 条)</span>
                        <ChevronRight className="w-3.5 h-3.5" />
                      </Button>
                    ) : rule.payload || '-'}
                  </TableCell>
                  <TableCell><Badge tone={policyTone(rule.proxy)}>{rule.proxy}</Badge></TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
        {matchedRules.length > visibleRules.length ? (
          <div className="px-4 py-3 border-t border-line flex justify-center">
            <Button size="sm" variant="secondary" onClick={() => setVisibleLimit((n) => n + 300)}>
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
        onRefreshProvider={handleUpdateProvider}
      />
    </div>
  );
}
