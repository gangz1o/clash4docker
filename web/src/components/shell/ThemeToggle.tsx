import { Moon, Sun } from 'lucide-react';
import { Tooltip } from '@/components/ui/Tooltip';
import { useTheme } from '@/context/ThemeContext';
import { cn } from '@/lib/cn';

interface ThemeToggleProps {
  variant?: 'rail' | 'topbar';
  showLabel?: boolean;
  hideTitle?: boolean;
  className?: string;
}

export function ThemeToggle({
  variant = 'rail',
  showLabel = false,
  hideTitle = false,
  className = '',
}: ThemeToggleProps) {
  const { theme, toggleTheme } = useTheme();

  const label = theme === 'dark' ? '浅色模式' : '深色模式';
  const tip = theme === 'dark' ? '切换浅色模式' : '切换深色模式';

  const isTopbar = variant === 'topbar';
  const iconCls = isTopbar ? 'w-4 h-4 shrink-0' : 'w-[17px] h-[17px] shrink-0';

  return (
    <Tooltip content={tip} side={showLabel ? 'right' : 'bottom'} disabled={hideTitle}>
      <button
        type="button"
        onClick={toggleTheme}
        aria-label={tip}
        className={cn(
          isTopbar
            ? 'h-8 w-8 rounded-pill bg-card shadow-card text-ink-2 hover:text-ink hover:bg-well inline-flex items-center justify-center transition-colors cursor-pointer shrink-0'
            : 'rail-btn',
          className,
        )}
      >
        {theme === 'dark' ? <Sun className={iconCls} /> : <Moon className={iconCls} />}
        {showLabel && !isTopbar ? <span className="rail-label">{label}</span> : null}
      </button>
    </Tooltip>
  );
}
