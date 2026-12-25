import { Trash2 } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Select } from '@/components/ui/Field';
import type { RuleSetBinding } from '@/types/rulesets';

interface InstalledRuleSetsCardProps {
  items: RuleSetBinding[];
  targetOptions: string[];
  readOnly: boolean;
  saving: boolean;
  onToggle: (id: string) => void;
  onChangeTarget: (id: string, target: string) => void;
  onRemove: (id: string) => void;
}

export function InstalledRuleSetsCard({
  items,
  targetOptions,
  readOnly,
  saving,
  onToggle,
  onChangeTarget,
  onRemove,
}: InstalledRuleSetsCardProps) {
  if (items.length === 0) return null;

  return (
    <Card>
      <CardHeader
        title={`已引入的开源规则集（${items.length}）`}
        description="订阅自动更新时持续保留；切换策略或开关后立即热重载"
      />
      <div className="divide-y divide-line">
        {items.map((item) => (
          <div
            key={item.id}
            className="flex flex-wrap items-center justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
          >
            <div className="min-w-0 space-y-0.5">
              <div className="flex items-center gap-2 flex-wrap">
                <Badge
                  tone={item.enabled ? 'ok' : 'mute'}
                  disabled={readOnly || saving}
                  onClick={() => onToggle(item.id)}
                >
                  {item.enabled ? '已启用' : '已停用'}
                </Badge>
                <span className="text-sm font-medium text-ink">{item.comment || item.name}</span>
                <span className="mono text-xs text-quiet">{item.name}</span>
                <Badge variant="tag" size="xs" tone="info">{item.format}</Badge>
                <Badge variant="tag" size="xs" tone="mute">{item.behavior}</Badge>
              </div>
              <div className="mono text-2xs text-quiet truncate max-w-xl">{item.url}</div>
            </div>

            <div className="flex items-center gap-2 shrink-0">
              <Select
                disabled={readOnly || saving}
                value={item.target}
                onChange={(e) => onChangeTarget(item.id, e.target.value)}
                className="h-8 w-36 text-xs"
              >
                {!targetOptions.includes(item.target) ? (
                  <option value={item.target}>{item.target}</option>
                ) : null}
                {targetOptions.map((opt) => (
                  <option key={opt} value={opt}>
                    {opt}
                  </option>
                ))}
              </Select>
              {!readOnly ? (
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={saving}
                  onClick={() => onRemove(item.id)}
                  aria-label="移除规则集"
                >
                  <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
                </Button>
              ) : null}
            </div>
          </div>
        ))}
      </div>
    </Card>
  );
}
