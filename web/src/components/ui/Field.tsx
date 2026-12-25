import { Eye, EyeOff } from 'lucide-react';
import {
  useEffect,
  useRef,
  useState,
  type InputHTMLAttributes,
  type ReactNode,
  type TextareaHTMLAttributes,
} from 'react';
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
      <div className={`block space-y-1.5 ${className}`}>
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
    <label className={`block space-y-1.5 ${className}`}>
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

export function PasswordInput({
  className = '',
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
        className={`h-9 pr-9 ${INPUT_BASE} ${className}`}
      />
      <button
        type="button"
        tabIndex={disabled ? -1 : 0}
        disabled={disabled}
        onClick={() => setVisible((v) => !v)}
        aria-label={visible ? '隐藏密码' : '显示密码'}
        title={visible ? '隐藏密码' : '显示密码'}
        className="absolute right-1.5 top-1/2 -translate-y-1/2 w-7 h-7 rounded-xs grid place-items-center bg-transparent border-0 text-quiet hover:text-ink cursor-pointer disabled:opacity-40"
      >
        {visible ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
      </button>
    </div>
  );
}

export function Textarea({
  className = '',
  ...props
}: TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return <textarea className={`py-2.5 leading-relaxed ${INPUT_BASE} ${className}`} {...props} />;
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
