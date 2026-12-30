import { useEffect } from 'react';
import { homeApi } from '@/api/home';
import { isAppVisible, subscribeAppVisibility } from '@/lib/appVisibility';
import type { HomeGatewayStatus } from '@/types/home';

export function normalizeHomeGatewayStatus(raw: HomeGatewayStatus): HomeGatewayStatus {
  const cfg = raw?.config;
  return {
    ...raw,
    config: {
      publicHost: cfg?.publicHost ?? '',
      publicIpv6Host: cfg?.publicIpv6Host ?? '',
      endpoints: cfg?.endpoints ?? [],
      tailscale: {
        ...cfg?.tailscale,
        coexistGuard: cfg?.tailscale?.coexistGuard ?? false,
        directRules: cfg?.tailscale?.directRules ?? true,
        advertiseRoutes: cfg?.tailscale?.advertiseRoutes ?? [],
      },
      relay: {
        ...cfg?.relay,
        enabled: cfg?.relay?.enabled ?? false,
        mappings: cfg?.relay?.mappings ?? [],
      },
    },
    detectedLanSubnets: raw?.detectedLanSubnets ?? [],
    hostLanIps: raw?.hostLanIps ?? [],
    tailscaleCommands: raw?.tailscaleCommands ?? {},
    relayCommands: raw?.relayCommands ?? {},
  };
}

/** Poll with 1.5s->5s backoff ONLY while relay handshakes & app is visible. */
export function useRelayConnectPoll(
  connecting: boolean,
  onStatus: (status: HomeGatewayStatus) => void,
): void {
  useEffect(() => {
    if (!connecting) return;
    let disposed = false;
    let inflight = false;
    let delayMs = 1500;
    let timer: number | null = null;
    let ctrl: AbortController | null = null;

    const clearPending = () => {
      if (timer !== null) {
        window.clearTimeout(timer);
        timer = null;
      }
      ctrl?.abort();
      ctrl = null;
    };

    const schedule = () => {
      if (disposed || !isAppVisible() || timer !== null) return;
      timer = window.setTimeout(() => {
        timer = null;
        void poll();
      }, delayMs);
    };

    const poll = async () => {
      if (disposed || inflight || !isAppVisible()) return;
      inflight = true;
      const cur = new AbortController();
      ctrl = cur;
      try {
        const st = await homeApi.getStatus(false, cur.signal);
        if (!disposed && !cur.signal.aborted) onStatus(st);
      } catch {
        // ignore aborted or transient poll errors
      } finally {
        if (ctrl === cur) ctrl = null;
        inflight = false;
        delayMs = Math.min(5000, Math.round(delayMs * 1.5));
        schedule();
      }
    };

    if (isAppVisible()) schedule();
    const unsub = subscribeAppVisibility((vis) => {
      if (!vis) {
        clearPending();
        return;
      }
      delayMs = 1500;
      void poll();
    });

    return () => {
      disposed = true;
      unsub();
      clearPending();
    };
  }, [connecting, onStatus]);
}
