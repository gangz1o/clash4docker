import { resolveHostCoord, resolveNodeNameCoord, type GeoCoord } from '@/features/overview/globe/geoCatalog';
import { localizePlaceName, shortPlaceName, stripFlagEmojis } from '@/features/overview/globe/placeFormat';
import { coordKey, isSameRegion, resolveOriginAndProxy } from '@/features/overview/globe/routeOriginHelpers';
import { appendStandbyBaseline, pushHostSample, upsertRadarArc, upsertRadarBeacon } from '@/features/overview/globe/routeStandby';
import type { LiveRouteRow, RadarArc, RadarBeacon, RouteRadarModel } from '@/features/overview/globe/routeTypes';
import type { ConnectionsState } from '@/hooks/useMihomoConnections';
import type { ProxyNode } from '@/types/mihomo';
import type { ConnectivityReport, EgressReport, GeoPoint } from '@/types/network';

export interface BuildRouteModelParams {
  isLocal: boolean;
  proxyRunning: boolean;
  egress: EgressReport | null;
  connectivity: ConnectivityReport | null;
  conn: ConnectionsState;
  proxies: Record<string, ProxyNode>;
  activeGroupName: string;
  manualOrigin: GeoCoord | null;
  geoMap: Record<string, GeoPoint>;
}

function upsertRow(map: Map<string, LiveRouteRow>, next: LiveRouteRow, host: string) {
  const prev = map.get(next.id);
  if (prev) {
    prev.count += 1;
    prev.downSpeed += next.downSpeed;
    prev.upSpeed += next.upSpeed;
    pushHostSample(prev.sampleHosts, host);
  } else {
    map.set(next.id, next);
  }
}

