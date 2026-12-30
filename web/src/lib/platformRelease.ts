import { isAndroidApp } from '@/lib/androidBridge';

declare global {
  interface Window {
    __GLASH_DESKTOP__?: {
      platform?: string;
      devtools?: boolean;
    };
  }
}

export type GlashPlatformId =
  | 'macos'
  | 'windows'
  | 'linux-desktop'
  | 'android'
  | 'docker'
  | 'openwrt'
  | 'merlin'
  | 'linux-server';

export interface GlashClientPlatform {
  id: Extract<GlashPlatformId, 'macos' | 'windows' | 'linux-desktop' | 'android'>;
  name: string;
  description: string;
  isNew: boolean;
}

export interface GlashServerPlatform {
  id: Extract<GlashPlatformId, 'docker' | 'openwrt' | 'merlin' | 'linux-server'>;
  name: string;
  shortName: string;
}

export const CLIENT_PLATFORMS: readonly GlashClientPlatform[] = [
  {
    id: 'macos',
    name: 'macOS',
    description: '原生菜单栏浮窗与实时网速，Apple 公证 .dmg',
    isNew: true,
  },
  {
    id: 'windows',
    name: 'Windows',
    description: 'Fluent 磨砂托盘浮窗，自动接管系统代理',
    isNew: true,
  },
  {
    id: 'linux-desktop',
    name: 'Linux 桌面',
    description: 'GTK4 原生窗口，提供 .deb / .rpm / .AppImage',
    isNew: true,
  },
  {
    id: 'android',
    name: 'Android',
    description: '原生 VPN、快捷磁贴与分应用代理，切配置不断连',
    isNew: true,
  },
] as const;

export const SERVER_PLATFORMS: readonly GlashServerPlatform[] = [
  { id: 'docker', name: 'Docker / NAS', shortName: 'Docker / NAS' },
  { id: 'openwrt', name: 'OpenWrt / iStoreOS', shortName: 'OpenWrt' },
  { id: 'merlin', name: '华硕梅林', shortName: '华硕梅林' },
  { id: 'linux-server', name: 'Linux 裸机', shortName: 'Linux 裸机' },
] as const;

const RELEASE_NOTICE_STORAGE_KEY = 'glash-release-notice-version';
const JUST_INITIALIZED_SESSION_KEY = 'glash-just-initialized';

export function normalizeDisplayVersion(version: string | undefined): string {
  const raw = (version ?? '').trim();
  if (!raw) return '';
  if (/^[vV]\d/.test(raw)) return `v${raw.slice(1)}`;
  if (/^\d/.test(raw)) return `v${raw}`;
  return raw;
}

export function getSeenReleaseVersion(): string {
  try {
    return window.localStorage.getItem(RELEASE_NOTICE_STORAGE_KEY) ?? '';
  } catch {
    return '';
  }
}

export function markReleaseVersionSeen(version: string | undefined): void {
  const normalized = normalizeDisplayVersion(version);
  if (!normalized) return;
  try {
    window.localStorage.setItem(RELEASE_NOTICE_STORAGE_KEY, normalized);
  } catch {
    // Ignore storage quota or private-mode restrictions.
  }
}

export function shouldShowReleaseNotice(version: string | undefined): boolean {
  const normalized = normalizeDisplayVersion(version);
  if (!normalized) return false;
  return getSeenReleaseVersion() !== normalized;
}

export function markJustInitialized(): void {
  try {
    window.sessionStorage.setItem(JUST_INITIALIZED_SESSION_KEY, '1');
    window.localStorage.removeItem(RELEASE_NOTICE_STORAGE_KEY);
  } catch {
    // Ignore storage restrictions.
  }
}

export function consumeJustInitialized(): boolean {
  try {
    const flag = window.sessionStorage.getItem(JUST_INITIALIZED_SESSION_KEY) === '1';
    if (flag) window.sessionStorage.removeItem(JUST_INITIALIZED_SESSION_KEY);
    return flag;
  } catch {
    return false;
  }
}

export function detectCurrentPlatform(
  appUpdate?: { upgradeBlocked?: string } | null,
): GlashPlatformId | null {
  if (typeof window === 'undefined') return null;
  if (isAndroidApp()) return 'android';

  const desktopPlatform = window.__GLASH_DESKTOP__?.platform;
  if (desktopPlatform === 'darwin') return 'macos';
  if (desktopPlatform === 'windows') return 'windows';
  if (desktopPlatform === 'linux') return 'linux-desktop';

  const blocked = (appUpdate?.upgradeBlocked ?? '').toLowerCase();
  if (blocked.includes('openwrt')) return 'openwrt';
  if (blocked.includes('梅林') || blocked.includes('merlin')) return 'merlin';

  return null;
}
