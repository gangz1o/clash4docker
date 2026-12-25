import { useCallback, useState } from 'react';
import { glashApi } from '@/api/glash';
import { mihomoApi } from '@/api/mihomo';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import type { Settings } from '@/types/glash';

export function useTunToggle() {
  const {
    activeBackendId,
    overview,
    mihomoConfig,
    refreshAll,
    refreshMihomoConfig,
    notifySettingsChanged,
  } = useAppSession();
  const { push } = useToast();
  const [busy, setBusy] = useState(false);

  const isLocal = activeBackendId === 'local';
  const isLocalManaged = isLocal && !overview?.readOnly;
  const enabled = Boolean(mihomoConfig?.tun?.enable);
  const stack = mihomoConfig?.tun?.stack || 'mixed';
  const diagnostics = overview?.diagnostics;
  const tunReady = !isLocal || Boolean(diagnostics?.tunReady);
  const available = Boolean(mihomoConfig) || isLocalManaged;

  const setTunEnabled = useCallback(
    async (nextEnable: boolean) => {
      setBusy(true);
      try {
        if (isLocalManaged) {
          const current = await glashApi.getSettings();
          const next: Settings = {
            ...current,
            tun: {
              ...current.tun,
              managed: true,
              enable: nextEnable,
              stack: current.tun.stack || 'mixed',
            },
          };
          await glashApi.saveSettings(next);
          notifySettingsChanged();
          await refreshAll();
          push('ok', nextEnable ? 'TUN 模式已开启并持久化热重载生效' : 'TUN 模式已关闭并热重载生效');
          return true;
        }

        const patch = nextEnable
          ? mihomoConfig?.tun?.stack
            ? { tun: { enable: true } }
            : {
                tun: {
                  enable: true,
                  stack: 'mixed',
                  'auto-route': true,
                  'auto-detect-interface': true,
                  'dns-hijack': ['any:53', 'tcp://any:53'],
                },
              }
          : { tun: { enable: false } };

        await mihomoApi.patchConfigs(activeBackendId, patch);
        await refreshMihomoConfig();
        push('ok', nextEnable ? 'TUN 模式已开启（当前内核会话生效）' : 'TUN 模式已关闭');
        return true;
      } catch (err) {
        push('err', err instanceof Error ? err.message : 'TUN 模式切换失败');
        return false;
      } finally {
        setBusy(false);
      }
    },
    [
      activeBackendId,
      isLocalManaged,
      mihomoConfig?.tun?.stack,
      notifySettingsChanged,
      push,
      refreshAll,
      refreshMihomoConfig,
    ],
  );

  return {
    available,
    busy,
    enabled,
    stack,
    isLocal,
    isLocalManaged,
    tunReady,
    diagnostics,
    setTunEnabled,
  };
}