export function buildRouteModel(params: BuildRouteModelParams): RouteRadarModel {
  const { isLocal, proxyRunning, egress, connectivity, conn, proxies, activeGroupName, manualOrigin, geoMap } = params;
  const { originCoord, originSource, origin, primaryProxy, leafNodeName } = resolveOriginAndProxy({
    isLocal,
    proxyRunning,
    egress,
    proxies,
    activeGroupName,
    manualOrigin,
    connCount: conn.connections.length,
  });

  const beaconMap = new Map<string, RadarBeacon>();
  const arcMap = new Map<string, RadarArc>();
  const routeMap = new Map<string, LiveRouteRow>();
  let rejectCount = 0;
  let proxyConns = 0;
  let directConns = 0;
  let totalDownSpeed = 0;
  let totalUpSpeed = 0;

  for (const c of conn.connections) {
    const exitRaw = (c.chains?.[0] || '').trim();
    const exitUpper = exitRaw.toUpperCase();
    const spd = conn.speeds[c.id] ?? { downSpeed: 0, upSpeed: 0 };
    totalDownSpeed += spd.downSpeed;
    totalUpSpeed += spd.upSpeed;

    if (exitUpper === 'REJECT' || exitUpper.startsWith('REJECT-')) {
      rejectCount += 1;
      continue;
    }

    const host = (c.metadata?.host || c.metadata?.sniffHost || c.metadata?.destinationIP || '').trim();
    const destIP = (c.metadata?.destinationIP || '').trim();
    const geo = destIP ? geoMap[destIP] : undefined;
    const destCoord: GeoCoord | null = geo
      ? {
          lat: geo.lat,
          lon: geo.lon,
          label: localizePlaceName(geo.city || geo.region || geo.country, geo.countryCode) || destIP,
          code: geo.countryCode?.toLowerCase(),
        }
      : resolveHostCoord(host, c.rule, c.rulePayload);

    if (exitUpper === 'DIRECT') {
      directConns += 1;
      if (!destCoord || isSameRegion(originCoord, destCoord)) continue;
      const dKey = `dest:${coordKey(destCoord.lat, destCoord.lon)}`;
      const routeId = `direct:${dKey}`;
      upsertRadarBeacon(
        beaconMap,
        { id: dKey, role: 'dest', label: destCoord.label, sublabel: '直连目标', lat: destCoord.lat, lon: destCoord.lon, code: destCoord.code },
        spd.downSpeed,
        spd.upSpeed,
        host,
      );
      upsertRadarArc(arcMap, `arc:direct:${dKey}`, routeId, 'direct', originCoord, destCoord, spd.downSpeed, spd.upSpeed, host, `直连 → ${destCoord.label}`);
      upsertRow(routeMap, {
        id: routeId,
        kind: 'direct',
        originLabel: originCoord.label,
        hops: [],
        destLabel: destCoord.label,
        destCode: destCoord.code,
        destLat: destCoord.lat,
        destLon: destCoord.lon,
        focusLat: (originCoord.lat + destCoord.lat) / 2,
        focusLon: destCoord.lon,
        count: 1,
        downSpeed: spd.downSpeed,
        upSpeed: spd.upSpeed,
        sampleHosts: host ? [host] : [],
      }, host);
      continue;
    }

    proxyConns += 1;
    const chainNodes = [...(c.chains ?? [])].reverse();
    const geoHops: { name: string; coord: GeoCoord }[] = [];
    for (const name of chainNodes) {
      const up = name.toUpperCase();
      if (up === 'DIRECT' || up === 'REJECT' || up === 'GLOBAL') continue;
      const hc =
        leafNodeName && name === leafNodeName && primaryProxy
          ? { lat: primaryProxy.lat, lon: primaryProxy.lon, label: primaryProxy.label, code: primaryProxy.code }
          : resolveNodeNameCoord(name);
      if (!hc) continue;
      const last = geoHops[geoHops.length - 1];
      if (!last || !isSameRegion(last.coord, hc)) geoHops.push({ name, coord: hc });
    }
    if (geoHops.length === 0 && primaryProxy) {
      geoHops.push({
        name: exitRaw || primaryProxy.proxyName || primaryProxy.label,
        coord: { lat: primaryProxy.lat, lon: primaryProxy.lon, label: primaryProxy.label, code: primaryProxy.code },
      });
    }
    if (geoHops.length === 0) continue;

    const exitHop = geoHops[geoHops.length - 1];
    const hasDest = Boolean(destCoord && !isSameRegion(exitHop.coord, destCoord));
    const dKey = hasDest && destCoord ? `dest:${coordKey(destCoord.lat, destCoord.lon)}` : `exit:${coordKey(exitHop.coord.lat, exitHop.coord.lon)}`;
    const routeId = `proxy:${geoHops.map((h) => coordKey(h.coord.lat, h.coord.lon)).join('>')}:${dKey}`;

    let prevCoord = originCoord;
    geoHops.forEach((hop, idx) => {
      const isLast = idx === geoHops.length - 1;
      const hId = `${isLast ? 'proxy' : 'relay'}:${coordKey(hop.coord.lat, hop.coord.lon)}`;
      upsertRadarBeacon(
        beaconMap,
        { id: hId, role: isLast ? 'proxy' : 'relay', label: hop.coord.label, sublabel: stripFlagEmojis(hop.name), lat: hop.coord.lat, lon: hop.coord.lon, code: hop.coord.code, proxyName: hop.name },
        spd.downSpeed,
        spd.upSpeed,
        host,
      );
      const segKind: RadarArc['kind'] = idx === 0 ? 'proxy-hop' : 'relay-hop';
      upsertRadarArc(
        arcMap,
        `arc:${segKind}:${coordKey(prevCoord.lat, prevCoord.lon)}->${coordKey(hop.coord.lat, hop.coord.lon)}`,
        routeId,
        segKind,
        prevCoord,
        hop.coord,
        spd.downSpeed,
        spd.upSpeed,
        host,
        `${prevCoord.label} → ${hop.coord.label}`,
      );
      prevCoord = hop.coord;
    });

    if (hasDest && destCoord) {
      upsertRadarBeacon(
        beaconMap,
        { id: dKey, role: 'dest', label: destCoord.label, sublabel: `经由 ${exitHop.coord.label}`, lat: destCoord.lat, lon: destCoord.lon, code: destCoord.code },
        spd.downSpeed,
        spd.upSpeed,
        host,
      );
      upsertRadarArc(
        arcMap,
        `arc:dest:${coordKey(exitHop.coord.lat, exitHop.coord.lon)}->${coordKey(destCoord.lat, destCoord.lon)}`,
        routeId,
        'proxy-dest',
        exitHop.coord,
        destCoord,
        spd.downSpeed,
        spd.upSpeed,
        host,
        `${exitHop.coord.label} → ${destCoord.label}`,
      );
    }

    const finalTarget = hasDest && destCoord ? destCoord : exitHop.coord;
    upsertRow(routeMap, {
      id: routeId,
      kind: 'proxy',
      originLabel: originCoord.label,
      hops: geoHops.map((h) => shortPlaceName(h.coord.label, h.coord.code)),
      destLabel: hasDest && destCoord ? destCoord.label : shortPlaceName(exitHop.coord.label, exitHop.coord.code),
      destCode: finalTarget.code,
      exitCode: exitHop.coord.code,
      exitOnly: !hasDest,
      destLat: finalTarget.lat,
      destLon: finalTarget.lon,
      focusLat: exitHop.coord.lat,
      focusLon: exitHop.coord.lon,
      count: 1,
      downSpeed: spd.downSpeed,
      upSpeed: spd.upSpeed,
      sampleHosts: host ? [host] : [],
    }, host);
  }

  const isStandby = arcMap.size === 0;
  if (primaryProxy && !beaconMap.has(primaryProxy.id)) {
    beaconMap.set(primaryProxy.id, { ...primaryProxy, standby: isStandby });
  }
  if (isStandby && primaryProxy) {
    appendStandbyBaseline(originCoord, primaryProxy, connectivity, beaconMap, arcMap, routeMap);
  }

  origin.downSpeed = totalDownSpeed;
  origin.upSpeed = totalUpSpeed;

  const arcs = Array.from(arcMap.values())
    .sort((a, b) => (b.downSpeed + b.upSpeed + b.count * 2048) - (a.downSpeed + a.upSpeed + a.count * 2048))
    .slice(0, 26);
  const maxMetric = Math.max(1, ...arcs.map((a) => a.downSpeed + a.upSpeed + a.count * 4096));
  for (const arc of arcs) {
    arc.weight = 0.25 + 0.75 * Math.min(1, (arc.downSpeed + arc.upSpeed + arc.count * 4096) / maxMetric);
  }

  const routes = Array.from(routeMap.values())
    .sort((a, b) => (b.downSpeed + b.upSpeed + b.count * 2048) - (a.downSpeed + a.upSpeed + a.count * 2048))
    .slice(0, 8);

  return {
    origin,
    primaryProxy,
    beacons: [origin, ...Array.from(beaconMap.values()).slice(0, 22)],
    arcs,
    routes,
    rejectCount,
    proxyConns,
    directConns,
    totalDownSpeed,
    totalUpSpeed,
    originSource,
    isStandby,
  };
}
