import { ArrowDown, ArrowUp, Pencil, Trash2 } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Select } from '@/components/ui/Field';
import { useConfirm } from '@/context/ConfirmContext';
import type { RuleSetBinding } from '@/types/rulesets';

interface InstalledRuleSetsCardProps {
  items: RuleSetBinding[];
  targetOptions: string[];
  readOnly: boolean;
  saving: boolean;
  onToggle: (id: string) => void;
  onChangeTarget: (id: string, target: string) => void;
  onMove: (id: string, delta: number) => void;
  onEdit: (item: RuleSetBinding) => void;
  onRemove: (id: string) => void;
}

export function InstalledRuleSetsCard({
  items,
  targetOptions,
  readOnly,
  saving,
  onToggle,
  onChangeTarget,
  onMove,
  onEdit,
  onRemove,
}: InstalledRuleSetsCardProps) {
  const confirm = useConfirm();

  if (items.length === 0) return null;

  const handleConfirmRemove = async (item: RuleSetBinding) => {
    const ok = await confirm({
      title: `移除规则集「${item.comment || item.name}」？`,
      description: '移除后将取消 RULE-SET 绑定并热重载。',
      confirmText: '移除',
      cancelText: '取消',
      tone: 'danger',
    });
    if (ok) onRemove(item.id);
  };

  return (
    <Card>
      <CardHeader title={`已引入规则集（${items.length}）`} />
      <div className="space-y-2">
        {items.map((item, idx) => (
          <div key={item.id} className="rounded-card bg-well px-3.5 py-2.5">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="min-w-0 space-y-0.5 flex-1">
                <div className="flex items-center gap-1.5 flex-wrap">
                  <Badge
                    variant="pill"
                    size="xs"
                    dot
                    tone={item.enabled ? 'ok' : 'mute'}
                    disabled={readOnly || saving}
                    onClick={() => onToggle(item.id)}
                  >
                    {item.enabled ? '已启用' : '已停用'}
                  </Badge>
                  <span className="text-sm font-medium text-ink mr-0.5">{item.comment || item.name}</span>
                  <span className="mono text-xs text-quiet">{item.name}</span>
                  <Badge variant="tag" size="xs" tone="info">{item.format}</Badge>
                  <Badge variant="tag" size="xs" tone="mute">{item.behavior}</Badge>
                  {item.noResolve ? (
                    <Badge variant="tag" size="xs" tone="warn">no-resolve</Badge>
                  ) : null}
                </div>
                <div className="mono text-2xs text-quiet truncate max-w-xl">{item.url}</div>
              </div>

              <div className="flex flex-wrap items-center justify-between sm:justify-end gap-1 w-full sm:w-auto shrink-0">
                <Select
                  variant="compact"
                  disabled={readOnly || saving}
                  value={item.target}
                  onChange={(e) => onChangeTarget(item.id, e.target.value)}
                  className="flex-1 sm:flex-none sm:w-36 mr-1 min-w-[120px]"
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
                  <div className="inline-flex items-center gap-0.5 shrink-0">
                    <Button
                      size="icon-xs"
                      variant="ghost"
                      disabled={saving || idx === 0}
                      onClick={() => onMove(item.id, -1)}
                      aria-label="上移规则集"
                      tooltip="上移"
                    >
                      <ArrowUp className="w-3.5 h-3.5" />
                    </Button>
                    <Button
                      size="icon-xs"
                      variant="ghost"
                      disabled={saving || idx === items.length - 1}
                      onClick={() => onMove(item.id, 1)}
                      aria-label="下移规则集"
                      tooltip="下移"
                    >
                      <ArrowDown className="w-3.5 h-3.5" />
                    </Button>
                    <Button
                      size="icon-xs"
                      variant="ghost"
                      disabled={saving}
                      onClick={() => onEdit(item)}
                      aria-label="编辑规则集"
                      tooltip="编辑"
                    >
                      <Pencil className="w-3.5 h-3.5" />
                    </Button>
                    <Button
                      size="icon-xs"
                      variant="ghost"
                      disabled={saving}
                      onClick={() => void handleConfirmRemove(item)}
                      aria-label="移除规则集"
                      tooltip="移除"
                    >
                      <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
                    </Button>
                  </div>
                ) : null}
              </div>
            </div>
          </div>
        ))}
      </div>
    </Card>
  );
}
