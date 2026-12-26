import { Moon, Sun } from 'lucide-react';
import { Tooltip } from '@/components/ui/Tooltip';
import { useTheme } from '@/context/ThemeContext';

interface ThemeToggleProps {
  showLabel?: boolean;
  hideTitle?: boolean;
  className?: string;
}

export function ThemeToggle({
  showLabel = false,
  hideTitle = false,
  className = '',
}: ThemeToggleProps) {
  const { theme, toggleTheme } = useTheme();

  const label = theme === 'dark' ? '浅色模式' : '深色模式';
  const tip = theme === 'dark' ? '切换到浅色模式' : '切换到深色模式';

  return (
    <Tooltip content={tip} side={showLabel ? 'right' : 'bottom'} disabled={hideTitle}>
      <button
        type="button"
        onClick={toggleTheme}
        aria-label={tip}
        className={`rail-btn ${className}`}
      >
        {theme === 'dark' ? (
          <Sun className="w-[17px] h-[17px] shrink-0" />
        ) : (
          <Moon className="w-[17px] h-[17px] shrink-0" />
        )}
        {showLabel ? <span className="rail-label">{label}</span> : null}
      </button>
    </Tooltip>
  );
}
