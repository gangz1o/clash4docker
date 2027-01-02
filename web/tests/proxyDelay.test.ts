import assert from 'node:assert/strict';
import test from 'node:test';
import {
  collectPositiveDelayKeys,
  mergeGroupDelayResults,
  recordNodeDelay,
  resolveSelectedChainStatus,
  resolveTileDelay,
} from '@/features/proxies/proxyDelay';
import { selectGroupsForFullTest } from '@/features/proxies/proxyTestPlan';
import { isNodeReportedAlive, latestNodeHistoryDelay } from '@/lib/proxyHistory';
import type { ProxyNode } from '@/types/mihomo';

const GSTATIC = 'https://www.gstatic.com/generate_204';
const CF_URL = 'http://cp.cloudflare.com/generate_204';

function makeProxies(): Record<string, ProxyNode> {
  return {
    节点选择: {
      name: '节点选择',
      type: 'Selector',
      now: 'AI 专线',
      all: ['自动优选', 'AI 专线', '全球直连', 'HK-1', 'US-BWH', 'US-DMIT'],
    },
    自动优选: {
      name: '自动优选',
      type: 'URLTest',
      now: 'HK-1',
      all: ['HK-1'],
    },
    'AI 专线': {
      name: 'AI 专线',
      type: 'Selector',
      now: '家宽主备',
      all: ['家宽主备', 'HK-1', 'DIRECT'],
    },
    家宽主备: {
      name: '家宽主备',
      type: 'Fallback',
      now: 'US-BWH',
      all: ['US-BWH', 'US-DMIT'],
    },
    TikTok: {
      name: 'TikTok',
      type: 'Selector',
      now: 'AI 专线',
      all: ['AI 专线', 'DIRECT'],
    },
    全球直连: {
      name: '全球直连',
      type: 'Selector',
      now: 'DIRECT',
      all: ['DIRECT'],
    },
    GLOBAL: {
      name: 'GLOBAL',
      type: 'Selector',
      now: '节点选择',
      all: ['节点选择', 'HK-1', 'US-BWH', 'US-DMIT'],
    },
    'HK-1': {
      name: 'HK-1',
      type: 'Vless',
      alive: true,
      history: [{ time: '2027-01-02T01:00:00Z', delay: 68 }],
    },
    'US-BWH': {
      name: 'US-BWH',
      type: 'Vless',
      alive: false,
      history: [{ time: '2027-01-02T01:00:00Z', delay: 0 }],
    },
    'US-DMIT': {
      name: 'US-DMIT',
      type: 'Vless',
      alive: false,
      history: [{ time: '2027-01-02T01:00:00Z', delay: 0 }],
    },
  };
}

test('latestNodeHistoryDelay prefers newer extra entry over stale top-level timeout', () => {
  const node: ProxyNode = {
    name: 'US-BWH',
    type: 'Vless',
    alive: false,
    history: [{ time: '2027-01-02T01:00:00Z', delay: 0 }],
    extra: {
      [GSTATIC]: {
        alive: true,
        history: [{ time: '2027-01-02T01:02:00Z', delay: 188 }],
      },
    },
  };

  assert.equal(latestNodeHistoryDelay(node, GSTATIC), 188);
  assert.equal(isNodeReportedAlive(node, GSTATIC), true);
});

test('latestNodeHistoryDelay reports timeout when newer test actually failed', () => {
  const node: ProxyNode = {
    name: 'US-BWH',
    type: 'Vless',
    history: [{ time: '2027-01-02T01:00:00Z', delay: 188 }],
    extra: {
      [GSTATIC]: {
        alive: false,
        history: [{ time: '2027-01-02T01:05:00Z', delay: 0 }],
      },
    },
  };

  assert.equal(latestNodeHistoryDelay(node, GSTATIC), 0);
});

test('latestNodeHistoryDelay prefers preferredUrl within same burst and reads extra when history is empty', () => {
  const burstNode: ProxyNode = {
    name: 'US-DMIT',
    type: 'Vless',
    history: [],
    extra: {
      [CF_URL]: { alive: false, history: [{ time: '2027-01-02T01:00:00.100Z', delay: 0 }] },
      [GSTATIC]: { alive: true, history: [{ time: '2027-01-02T01:00:00.400Z', delay: 196 }] },
    },
  };

  assert.equal(latestNodeHistoryDelay(burstNode, GSTATIC), 196);
  assert.equal(latestNodeHistoryDelay(burstNode, CF_URL), 0);
  assert.equal(latestNodeHistoryDelay(burstNode), 196);

  // Fast path without extra returns last valid history delay
  const plainNode: ProxyNode = {
    name: 'HK-1',
    type: 'Vless',
    history: [
      { time: '2027-01-02T01:00:00Z', delay: 0 },
      { time: '2027-01-02T01:01:00Z', delay: 68 },
    ],
  };
  assert.equal(latestNodeHistoryDelay(plainNode, GSTATIC), 68);
});

