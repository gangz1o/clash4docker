import { useCallback, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { mihomoApi } from '@/api/mihomo';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';

const MODE_LABELS: Record<string, string> = {
  rule: '规则',
  global: '全局',
  direct: '直连',
};

export function useModeSwitch() {
  const {
    activeBackendId,
    overview,
    mihomoConfig,
    patchMihomoConfigLocal,
    refreshMihomoConfig,
    notifySettingsChanged,
  } = useAppSession();
  const { push } = useToast();
  const [pendingMode, setPendingMode] = useState<string | null>(null);
  const inflightRef = useRef(false);

  const isLocal = activeBackendId === 'local';
  const isLocalManaged = isLocal && !overview?.readOnly;
  const currentMode = (mihomoConfig?.mode || 'rule').toLowerCase();

  const closeConnectionsFor = useCallback(
    async (targetBackendId: string) => {
      try {
        await mihomoApi.closeAllConnections(targetBackendId);
        push('ok', '已断开全部现有连接');
      } catch (err) {
        push('err', err instanceof Error ? err.message : '断开连接失败');
      }
    },
    [push],
  );

  const switchMode = useCallback(
    async (mode: string) => {
      const normalized = mode.toLowerCase();
      const label = MODE_LABELS[normalized];
      if (!mihomoConfig || !label || normalized === currentMode || inflightRef.current) return false;

      const targetBackendId = activeBackendId;
      const prevMode = mihomoConfig.mode;
      inflightRef.current = true;
      setPendingMode(normalized);
      patchMihomoConfigLocal({ mode: normalized });
      try {
        if (isLocalManaged) {
          const res = await glashApi.switchMode(normalized);
          notifySettingsChanged();
          await refreshMihomoConfig();
          if (res.persisted && res.connectionsClosed) {
            push('ok', `已切换为${label}模式（已持久化并断开旧连接）`);
          } else if (res.persisted) {
            push('ok', `已切换为${label}模式并持久化（旧连接保留）`, {
              duration: 5500,
              action: {
                label: '断开旧连接',
                onClick: () => void closeConnectionsFor(targetBackendId),
              },
            });
          } else {
            push('ok', `已切换为${label}模式（仅当前内核会话生效）`, {
              duration: 5500,
              action: res.connectionsClosed
                ? undefined
                : {
                    label: '断开旧连接',
                    onClick: () => void closeConnectionsFor(targetBackendId),
                  },
            });
          }
          return true;
        }

        await mihomoApi.patchConfigs(targetBackendId, { mode: normalized });
        await refreshMihomoConfig();
        push('ok', `已切换为${label}模式（仅当前内核会话生效）`, {
          duration: 5500,
          action: {
            label: '断开旧连接',
            onClick: () => void closeConnectionsFor(targetBackendId),
          },
        });
        return true;
      } catch (err) {
        patchMihomoConfigLocal({ mode: prevMode });
        push('err', err instanceof Error ? err.message : '模式切换失败');
        return false;
      } finally {
        inflightRef.current = false;
        setPendingMode(null);
      }
    },
    [
      activeBackendId,
      closeConnectionsFor,
      currentMode,
      isLocalManaged,
      mihomoConfig,
      notifySettingsChanged,
      patchMihomoConfigLocal,
      push,
      refreshMihomoConfig,
    ],
  );

  return {
    available: Boolean(mihomoConfig),
    currentMode,
    pendingMode,
    isLocalManaged,
    switchMode,
  };
}
