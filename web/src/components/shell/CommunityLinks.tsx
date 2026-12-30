import { ArrowUpRight, ExternalLink } from 'lucide-react';
import { GitHubIcon, TelegramIcon } from '@/components/ui/BrandIcons';
import { Tooltip } from '@/components/ui/Tooltip';
import { cn } from '@/lib/cn';
import { PROJECT_LINKS, type ProjectLinkId } from '@/lib/projectLinks';

const ICON_MAP: Record<ProjectLinkId, typeof GitHubIcon> = {
  github: GitHubIcon,
  telegram: TelegramIcon,
};

interface CommunityLinksProps {
  variant: 'rail' | 'topbar' | 'auth' | 'cards';
  railExpanded?: boolean;
  className?: string;
}

export function CommunityLinks({
  variant,
  railExpanded = false,
  className,
}: CommunityLinksProps) {
  if (variant === 'rail') {
    return (
      <div className={cn('rail-group pt-2', className)} aria-label="项目与社区">
        {PROJECT_LINKS.map((item) => {
          const Icon = ICON_MAP[item.id];
          return (
            <Tooltip key={item.id} content={item.tooltip} side="right">
              <a
                href={item.href}
                target="_blank"
                rel="noopener noreferrer"
                aria-label={item.ariaLabel}
                className="rail-btn no-underline"
              >
                <Icon className="w-[17px] h-[17px] shrink-0" />
                <span className="rail-label flex-1 text-left truncate" aria-hidden={!railExpanded}>
                  {item.railLabel}
                </span>
                <span
                  className="rail-trailing inline-flex items-center text-quiet"
                  aria-hidden={!railExpanded}
                >
                  <ArrowUpRight className="w-3.5 h-3.5" aria-hidden="true" />
                </span>
              </a>
            </Tooltip>
          );
        })}
      </div>
    );
  }

  if (variant === 'topbar') {
    return (
      <>
        {PROJECT_LINKS.map((item) => {
          const Icon = ICON_MAP[item.id];
          return (
            <Tooltip key={item.id} content={item.tooltip} side="bottom">
              <a
                href={item.href}
                target="_blank"
                rel="noopener noreferrer"
                aria-label={item.ariaLabel}
                className={cn(
                  'h-8 w-8 rounded-pill text-ink-2 hover:text-ink hover:bg-well-hover/70 inline-flex items-center justify-center transition-colors shrink-0 no-underline',
                  className,
                )}
              >
                <Icon className="w-4 h-4" />
              </a>
            </Tooltip>
          );
        })}
      </>
    );
  }

  if (variant === 'auth') {
    return (
      <div
        className={cn('flex flex-wrap items-center justify-center gap-2 text-xs', className)}
        aria-label="项目与社区"
      >
        {PROJECT_LINKS.map((item) => {
          const Icon = ICON_MAP[item.id];
          return (
            <Tooltip key={item.id} content={item.tooltip} side="top">
              <a
                href={item.href}
                target="_blank"
                rel="noopener noreferrer"
                aria-label={item.ariaLabel}
                className="inline-flex items-center gap-1.5 h-7 px-3 rounded-pill bg-card/75 hover:bg-card text-ink-2 hover:text-ink shadow-card transition-colors no-underline"
              >
                <Icon className="w-3.5 h-3.5 shrink-0" />
                <span className="font-medium">{item.authLabel}</span>
              </a>
            </Tooltip>
          );
        })}
      </div>
    );
  }

  return (
    <div className={cn('grid grid-cols-1 sm:grid-cols-2 gap-3', className)}>
      {PROJECT_LINKS.map((item) => {
        const Icon = ICON_MAP[item.id];
        return (
          <a
            key={item.id}
            href={item.href}
            target="_blank"
            rel="noopener noreferrer"
            aria-label={item.ariaLabel}
            className="rounded-card bg-well hover:bg-well-hover px-3.5 py-3 flex items-center justify-between gap-3 transition-colors no-underline group"
          >
            <span className="flex items-center gap-3 min-w-0">
              <span className="w-9 h-9 rounded-md bg-card shadow-card text-ink grid place-items-center shrink-0 group-hover:text-brand-ink transition-colors">
                <Icon className="w-[18px] h-[18px]" />
              </span>
              <span className="min-w-0">
                <span className="block text-sm font-medium text-ink truncate">{item.label}</span>
                <span className="block text-xs mono text-quiet truncate mt-0.5">{item.subtitle}</span>
              </span>
            </span>
            <ExternalLink
              className="w-3.5 h-3.5 text-quiet group-hover:text-ink transition-colors shrink-0"
              aria-hidden="true"
            />
          </a>
        );
      })}
    </div>
  );
}