test('nested group tile delay never stays stuck at 0 once leaf node succeeds', () => {
  const proxies = makeProxies();

  // First group test fails for US-BWH and US-DMIT
  const afterFail = mergeGroupDelayResults({}, '节点选择', { 'HK-1': 68 }, proxies);
  assert.equal(afterFail['US-BWH'], 0);
  assert.equal(afterFail['AI 专线'], undefined);
  assert.equal(resolveTileDelay('AI 专线', proxies, afterFail, GSTATIC), 0);

  // Even if a stale `0` were somehow present on the group key, testing the leaf overrides it
  const polluted = { ...afterFail, 'AI 专线': 0 };
  const afterLeafOk = recordNodeDelay(polluted, 'US-BWH', 185, proxies);
  assert.equal(afterLeafOk['AI 专线'], undefined);
  assert.equal(resolveTileDelay('AI 专线', proxies, afterLeafOk, GSTATIC), 185);
  assert.equal(
    resolveSelectedChainStatus(['TikTok', 'AI 专线', '家宽主备', 'US-BWH'], proxies, afterLeafOk, GSTATIC).statusLabel,
    '185ms',
  );
});

test('mergeGroupDelayResults maps nested group response keys onto concrete leaf and keeps positive sweep results', () => {
  const proxies = makeProxies();

  // Mihomo returns delay keyed by nested group name `家宽主备`
  const res = { 家宽主备: 210, 'HK-1': 66 };
  const merged = mergeGroupDelayResults({}, 'AI 专线', res, proxies);
  assert.equal(merged['US-BWH'], 210);
  assert.equal(merged['HK-1'], 66);
  assert.equal(merged['家宽主备'], undefined);

  // Protected positive keys from earlier group in same full-test sweep are not clobbered by a 504
  const protectedKeys = new Set(collectPositiveDelayKeys(res, proxies));
  assert.equal(protectedKeys.has('US-BWH'), true);
  const after504 = mergeGroupDelayResults(merged, '家宽主备', {}, proxies, {
    protectedPositiveKeys: protectedKeys,
  });
  assert.equal(after504['US-BWH'], 210);
  assert.equal(after504['US-DMIT'], 0);
});

test('recordNodeDelay on a nested group pill updates its leaf and ignores DIRECT builtins', () => {
  const proxies = makeProxies();
  const next = recordNodeDelay({ 'AI 专线': 0, 家宽主备: 0 }, 'AI 专线', 192, proxies);
  assert.equal(next['US-BWH'], 192);
  assert.equal(next['AI 专线'], undefined);
  assert.equal(next['家宽主备'], undefined);

  const unchanged = recordNodeDelay(next, '全球直连', 0, proxies);
  assert.deepEqual(unchanged, next);

  // Even if Mihomo records a delay (or timeout=0) on a DIRECT group during group delay test,
  // resolveTileDelay keeps it undefined so it never falsely renders as 超时.
  const withDirectHistory: Record<string, ProxyNode> = {
    ...proxies,
    全球直连: {
      ...proxies.全球直连,
      history: [{ time: '2027-01-02T01:02:00Z', delay: 0 }],
    },
  };
  assert.equal(resolveTileDelay('全球直连', withDirectHistory, {}, GSTATIC), undefined);
});

test('selectGroupsForFullTest deduplicates overlapping groups and skips builtin-only groups', () => {
  const proxies = makeProxies();
  const groupNames = ['节点选择', '自动优选', 'AI 专线', '家宽主备', 'TikTok', '全球直连', 'GLOBAL'];
  const selected = selectGroupsForFullTest(groupNames, proxies);
  assert.deepEqual(selected, ['节点选择']);

  // When leaf nodes are split across disjoint groups, both are selected (and GLOBAL is skipped)
  const splitProxies: Record<string, ProxyNode> = {
    主选: { name: '主选', type: 'Selector', now: '自动', all: ['自动', '家宽'] },
    自动: { name: '自动', type: 'URLTest', now: 'HK-1', all: ['HK-1'] },
    家宽: { name: '家宽', type: 'Fallback', now: 'US-1', all: ['US-1', 'US-2'] },
    直连: { name: '直连', type: 'Selector', now: 'DIRECT', all: ['DIRECT'] },
    'HK-1': { name: 'HK-1', type: 'Vless' },
    'US-1': { name: 'US-1', type: 'Vless' },
    'US-2': { name: 'US-2', type: 'Vless' },
  };
  assert.deepEqual(
    selectGroupsForFullTest(['主选', '自动', '家宽', '直连'], splitProxies),
    ['家宽', '自动'],
  );
});
