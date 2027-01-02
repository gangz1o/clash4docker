import { useCallback, useEffect, useRef, useState, type MutableRefObject } from 'react';
import { ApiError } from '@/api/http';
import { mihomoApi } from '@/api/mihomo';
import { useToast } from '@/context/ToastContext';
import {
  clearStaleGroupDelays,
  collectPositiveDelayKeys,
  isStrategyGroupNode,
  mergeGroupDelayResults,
  recordNodeDelay,
} from '@/features/proxies/proxyDelay';
import {
  DEFAULT_TEST_OPTS,
  loadTestOpts,
  saveTestOpts,
  type DelayTestOptions,
} from '@/features/proxies/proxyTestOpts';
import { selectGroupsForFullTest } from '@/features/proxies/proxyTestPlan';
import type { ProxyNode } from '@/types/mihomo';

interface UseProxyDelayTestsParams {
  backendId: string;
  reqSeqRef: MutableRefObject<number>;
  proxiesRef: MutableRefObject<Record<string, ProxyNode>>;
  refreshProxiesSilent: () => Promise<void>;
}

export function useProxyDelayTests({
  backendId,
  reqSeqRef,
  proxiesRef,
  refreshProxiesSilent,
}: UseProxyDelayTestsParams) {
  const { push } = useToast();
  const [delays, setDelays] = useState<Record<string, number>>({});
  const [testingNodes, setTestingNodes] = useState<Record<string, boolean>>({});
  const [testingGroups, setTestingGroups] = useState<Record<string, boolean>>({});
  const [testingAll, setTestingAll] = useState(false);
  const [testOpts, setTestOptsState] = useState<DelayTestOptions>(loadTestOpts);

  const mountedRef = useRef(true);
  const resetGenRef = useRef(0);
  const testingAllRef = useRef(false);
  const testOptsRef = useRef(testOpts);
  testOptsRef.current = testOpts;

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const setTestOpts = useCallback((next: DelayTestOptions) => {
    const clean: DelayTestOptions = {
      url: next.url.trim() || DEFAULT_TEST_OPTS.url,
      timeout: Math.max(1000, Math.min(30000, Number(next.timeout) || DEFAULT_TEST_OPTS.timeout)),
    };
    setTestOptsState(clean);
    saveTestOpts(clean);
  }, []);

  const clearDelays = useCallback(() => setDelays({}), []);

  const resetTestState = useCallback(() => {
    resetGenRef.current += 1;
    testingAllRef.current = false;
    setDelays({});
    setTestingNodes({});
    setTestingGroups({});
    setTestingAll(false);
  }, []);

  const invalidateGroupDelays = useCallback(
    (groupName: string) => {
      setDelays((prev) => clearStaleGroupDelays(prev, groupName, proxiesRef.current));
    },
    [proxiesRef],
  );

  const testNode = useCallback(
    async (nodeName: string) => {
      const gen = resetGenRef.current;
      const loadSeq = reqSeqRef.current;
      setTestingNodes((prev) => ({ ...prev, [nodeName]: true }));
      const opts = testOptsRef.current;
      const isGroup = isStrategyGroupNode(proxiesRef.current[nodeName]);
      try {
        const res = await mihomoApi.testProxyDelay(backendId, nodeName, opts.url, opts.timeout);
        if (mountedRef.current && gen === resetGenRef.current && loadSeq === reqSeqRef.current) {
          setDelays((prev) => recordNodeDelay(prev, nodeName, res.delay, proxiesRef.current));
        }
      } catch {
        if (mountedRef.current && gen === resetGenRef.current && loadSeq === reqSeqRef.current) {
          setDelays((prev) => recordNodeDelay(prev, nodeName, 0, proxiesRef.current));
        }
      } finally {
        if (mountedRef.current && gen === resetGenRef.current) {
          setTestingNodes((prev) => ({ ...prev, [nodeName]: false }));
          if (isGroup && loadSeq === reqSeqRef.current) void refreshProxiesSilent();
        }
      }
    },
    [backendId, proxiesRef, refreshProxiesSilent, reqSeqRef],
  );

  const runGroupTest = useCallback(
    async (groupName: string, silent: boolean, protectedKeys?: Set<string>, skipRefresh = false) => {
      const gen = resetGenRef.current;
      const loadSeq = reqSeqRef.current;
      setTestingGroups((prev) => ({ ...prev, [groupName]: true }));
      const opts = testOptsRef.current;
      const mergeOpts = protectedKeys ? { protectedPositiveKeys: protectedKeys } : undefined;
      try {
        const res = await mihomoApi.testGroupDelay(backendId, groupName, opts.url, opts.timeout);
        if (!mountedRef.current || gen !== resetGenRef.current || loadSeq !== reqSeqRef.current) return;
        if (protectedKeys) {
          for (const key of collectPositiveDelayKeys(res, proxiesRef.current)) protectedKeys.add(key);
        }
        setDelays((prev) => mergeGroupDelayResults(prev, groupName, res, proxiesRef.current, mergeOpts));
        if (!silent) push('ok', `代理组「${groupName}」测速完成`);
      } catch (err) {
        if (mountedRef.current && gen === resetGenRef.current && loadSeq === reqSeqRef.current) {
          if (err instanceof ApiError && err.status === 504) {
            setDelays((prev) => mergeGroupDelayResults(prev, groupName, {}, proxiesRef.current, mergeOpts));
          }
          if (!silent) push('err', err instanceof Error ? err.message : '测速失败');
        }
      } finally {
        if (mountedRef.current && gen === resetGenRef.current) {
          setTestingGroups((prev) => ({ ...prev, [groupName]: false }));
          if (!skipRefresh && loadSeq === reqSeqRef.current) await refreshProxiesSilent();
        }
      }
    },
    [backendId, proxiesRef, push, refreshProxiesSilent, reqSeqRef],
  );

  const testGroup = useCallback(
    (groupName: string, silent = false) => runGroupTest(groupName, silent),
    [runGroupTest],
  );

  const testAllGroups = useCallback(
    async (groupNames: string[]) => {
      if (groupNames.length === 0 || testingAllRef.current) return;
      const targets = selectGroupsForFullTest(groupNames, proxiesRef.current);
      if (targets.length === 0) return;
      const gen = resetGenRef.current;
      const loadSeq = reqSeqRef.current;
      testingAllRef.current = true;
      setTestingAll(true);
      const testedOk = new Set<string>();
      try {
        for (const name of targets) {
          if (!mountedRef.current || gen !== resetGenRef.current || loadSeq !== reqSeqRef.current) return;
          await runGroupTest(name, true, testedOk, true);
        }
        if (mountedRef.current && gen === resetGenRef.current && loadSeq === reqSeqRef.current) {
          await refreshProxiesSilent();
          push('ok', `已完成全部 ${groupNames.length} 个策略组测速`);
        }
      } finally {
        if (mountedRef.current && gen === resetGenRef.current) {
          testingAllRef.current = false;
          setTestingAll(false);
        }
      }
    },
    [proxiesRef, push, refreshProxiesSilent, reqSeqRef, runGroupTest],
  );

  return {
    delays,
    testingNodes,
    testingGroups,
    testingAll,
    testOpts,
    setTestOpts,
    clearDelays,
    resetTestState,
    invalidateGroupDelays,
    testNode,
    testGroup,
    testAllGroups,
  };
}
