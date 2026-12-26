import { Select as BaseSelect } from '@base-ui/react/select';
import { Check, ChevronDown, Search } from 'lucide-react';
import { useMemo, useState, type ChangeEvent, type ReactNode } from 'react';
import {
  createSyntheticSelectEvent,
  parseSelectChildren,
  type SelectOptionItem,
} from '@/components/ui/selectUtils';
import { cn } from '@/lib/cn';

export type { SelectOptionItem };

export interface SelectProps {
  value?: string | number | readonly string[];
  defaultValue?: string | number | readonly string[];
  onChange?: (e: ChangeEvent<HTMLSelectElement>) => void;
  disabled?: boolean;
  required?: boolean;
  name?: string;
  id?: string;
  className?: string;
  'aria-label'?: string;
  variant?: 'default' | 'compact' | 'pill';
  placeholder?: string;
  options?: SelectOptionItem[];
  align?: 'left' | 'right';
  leadingIcon?: ReactNode;
  searchable?: boolean;
  searchPlaceholder?: string;
  children?: ReactNode;
}

export function Select({
  value,
  defaultValue,
  onChange,
  disabled = false,
  required,
  name,
  id,
  className,
  'aria-label': ariaLabel,
  variant = 'default',
  placeholder = '请选择',
  options,
  align = 'left',
  leadingIcon,
  searchable,
  searchPlaceholder = '搜索选项...',
  children,
}: SelectProps) {
  const [innerValue, setInnerValue] = useState(() =>
    defaultValue !== undefined ? String(defaultValue) : '',
  );

  const items = useMemo(() => options ?? parseSelectChildren(children), [options, children]);
  const controlled = value !== undefined;
  const currentValue = controlled ? String(value ?? '') : innerValue;
  const selectedItem = useMemo(
    () => items.find((item) => item.value === currentValue) ?? null,
    [items, currentValue],
  );

  const enableSearch = searchable ?? items.length >= 12;

  const grouped = useMemo(() => {
    const sections: { group?: string; items: SelectOptionItem[] }[] = [];
    for (const item of items) {
      const last = sections[sections.length - 1];
      if (last && last.group === item.group) {
        last.items.push(item);
      } else {
        sections.push({ group: item.group, items: [item] });
      }
    }
    return sections;
  }, [items]);

  const variantCls = variant === 'compact' ? 'is-compact' : variant === 'pill' ? 'is-pill' : '';

  const selectRoot = (
    <BaseSelect.Root
      value={currentValue}
      disabled={disabled || items.length === 0}
      required={required}
      name={name}
      onValueChange={(next) => {
        const val = next == null ? '' : String(next);
        if (!controlled) setInnerValue(val);
        if (val !== currentValue) {
          onChange?.(createSyntheticSelectEvent(val, name));
        }
      }}
    >
      <BaseSelect.Trigger
        id={id}
        aria-label={ariaLabel}
        className={cn('ui-select-trigger', variantCls, className)}
      >
        <span className="inline-flex items-center gap-1.5 min-w-0 flex-1">
          {leadingIcon}
          <span className={cn('truncate', selectedItem ? 'text-ink' : 'text-quiet')}>
            {selectedItem ? selectedItem.label : placeholder}
          </span>
        </span>
        <BaseSelect.Icon className="inline-flex items-center">
          <ChevronDown className="ui-select-chevron w-3.5 h-3.5" aria-hidden="true" />
        </BaseSelect.Icon>
      </BaseSelect.Trigger>

      <BaseSelect.Portal>
        <BaseSelect.Positioner
          align={align === 'right' ? 'end' : 'start'}
          sideOffset={6}
          alignItemWithTrigger={false}
          className="z-[75]"
        >
          <BaseSelect.Popup className="ui-select-popup">
            {enableSearch ? (
              <div className="p-1 pb-1.5 border-b border-line mb-1">
                <div className="relative flex items-center">
                  <Search
                    className="w-3.5 h-3.5 text-quiet absolute left-2.5 pointer-events-none"
                    aria-hidden="true"
                  />
                  <BaseSelect.Input
                    placeholder={searchPlaceholder}
                    aria-label={searchPlaceholder}
                    className="w-full h-7 pl-7 pr-2 rounded-sm bg-well text-xs text-ink placeholder:text-quiet border border-transparent focus:border-brand outline-none"
                  />
                </div>
              </div>
            ) : null}

            <BaseSelect.List className="max-h-[260px] overflow-y-auto outline-none">
              {enableSearch ? (
                <BaseSelect.Empty className="py-5 text-center text-xs text-quiet empty:hidden">
                  无匹配选项
                </BaseSelect.Empty>
              ) : null}
              {grouped.map((sec, secIdx) => {
                const list = sec.items.map((item, idx) => (
                  <BaseSelect.Item
                    key={`${sec.group ?? ''}-${item.value}-${idx}`}
                    value={item.value}
                    label={`${item.label} ${item.value} ${item.group ?? ''}`.trim()}
                    disabled={item.disabled}
                    className="ui-select-option"
                  >
                    <BaseSelect.ItemText className="truncate">{item.label}</BaseSelect.ItemText>
                    <BaseSelect.ItemIndicator className="shrink-0 inline-flex items-center">
                      <Check className="w-3.5 h-3.5" aria-hidden="true" />
                    </BaseSelect.ItemIndicator>
                  </BaseSelect.Item>
                ));

                if (!sec.group) return <div key={`ungrouped-${secIdx}`}>{list}</div>;
                return (
                  <BaseSelect.Group key={`${sec.group}-${secIdx}`}>
                    <BaseSelect.GroupLabel className="px-2.5 pt-2 pb-1 text-2xs font-semibold text-quiet tracking-wide">
                      {sec.group}
                    </BaseSelect.GroupLabel>
                    {list}
                  </BaseSelect.Group>
                );
              })}
            </BaseSelect.List>
          </BaseSelect.Popup>
        </BaseSelect.Positioner>
      </BaseSelect.Portal>
    </BaseSelect.Root>
  );

  return enableSearch ? (
    <BaseSelect.FilterProvider autoHighlight>{selectRoot}</BaseSelect.FilterProvider>
  ) : (
    selectRoot
  );
}
