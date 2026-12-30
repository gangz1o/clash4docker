import { ChevronRight } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/Table';
import { policyTone } from '@/features/rules/RuleProviderSearchResults';
import type { RuleEntry, RuleProvider } from '@/types/mihomo';

interface ActiveRulesDesktopTableProps {
  rules: RuleEntry[];
  providerMap: Map<string, RuleProvider>;
  onInspectProvider: (provider: RuleProvider) => void;
}

export function ActiveRulesDesktopTable({
  rules,
  providerMap,
  onInspectProvider,
}: ActiveRulesDesktopTableProps) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>类型</TableHead>
          <TableHead>匹配内容</TableHead>
          <TableHead>出站策略</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rules.map((rule, idx) => {
          const lowerType = rule.type.toLowerCase();
          const linkedProvider =
            lowerType === 'ruleset' || lowerType === 'rule-set'
              ? providerMap.get(rule.payload)
              : undefined;
          return (
            <TableRow key={`${rule.type}-${rule.payload}-${idx}`}>
              <TableCell>
                <Badge variant="tag" size="xs" tone={linkedProvider ? 'info' : 'mute'}>
                  {rule.type}
                </Badge>
              </TableCell>
              <TableCell className="mono text-sm">
                {linkedProvider ? (
                  <Button
                    size="xs"
                    variant="ghost"
                    onClick={() => onInspectProvider(linkedProvider)}
                    className="h-auto px-1.5 py-0.5 mono text-sm text-brand-ink hover:text-brand-ink"
                  >
                    <span>{rule.payload}</span>
                    <span className="text-2xs text-quiet tabular">
                      ({linkedProvider.ruleCount.toLocaleString()} 条)
                    </span>
                    <ChevronRight className="w-3.5 h-3.5" />
                  </Button>
                ) : (
                  rule.payload || '-'
                )}
              </TableCell>
              <TableCell>
                <Badge tone={policyTone(rule.proxy)}>{rule.proxy}</Badge>
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}
