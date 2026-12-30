import { Tabs } from '@base-ui/react/tabs';
import {
  Bell,
  Bot,
  Cloud,
  Globe,
  Home,
  KeyRound,
  Shield,
  SlidersHorizontal,
  Sparkles,
  Wrench,
} from 'lucide-react';
import { SETTINGS_TABS, type SettingsTab } from '@/features/settings/settingsValidation';
import { useMediaQuery } from '@/hooks/useMediaQuery';

const TAB_ICONS: Record<SettingsTab, typeof SlidersHorizontal> = {
  general: SlidersHorizontal,
  dns: Globe,
  tun: Shield,
  home: Home,
  sniffer: Sparkles,
  notify: Bell,
  mcp: Bot,
  security: KeyRound,
  webdav: Cloud,
  maintenance: Wrench,
};

interface SettingsNavProps {
  value: SettingsTab;
  onChange: (tab: SettingsTab) => void;
}

export function SettingsNav({ value, onChange }: SettingsNavProps) {
  const isVertical = useMediaQuery('(min-width: 1280px)', true);

  return (
    <Tabs.Root
      value={value}
      orientation={isVertical ? 'vertical' : 'horizontal'}
      onValueChange={(next) => typeof next === 'string' && onChange(next as SettingsTab)}
      className="min-w-0 max-w-full xl:sticky xl:top-[68px]"
    >
      <Tabs.List
        aria-label="设置分类"
        className="flex flex-nowrap xl:flex-col items-center xl:items-stretch gap-1 overflow-x-auto xl:overflow-visible no-scrollbar py-0.5 xl:py-0"
      >
        {SETTINGS_TABS.map((opt) => {
          const Icon = TAB_ICONS[opt.value];
          return (
            <Tabs.Tab
              key={opt.value}
              value={opt.value}
              onClick={(e) =>
                e.currentTarget.scrollIntoView({
                  behavior: 'smooth',
                  inline: 'nearest',
                  block: 'nearest',
                })
              }
              className="group shrink-0 inline-flex items-center gap-2 h-8 xl:h-9 px-3.5 xl:px-3 rounded-pill xl:rounded-card text-xs sm:text-sm font-medium text-ink-2 hover:text-ink hover:bg-well-hover/70 data-[active]:bg-card data-[active]:text-ink data-[active]:shadow-card transition-[color,background-color,box-shadow] cursor-pointer whitespace-nowrap"
            >
              <Icon
                className="w-3.5 h-3.5 xl:w-4 xl:h-4 shrink-0 text-quiet group-hover:text-ink-2 group-data-[active]:text-brand-ink transition-colors"
                aria-hidden="true"
              />
              <span>{opt.label}</span>
            </Tabs.Tab>
          );
        })}
      </Tabs.List>
    </Tabs.Root>
  );
}
