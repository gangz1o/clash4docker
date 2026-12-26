import { createContext, useCallback, useContext, useMemo, type ReactNode } from 'react';
import { toast } from 'sonner';

export type ToastTone = 'ok' | 'err' | 'info' | 'warn';

interface ToastContextValue {
  push: (tone: ToastTone, message: string) => void;
  dismiss: (id?: string | number) => void;
}

const ToastContext = createContext<ToastContextValue | null>(null);

export function ToastProvider({ children }: { children: ReactNode }) {
  const push = useCallback((tone: ToastTone, message: string) => {
    if (tone === 'ok') {
      toast.success(message, { duration: 3600 });
    } else if (tone === 'err') {
      toast.error(message, { duration: 6000 });
    } else if (tone === 'warn') {
      toast.warning(message, { duration: 5000 });
    } else {
      toast.info(message, { duration: 3800 });
    }
  }, []);

  const dismiss = useCallback((id?: string | number) => {
    toast.dismiss(id);
  }, []);

  const value = useMemo(() => ({ push, dismiss }), [push, dismiss]);
  return <ToastContext.Provider value={value}>{children}</ToastContext.Provider>;
}

export function useToast() {
  const ctx = useContext(ToastContext);
  if (!ctx) throw new Error('useToast must be used within ToastProvider');
  return ctx;
}
