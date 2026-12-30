import { useCallback, useEffect, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { useOverviewCache } from '@/context/OverviewCacheContext';
import { useToast } from '@/context/ToastContext';
import type { ConnectivityReport, EgressReport, PurityReport } from '@/types/network';

type ProbeKey = 'egress' | 'connect' | 'purity';

export function useOverviewProbes(backendId: string, proxyRunning: boolean, mode?: string) {
  const { push } = useToast();
  const { getProbes, patchProbes } = useOverviewCache();
  const isLocal = backendId === 'local';
  const cached = getProbes(backendId);

  const [egress, setEgressState] = useState<EgressReport | null>(cached.egress);
  const [loadingEgress, setLoadingEgress] = useState(false);
  const [connectivity, setConnectivityState] = useState<ConnectivityReport | null>(
    cached.connectivity,
  );
  const [loadingConnect, setLoadingConnect] = useState(false);
  const [purity, setPurityState] = useState<PurityReport | null>(cached.purity);
  const [loadingPurity, setLoadingPurity] = useState(false);

  const lastModeRef = useRef<string | undefined>(mode);
  const lastRunningRef = useRef<boolean>(proxyRunning);
  const mountedRef = useRef(true);
  const ctrlsRef = useRef<Record<ProbeKey, AbortController | null>>({
    egress: null,
    connect: null,
    purity: null,
  });

  const nextCtrl = useCallback((key: ProbeKey) => {
    ctrlsRef.current[key]?.abort();
    const ctrl = new AbortController();
    ctrlsRef.current[key] = ctrl;
    return ctrl;
  }, []);

  const abortAll = useCallback(() => {
    (Object.keys(ctrlsRef.current) as ProbeKey[]).forEach((k) => {
      ctrlsRef.current[k]?.abort();
      ctrlsRef.current[k] = null;
    });
    if (mountedRef.current) {
      setLoadingEgress(false);
      setLoadingConnect(false);
      setLoadingPurity(false);
    }
  }, []);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      abortAll();
    };
  }, [abortAll]);

  const refreshEgress = useCallback(
    async (force = false) => {
      if (!isLocal) {
        setEgressState(null);
        patchProbes(backendId, { egress: null });
        return;
      }
      const ctrl = nextCtrl('egress');
      setLoadingEgress(true);
      try {
        const res = await glashApi.networkEgress(force, ctrl.signal);
        if (!mountedRef.current || ctrl.signal.aborted) return;
        setEgressState(res);
        const curPurity = getProbes(backendId).purity;
        const nextIP = res.proxy.ipv4?.ip || res.proxy.ipv6?.ip || '';
        const clearPurity = Boolean(curPurity && nextIP && curPurity.ip !== nextIP);
        if (clearPurity) setPurityState(null);
        patchProbes(backendId, clearPurity ? { egress: res, purity: null } : { egress: res });
      } catch {
        // leave prior result on transient/aborted failure
      } finally {
        if (ctrlsRef.current.egress === ctrl) {
          ctrlsRef.current.egress = null;
          if (mountedRef.current) setLoadingEgress(false);
        }
      }
    },
    [backendId, getProbes, isLocal, nextCtrl, patchProbes],
  );

  const refreshConnectivity = useCallback(
    async (force = false) => {
      if (!isLocal) {
        setConnectivityState(null);
        patchProbes(backendId, { connectivity: null });
        return;
      }
      const ctrl = nextCtrl('connect');
      setLoadingConnect(true);
      try {
        const res = await glashApi.networkConnectivity(force, ctrl.signal);
        if (!mountedRef.current || ctrl.signal.aborted) return;
        setConnectivityState(res);
        patchProbes(backendId, { connectivity: res });
      } catch {
        // ignore transient/aborted error
      } finally {
        if (ctrlsRef.current.connect === ctrl) {
          ctrlsRef.current.connect = null;
          if (mountedRef.current) setLoadingConnect(false);
        }
      }
    },
    [backendId, isLocal, nextCtrl, patchProbes],
  );

  const checkPurity = useCallback(
    async (force = false) => {
      if (!isLocal) return;
      const ctrl = nextCtrl('purity');
      setLoadingPurity(true);
      try {
        const targetIP = egress?.proxy.ipv4?.ip || egress?.proxy.ipv6?.ip || undefined;
        const res = await glashApi.networkPurity(targetIP, force, ctrl.signal);
        if (!mountedRef.current || ctrl.signal.aborted) return;
        setPurityState(res);
        patchProbes(backendId, { purity: res });
        if (res.error) push('warn', res.error);
      } catch (err) {
        if (mountedRef.current && !ctrl.signal.aborted) {
          push('err', err instanceof Error ? err.message : '纯净度检测失败');
        }
      } finally {
        if (ctrlsRef.current.purity === ctrl) {
          ctrlsRef.current.purity = null;
          if (mountedRef.current) setLoadingPurity(false);
        }
      }
    },
    [backendId, egress, isLocal, nextCtrl, patchProbes, push],
  );

  useEffect(() => {
    const prev = getProbes(backendId);
    setEgressState(prev.egress);
    setConnectivityState(prev.connectivity);
    setPurityState(prev.purity);
    if (!isLocal) {
      abortAll();
      return;
    }
    const runningChanged = lastRunningRef.current !== proxyRunning;
    lastRunningRef.current = proxyRunning;
    if (!prev.egress || runningChanged) void refreshEgress(runningChanged);
    if (!prev.connectivity || runningChanged) void refreshConnectivity(runningChanged);
    return () => {
      ctrlsRef.current.egress?.abort();
      ctrlsRef.current.connect?.abort();
    };
  }, [abortAll, backendId, getProbes, isLocal, proxyRunning, refreshConnectivity, refreshEgress]);

  useEffect(() => {
    if (!isLocal || !proxyRunning) return;
    if (lastModeRef.current && mode && lastModeRef.current !== mode) {
      const timer = window.setTimeout(() => {
        void refreshEgress(true);
        void refreshConnectivity(true);
      }, 400);
      lastModeRef.current = mode;
      return () => window.clearTimeout(timer);
    }
    lastModeRef.current = mode;
  }, [isLocal, mode, proxyRunning, refreshConnectivity, refreshEgress]);

  return {
    egress,
    loadingEgress,
    connectivity,
    loadingConnect,
    purity,
    loadingPurity,
    refreshEgress,
    refreshConnectivity,
    checkPurity,
  };
}
