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
