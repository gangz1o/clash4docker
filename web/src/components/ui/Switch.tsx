interface SwitchProps {
  checked: boolean;
  onChange: (checked: boolean) => void;
  label: string;
  description?: string;
  disabled?: boolean;
}

export function Switch({ checked, onChange, label, description, disabled }: SwitchProps) {
  return (
    <div className="flex items-center justify-between gap-4 py-1.5">
      <div className="min-w-0">
        <div className="text-sm font-medium text-ink">{label}</div>
        {description ? <div className="text-xs text-quiet mt-0.5">{description}</div> : null}
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className={`relative shrink-0 w-10 h-6 rounded-full border-0 transition-colors cursor-pointer disabled:opacity-50 ${
          checked ? 'bg-brand' : 'bg-well-hover'
        }`}
      >
        <span
          className={`block w-4 h-4 rounded-full bg-switch-thumb shadow-thumb transition-transform ${
            checked ? 'translate-x-5' : 'translate-x-1'
          }`}
        />
      </button>
    </div>
  );
}
