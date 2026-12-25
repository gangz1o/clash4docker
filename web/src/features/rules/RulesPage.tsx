import { useCallback, useEffect, useMemo, useState } from 'react';
import { glashApi } from '@/api/glash';
import { opsApi } from '@/api/ops';
import { PageHeader } from '@/components/ui/PageHeader';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import { ActiveRulesTable } from '@/features/rules/ActiveRulesTable';
import { CustomRulesEditor } from '@/features/rules/CustomRulesEditor';
import { DiagnosticsLabPanel } from '@/features/rules/DiagnosticsLabPanel';
import { RuleSetLibrary } from '@/features/rules/RuleSetLibrary';
import { YamlOverridesEditor } from '@/features/rules/YamlOverridesEditor';
import type { CustomRule, Overrides } from '@/types/glash';
import type { RuleSetBinding } from '@/types/rulesets';

type RulesTab = 'active' | 'lab' | 'library' | 'custom' | 'yaml';

const TAB_OPTIONS: { value: RulesTab; label: string }[] = [
  { value: 'active', label: '运行规则' },
  { value: 'lab', label: '排障实验室' },
  { value: 'library', label: '开源规则库' },
  { value: 'custom', label: '自定义置顶规则' },
  { value: 'yaml', label: 'YAML 覆写' },
];

const EMPTY_OVERRIDES: Overrides = {
  prependRules: [],
  ruleSets: [],
  yamlOverride: '',
};

