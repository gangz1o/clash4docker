import { Eye, EyeOff, Search, X } from 'lucide-react';
import {
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
  type InputHTMLAttributes,
  type ReactNode,
  type Ref,
  type TextareaHTMLAttributes,
} from 'react';
import { Button } from '@/components/ui/Button';
import { cn } from '@/lib/cn';
export { Checkbox, type CheckboxProps } from '@/components/ui/Checkbox';
export { Select, type SelectOptionItem, type SelectProps } from '@/components/ui/Select';

interface FieldProps {
  label: string;
  hint?: string;
  actions?: ReactNode;
  className?: string;
  children: ReactNode;
}

export function Field({ label, hint, actions, className = '', children }: FieldProps) {
  if (actions) {
    return (
      <div className={cn('block space-y-1.5', className)}>
        <div className="flex items-center justify-between gap-2">
          <span className="block text-xs font-medium text-ink">{label}</span>
          {actions}
        </div>
        {children}
        {hint ? <span className="block text-xs text-quiet">{hint}</span> : null}
      </div>
    );
  }
  return (
    <label className={cn('block space-y-1.5', className)}>
      <span className="block text-xs font-medium text-ink">{label}</span>
      {children}
      {hint ? <span className="block text-xs text-quiet">{hint}</span> : null}
    </label>
  );
}

const INPUT_BASE =
  'w-full rounded-md border border-transparent bg-input-bg shadow-input text-ink placeholder:text-quiet text-sm px-3 outline-none hover:bg-input-hover focus:bg-canvas focus:border-brand focus:ring-2 focus:ring-brand/15 transition-[background-color,border-color,box-shadow] disabled:opacity-55 disabled:cursor-not-allowed';

export function Input({
  ref,
  className,
  ...props
}: InputHTMLAttributes<HTMLInputElement> & { ref?: Ref<HTMLInputElement> }) {
  return <input ref={ref} className={cn(INPUT_BASE, 'h-9', className)} {...props} />;
}

interface SearchInputProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type' | 'value' | 'onChange'> {
  value: string;
  onValueChange: (next: string) => void;
  wrapperClassName?: string;
  compact?: boolean;
}

export function SearchInput({
  value,
  onValueChange,
  wrapperClassName,
  className,
  compact = false,
  ...props
}: SearchInputProps) {
  return (
    <div className={cn('relative flex items-center', wrapperClassName)}>
      <Search
        className="w-3.5 h-3.5 text-quiet absolute left-2.5 pointer-events-none"
        aria-hidden="true"
      />
      <input
        type="search"
        value={value}
        onChange={(e) => onValueChange(e.target.value)}
        className={cn(
          INPUT_BASE,
          compact ? 'h-8 text-xs' : 'h-9 text-sm',
          'pl-8 pr-7 [&::-webkit-search-cancel-button]:appearance-none',
          className,
        )}
        {...props}
      />
      {value ? (
        <Button
          size="icon-xs"
          variant="ghost"
          aria-label="清空搜索"
          onClick={() => onValueChange('')}
          className="absolute right-1 h-6 w-6"
        >
          <X className="w-3 h-3" />
        </Button>
      ) : null}
    </div>
  );
}

export function PasswordInput({
  className,
  disabled,
  ...props
}: Omit<InputHTMLAttributes<HTMLInputElement>, 'type'>) {
  const [visible, setVisible] = useState(false);

  return (
    <div className="relative">
      <input
        {...props}
        type={visible ? 'text' : 'password'}
        disabled={disabled}
        className={cn(INPUT_BASE, 'h-9 pr-9', className)}
      />
      <Button
        size="icon-xs"
        variant="ghost"
        tabIndex={disabled ? -1 : 0}
        disabled={disabled}
        onClick={() => setVisible((v) => !v)}
        aria-label={visible ? '隐藏密码' : '显示密码'}
        tooltip={visible ? '隐藏密码' : '显示密码'}
        className="absolute right-1 top-1/2 -translate-y-1/2"
      >
        {visible ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
      </Button>
    </div>
  );
}

export function Textarea({
  ref,
  className,
  ...props
}: TextareaHTMLAttributes<HTMLTextAreaElement> & { ref?: Ref<HTMLTextAreaElement> }) {
  return <textarea ref={ref} className={cn(INPUT_BASE, 'py-2.5 leading-relaxed', className)} {...props} />;
}

interface FilePickerInputProps {
  accept?: string;
  disabled?: boolean;
  onSelectFile: (file: File) => void;
  className?: string;
  children: ReactNode;
}

export function FilePickerInput({
  accept,
  disabled,
  onSelectFile,
  className,
  children,
}: FilePickerInputProps) {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const handleChange = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (file) onSelectFile(file);
  };

  return (
    <>
      <input
        ref={inputRef}
        type="file"
        accept={accept}
        disabled={disabled}
        className="hidden"
        onChange={handleChange}
      />
      <Button
        size="sm"
        variant="secondary"
        disabled={disabled}
        onClick={() => inputRef.current?.click()}
        className={className}
      >
        {children}
      </Button>
    </>
  );
}

const splitLines = (text: string): string[] =>
  text
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean);

const joinLines = (arr: string[] | undefined): string => (arr ?? []).join('\n');

interface LinesTextareaProps
  extends Omit<TextareaHTMLAttributes<HTMLTextAreaElement>, 'value' | 'onChange'> {
  values: string[] | undefined;
  onChangeValues: (next: string[]) => void;
}

export function LinesTextarea({
  values,
  onChangeValues,
  onBlur,
  ...rest
}: LinesTextareaProps) {
  const [draft, setDraft] = useState(() => joinLines(values));
  const lastCommittedRef = useRef(JSON.stringify(values ?? []));

  useEffect(() => {
    const serialized = JSON.stringify(values ?? []);
    if (serialized !== lastCommittedRef.current) {
      lastCommittedRef.current = serialized;
      setDraft(joinLines(values));
    }
  }, [values]);

  return (
    <Textarea
      {...rest}
      value={draft}
      onChange={(e) => {
        const raw = e.target.value;
        setDraft(raw);
        const parsed = splitLines(raw);
        lastCommittedRef.current = JSON.stringify(parsed);
        onChangeValues(parsed);
      }}
      onBlur={(e) => {
        const parsed = splitLines(draft);
        lastCommittedRef.current = JSON.stringify(parsed);
        setDraft(joinLines(parsed));
        onChangeValues(parsed);
        onBlur?.(e);
      }}
    />
  );
}
