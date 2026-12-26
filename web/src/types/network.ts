export interface IPProfile {
  ip: string;
  version: 'v4' | 'v6';
  country?: string;
  countryCode?: string;
  region?: string;
  city?: string;
  lat?: number;
  lon?: number;
  hasCoords?: boolean;
  asn?: string;
  org?: string;
  source?: string;
  latencyMs?: number;
  error?: string;
}

export interface GeoPoint {
  ip: string;
  country?: string;
  countryCode?: string;
  region?: string;
  city?: string;
  isp?: string;
  lat: number;
  lon: number;
  source: 'ip-api' | 'mmdb' | 'centroid' | string;
}

export interface GeoLookupResponse {
  items: Record<string, GeoPoint>;
}

export interface DualStackResult {
  ipv4?: IPProfile | null;
  ipv6?: IPProfile | null;
}

export interface DualStackAssessment {
  level: 'ok' | 'warn' | 'info';
  code: string;
  message: string;
}

export interface EgressReport {
  checkedAt: string;
  proxyRunning: boolean;
  proxy: DualStackResult;
  direct: DualStackResult;
  assessment: DualStackAssessment;
  cached?: boolean;
}

export interface PurityReport {
  checkedAt: string;
  ip: string;
  ipType: 'residential' | 'datacenter' | 'business' | 'education' | 'government' | 'unknown';
  riskLevel: 'low' | 'medium' | 'high' | 'unknown';
  riskScore?: string;
  isDatacenter: boolean;
  isProxy: boolean;
  isVpn: boolean;
  isTor: boolean;
  isAbuser: boolean;
  isBogon: boolean;
  asn?: string;
  company?: string;
  countryCode?: string;
  country?: string;
  source: string;
  error?: string;
  cached?: boolean;
}

export interface ConnectivityTarget {
  id: string;
  name: string;
  group: 'direct' | 'proxy';
  url: string;
  reachable: boolean;
  statusCode?: number;
  latencyMs?: number;
  error?: string;
}

export interface ConnectivityReport {
  checkedAt: string;
  proxyRunning: boolean;
  items: ConnectivityTarget[];
  cached?: boolean;
}

export interface DnsAnswerRecord {
  name: string;
  type: number;
  TTL: number;
  data: string;
}

export interface DnsQueryResponse {
  Status: number;
  TC?: boolean;
  RD?: boolean;
  RA?: boolean;
  AD?: boolean;
  Question?: { Name: string; Qtype: number; Qclass: number }[];
  Answer?: DnsAnswerRecord[];
}
