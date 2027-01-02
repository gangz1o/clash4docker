import { createContext, useCallback, useContext, useMemo, type ReactNode } from 'react';
import { toast } from 'sonner';

export type ToastTone = 'ok' | 'err' | 'info' | 'warn';

export interface ToastAction {
  label: string;
  onClick: () => void;
}

export interface ToastOptions {
  duration?: number;
  action?: ToastAction;
}

interface ToastContextValue {
  push: (tone: ToastTone, message: string, options?: ToastOptions) => void;
  dismiss: (id?: string | number) => void;
}

const ToastContext = createContext<ToastContextValue | null>(null);

export function ToastProvider({ children }: { children: ReactNode }) {
  const push = useCallback((tone: ToastTone, message: string, options?: ToastOptions) => {
    const action = options?.action
      ? { label: options.action.label, onClick: options.action.onClick }
      : undefined;
    if (tone === 'ok') {
      toast.success(message, { duration: options?.duration ?? 3600, action });
    } else if (tone === 'err') {
      toast.error(message, { duration: options?.duration ?? 6000, action });
    } else if (tone === 'warn') {
      toast.warning(message, { duration: options?.duration ?? 5000, action });
    } else {
      toast.info(message, { duration: options?.duration ?? 3800, action });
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
