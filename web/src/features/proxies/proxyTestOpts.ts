import type { Inventory } from '@/types/glash';

export const GROUP_TYPES = new Set(['Selector', 'URLTest', 'Fallback', 'LoadBalance', 'Smart']);
export const HIDDEN_INTERNAL_GROUPS = new Set(['__glash_probe__']);
export const NON_TESTABLE_BUILTINS = new Set(['DIRECT', 'REJECT', 'REJECT-DROP', 'PASS', 'COMPATIBLE']);
export const EMPTY_INVENTORY: Inventory = {
  proxies: [],
  groups: [],
  deletedProxies: [],
  deletedGroups: [],
};

const TEST_OPTS_KEY = 'glash-delay-test-opts';
const EXPANDED_STORAGE_KEY = 'glash-proxies-expanded';

export interface DelayTestOptions {
  url: string;
  timeout: number;
}

export const DEFAULT_TEST_OPTS: DelayTestOptions = {
  url: 'https://www.gstatic.com/generate_204',
  timeout: 5000,
};

export function loadTestOpts(): DelayTestOptions {
  try {
    const raw = localStorage.getItem(TEST_OPTS_KEY);
    if (raw) {
      const parsed = JSON.parse(raw) as Partial<DelayTestOptions>;
      return {
        url: parsed.url?.trim() || DEFAULT_TEST_OPTS.url,
        timeout: Number(parsed.timeout) >= 1000 ? Number(parsed.timeout) : DEFAULT_TEST_OPTS.timeout,
      };
    }
  } catch {
    // ignore storage errors
  }
  return DEFAULT_TEST_OPTS;
}

export function saveTestOpts(opts: DelayTestOptions): void {
  try {
    localStorage.setItem(TEST_OPTS_KEY, JSON.stringify(opts));
  } catch {
    // ignore storage errors
  }
}

export function loadExpandedMap(): Record<string, boolean> {
  try {
    const raw = localStorage.getItem(EXPANDED_STORAGE_KEY);
    if (raw) return JSON.parse(raw) as Record<string, boolean>;
  } catch {
    // ignore storage errors
  }
  return {};
}

export function saveExpandedMap(next: Record<string, boolean>): void {
  try {
    localStorage.setItem(EXPANDED_STORAGE_KEY, JSON.stringify(next));
  } catch {
    // ignore storage errors
  }
}
