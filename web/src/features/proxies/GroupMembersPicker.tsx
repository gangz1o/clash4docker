import { ArrowDown, ArrowUp, X } from 'lucide-react';
import { useState } from 'react';
import { Input } from '@/components/ui/Field';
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
        <div className="text-xs font-medium text-ink">当前成员顺序（{members.length}）</div>
        <div className="space-y-1 max-h-44 overflow-y-auto p-2 rounded-md bg-well">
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
                <button
                  type="button"
                  onClick={() => move(i, -1)}
                  aria-label="上移"
                  className="p-1 text-ink-2 hover:text-ink bg-transparent border-0 cursor-pointer"
                >
                  <ArrowUp className="w-3.5 h-3.5" />
                </button>
                <button
                  type="button"
                  onClick={() => move(i, 1)}
                  aria-label="下移"
                  className="p-1 text-ink-2 hover:text-ink bg-transparent border-0 cursor-pointer"
                >
                  <ArrowDown className="w-3.5 h-3.5" />
                </button>
                <button
                  type="button"
                  onClick={() => toggle(m)}
                  aria-label="移除"
                  className="p-1 text-st-err-tx bg-transparent border-0 cursor-pointer"
                >
                  <X className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
          ))}
        </div>
      </div>

      <div className="space-y-2">
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs font-medium text-ink">添加节点 / 分组</span>
          <div className="relative w-44">
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="筛选..."
              className="h-7 pr-7 text-xs"
            />
            {search ? (
              <button
                type="button"
                onClick={() => setSearch('')}
                aria-label="清空筛选"
                className="absolute right-2 top-1/2 -translate-y-1/2 p-0.5 text-quiet hover:text-ink border-0 bg-transparent cursor-pointer"
              >
                <X className="w-3 h-3" />
              </button>
            ) : null}
          </div>
        </div>
        <div className="flex flex-wrap gap-1.5 max-h-40 overflow-y-auto">
          {candidates.map((item) => (
            <PillChip
              key={item}
              tone="brand"
              active={members.includes(item)}
              onClick={() => toggle(item)}
            >
              <ProxyAvatar name={item} size="xs" />
              <span>{stripLeadingDecorEmoji(item)}</span>
            </PillChip>
          ))}
        </div>
      </div>
    </div>
  );
}
