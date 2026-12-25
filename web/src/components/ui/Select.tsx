import { Check, ChevronDown } from 'lucide-react';
import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ChangeEvent,
  type KeyboardEvent,
  type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';
import {
  computeSelectMenuCoords,
  createSyntheticSelectEvent,
  findNextEnabledIndex,
  parseSelectChildren,
  type SelectMenuCoords,
  type SelectOptionItem,
} from '@/components/ui/selectUtils';

export type { SelectOptionItem };

export interface SelectProps {
  value?: string | number | readonly string[];
  defaultValue?: string | number | readonly string[];
  onChange?: (e: ChangeEvent<HTMLSelectElement>) => void;
  disabled?: boolean;
  required?: boolean;
  name?: string;
  id?: string;
  title?: string;
  className?: string;
  'aria-label'?: string;
  variant?: 'default' | 'compact' | 'pill';
  placeholder?: string;
  options?: SelectOptionItem[];
  align?: 'left' | 'right';
  leadingIcon?: ReactNode;
  children?: ReactNode;
}

export function Select({
  value,
  defaultValue,
  onChange,
  disabled = false,
  name,
  id,
  title,
  className = '',
  'aria-label': ariaLabel,
  variant = 'default',
  placeholder = '请选择',
  options,
  align = 'left',
  leadingIcon,
  children,
}: SelectProps) {
  const listboxId = useId();
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);
  const [open, setOpen] = useState(false);
  const [innerValue, setInnerValue] = useState(() =>
    defaultValue !== undefined ? String(defaultValue) : '',
  );
  const [highlightIdx, setHighlightIdx] = useState(-1);
  const [coords, setCoords] = useState<SelectMenuCoords>({
    left: 0,
    top: 0,
    minWidth: 148,
    maxWidth: 320,
  });

  const items = useMemo(() => options ?? parseSelectChildren(children), [options, children]);
  const controlled = value !== undefined;
  const currentValue = controlled ? String(value ?? '') : innerValue;
  const selectedIndex = useMemo(
    () => items.findIndex((item) => item.value === currentValue),
    [items, currentValue],
  );
  const selectedItem = selectedIndex >= 0 ? items[selectedIndex] : null;

  const commitSelection = useCallback(
    (item: SelectOptionItem) => {
      if (item.disabled) return;
      if (!controlled) setInnerValue(item.value);
      setOpen(false);
      if (item.value !== currentValue) {
        onChange?.(createSyntheticSelectEvent(item.value, name));
      }
      triggerRef.current?.focus();
    },
    [controlled, currentValue, name, onChange],
  );

  const openMenu = useCallback(() => {
    if (disabled || items.length === 0) return;
    setOpen(true);
    setHighlightIdx(
      selectedIndex >= 0 && !items[selectedIndex]?.disabled
        ? selectedIndex
        : findNextEnabledIndex(items, -1, 1),
    );
  }, [disabled, items, selectedIndex]);

  useLayoutEffect(() => {
    if (!open) return;
    const update = () => {
      if (triggerRef.current) {
        setCoords(computeSelectMenuCoords(triggerRef.current.getBoundingClientRect(), align));
      }
    };
    update();
    window.addEventListener('resize', update);
    window.addEventListener('scroll', update, true);
    return () => {
      window.removeEventListener('resize', update);
      window.removeEventListener('scroll', update, true);
    };
  }, [open, align]);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: MouseEvent) => {
      const t = e.target as Node;
      if (triggerRef.current?.contains(t) || menuRef.current?.contains(t)) return;
      setOpen(false);
    };
    document.addEventListener('mousedown', onPointerDown);
    return () => document.removeEventListener('mousedown', onPointerDown);
  }, [open]);

  useEffect(() => {
    if (!open || highlightIdx < 0 || !menuRef.current) return;
    menuRef.current.querySelector<HTMLElement>(`[data-opt-idx="${highlightIdx}"]`)?.scrollIntoView({
      block: 'nearest',
    });
  }, [open, highlightIdx]);

  const handleKeyDown = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (disabled) return;
    if (!open) {
      if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) {
        e.preventDefault();
        openMenu();
      }
      return;
    }
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      e.nativeEvent.stopPropagation();
      setOpen(false);
    } else if (e.key === 'Tab') {
      setOpen(false);
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      setHighlightIdx((idx) => findNextEnabledIndex(items, idx < 0 ? -1 : idx, 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setHighlightIdx((idx) => findNextEnabledIndex(items, idx < 0 ? 0 : idx, -1));
    } else if (e.key === 'Home') {
      e.preventDefault();
      setHighlightIdx(findNextEnabledIndex(items, -1, 1));
    } else if (e.key === 'End') {
      e.preventDefault();
      setHighlightIdx(findNextEnabledIndex(items, 0, -1));
    } else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      const target = items[highlightIdx];
      if (target && !target.disabled) commitSelection(target);
    }
  };

  const variantCls = variant === 'compact' ? 'is-compact' : variant === 'pill' ? 'is-pill' : '';
  let lastGroup: string | undefined;

  return (
    <>
      <button
        ref={triggerRef}
        id={id}
        type="button"
        role="combobox"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={open ? listboxId : undefined}
        aria-label={ariaLabel}
        title={title ?? selectedItem?.label}
        disabled={disabled}
        onClick={() => (open ? setOpen(false) : openMenu())}
        onKeyDown={handleKeyDown}
        className={`ui-select-trigger ${variantCls} ${open ? 'is-open' : ''} ${className}`}
      >
        <span className="inline-flex items-center gap-1.5 min-w-0 flex-1">
          {leadingIcon}
          <span className={`truncate ${selectedItem ? 'text-ink' : 'text-quiet'}`}>
            {selectedItem ? selectedItem.label : placeholder}
          </span>
        </span>
        <ChevronDown className="ui-select-chevron w-3.5 h-3.5" aria-hidden="true" />
      </button>

      {open
        ? createPortal(
            <div
              ref={menuRef}
              id={listboxId}
              role="listbox"
              aria-label={ariaLabel}
              style={{
                position: 'fixed',
                left: `${coords.left}px`,
                top: coords.top !== undefined ? `${coords.top}px` : undefined,
                bottom: coords.bottom !== undefined ? `${coords.bottom}px` : undefined,
                minWidth: `${coords.minWidth}px`,
                maxWidth: `${coords.maxWidth}px`,
              }}
              className="z-[65] ui-select-menu"
            >
              {items.map((item, idx) => {
                const showGroup = Boolean(item.group && item.group !== lastGroup);
                if (item.group) lastGroup = item.group;
                const isSelected = item.value === currentValue;
                const isHighlighted = idx === highlightIdx;
                return (
                  <div key={`${item.group ?? ''}-${item.value}-${idx}`}>
                    {showGroup ? <div className="ui-select-group-label">{item.group}</div> : null}
                    <button
                      type="button"
                      role="option"
                      data-opt-idx={idx}
                      aria-selected={isSelected}
                      disabled={item.disabled}
                      onMouseEnter={() => !item.disabled && setHighlightIdx(idx)}
                      onMouseDown={(e) => e.preventDefault()}
                      onClick={() => commitSelection(item)}
                      className={`ui-select-option ${isSelected ? 'is-selected' : ''} ${
                        isHighlighted && !isSelected ? 'is-highlighted' : ''
                      } ${item.disabled ? 'is-disabled' : ''}`}
                    >
                      <span className="truncate">{item.label}</span>
                      {isSelected ? <Check className="w-3.5 h-3.5 shrink-0" aria-hidden="true" /> : null}
                    </button>
                  </div>
                );
              })}
            </div>,
            document.body,
          )
        : null}
    </>
  );
}
