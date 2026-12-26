import { useEffect, useMemo, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { buildRouteModel } from '@/features/overview/globe/buildRouteModel';
import type { GeoCoord } from '@/features/overview/globe/geoCatalog';
import { isPublicIPv4Or6 } from '@/features/overview/globe/routeOriginHelpers';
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

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  useEffect(() => {
    if (!isLocal || conn.connections.length === 0) return;
    const missing: string[] = [];
    for (const c of conn.connections) {
      const ip = c.metadata?.destinationIP?.trim() || '';
      if (!ip || queriedRef.current.has(ip) || !isPublicIPv4Or6(ip)) continue;
      missing.push(ip);
      if (missing.length >= 20) break;
    }
    if (missing.length === 0 || inflightRef.current) return;

    const timer = window.setTimeout(() => {
      if (!mountedRef.current || inflightRef.current) return;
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
        .lookupGeoIP(missing)
        .then((res) => {
          if (mountedRef.current && res?.items && Object.keys(res.items).length > 0) {
            setGeoMap((prev) => trimGeoMap(prev, res.items));
          }
        })
        .catch(() => {
          for (const ip of missing) queriedRef.current.delete(ip);
        })
        .finally(() => {
          inflightRef.current = false;
        });
    }, 600);
    return () => window.clearTimeout(timer);
  }, [conn.connections, isLocal]);

  return useMemo(
    () =>
      buildRouteModel({
        isLocal,
        proxyRunning,
        egress,
        connectivity,
        conn,
        proxies,
        activeGroupName,
        manualOrigin,
        geoMap,
      }),
    [activeGroupName, conn, connectivity, egress, geoMap, isLocal, manualOrigin, proxies, proxyRunning],
  );
}
