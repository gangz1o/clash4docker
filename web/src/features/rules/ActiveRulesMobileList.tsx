import { ChevronRight } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { policyTone } from '@/features/rules/RuleProviderSearchResults';
import type { RuleEntry, RuleProvider } from '@/types/mihomo';

interface ActiveRulesMobileListProps {
  rules: RuleEntry[];
  providerMap: Map<string, RuleProvider>;
  onInspectProvider: (provider: RuleProvider) => void;
}

export function ActiveRulesMobileList({
  rules,
  providerMap,
  onInspectProvider,
}: ActiveRulesMobileListProps) {
  return (
    <div className="px-3.5 pb-3.5 space-y-2">
      {rules.map((rule, idx) => {
        const lowerType = rule.type.toLowerCase();
        const linkedProvider =
          lowerType === 'ruleset' || lowerType === 'rule-set'
            ? providerMap.get(rule.payload)
            : undefined;
        return (
          <div key={`${rule.type}-${rule.payload}-${idx}`} className="mobile-list-card px-3.5 py-2.5 rounded-card bg-well space-y-1.5">
            <div className="flex items-center justify-between gap-2 min-w-0">
              <Badge variant="tag" size="xs" tone={linkedProvider ? 'info' : 'mute'} className="shrink-0">
                {rule.type}
              </Badge>
              <Badge size="xs" tone={policyTone(rule.proxy)} className="min-w-0 max-w-[60%]">
                <span className="truncate">{rule.proxy}</span>
              </Badge>
            </div>
            <div className="mono text-xs text-ink break-all">
              {linkedProvider ? (
                <Button
                  size="xs"
                  variant="ghost"
                  onClick={() => onInspectProvider(linkedProvider)}
                  className="w-full justify-between h-auto px-0 py-0.5 text-left mono text-xs text-brand-ink hover:text-brand-ink"
                >
                  <span className="truncate min-w-0">{rule.payload}</span>
                  <span className="inline-flex items-center gap-0.5 text-2xs text-quiet tabular shrink-0 whitespace-nowrap">
                    ({linkedProvider.ruleCount.toLocaleString()} 条)
                    <ChevronRight className="w-3.5 h-3.5" />
                  </span>
                </Button>
              ) : (
                rule.payload || '-'
              )}
            </div>
          </div>
        );
      })}
    </div>
  );
}
