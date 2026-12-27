import {
  inferBrowserOrigin,
  resolveCountryCoord,
  resolveNodeNameCoord,
  type GeoCoord,
} from '@/features/overview/globe/geoCatalog';
import { localizePlaceName, stripFlagEmojis } from '@/features/overview/globe/placeFormat';
import type { RadarBeacon } from '@/features/overview/globe/routeTypes';
import { resolveExitChain } from '@/features/overview/overviewHelpers';
import type { ProxyNode } from '@/types/mihomo';
import type { EgressReport } from '@/types/network';

const ORIGIN_STORAGE_KEY = 'glash:radar-origin';

export function isPublicIPv4Or6(ip: string): boolean {
  const s = ip.trim();
  if (!s || s === '::1' || s === '127.0.0.1') return false;
  if (s.includes(':')) {
    const low = s.toLowerCase();
    return !(low.startsWith('fe80:') || low.startsWith('fc') || low.startsWith('fd') || low === '::');
  }
  const parts = s.split('.').map(Number);
  if (parts.length !== 4 || parts.some((n) => !Number.isInteger(n) || n < 0 || n > 255)) return false;
  const [a, b] = parts;
  if (a === 10 || a === 127 || a === 0) return false;
  if (a === 172 && b >= 16 && b <= 31) return false;
  if (a === 192 && b === 168) return false;
  if (a === 169 && b === 254) return false;
  if (a === 100 && b >= 64 && b <= 127) return false;
  if (a === 198 && (b === 18 || b === 19)) return false;
  return true;
}

export function readManualOrigin(): GeoCoord | null {
  try {
    const raw = localStorage.getItem(ORIGIN_STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<GeoCoord>;
    if (typeof parsed.lat === 'number' && typeof parsed.lon === 'number' && parsed.label) {
      return { lat: parsed.lat, lon: parsed.lon, label: parsed.label, code: parsed.code };
    }
  } catch {
    // ignore
  }
  return null;
}

export function saveManualOrigin(coord: GeoCoord | null): void {
  try {
    if (!coord) localStorage.removeItem(ORIGIN_STORAGE_KEY);
    else localStorage.setItem(ORIGIN_STORAGE_KEY, JSON.stringify(coord));
  } catch {
    // ignore
  }
}

export function coordKey(lat: number, lon: number): string {
  return `${Math.round(lat * 2) / 2},${Math.round(lon * 2) / 2}`;
}

export function isSameRegion(a: { lat: number; lon: number }, b: { lat: number; lon: number }): boolean {
  return Math.hypot(a.lat - b.lat, a.lon - b.lon) < 1.2;
}

export function resolveOriginAndProxy(params: {
  isLocal: boolean;
  proxyRunning: boolean;
  egress: EgressReport | null;
  proxies: Record<string, ProxyNode>;
  activeGroupName: string;
  manualOrigin: GeoCoord | null;
  connCount: number;
}): {
  originCoord: GeoCoord;
  originSource: 'direct' | 'manual' | 'tz';
  origin: RadarBeacon;
  primaryProxy: RadarBeacon | null;
  leafNodeName?: string;
} {
  const { isLocal, proxyRunning, egress, proxies, activeGroupName, manualOrigin, connCount } = params;
  const directProf = egress?.direct.ipv4 ?? egress?.direct.ipv6 ?? null;
  const proxyProf = egress?.proxy.ipv4 ?? egress?.proxy.ipv6 ?? null;
  const tunHijacked =
    egress?.assessment.code === 'tun_direct_hijacked' ||
    Boolean(directProf?.ip && proxyProf?.ip && directProf.ip === proxyProf.ip);

  let originCoord: GeoCoord;
  let originSource: 'direct' | 'manual' | 'tz';
  let originSub = '本机时区定位';
  let originIP: string | undefined;

  if (manualOrigin) {
    originCoord = manualOrigin;
    originSource = 'manual';
    originSub = '手动定位锚点';
  } else if (directProf && !tunHijacked) {
    const fb =
      resolveNodeNameCoord(directProf.city || directProf.region || '') ??
      resolveCountryCoord(directProf.countryCode) ??
      inferBrowserOrigin();
    const label =
      localizePlaceName(directProf.city || directProf.region || directProf.country, directProf.countryCode) ||
      fb.label;
    originCoord = {
      lat: directProf.hasCoords && typeof directProf.lat === 'number' ? directProf.lat : fb.lat,
      lon: directProf.hasCoords && typeof directProf.lon === 'number' ? directProf.lon : fb.lon,
      label,
      code: (directProf.countryCode || fb.code || '').toLowerCase() || undefined,
    };
    originSource = 'direct';
    originSub = directProf.org || '宿主机直连基线';
    originIP = directProf.ip;
  } else {
    originCoord = inferBrowserOrigin();
    originSource = 'tz';
    originSub = tunHijacked ? 'TUN 已接管直连 · 时区定位' : '本机时区定位';
  }

  const origin: RadarBeacon = {
    id: 'origin',
    role: 'origin',
    label: originCoord.label,
    sublabel: originSub,
    lat: originCoord.lat,
    lon: originCoord.lon,
    code: originCoord.code,
    count: connCount,
    downSpeed: 0,
    upSpeed: 0,
    hosts: [],
    ip: originIP,
  };

  const activeChain = activeGroupName ? resolveExitChain(proxies, activeGroupName) : [];
  const leafNode = activeChain.length > 0 ? activeChain[activeChain.length - 1] : undefined;
  let primaryProxy: RadarBeacon | null = null;
  if (proxyRunning || !isLocal) {
    const fromName = leafNode ? resolveNodeNameCoord(leafNode.name) : null;
    const fromEgress = proxyProf
      ? {
          lat:
            proxyProf.hasCoords && typeof proxyProf.lat === 'number'
              ? proxyProf.lat
              : (resolveCountryCoord(proxyProf.countryCode)?.lat ?? fromName?.lat ?? 22.32),
          lon:
            proxyProf.hasCoords && typeof proxyProf.lon === 'number'
              ? proxyProf.lon
              : (resolveCountryCoord(proxyProf.countryCode)?.lon ?? fromName?.lon ?? 114.17),
          label:
            localizePlaceName(proxyProf.city || proxyProf.country, proxyProf.countryCode) ||
            fromName?.label ||
            '代理出口',
          code: (proxyProf.countryCode || fromName?.code || '').toLowerCase() || undefined,
        }
      : fromName;
    if (fromEgress) {
      primaryProxy = {
        id: `proxy:${coordKey(fromEgress.lat, fromEgress.lon)}`,
        role: 'proxy',
        label: fromEgress.label,
        sublabel: (leafNode?.name ? stripFlagEmojis(leafNode.name) : '') || proxyProf?.org || '主力代理出口',
        lat: fromEgress.lat,
        lon: fromEgress.lon,
        code: fromEgress.code,
        count: 0,
        downSpeed: 0,
        upSpeed: 0,
        hosts: [],
        ip: proxyProf?.ip,
        proxyName: leafNode?.name,
      };
    }
  }

  return { originCoord, originSource, origin, primaryProxy, leafNodeName: leafNode?.name };
}
