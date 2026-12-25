import type {
  InputHTMLAttributes,
  ReactNode,
  SelectHTMLAttributes,
  TextareaHTMLAttributes,
} from 'react';

interface FieldProps {
  label: string;
  hint?: string;
  children: ReactNode;
}

export function Field({ label, hint, children }: FieldProps) {
  return (
    <label className="block space-y-1.5">
      <span className="block text-xs font-medium text-ink">{label}</span>
      {children}
      {hint ? <span className="block text-xs text-quiet">{hint}</span> : null}
    </label>
  );
}

const INPUT_BASE =
  'w-full rounded-md border border-line-strong bg-well focus:bg-card text-ink placeholder:text-quiet text-sm px-3 outline-none focus:border-brand transition-colors disabled:opacity-60';

export function Input({ className = '', ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return <input className={`h-9 ${INPUT_BASE} ${className}`} {...props} />;
}

export function Select({ className = '', ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return <select className={`h-9 ${INPUT_BASE} ${className}`} {...props} />;
}

export function Textarea({
  className = '',
  ...props
}: TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return <textarea className={`py-2.5 leading-relaxed ${INPUT_BASE} ${className}`} {...props} />;
}
