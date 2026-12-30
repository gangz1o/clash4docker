import { Moon, Sun } from 'lucide-react';
import { BrandLogo } from '@/components/ui/BrandLogo';
import { Button } from '@/components/ui/Button';
import { useTheme } from '@/context/ThemeContext';

interface SetupHeaderProps {
  version?: string;
  activeStepIdx: number;
  totalSteps: number;
  showSkip: boolean;
  busy: boolean;
  onSkip: () => void;
}

export function SetupHeader({
  version,
  activeStepIdx,
  totalSteps,
  showSkip,
  busy,
  onSkip,
}: SetupHeaderProps) {
  const { theme, toggleTheme } = useTheme();

  return (
    <div className="flex items-center justify-between gap-3">
      <div className="flex items-center gap-2.5 min-w-0">
        <BrandLogo size={30} className="shrink-0" decorative />
        <span className="text-sm font-semibold tracking-[-0.015em] text-ink">glash</span>
        {version ? <span className="text-2xs mono text-quiet">v{version}</span> : null}
      </div>

      <div className="flex items-center gap-1.5">
        <div
          className="flex items-center gap-1 mr-1.5"
          aria-label={`步骤 ${activeStepIdx + 1} / ${totalSteps}`}
        >
          {Array.from({ length: totalSteps }).map((_, idx) => (
            <span
              key={idx}
              className={`h-1 rounded-pill transition-[width,background-color] ${
                idx === activeStepIdx
                  ? 'w-5 bg-ink'
                  : idx < activeStepIdx
                    ? 'w-2.5 bg-ink-2'
                    : 'w-2.5 bg-well-hover'
              }`}
            />
          ))}
        </div>
        <Button
          size="icon-xs"
          variant="ghost"
          disabled={busy}
          onClick={toggleTheme}
          aria-label={theme === 'dark' ? '切换浅色模式' : '切换深色模式'}
          tooltip={theme === 'dark' ? '浅色模式' : '深色模式'}
        >
          {theme === 'dark' ? <Sun className="w-3.5 h-3.5" /> : <Moon className="w-3.5 h-3.5" />}
        </Button>
        {showSkip ? (
          <Button size="xs" variant="ghost" disabled={busy} onClick={onSkip}>
            跳过
          </Button>
        ) : null}
      </div>
    </div>
  );
}
