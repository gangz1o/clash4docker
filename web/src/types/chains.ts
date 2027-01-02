export type ChainHopMode = 'none' | 'existing' | 'profile' | 'residential' | 'uri';

export interface ResidentialProxySpec {
  protocol: 'socks5' | 'http';
  server: string;
  port: number;
  username?: string;
  password?: string;
  tls?: boolean;
  skipCertVerify?: boolean;
  udp?: boolean;
}

export interface ChainHop {
  mode: ChainHopMode;
  target?: string;
  profileId?: string;
  nodeName?: string;
  residential?: ResidentialProxySpec;
  rawUri?: string;
  parsedYaml?: string;
}

export interface ProxyChain {
  id: string;
  name: string;
  enabled: boolean;
  entry: ChainHop;
  relay: ChainHop;
  exit: ChainHop;
  addToGroups: string[];
  note?: string;
}

export interface ChainStatusItem {
  chain: ProxyChain;
  status: 'active' | 'disabled' | 'degraded';
  issue?: string;
  resolvedEntry?: string;
  resolvedRelay?: string;
  resolvedExit?: string;
  warnings?: string[];
}

export interface ParsedNodeSummary {
  name: string;
  type: string;
  server: string;
  port: number;
  skipCertVerify?: boolean;
}

export interface ProfileNodeCatalogEntry {
  profileId: string;
  profileName: string;
  type: string;
  sourceFormat?: string;
  active: boolean;
  nodes: ParsedNodeSummary[];
}
