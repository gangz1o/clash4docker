import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { glashApi } from '@/api/glash';
import { ProxyIconPickerDrawer } from '@/components/ui/ProxyIconPickerDrawer';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';

const LOCAL_STORAGE_KEY = 'glash-proxy-icons';

function readLocalIcons(): Record<string, string> {
  try {
    const raw = localStorage.getItem(LOCAL_STORAGE_KEY);
    if (!raw) return {};
    const parsed = JSON.parse(raw);
    return parsed && typeof parsed === 'object' ? (parsed as Record<string, string>) : {};
  } catch {
    return {};
  }
}

function writeLocalIcons(icons: Record<string, string>) {
  try {
    localStorage.setItem(LOCAL_STORAGE_KEY, JSON.stringify(icons));
  } catch {
    // ignore storage errors
  }
}

interface PickerTarget {
  name: string;
  nodeType?: string;
}

interface ProxyIconsContextValue {
  icons: Record<string, string>;
  setIcon: (name: string, icon: string) => Promise<void>;
  openPicker: (name: string, nodeType?: string) => void;
}

const ProxyIconsContext = createContext<ProxyIconsContextValue>({
  icons: {},
  setIcon: async () => {},
  openPicker: () => {},
});

export function ProxyIconsProvider({ children }: { children: ReactNode }) {
  const { auth, overview } = useAppSession();
  const { push } = useToast();
  const [icons, setIcons] = useState<Record<string, string>>(readLocalIcons);
  const [target, setTarget] = useState<PickerTarget | null>(null);
  const [saving, setSaving] = useState(false);

  const readOnly = Boolean(overview?.readOnly);

  useEffect(() => {
    if (!auth?.authenticated || !auth?.initialized) return;
    let active = true;
    void glashApi
      .getProxyIcons()
      .then((res) => {
        if (!active) return;
        const remote = res.icons ?? {};
        const merged = readOnly ? { ...remote, ...readLocalIcons() } : remote;
        setIcons(merged);
        writeLocalIcons(merged);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [auth?.authenticated, auth?.initialized, readOnly]);

  const setIcon = useCallback(
    async (name: string, icon: string) => {
      const prev = icons;
      const next = { ...prev };
      if (icon) next[name] = icon;
      else delete next[name];

      setIcons(next);
      writeLocalIcons(next);

      if (readOnly) {
        push('ok', icon ? `已更新「${name}」图标（保存在当前浏览器）` : `已恢复「${name}」默认图标`);
        return;
      }

      setSaving(true);
      try {
        const res = await glashApi.setProxyIcon(name, icon);
        const synced = res.icons ?? next;
        setIcons(synced);
        writeLocalIcons(synced);
        push('ok', icon ? `已更新「${name}」图标` : `已恢复「${name}」默认图标`);
      } catch (err) {
        setIcons(prev);
        writeLocalIcons(prev);
        push('err', err instanceof Error ? err.message : '保存图标失败');
      } finally {
        setSaving(false);
      }
    },
    [icons, readOnly, push],
  );

  const openPicker = useCallback((name: string, nodeType?: string) => {
    setTarget({ name, nodeType });
  }, []);

  const value = useMemo(
    () => ({ icons, setIcon, openPicker }),
    [icons, setIcon, openPicker],
  );

  return (
    <ProxyIconsContext.Provider value={value}>
      {children}
      <ProxyIconPickerDrawer
        target={target}
        currentIcon={target ? icons[target.name] ?? '' : ''}
        saving={saving}
        onClose={() => setTarget(null)}
        onSelect={async (iconVal) => {
          if (!target) return;
          await setIcon(target.name, iconVal);
          setTarget(null);
        }}
      />
    </ProxyIconsContext.Provider>
  );
}

export function useProxyIcons() {
  return useContext(ProxyIconsContext);
}
