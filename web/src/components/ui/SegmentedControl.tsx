interface SegmentedOption<T extends string> {
  value: T;
  label: string;
}

interface SegmentedControlProps<T extends string> {
  options: SegmentedOption<T>[];
  value: T;
  onChange: (value: T) => void;
  soft?: boolean;
  disabled?: boolean;
}

export function SegmentedControl<T extends string>({
  options,
  value,
  onChange,
  soft = false,
  disabled = false,
}: SegmentedControlProps<T>) {
  return (
    <div role="radiogroup" className={`seg ${soft ? 'seg-soft' : ''}`}>
      {options.map((opt) => (
        <button
          key={opt.value}
          type="button"
          role="radio"
          aria-checked={value === opt.value}
          disabled={disabled}
          onClick={() => onChange(opt.value)}
          className="seg-btn disabled:opacity-50"
        >
          {opt.label}
        </button>
      ))}
    </div>
  );
}
