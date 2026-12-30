import {
  Cloud,
  Code2,
  Compass,
  Gamepad2,
  Globe,
  Home,
  Layers,
  LayoutGrid,
  Lock,
  MessageCircle,
  Play,
  Rocket,
  Scale,
  Search,
  Send,
  Server,
  ShieldBan,
  ShieldCheck,
  Smartphone,
  Sparkles,
  Star,
  Tv,
  Wifi,
  Zap,
} from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Tooltip } from '@/components/ui/Tooltip';
import { useProxyIcons } from '@/context/ProxyIconsContext';
import { parseCustomIcon } from '@/lib/iconCatalog';
import { protocolLabel, resolveProxyVisual } from '@/lib/proxyMatcher';

type AvatarSize = 'xs' | 'sm' | 'md' | 'lg';

// Module-level cache of missing/failed flag URLs so remounts skip redundant network requests.
const failedFlagUrls = new Set<string>();

const SIZE_MAP: Record<AvatarSize, { box: string; icon: string; emoji: string; radius: string }> = {
  xs: { box: 'w-4 h-4', icon: 'w-2.5 h-2.5', emoji: 'text-2xs', radius: 'rounded-full' },
  sm: { box: 'w-5 h-5', icon: 'w-3 h-3', emoji: 'text-sm', radius: 'rounded-xs' },
  md: { box: 'w-6 h-6', icon: 'w-3.5 h-3.5', emoji: 'text-md', radius: 'rounded-xs' },
  lg: { box: 'w-7 h-7', icon: 'w-3.5 h-3.5', emoji: 'text-md', radius: 'rounded-sm' },
};

export const CATEGORY_ICONS: Record<string, typeof Globe> = {
  direct: Globe,
  reject: ShieldBan,
  auto: Zap,
  fallback: ShieldCheck,
  balance: Scale,
  ai: Sparkles,
  apple: Smartphone,
  microsoft: LayoutGrid,
  google: Search,
  youtube: Play,
  media: Tv,
  telegram: Send,
  social: MessageCircle,
  game: Gamepad2,
  dev: Code2,
  final: Compass,
  select: Layers,
  server: Server,
  home: Home,
  rocket: Rocket,
  cloud: Cloud,
  wifi: Wifi,
  lock: Lock,
  star: Star,
};

interface ProxyAvatarProps {
  name: string;
  nodeType?: string;
  size?: AvatarSize;
  interactive?: boolean;
  showTooltip?: boolean;
  overrideIcon?: string;
  ignoreCustom?: boolean;
}

export function ProxyAvatar({
  name,
  nodeType,
  size = 'md',
  interactive = false,
  showTooltip = true,
  overrideIcon,
  ignoreCustom = false,
}: ProxyAvatarProps) {
  const { icons, openPicker } = useProxyIcons();
  const [failedSrc, setFailedSrc] = useState<string | null>(null);
  const dims = SIZE_MAP[size];

  const markFailed = (src: string) => {
    failedFlagUrls.add(src);
    setFailedSrc(src);
  };
  const canTrySrc = (src: string) => failedSrc !== src && !failedFlagUrls.has(src);

  const customRaw = ignoreCustom ? undefined : overrideIcon ?? icons[name];
  const custom = parseCustomIcon(customRaw);

  const renderGlyph = (): ReactNode => {
    if (custom) {
      if (custom.kind === 'flag') {
        const src = `./flags/${custom.code}.svg`;
        if (canTrySrc(src)) {
          return (
            <span className={`flag-avatar ${dims.box} rounded-full overflow-hidden shrink-0 inline-flex items-center justify-center`}>
              <img src={src} alt="" loading="lazy" decoding="async" onError={() => markFailed(src)} className="w-full h-full object-cover block" />
            </span>
          );
        }
      }
      if (custom.kind === 'url' && canTrySrc(custom.url)) {
        return (
          <span className={`flag-avatar ${dims.box} rounded-full overflow-hidden shrink-0 inline-flex items-center justify-center`}>
            <img src={custom.url} alt="" loading="lazy" decoding="async" onError={() => markFailed(custom.url)} className="w-full h-full object-cover block" />
          </span>
        );
      }
      if (custom.kind === 'emoji') {
        return (
          <span className={`${dims.box} ${dims.radius} shrink-0 inline-flex items-center justify-center bg-well leading-none ${dims.emoji}`}>
            {custom.value}
          </span>
        );
      }
      if (custom.kind === 'cat') {
        const Icon = CATEGORY_ICONS[custom.id] ?? Server;
        return (
          <span className={`${dims.box} ${dims.radius} shrink-0 inline-flex items-center justify-center bg-well text-ink-2`}>
            <Icon className={dims.icon} strokeWidth={1.9} />
          </span>
        );
      }
    }

    const visual = resolveProxyVisual(name, nodeType);
    if (visual.kind === 'flag') {
      const src = `./flags/${visual.code}.svg`;
      if (canTrySrc(src)) {
        return (
          <span className={`flag-avatar ${dims.box} rounded-full overflow-hidden shrink-0 inline-flex items-center justify-center`}>
            <img src={src} alt="" loading="lazy" decoding="async" onError={() => markFailed(src)} className="w-full h-full object-cover block" />
          </span>
        );
      }
    }

    const category = visual.kind === 'category' ? visual.category : 'server';
    const Icon = CATEGORY_ICONS[category] ?? Server;
    return (
      <span className={`${dims.box} ${dims.radius} shrink-0 inline-flex items-center justify-center bg-well text-ink-2`}>
        <Icon className={dims.icon} strokeWidth={1.9} />
      </span>
    );
  };

  if (!interactive) {
    return <span className="inline-flex shrink-0" aria-hidden="true">{renderGlyph()}</span>;
  }

  const trigger = (
    <button
      type="button"
      aria-label={`更换「${name}」的图标`}
      onClick={(e) => {
        e.stopPropagation();
        openPicker(name, nodeType);
      }}
      className="proxy-avatar-btn inline-flex shrink-0 p-0 border-0 bg-transparent cursor-pointer rounded-full"
    >
      {renderGlyph()}
    </button>
  );

  return showTooltip ? <Tooltip content="点击浏览更换图标">{trigger}</Tooltip> : trigger;
}

interface ProtocolTagProps {
  type?: string;
}

export function ProtocolTag({ type }: ProtocolTagProps) {
  return (
    <Badge variant="tag" size="xs" tone="mute">
      {protocolLabel(type)}
    </Badge>
  );
}
