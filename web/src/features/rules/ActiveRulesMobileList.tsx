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
    <div className="md:hidden px-3.5 pb-3.5 space-y-2">
      {rules.map((rule, idx) => {
        const lowerType = rule.type.toLowerCase();
        const linkedProvider =
          lowerType === 'ruleset' || lowerType === 'rule-set'
            ? providerMap.get(rule.payload)
            : undefined;
        return (
          <div key={`${rule.type}-${rule.payload}-${idx}`} className="px-3.5 py-2.5 rounded-card bg-well space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <Badge variant="tag" size="xs" tone={linkedProvider ? 'info' : 'mute'}>
                {rule.type}
              </Badge>
              <Badge tone={policyTone(rule.proxy)}>{rule.proxy}</Badge>
            </div>
            <div className="mono text-xs text-ink break-all">
              {linkedProvider ? (
                <Button
                  size="xs"
                  variant="ghost"
                  onClick={() => onInspectProvider(linkedProvider)}
                  className="h-auto px-1 py-0.5 text-left mono text-xs text-brand-ink hover:text-brand-ink whitespace-normal"
                >
                  <span>{rule.payload}</span>
                  <span className="text-2xs text-quiet tabular shrink-0">
                    ({linkedProvider.ruleCount.toLocaleString()} 条)
                  </span>
                  <ChevronRight className="w-3.5 h-3.5 shrink-0" />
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
