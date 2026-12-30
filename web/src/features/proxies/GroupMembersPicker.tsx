import { ArrowDown, ArrowUp, X } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/Button';
import { SearchInput } from '@/components/ui/Field';
import { PillChip } from '@/components/ui/PillChip';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { stripLeadingDecorEmoji } from '@/lib/proxyMatcher';

interface GroupMembersPickerProps {
  groupName: string;
  members: string[];
  availableMembers: string[];
  onChange: (next: string[]) => void;
}

export function GroupMembersPicker({
  groupName,
  members,
  availableMembers,
  onChange,
}: GroupMembersPickerProps) {
  const [search, setSearch] = useState('');

  const move = (idx: number, delta: number) => {
    const target = idx + delta;
    if (target < 0 || target >= members.length) return;
    const next = [...members];
    [next[idx], next[target]] = [next[target], next[idx]];
    onChange(next);
  };

  const toggle = (item: string) => {
    onChange(members.includes(item) ? members.filter((x) => x !== item) : [...members, item]);
  };

  const candidates = availableMembers.filter(
    (m) => m !== groupName && (!search || m.toLowerCase().includes(search.toLowerCase())),
  );

  return (
    <div className="space-y-4">
      <div className="space-y-2">
        <div className="text-xs font-medium text-ink">成员顺序（{members.length}）</div>
        <div className="space-y-1.5 max-h-44 overflow-y-auto overscroll-contain p-2.5 rounded-card bg-well">
          {members.map((m, i) => (
            <div
              key={`${m}-${i}`}
              className="flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-sm bg-card text-sm"
            >
              <span className="flex items-center gap-2 min-w-0">
                <ProxyAvatar name={m} size="xs" />
                <span className="truncate text-ink">{stripLeadingDecorEmoji(m)}</span>
              </span>
              <div className="flex items-center gap-0.5 shrink-0">
                <Button size="icon-xs" variant="ghost" onClick={() => move(i, -1)} aria-label="上移" tooltip="上移">
                  <ArrowUp className="w-3.5 h-3.5" />
                </Button>
                <Button size="icon-xs" variant="ghost" onClick={() => move(i, 1)} aria-label="下移" tooltip="下移">
                  <ArrowDown className="w-3.5 h-3.5" />
                </Button>
                <Button size="icon-xs" variant="ghost" onClick={() => toggle(m)} aria-label="移除" tooltip="移除">
                  <X className="w-3.5 h-3.5 text-st-err-tx" />
                </Button>
              </div>
            </div>
          ))}
        </div>
      </div>

      <div className="space-y-2">
        <div className="flex items-center justify-between gap-2 flex-nowrap">
          <span className="text-xs font-medium text-ink whitespace-nowrap shrink-0">添加成员</span>
          <SearchInput
            compact
            value={search}
            onValueChange={setSearch}
            placeholder="筛选..."
            aria-label="筛选成员"
            wrapperClassName="w-36 sm:w-44 shrink-0"
          />
        </div>
        <div className="flex flex-wrap gap-1.5 max-h-40 overflow-y-auto overscroll-contain">
          {candidates.map((item) => (
            <PillChip
              key={item}
              tone="brand"
              active={members.includes(item)}
              onClick={() => toggle(item)}
              className="max-w-full"
            >
              <ProxyAvatar name={item} size="xs" />
              <span className="truncate">{stripLeadingDecorEmoji(item)}</span>
            </PillChip>
          ))}
        </div>
      </div>
    </div>
  );
}
