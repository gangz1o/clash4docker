import { ChevronRight } from 'lucide-react';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import type { RuleProvider } from '@/types/mihomo';
import type { RuleProviderSearchResult } from '@/types/rulesets';

export function policyTone(policy: string): BadgeTone {
  if (policy === 'DIRECT') return 'info';
  if (policy === 'REJECT') return 'err';
  return 'ai';
}

interface RuleProviderSearchResultsProps {
  result: RuleProviderSearchResult;
  providerMap: Map<string, RuleProvider>;
  policiesByProvider: Map<string, string[]>;
  onInspect: (provider: RuleProvider, initialQuery?: string) => void;
  onDismiss: () => void;
}

export function RuleProviderSearchResults({
  result,
  providerMap,
  policiesByProvider,
  onInspect,
  onDismiss,
}: RuleProviderSearchResultsProps) {
  return (
    <div className="rounded-card border border-line bg-well p-3 space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="text-ink font-medium tabular">
          跨规则集内容检索「{result.query}」：共命中{' '}
          <span className="text-brand-ink">{result.totalMatches.toLocaleString()}</span> 条（
          {result.results.length} / {result.scanned} 个规则集）
        </div>
        <button
          type="button"
          onClick={onDismiss}
          className="text-xs text-quiet hover:text-ink border-0 bg-transparent cursor-pointer"
        >
          收起结果
        </button>
      </div>
      {result.results.length === 0 ? (
        <div className="text-xs text-quiet">
          未在已缓存的 {result.scanned} 个规则集中找到包含「{result.query}」的条目
          {result.skipped > 0 ? `（跳过 ${result.skipped} 个尚未缓存的规则集）` : ''}
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
          {result.results.map((hit) => {
            const prov = providerMap.get(hit.name);
            const pols = policiesByProvider.get(hit.name) ?? [];
            return (
              <button
                key={hit.name}
                type="button"
                onClick={() => {
                  if (prov) onInspect(prov, result.query);
                }}
                className="text-left p-2.5 rounded-md bg-card border border-line hover:border-line-strong transition-colors cursor-pointer space-y-1.5"
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5 flex-wrap min-w-0">
                    <span className="text-sm font-medium text-ink truncate">{hit.name}</span>
                    <Badge tone="ok">命中 {hit.matched} 条</Badge>
                    {pols[0] ? <Badge tone={policyTone(pols[0])}>{pols[0]}</Badge> : null}
                  </div>
                  <ChevronRight className="w-3.5 h-3.5 text-quiet shrink-0" />
                </div>
                <div className="flex flex-wrap gap-1">
                  {hit.samples.map((s) => (
                    <Badge key={s} variant="tag" size="xs" tone="mute" className="max-w-full truncate">
                      {s}
                    </Badge>
                  ))}
                </div>
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}
