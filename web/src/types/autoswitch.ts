export type AutoSwitchMode = 'balanced' | 'risk_first' | 'latency_first' | 'custom';
export type RiskProvider = 'auto' | 'ping0';

export interface AutoSwitchPolicy {
  id: string;
  name: string;
  enabled: boolean;
  group: string;
  nodeFilter: string;
  mode: AutoSwitchMode;
  latencyWeight: number;
  riskWeight: number;
  enableRiskCheck: boolean;
  riskProvider: RiskProvider;
  riskTopK?: number;
  intervalMinutes: number;
  testUrl: string;
  timeoutMs: number;
  minScoreDelta: number;
  cooldownMinutes: number;
  maxRiskScore: number;
  maxLatencyMs: number;
}

export interface NodeEvaluation {
  node: string;
  alive: boolean;
  latencyMs: number;
  egressIp?: string;
  countryCode?: string;
  ipType?: string;
  riskScore: number;
  riskLevel?: string;
  riskSource?: string;
  latencyScore: number;
  purityScore: number;
  totalScore: number;
  error?: string;
  checkedAt: string;
}

export interface PolicyRuntimeState {
  policyId: string;
  currentNode?: string;
  lastSelected?: string;
  lastSwitchedAt?: string;
  lastRunAt?: string;
  lastReason?: string;
  lastError?: string;
  scores?: NodeEvaluation[];
}

export interface AutoSwitchConfig {
  probePort: number;
  policies: AutoSwitchPolicy[];
  states: Record<string, PolicyRuntimeState>;
}

export interface AutoSwitchStatus {
  config: AutoSwitchConfig;
  runningPolicyIds: string[];
  probeEnabled: boolean;
  probePort: number;
}

export interface AutoSwitchRunResult {
  policyId: string;
  dryRun: boolean;
  switched: boolean;
  state: PolicyRuntimeState;
}
