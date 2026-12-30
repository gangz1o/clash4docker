import { useCallback, useEffect, useRef, useState } from 'react';
import { copyToClipboard } from '@/lib/theme';

export function useCopyFeedback(durationMs = 1400) {
  const [copiedKey, setCopiedKey] = useState('');
  const timerRef = useRef<number | null>(null);

  const reset = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    setCopiedKey('');
  }, []);

  useEffect(() => reset, [reset]);

  const copy = useCallback(
    async (text: string, key = 'default'): Promise<boolean> => {
      const ok = await copyToClipboard(text);
      if (!ok) return false;
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
      setCopiedKey(key);
      timerRef.current = window.setTimeout(() => {
        timerRef.current = null;
        setCopiedKey('');
      }, durationMs);
      return true;
    },
    [durationMs],
  );

  return { copied: Boolean(copiedKey), copiedKey, copy, reset };
}
