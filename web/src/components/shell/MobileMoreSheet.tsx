import {
  Activity, Blocks, FileCode2, Settings, ShieldCheck, SlidersHorizontal,
} from 'lucide-react';
import type { RefObject } from 'react';
import { Popover } from '@/components/ui/Popover';
import {
  isAndroidApp,
  openAndroidAppBypass,
  openAndroidNativeSettings,
  useAndroidVpn,
} from '@/lib/androidBridge';
import type { NavSection } from '@/types/glash';

export interface MoreTab {
  id: NavSection;
  label: string;
  icon: typeof FileCode2;
}

export const MORE_TABS: MoreTab[] = [
  { id: 'rules', label: '规则', icon: FileCode2 },
  { id: 'activity', label: '连接', icon: Activity },
  { id: 'plugins', label: '插件', icon: Blocks },
  { id: 'settings', label: '设置', icon: Settings },
];

export const MORE_IDS = new Set<NavSection>(MORE_TABS.map((t) => t.id));

interface SheetTile {
  key: string;
  label: string;
  icon: typeof FileCode2;
  selected?: boolean;
  badgeCount?: number;
  onPress: () => void;
}

interface MobileMoreSheetProps {
  open: boolean;
  onClose: () => void;
  anchorRef: RefObject<HTMLElement | null>;
  active: NavSection;
  onPick: (id: NavSection) => void;
}

export function MobileMoreSheet({
  open,
  onClose,
  anchorRef,
  active,
  onPick,
}: MobileMoreSheetProps) {
  const androidMode = isAndroidApp();
  const splitCount = useAndroidVpn((s) => s.splitCount);

  const tiles: SheetTile[] = MORE_TABS.map((item) => ({
    key: item.id,
    label: item.label,
    icon: item.icon,
    selected: active === item.id,
    onPress: () => onPick(item.id),
  }));

  if (androidMode) {
    tiles.push(
      {
        key: 'android-bypass',
        label: '分应用',
        icon: ShieldCheck,
        badgeCount: splitCount > 0 ? splitCount : undefined,
        onPress: () => {
          onClose();
          openAndroidAppBypass();
        },
      },
      {
        key: 'android-vpn-settings',
        label: 'VPN 设置',
        icon: SlidersHorizontal,
        onPress: () => {
          onClose();
          openAndroidNativeSettings();
        },
      },
    );
  }

  return (
    <Popover
      open={open}
      onClose={onClose}
      anchorRef={anchorRef}
      placement="top-right"
      width={androidMode ? 288 : 232}
      mobileTitle="更多"
      ariaLabel="更多功能导航"
    >
      <div className={`grid gap-2 ${androidMode ? 'grid-cols-3' : 'grid-cols-2'}`}>
        {tiles.map((tile) => {
          const Icon = tile.icon;
          return (
            <button
              key={tile.key}
              type="button"
              onClick={tile.onPress}
              aria-current={tile.selected ? 'page' : undefined}
              className={`relative flex flex-col items-center justify-center gap-2 px-2 py-3.5 rounded-card transition-colors cursor-pointer select-none active:scale-[0.97] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand ${
                tile.selected
                  ? 'bg-brand-wash text-brand-ink ring-1 ring-inset ring-brand/30'
                  : 'bg-shell hover:bg-well text-ink'
              }`}
            >
              {tile.badgeCount !== undefined ? (
                <span
                  aria-label={`已选 ${tile.badgeCount} 个应用`}
                  className="absolute top-1.5 right-1.5 min-w-[18px] h-[18px] px-1 rounded-pill bg-brand text-brand-fg text-2xs font-semibold tabular-nums leading-none inline-flex items-center justify-center"
                >
                  {tile.badgeCount > 99 ? '99+' : tile.badgeCount}
                </span>
              ) : null}
              <Icon
                className={`w-5 h-5 shrink-0 ${tile.selected ? 'text-brand-ink' : 'text-ink-2'}`}
                strokeWidth={tile.selected ? 2.1 : 1.85}
              />
              <span className="text-xs font-medium leading-none truncate max-w-full">
                {tile.label}
              </span>
            </button>
          );
        })}
      </div>
    </Popover>
  );
}
