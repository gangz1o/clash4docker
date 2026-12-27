export type RadarViewMode = '3d' | '2d';

export type ArcKind = 'proxy-hop' | 'relay-hop' | 'proxy-dest' | 'direct' | 'standby';

export interface GeoEndpoint {
  lat: number;
  lon: number;
  label: string;
  code?: string;
}

export interface RadarBeacon {
  id: string;
  role: 'origin' | 'proxy' | 'relay' | 'dest';
  label: string;
  sublabel?: string;
  lat: number;
  lon: number;
  code?: string;
  count: number;
  downSpeed: number;
  upSpeed: number;
  standby?: boolean;
  hosts: string[];
  ip?: string;
  proxyName?: string;
}

export interface RadarArc {
  id: string;
  routeId: string;
  kind: ArcKind;
  from: GeoEndpoint;
  to: GeoEndpoint;
  count: number;
  downSpeed: number;
  upSpeed: number;
  weight: number;
  standby?: boolean;
  hosts: string[];
  chainLabel: string;
}

export interface LiveRouteRow {
  id: string;
  kind: 'proxy' | 'direct';
  originLabel: string;
  hops: string[];
  destLabel: string;
  destCode?: string;
  exitCode?: string;
  exitOnly?: boolean;
  destLat: number;
  destLon: number;
  focusLat: number;
  focusLon: number;
  count: number;
  downSpeed: number;
  upSpeed: number;
  sampleHosts: string[];
  standby?: boolean;
}

export interface RouteRadarModel {
  origin: RadarBeacon;
  primaryProxy: RadarBeacon | null;
  beacons: RadarBeacon[];
  arcs: RadarArc[];
  routes: LiveRouteRow[];
  rejectCount: number;
  proxyConns: number;
  directConns: number;
  totalDownSpeed: number;
  totalUpSpeed: number;
  originSource: 'direct' | 'manual' | 'tz';
  isStandby: boolean;
}

export interface HoverTarget {
  kind: 'beacon' | 'arc';
  id: string;
  routeId?: string;
  x: number;
  y: number;
  title: string;
  subtitle: string;
  detail?: string;
  count?: number;
  downSpeed?: number;
  upSpeed?: number;
  hosts?: string[];
  tone: 'brand' | 'info' | 'relay' | 'mute';
}
