import { Moon, Sun } from 'lucide-react';
import { useTheme } from '@/context/ThemeContext';

interface ThemeToggleProps {
  showLabel?: boolean;
  hideTitle?: boolean;
}

export function ThemeToggle({ showLabel = false, hideTitle = false }: ThemeToggleProps) {
  const { theme, toggleTheme } = useTheme();

  const label = theme === 'dark' ? '浅色模式' : '深色模式';
  const tip = theme === 'dark' ? '切换到浅色模式' : '切换到深色模式';

  return (
    <button
      type="button"
      onClick={toggleTheme}
      title={hideTitle ? undefined : tip}
      aria-label={tip}
      className="rail-btn"
    >
      {theme === 'dark' ? (
        <Sun className="w-[18px] h-[18px] shrink-0" />
      ) : (
        <Moon className="w-[18px] h-[18px] shrink-0" />
      )}
      {showLabel ? <span className="rail-label">{label}</span> : null}
    </button>
  );
}
