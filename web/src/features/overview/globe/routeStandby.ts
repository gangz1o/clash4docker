import type { GeoCoord } from '@/features/overview/globe/geoCatalog';
import { isSameRegion } from '@/features/overview/globe/routeOriginHelpers';
import type { LiveRouteRow, RadarArc, RadarBeacon } from '@/features/overview/globe/routeTypes';
import type { ConnectivityReport } from '@/types/network';

const STANDBY_DESTS: Record<string, GeoCoord> = {
  google: { lat: 37.42, lon: -122.08, label: '山景城 · Google', code: 'us' },
  github: { lat: 39.04, lon: -77.49, label: '美东 · GitHub', code: 'us' },
  openai: { lat: 37.77, lon: -122.42, label: '旧金山 · OpenAI', code: 'us' },
  cloudflare: { lat: 1.35, lon: 103.82, label: '边缘 · Cloudflare', code: 'sg' },
  baidu: { lat: 39.9, lon: 116.41, label: '北京 · 百度', code: 'cn' },
  bilibili: { lat: 31.23, lon: 121.47, label: '上海 · Bilibili', code: 'cn' },
};

export function pushHostSample(arr: string[], host: string) {
  if (host && arr.length < 5 && !arr.includes(host)) arr.push(host);
}

export function upsertRadarBeacon(
  map: Map<string, RadarBeacon>,
  b: Omit<RadarBeacon, 'count' | 'downSpeed' | 'upSpeed' | 'hosts'>,
  down: number,
  up: number,
  host: string,
) {
  const prev = map.get(b.id);
  if (prev) {
    prev.count += 1;
    prev.downSpeed += down;
    prev.upSpeed += up;
    pushHostSample(prev.hosts, host);
    if (b.role === 'proxy' && prev.role === 'dest') prev.role = 'proxy';
  } else {
    map.set(b.id, { ...b, count: 1, downSpeed: down, upSpeed: up, hosts: host ? [host] : [] });
  }
}

export function upsertRadarArc(
  map: Map<string, RadarArc>,
  id: string,
  routeId: string,
  kind: RadarArc['kind'],
  from: GeoCoord,
  to: GeoCoord,
  down: number,
  up: number,
  host: string,
  chainLabel: string,
) {
  if (isSameRegion(from, to)) return;
  const prev = map.get(id);
  if (prev) {
    prev.count += 1;
    prev.downSpeed += down;
    prev.upSpeed += up;
    pushHostSample(prev.hosts, host);
  } else {
    map.set(id, {
      id,
      routeId,
      kind,
      from: { lat: from.lat, lon: from.lon, label: from.label, code: from.code },
      to: { lat: to.lat, lon: to.lon, label: to.label, code: to.code },
      count: 1,
      downSpeed: down,
      upSpeed: up,
      weight: 1,
      hosts: host ? [host] : [],
      chainLabel,
    });
  }
}

export function appendStandbyBaseline(
  originCoord: GeoCoord,
  primaryProxy: RadarBeacon,
  connectivity: ConnectivityReport | null,
  beaconMap: Map<string, RadarBeacon>,
  arcMap: Map<string, RadarArc>,
  routeMap: Map<string, LiveRouteRow>,
) {
  const pCoord: GeoCoord = {
    lat: primaryProxy.lat,
    lon: primaryProxy.lon,
    label: primaryProxy.label,
    code: primaryProxy.code,
  };
  if (!isSameRegion(originCoord, pCoord)) {
    arcMap.set('standby:origin->proxy', {
      id: 'standby:origin->proxy',
      routeId: 'standby:primary',
      kind: 'proxy-hop',
      from: originCoord,
      to: pCoord,
      count: 0,
      downSpeed: 0,
      upSpeed: 0,
      weight: 0.7,
      standby: true,
      hosts: [],
      chainLabel: `${originCoord.label} → ${pCoord.label}`,
    });
  }
  const probed = connectivity?.items?.filter((i) => i.reachable) ?? [];
  const keys = probed.length > 0 ? probed.map((i) => i.id) : ['google', 'github', 'openai'];
  for (const id of keys) {
    const dst = STANDBY_DESTS[id];
    if (!dst) continue;
    const isDirect = id === 'baidu' || id === 'bilibili';
    const from = isDirect ? originCoord : pCoord;
    if (isSameRegion(from, dst)) continue;
    const rId = `standby:${id}`;
    beaconMap.set(rId, {
      id: rId,
      role: 'dest',
      label: dst.label,
      sublabel: isDirect ? '直连探测目标' : '代理连通探测',
      lat: dst.lat,
      lon: dst.lon,
      code: dst.code,
      count: 0,
      downSpeed: 0,
      upSpeed: 0,
      standby: true,
      hosts: [],
    });
    arcMap.set(`arc:${rId}`, {
      id: `arc:${rId}`,
      routeId: rId,
      kind: isDirect ? 'direct' : 'standby',
      from,
      to: dst,
      count: 0,
      downSpeed: 0,
      upSpeed: 0,
      weight: 0.4,
      standby: true,
      hosts: [],
      chainLabel: `${from.label} → ${dst.label}`,
    });
    routeMap.set(rId, {
      id: rId,
      kind: isDirect ? 'direct' : 'proxy',
      originLabel: originCoord.label,
      hops: isDirect ? [] : [pCoord.label],
      destLabel: dst.label,
      destCode: dst.code,
      destLat: dst.lat,
      destLon: dst.lon,
      focusLat: pCoord.lat,
      focusLon: pCoord.lon,
      count: 0,
      downSpeed: 0,
      upSpeed: 0,
      sampleHosts: [],
      standby: true,
    });
  }
}
