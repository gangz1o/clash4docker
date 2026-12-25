import { useId } from 'react';

interface SwitchProps {
  checked: boolean;
  onChange: (checked: boolean) => void;
  label: string;
  description?: string;
  disabled?: boolean;
}

export function Switch({ checked, onChange, label, description, disabled }: SwitchProps) {
  const labelId = useId();
  const descId = useId();

  const toggle = () => {
    if (!disabled) onChange(!checked);
  };

  return (
    <div className="flex items-center justify-between gap-4 py-1.5">
      <div
        onClick={toggle}
        className={`min-w-0 select-none ${disabled ? 'opacity-60' : 'cursor-pointer'}`}
      >
        <div id={labelId} className="text-sm font-medium text-ink">
          {label}
        </div>
        {description ? (
          <div id={descId} className="text-xs text-quiet mt-0.5">
            {description}
          </div>
        ) : null}
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        aria-labelledby={labelId}
        aria-describedby={description ? descId : undefined}
        disabled={disabled}
        onClick={toggle}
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