export function RulesPage() {
  const { overview, refreshAll } = useAppSession();
  const confirm = useConfirm();
  const { push } = useToast();
  const [tab, setTab] = useState<RulesTab>('active');
  const [scope, setScope] = useState<'global' | 'profile'>('global');
  const [savedOverrides, setSavedOverrides] = useState<Overrides>(EMPTY_OVERRIDES);
  const [customDraft, setCustomDraft] = useState<CustomRule[]>([]);
  const [yamlDraft, setYamlDraft] = useState('');
  const [targetOptions, setTargetOptions] = useState<string[]>(['DIRECT', 'REJECT']);
  const [saving, setSaving] = useState(false);

  const readOnly = Boolean(overview?.readOnly);
  const activeProfile = overview?.activeProfile;
  const supportsProfileScope =
    activeProfile &&
    (activeProfile.overrideMode === 'isolated' || activeProfile.overrideMode === 'merged');
  const effectiveProfileId = scope === 'profile' && supportsProfileScope ? activeProfile.id : '';

  useEffect(() => {
    void glashApi
      .getInventory()
      .then((inv) => {
        const names = inv.groups.map((g) => g.name);
        setTargetOptions([...names, 'DIRECT', 'REJECT']);
      })
      .catch(() => {});
  }, [overview?.activeProfile?.id]);

  const loadOverrides = useCallback(async () => {
    try {
      const res = effectiveProfileId
        ? await opsApi.getScopedOverrides(effectiveProfileId)
        : await glashApi.getOverrides();
      const normalized: Overrides = {
        prependRules: res.prependRules ?? [],
        ruleSets: res.ruleSets ?? [],
        yamlOverride: res.yamlOverride ?? '',
      };
      setSavedOverrides(normalized);
      setCustomDraft(normalized.prependRules);
      setYamlDraft(normalized.yamlOverride);
    } catch {
      // ignore initial load error
    }
  }, [effectiveProfileId]);

  useEffect(() => {
    void loadOverrides();
  }, [loadOverrides]);

  const isCustomDirty = useMemo(
    () => JSON.stringify(customDraft) !== JSON.stringify(savedOverrides.prependRules),
    [customDraft, savedOverrides.prependRules],
  );
  const isYamlDirty = yamlDraft !== savedOverrides.yamlOverride;

  const persistOverrides = async (
    next: Overrides,
    okMsg: string,
    syncTarget: 'ruleSets' | 'custom' | 'yaml',
  ): Promise<boolean> => {
    setSaving(true);
    try {
      const saved = effectiveProfileId
        ? await opsApi.saveScopedOverrides(next, effectiveProfileId)
        : await glashApi.saveOverrides(next);
      const normalized: Overrides = {
        prependRules: saved.prependRules ?? [],
        ruleSets: saved.ruleSets ?? [],
        yamlOverride: saved.yamlOverride ?? '',
      };
      setSavedOverrides(normalized);
      if (syncTarget === 'custom') setCustomDraft(normalized.prependRules);
      if (syncTarget === 'yaml') setYamlDraft(normalized.yamlOverride);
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
    persistOverrides(
      { ...savedOverrides, ruleSets },
      '开源规则集已更新并热重载生效',
      'ruleSets',
    );

  const handleScopeChange = async (nextScope: 'global' | 'profile') => {
    if (nextScope === scope) return;
    if (isCustomDirty || isYamlDirty) {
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

  return (
    <div className="space-y-4">
      <PageHeader
        title="规则与覆写"
        subtitle="查看运行规则、执行 DNS/规则命中排障，并管理全局或单订阅隔离覆写"
        actions={
          <div className="overflow-x-auto">
            <div role="radiogroup" className="seg">
              {TAB_OPTIONS.map((opt) => {
                const dirtyDot =
                  (opt.value === 'custom' && isCustomDirty) ||
                  (opt.value === 'yaml' && isYamlDirty);
                return (
                  <button
                    key={opt.value}
                    type="button"
                    role="radio"
                    aria-checked={tab === opt.value}
                    onClick={() => setTab(opt.value)}
                    className="seg-btn"
                  >
                    <span>{opt.label}</span>
                    {dirtyDot ? (
                      <span
                        className="w-1.5 h-1.5 rounded-full bg-st-warn-dot shrink-0"
                        title="有未保存改动"
                      />
                    ) : null}
                  </button>
                );
              })}
            </div>
          </div>
        }
      />

      {supportsProfileScope && tab !== 'active' && tab !== 'lab' ? (
        <div className="surface-card px-4 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
          <span className="text-ink-2">
            当前激活配置「{activeProfile.name}」已启用
            {activeProfile.overrideMode === 'isolated' ? '独立隔离' : '全局+独立叠加'}覆写，正在编辑：
          </span>
          <SegmentedControl
            soft
            value={scope}
            onChange={(next) => void handleScopeChange(next)}
            options={[
              { value: 'global', label: '全局覆写' },
              { value: 'profile', label: `${activeProfile.name} 专属` },
            ]}
          />
        </div>
      ) : null}

      <div className={tab === 'active' ? '' : 'hidden'}>
        <ActiveRulesTable />
      </div>
      {tab === 'lab' ? <DiagnosticsLabPanel /> : null}
      {tab === 'library' ? (
        <RuleSetLibrary
          installed={savedOverrides.ruleSets}
          targetOptions={targetOptions}
          readOnly={readOnly}
          saving={saving}
          onSaveRuleSets={handleSaveRuleSets}
        />
      ) : null}
      {tab === 'custom' ? (
        <CustomRulesEditor
          rules={customDraft}
          targetOptions={targetOptions}
          isDirty={isCustomDirty}
          readOnly={readOnly}
          saving={saving}
          onChange={setCustomDraft}
          onDiscard={() => setCustomDraft(savedOverrides.prependRules)}
          onSave={() =>
            void persistOverrides(
              { ...savedOverrides, prependRules: customDraft },
              '自定义规则已保存并热重载生效',
              'custom',
            )
          }
        />
      ) : null}
      {tab === 'yaml' ? (
        <YamlOverridesEditor
          savedOverrides={savedOverrides}
          yaml={yamlDraft}
          isDirty={isYamlDirty}
          readOnly={readOnly}
          saving={saving}
          onChangeYaml={setYamlDraft}
          onDiscard={() => setYamlDraft(savedOverrides.yamlOverride)}
          onSave={() =>
            void persistOverrides(
              { ...savedOverrides, yamlOverride: yamlDraft },
              'YAML 覆写已保存并热重载生效',
              'yaml',
            )
          }
        />
      ) : null}
    </div>
  );
}
