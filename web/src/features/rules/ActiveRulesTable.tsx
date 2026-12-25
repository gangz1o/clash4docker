import { ChevronRight, RefreshCw, Search } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Input } from '@/components/ui/Field';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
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
      const sortedProviders = Object.values(provRes.providers ?? {}).sort((a, b) =>
        a.name.localeCompare(b.name),
      );
      setRules(rulesRes.rules ?? []);
      setProviders(sortedProviders);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '加载规则失败');
    } finally {
      setLoading(false);
    }
  }, [activeBackendId, push]);

  useEffect(() => {
    void load();
  }, [load]);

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
    if (providers.length === 0) return;
    setUpdatingAll(true);
    let okCount = 0;
    let failCount = 0;
    try {
      for (const p of providers) {
        try {
          await mihomoApi.updateRuleProvider(activeBackendId, p.name);
          okCount++;
        } catch {
          failCount++;
        }
      }
      await load();
      if (failCount === 0) {
        push('ok', `全部 ${okCount} 个规则集已刷新`);
      } else {
        push('warn', `已刷新 ${okCount} 个规则集，${failCount} 个刷新失败`);
      }
    } finally {
      setUpdatingAll(false);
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
          onInspect={handleOpenProvider}
          onUpdateProvider={handleUpdateProvider}
          onUpdateAll={handleUpdateAllProviders}
        />
      ) : null}

      <Card className="p-0 overflow-hidden">
        <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-2">
          <div className="text-base font-medium text-ink tabular">
            当前生效规则（
            {query.trim()
              ? `匹配 ${matchedRules.length} / 共 ${rules.length} 条`
              : `共 ${rules.length} 条`}
            {matchedRules.length > visibleRules.length ? `，当前展示前 ${visibleRules.length} 条` : ''}）
          </div>
          <div className="flex items-center gap-2">
            <div className="relative w-60">
              <Search className="w-3.5 h-3.5 text-quiet absolute left-3 top-1/2 -translate-y-1/2" />
              <Input
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value);
                  setVisibleLimit(INITIAL_RULES_LIMIT);
                }}
                placeholder="筛选类型 / 域名 / 规则集 / 策略..."
                className="pl-8 h-8 text-xs"
              />
            </div>
            <Button size="sm" onClick={() => void load()} disabled={loading}>
              <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
            </Button>
          </div>
        </div>
        <div className="overflow-x-auto">
          <table className="data-table">
            <thead>
              <tr>
                <th>类型</th>
                <th>匹配内容</th>
                <th>出站策略</th>
              </tr>
            </thead>
            <tbody>
              {visibleRules.map((rule, idx) => {
                const linkedProvider =
                  rule.type.toLowerCase() === 'ruleset' || rule.type.toLowerCase() === 'rule-set'
                    ? providerMap.get(rule.payload)
                    : undefined;
                return (
                  <tr key={`${rule.type}-${rule.payload}-${idx}`}>
                    <td>
                      <Badge variant="tag" size="xs" tone={linkedProvider ? 'info' : 'mute'}>
                        {rule.type}
                      </Badge>
                    </td>
                    <td className="mono text-sm">
                      {linkedProvider ? (
                        <button
                          type="button"
                          onClick={() => handleOpenProvider(linkedProvider)}
                          className="inline-flex items-center gap-1.5 text-left mono text-sm text-brand-ink hover:underline border-0 bg-transparent p-0 cursor-pointer"
                        >
                          <span>{rule.payload}</span>
                          <span className="text-2xs text-quiet tabular">
                            ({linkedProvider.ruleCount.toLocaleString()} 条)
                          </span>
                          <ChevronRight className="w-3.5 h-3.5" />
                        </button>
                      ) : (
                        rule.payload || '-'
                      )}
                    </td>
                    <td>
                      <Badge tone={policyTone(rule.proxy)}>{rule.proxy}</Badge>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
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
