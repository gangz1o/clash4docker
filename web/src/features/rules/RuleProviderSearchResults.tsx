import { ChevronRight } from 'lucide-react';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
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
    <div className="rounded-card bg-well p-3.5 space-y-2.5">
      <div className="flex items-center justify-between gap-2 text-xs min-w-0">
        <div className="text-ink font-medium tabular truncate min-w-0">
          「{result.query}」命中{' '}
          <span className="text-brand-ink">{result.totalMatches.toLocaleString()}</span> 条（
          {result.results.length}/{result.scanned} 规则集）
        </div>
        <Button size="xs" variant="ghost" className="shrink-0" onClick={onDismiss}>
          收起
        </Button>
      </div>
      {result.results.length === 0 ? (
        <div className="text-xs text-quiet">
          未在 {result.scanned} 个已缓存规则集中命中「{result.query}」
          {result.skipped > 0 ? `（跳过 ${result.skipped} 个未缓存）` : ''}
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
                className="text-left p-3 rounded-card bg-card border-0 hover:shadow-card-hover transition-shadow cursor-pointer space-y-1.5 min-w-0"
              >
                <div className="flex items-center justify-between gap-2 min-w-0">
                  <span className="text-sm font-medium text-ink truncate min-w-0 flex-1">{hit.name}</span>
                  <ChevronRight className="w-3.5 h-3.5 text-quiet shrink-0" />
                </div>
                <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
                  <Badge size="xs" tone="ok" className="shrink-0">命中 {hit.matched} 条</Badge>
                  {pols[0] ? <Badge size="xs" tone={policyTone(pols[0])} className="shrink-0">{pols[0]}</Badge> : null}
                </div>
                <div className="flex items-center gap-1 flex-nowrap overflow-x-auto no-scrollbar">
                  {hit.samples.map((s) => (
                    <Badge key={s} variant="tag" size="xs" tone="mute" className="shrink-0">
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
