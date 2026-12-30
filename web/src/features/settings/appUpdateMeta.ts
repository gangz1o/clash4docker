import { isAndroidApp } from '@/lib/androidBridge';
import type { AppUpdateInfo } from '@/types/ops';

export type AppUpdateClientMode = 'desktop' | 'android' | 'server';

export interface AppUpdateUiMeta {
  clientMode: AppUpdateClientMode;
  sourceLabel: string;
  platformCardTitle: string;
  platformSubtitle: string;
  upgradeButtonLabel: string;
  confirmTitle: string;
  confirmDescription: string;
  confirmButtonLabel: string;
  showDockerCmd: boolean;
}

export function resolveAppUpdateUiMeta(info: AppUpdateInfo | null): AppUpdateUiMeta {
  let clientMode: AppUpdateClientMode = 'server';
  if (info?.upgradeMode === 'android-apk' || info?.managedBy === 'android-apk' || isAndroidApp()) {
    clientMode = 'android';
  } else if (
    info?.upgradeMode === 'installer' ||
    info?.managedBy === 'desktop-app' ||
    (typeof window !== 'undefined' && Boolean(window.__GLASH_DESKTOP__))
  ) {
    clientMode = 'desktop';
  }

  const targetVer = info?.latestVersion ?? '';

  if (clientMode === 'android') {
    return {
      clientMode,
      sourceLabel: 'Android APK',
      platformCardTitle: '运行平台',
      platformSubtitle: 'Android 客户端',
      upgradeButtonLabel: targetVer ? `下载并安装 ${targetVer}` : '下载并安装 APK',
      confirmTitle: `下载并安装 Glash ${targetVer}？`,
      confirmDescription: '将下载对应架构的 APK 并校验 SHA256，完成后自动拉起系统安装器完成覆盖升级。',
      confirmButtonLabel: '下载并安装',
      showDockerCmd: false,
    };
  }

  if (clientMode === 'desktop') {
    return {
      clientMode,
      sourceLabel: '桌面客户端',
      platformCardTitle: '运行平台',
      platformSubtitle: 'Desktop 客户端',
      upgradeButtonLabel: targetVer ? `下载并安装 ${targetVer}` : '下载安装包',
      confirmTitle: `下载并安装 Glash ${targetVer}？`,
      confirmDescription: '将下载适配当前系统的桌面安装包并校验 SHA256，完成后自动打开安装程序。',
      confirmButtonLabel: '下载并安装',
      showDockerCmd: false,
    };
  }

  const sourceLabel =
    info?.source === 'managed' ? '在线热更新' : info?.source === 'bundled' ? '镜像内置' : '--';
  const isRouterPkg = info?.managedBy === 'openwrt-pkg' || info?.managedBy === 'merlin-pkg';

  return {
    clientMode,
    sourceLabel,
    platformCardTitle: '平台与镜像',
    platformSubtitle: info?.imageTag || 'gangz1o/glash:latest',
    upgradeButtonLabel: targetVer ? `更新到 ${targetVer}` : '立即更新',
    confirmTitle: `更新 glash 到 ${targetVer}？`,
    confirmDescription: '下载校验后平滑重启（约 2–5 秒），失败自动回滚。',
    confirmButtonLabel: '立即更新',
    showDockerCmd: !isRouterPkg && info?.upgradeMode !== 'external',
  };
}
