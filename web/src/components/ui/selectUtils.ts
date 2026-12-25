import { Children, isValidElement, type ChangeEvent, type ReactNode } from 'react';

export interface SelectOptionItem {
  value: string;
  label: string;
  disabled?: boolean;
  group?: string;
}

function extractText(node: ReactNode): string {
  if (node === null || node === undefined || typeof node === 'boolean') return '';
  if (typeof node === 'string' || typeof node === 'number') return String(node);
  if (Array.isArray(node)) return node.map(extractText).join('');
  if (isValidElement<{ children?: ReactNode }>(node)) {
    return extractText(node.props.children);
  }
  return '';
}

export function parseSelectChildren(
  children: ReactNode,
  currentGroup?: string,
): SelectOptionItem[] {
  const result: SelectOptionItem[] = [];

  Children.forEach(children, (child) => {
    if (!isValidElement<Record<string, unknown>>(child)) return;

    if (typeof child.type === 'string') {
      if (child.type === 'optgroup') {
        const groupLabel = String(child.props.label ?? '');
        const groupDisabled = Boolean(child.props.disabled);
        const nested = parseSelectChildren(child.props.children as ReactNode, groupLabel);
        for (const item of nested) {
          result.push({ ...item, disabled: groupDisabled || item.disabled });
        }
        return;
      }

      if (child.type === 'option') {
        const label = extractText(child.props.children as ReactNode).trim();
        const rawVal = child.props.value;
        const value = rawVal !== undefined && rawVal !== null ? String(rawVal) : label;
        result.push({
          value,
          label: label || value,
          disabled: Boolean(child.props.disabled),
          group: currentGroup,
        });
        return;
      }
    }

    if (child.props && 'children' in child.props) {
      result.push(...parseSelectChildren(child.props.children as ReactNode, currentGroup));
    }
  });

  return result;
}

export function createSyntheticSelectEvent(
  value: string,
  name?: string,
): ChangeEvent<HTMLSelectElement> {
  const target = { value, name: name ?? '' } as HTMLSelectElement;
  return {
    target,
    currentTarget: target,
    preventDefault: () => {},
    stopPropagation: () => {},
  } as ChangeEvent<HTMLSelectElement>;
}

export function findNextEnabledIndex(
  items: SelectOptionItem[],
  startIdx: number,
  step: 1 | -1,
): number {
  if (items.length === 0) return -1;
  let idx = startIdx;
  for (let i = 0; i < items.length; i += 1) {
    idx = (idx + step + items.length) % items.length;
    if (!items[idx]?.disabled) return idx;
  }
  return -1;
}

export interface SelectMenuCoords {
  left: number;
  top?: number;
  bottom?: number;
  minWidth: number;
  maxWidth: number;
}

export function computeSelectMenuCoords(
  rect: DOMRect,
  align: 'left' | 'right',
): SelectMenuCoords {
  const vw = window.innerWidth;
  const vh = window.innerHeight;
  const margin = 10;
  const minWidth = Math.min(Math.max(rect.width, 148), vw - margin * 2);
  const maxWidth = Math.min(Math.max(rect.width + 80, 280), vw - margin * 2);
  const rawLeft = align === 'right' ? rect.right - minWidth : rect.left;
  const left = Math.max(margin, Math.min(rawLeft, vw - minWidth - margin));
  const spaceBelow = vh - rect.bottom - margin;
  const spaceAbove = rect.top - margin;

  if (spaceBelow < 220 && spaceAbove > spaceBelow) {
    return { left, bottom: Math.max(margin, vh - rect.top + 6), minWidth, maxWidth };
  }
  return { left, top: Math.max(margin, rect.bottom + 6), minWidth, maxWidth };
}
