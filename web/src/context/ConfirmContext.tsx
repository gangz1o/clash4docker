import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from 'react';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';

export interface ConfirmOptions {
  title: string;
  description?: string;
  confirmText?: string;
  cancelText?: string;
  tone?: 'danger' | 'warn' | 'primary';
}

type ConfirmFn = (options: ConfirmOptions) => Promise<boolean>;

const ConfirmContext = createContext<ConfirmFn | null>(null);

interface PendingRequest {
  options: ConfirmOptions;
  resolve: (accepted: boolean) => void;
}

export function ConfirmProvider({ children }: { children: ReactNode }) {
  const [current, setCurrent] = useState<PendingRequest | null>(null);
  const queueRef = useRef<PendingRequest[]>([]);

  const shiftNext = useCallback(() => {
    const next = queueRef.current.shift() ?? null;
    setCurrent(next);
  }, []);

  const confirm = useCallback<ConfirmFn>((options) => {
    return new Promise<boolean>((resolve) => {
      const req: PendingRequest = { options, resolve };
      setCurrent((prev) => {
        if (!prev) return req;
        queueRef.current.push(req);
        return prev;
      });
    });
  }, []);

  const handleResolve = useCallback(
    (accepted: boolean) => {
      setCurrent((prev) => {
        prev?.resolve(accepted);
        return null;
      });
      window.setTimeout(shiftNext, 0);
    },
    [shiftNext],
  );

  return (
    <ConfirmContext.Provider value={confirm}>
      {children}
      <ConfirmDialog
        open={current !== null}
        title={current?.options.title ?? ''}
        description={current?.options.description}
        confirmText={current?.options.confirmText ?? '确认'}
        cancelText={current?.options.cancelText ?? '取消'}
        tone={current?.options.tone ?? 'danger'}
        onCancel={() => handleResolve(false)}
        onConfirm={() => handleResolve(true)}
      />
    </ConfirmContext.Provider>
  );
}

export function useConfirm(): ConfirmFn {
  const ctx = useContext(ConfirmContext);
  if (!ctx) throw new Error('useConfirm must be used within ConfirmProvider');
  return ctx;
}
