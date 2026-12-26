import { ArrowDown, ArrowUp, ArrowUpDown } from 'lucide-react';
import type { HTMLAttributes, ReactNode, TdHTMLAttributes, ThHTMLAttributes } from 'react';
import { cn } from '@/lib/cn';

export function Table({
  className,
  wrapperClassName,
  children,
  ...rest
}: HTMLAttributes<HTMLTableElement> & { wrapperClassName?: string }) {
  return (
    <div className={cn('overflow-x-auto', wrapperClassName)}>
      <table className={cn('data-table', className)} {...rest}>
        {children}
      </table>
    </div>
  );
}

export function TableHeader({ className, ...rest }: HTMLAttributes<HTMLTableSectionElement>) {
  return <thead className={className} {...rest} />;
}

export function TableBody({ className, ...rest }: HTMLAttributes<HTMLTableSectionElement>) {
  return <tbody className={className} {...rest} />;
}

export function TableRow({ className, ...rest }: HTMLAttributes<HTMLTableRowElement>) {
  return <tr className={className} {...rest} />;
}

export function TableHead({ className, ...rest }: ThHTMLAttributes<HTMLTableCellElement>) {
  return <th className={className} {...rest} />;
}

export function TableCell({ className, ...rest }: TdHTMLAttributes<HTMLTableCellElement>) {
  return <td className={className} {...rest} />;
}

interface SortableTableHeadProps {
  active: boolean;
  direction: 'asc' | 'desc';
  onSort: () => void;
  align?: 'left' | 'right';
  className?: string;
  children: ReactNode;
}

export function SortableTableHead({
  active,
  direction,
  onSort,
  align = 'left',
  className,
  children,
}: SortableTableHeadProps) {
  return (
    <th className={cn(align === 'right' && 'text-right', className)}>
      <button
        type="button"
        onClick={onSort}
        className={cn(
          'inline-flex items-center gap-1 bg-transparent border-0 p-0 text-xs font-medium transition-colors cursor-pointer select-none',
          active ? 'text-ink' : 'text-quiet hover:text-ink',
          align === 'right' && 'justify-end ml-auto',
        )}
      >
        <span>{children}</span>
        {active ? (
          direction === 'desc' ? (
            <ArrowDown className="w-3 h-3 shrink-0" aria-hidden="true" />
          ) : (
            <ArrowUp className="w-3 h-3 shrink-0" aria-hidden="true" />
          )
        ) : (
          <ArrowUpDown className="w-3 h-3 opacity-40 shrink-0" aria-hidden="true" />
        )}
      </button>
    </th>
  );
}
