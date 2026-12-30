import { useCallback, useEffect, useMemo, useState } from 'react';
import { glashApi } from '@/api/glash';
import { opsApi } from '@/api/ops';
import { useAppSession } from '@/context/AppSessionContext';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import type { CustomRule, Overrides } from '@/types/glash';
import type { RuleSetBinding } from '@/types/rulesets';

const EMPTY_OVERRIDES: Overrides = {
  prependRules: [],
  ruleSets: [],
  yamlOverride: '',
  scriptEnabled: false,
  script: '',
};

function normalizeOverrides(res: Overrides): Overrides {
  return {
    prependRules: res.prependRules ?? [],
    ruleSets: res.ruleSets ?? [],
    yamlOverride: res.yamlOverride ?? '',
    scriptEnabled: Boolean(res.scriptEnabled),
    script: res.script ?? '',
  };
}

export function useOverridesState() {
  const { overview, refreshAll } = useAppSession();
  const confirm = useConfirm();
  const { push } = useToast();
  const [scope, setScope] = useState<'global' | 'profile'>('global');
  const [savedOverrides, setSavedOverrides] = useState<Overrides>(EMPTY_OVERRIDES);
  const [customDraft, setCustomDraft] = useState<CustomRule[]>([]);
  const [yamlDraft, setYamlDraft] = useState('');
  const [scriptEnabledDraft, setScriptEnabledDraft] = useState(false);
  const [scriptDraft, setScriptDraft] = useState('');
  const [targetOptions, setTargetOptions] = useState<string[]>(['DIRECT', 'REJECT']);
  const [saving, setSaving] = useState(false);

  const readOnly = Boolean(overview?.readOnly);
  const activeProfile = overview?.activeProfile;
  const supportsProfileScope = Boolean(
    activeProfile &&
      (activeProfile.overrideMode === 'isolated' || activeProfile.overrideMode === 'merged'),
  );
  const effectiveProfileId = scope === 'profile' && supportsProfileScope && activeProfile ? activeProfile.id : '';

  useEffect(() => {
    const ctrl = new AbortController();
    void glashApi
      .getInventory(ctrl.signal)
      .then((inv) => {
        if (ctrl.signal.aborted) return;
        const names = inv.groups.map((g) => g.name);
        setTargetOptions([...names, 'DIRECT', 'REJECT']);
      })
      .catch(() => {});
    return () => ctrl.abort();
  }, [overview?.activeProfile?.id]);

  const loadOverrides = useCallback(async (signal?: AbortSignal) => {
    try {
      const res = effectiveProfileId
        ? await opsApi.getScopedOverrides(effectiveProfileId, signal)
        : await glashApi.getOverrides(signal);
      if (signal?.aborted) return;
      const normalized = normalizeOverrides(res);
      setSavedOverrides(normalized);
      setCustomDraft(normalized.prependRules);
      setYamlDraft(normalized.yamlOverride);
      setScriptEnabledDraft(Boolean(normalized.scriptEnabled));
      setScriptDraft(normalized.script ?? '');
    } catch {
      // ignore initial/aborted load error
    }
  }, [effectiveProfileId]);

  useEffect(() => {
    const ctrl = new AbortController();
    void loadOverrides(ctrl.signal);
    return () => ctrl.abort();
  }, [loadOverrides]);

  const isCustomDirty = useMemo(
    () => JSON.stringify(customDraft) !== JSON.stringify(savedOverrides.prependRules),
    [customDraft, savedOverrides.prependRules],
  );
  const isYamlDirty = yamlDraft !== savedOverrides.yamlOverride;
  const isScriptDirty =
    scriptEnabledDraft !== Boolean(savedOverrides.scriptEnabled) ||
    scriptDraft !== (savedOverrides.script ?? '');

  const persistOverrides = async (
    next: Overrides,
    okMsg: string,
    syncTarget: 'ruleSets' | 'custom' | 'yaml' | 'script',
  ): Promise<boolean> => {
    setSaving(true);
    try {
      const saved = effectiveProfileId
        ? await opsApi.saveScopedOverrides(next, effectiveProfileId)
        : await glashApi.saveOverrides(next);
      const normalized = normalizeOverrides(saved);
      setSavedOverrides(normalized);
      if (syncTarget === 'custom') setCustomDraft(normalized.prependRules);
      if (syncTarget === 'yaml') setYamlDraft(normalized.yamlOverride);
      if (syncTarget === 'script') {
        setScriptEnabledDraft(Boolean(normalized.scriptEnabled));
        setScriptDraft(normalized.script ?? '');
      }
      await refreshAll();
      push('ok', okMsg);
      return true;
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存失败');
      return false;
    } finally {
      setSaving(false);
    }
  };

  const handleSaveRuleSets = (ruleSets: RuleSetBinding[]) =>
    persistOverrides({ ...savedOverrides, ruleSets }, '开源规则集已更新并热重载生效', 'ruleSets');

  const handleScopeChange = async (nextScope: 'global' | 'profile') => {
    if (nextScope === scope) return;
    if (isCustomDirty || isYamlDirty || isScriptDirty) {
      const ok = await confirm({
        title: '切换覆写作用域？',
        description: '当前作用域存在未保存的草稿改动，切换作用域将丢弃未保存修改。',
        confirmText: '丢弃并切换',
        cancelText: '继续编辑',
        tone: 'warn',
      });
      if (!ok) return;
    }
    setScope(nextScope);
  };

  return {
    readOnly,
    diagnostics: overview?.diagnostics,
    activeProfile,
    supportsProfileScope,
    effectiveProfileId,
    scope,
    savedOverrides,
    customDraft,
    setCustomDraft,
    yamlDraft,
    setYamlDraft,
    scriptEnabledDraft,
    setScriptEnabledDraft,
    scriptDraft,
    setScriptDraft,
    targetOptions,
    saving,
    isCustomDirty,
    isYamlDirty,
    isScriptDirty,
    persistOverrides,
    handleSaveRuleSets,
    handleScopeChange,
  };
}
