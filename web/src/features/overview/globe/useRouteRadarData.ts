import { useEffect, useMemo, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { buildRouteModel } from '@/features/overview/globe/buildRouteModel';
import type { GeoCoord } from '@/features/overview/globe/geoCatalog';
import { isPublicIPv4Or6, resolveOriginAndProxy } from '@/features/overview/globe/routeOriginHelpers';
import type { RouteRadarModel } from '@/features/overview/globe/routeTypes';
import type { ConnectionsState } from '@/hooks/useMihomoConnections';
import type { ProxyNode } from '@/types/mihomo';
import type { ConnectivityReport, EgressReport, GeoPoint } from '@/types/network';

const MAX_GEO_CACHE = 500;

function trimGeoMap(
  prev: Record<string, GeoPoint>,
  incoming: Record<string, GeoPoint>,
): Record<string, GeoPoint> {
  const merged = { ...prev, ...incoming };
  const keys = Object.keys(merged);
  if (keys.length <= MAX_GEO_CACHE) return merged;
  const trimmed: Record<string, GeoPoint> = {};
  for (const k of keys.slice(keys.length - MAX_GEO_CACHE)) {
    trimmed[k] = merged[k];
  }
  return trimmed;
}

export interface UseRouteRadarDataParams {
  enabled?: boolean;
  isLocal: boolean;
  proxyRunning: boolean;
  egress: EgressReport | null;
  connectivity: ConnectivityReport | null;
  conn: ConnectionsState;
  proxies: Record<string, ProxyNode>;
  activeGroupName: string;
  manualOrigin: GeoCoord | null;
}

export function useRouteRadarData({
  enabled = true,
  isLocal,
  proxyRunning,
  egress,
  connectivity,
  conn,
  proxies,
  activeGroupName,
  manualOrigin,
}: UseRouteRadarDataParams): RouteRadarModel {
  const [geoMap, setGeoMap] = useState<Record<string, GeoPoint>>({});
  const queriedRef = useRef<Set<string>>(new Set());
  const inflightRef = useRef(false);
  const mountedRef = useRef(true);
  const geoCtrlRef = useRef<AbortController | null>(null);
  const enabledRef = useRef(enabled);
  enabledRef.current = enabled;
  const isLocalRef = useRef(isLocal);
  isLocalRef.current = isLocal;

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      geoCtrlRef.current?.abort();
      geoCtrlRef.current = null;
      inflightRef.current = false;
    };
  }, []);

  // Abort in-flight GeoIP lookup ONLY when radar is collapsed, backend switches, or unmount.
  useEffect(() => {
    if (!enabled || !isLocal) {
      geoCtrlRef.current?.abort();
      geoCtrlRef.current = null;
      inflightRef.current = false;
    }
    return () => {
      geoCtrlRef.current?.abort();
      geoCtrlRef.current = null;
      inflightRef.current = false;
    };
  }, [enabled, isLocal]);

  useEffect(() => {
    if (!enabled || !isLocal || conn.connections.length === 0 || inflightRef.current) return;
    const missing: string[] = [];
    for (const c of conn.connections) {
      const ip = c.metadata?.destinationIP?.trim() || '';
      if (!ip || queriedRef.current.has(ip) || !isPublicIPv4Or6(ip)) continue;
      missing.push(ip);
      if (missing.length >= 20) break;
    }
    if (missing.length === 0) return;

    const timer = window.setTimeout(() => {
      if (!mountedRef.current || !enabledRef.current || !isLocalRef.current || inflightRef.current) {
        return;
      }
      const ctrl = new AbortController();
      geoCtrlRef.current = ctrl;
      inflightRef.current = true;
      const q = queriedRef.current;
      for (const ip of missing) q.add(ip);
      if (q.size > MAX_GEO_CACHE) {
        const drop = q.size - MAX_GEO_CACHE;
        let n = 0;
        for (const old of q) {
          q.delete(old);
          if (++n >= drop) break;
        }
      }
      void glashApi
        .lookupGeoIP(missing, ctrl.signal)
        .then((res) => {
          if (
            mountedRef.current &&
            !ctrl.signal.aborted &&
            res?.items &&
            Object.keys(res.items).length > 0
          ) {
            setGeoMap((prev) => trimGeoMap(prev, res.items));
          }
        })
        .catch(() => {
          for (const ip of missing) queriedRef.current.delete(ip);
        })
        .finally(() => {
          if (geoCtrlRef.current === ctrl) {
            geoCtrlRef.current = null;
            inflightRef.current = false;
          }
        });
    }, 600);
    return () => window.clearTimeout(timer);
  }, [enabled, conn.connections, isLocal]);

  const collapsedModel = useMemo<RouteRadarModel | null>(() => {
    if (enabled) return null;
    const { origin, primaryProxy, originSource } = resolveOriginAndProxy({
      isLocal,
      proxyRunning,
      egress,
      proxies,
      activeGroupName,
      manualOrigin,
      connCount: 0,
    });
    return {
      origin,
      primaryProxy,
      beacons: [],
      arcs: [],
      routes: [],
      rejectCount: 0,
      proxyConns: 0,
      directConns: 0,
      totalDownSpeed: 0,
      totalUpSpeed: 0,
      originSource,
      isStandby: true,
    };
  }, [enabled, isLocal, proxyRunning, egress, proxies, activeGroupName, manualOrigin]);

  const liveModel = useMemo<RouteRadarModel | null>(() => {
    if (!enabled) return null;
    return buildRouteModel({
      isLocal,
      proxyRunning,
      egress,
      connectivity,
      conn,
      proxies,
      activeGroupName,
      manualOrigin,
      geoMap,
    });
  }, [enabled, activeGroupName, conn, connectivity, egress, geoMap, isLocal, manualOrigin, proxies, proxyRunning]);

  return (liveModel ?? collapsedModel)!;
}
