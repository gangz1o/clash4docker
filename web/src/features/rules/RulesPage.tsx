import { useRef, useState } from 'react';
import { PageHeader } from '@/components/ui/PageHeader';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Tooltip } from '@/components/ui/Tooltip';
import { ActiveRulesTable, type ActiveRulesCache } from '@/features/rules/ActiveRulesTable';
import { CustomRulesEditor } from '@/features/rules/CustomRulesEditor';
import { DiagnosticsLabPanel } from '@/features/rules/DiagnosticsLabPanel';
import { RuleSetLibrary } from '@/features/rules/RuleSetLibrary';
import { ScriptOverridesEditor } from '@/features/rules/ScriptOverridesEditor';
import { YamlOverridesEditor } from '@/features/rules/YamlOverridesEditor';
import { useOverridesState } from '@/features/rules/useOverridesState';

type RulesTab = 'active' | 'lab' | 'library' | 'custom' | 'yaml' | 'script';

const TAB_OPTIONS: { value: RulesTab; label: string }[] = [
  { value: 'active', label: '运行规则' },
  { value: 'lab', label: '排障' },
  { value: 'library', label: '规则库' },
  { value: 'custom', label: '自定义规则' },
  { value: 'yaml', label: 'YAML 覆写' },
  { value: 'script', label: '扩展脚本' },
];

export function RulesPage() {
  const [tab, setTab] = useState<RulesTab>('active');
  const activeRulesCacheRef = useRef<ActiveRulesCache | null>(null);
  const st = useOverridesState();

  const scopeLabel =
    st.scope === 'profile' && st.activeProfile ? `${st.activeProfile.name} 专属` : '全局覆写';

  return (
    <div className="space-y-4">
      <PageHeader
        title="规则与覆写"
        actions={
          <SegmentedControl
            value={tab}
            onChange={setTab}
            aria-label="规则模块切换"
            className="max-w-full"
            options={TAB_OPTIONS.map((opt) => {
              const dirtyDot =
                (opt.value === 'custom' && st.isCustomDirty) ||
                (opt.value === 'yaml' && st.isYamlDirty) ||
                (opt.value === 'script' && st.isScriptDirty);
              const activeScriptDot =
                opt.value === 'script' && !dirtyDot && Boolean(st.savedOverrides.scriptEnabled);
              return {
                value: opt.value,
                label: (
                  <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
                    <span>{opt.label}</span>
                    {dirtyDot ? (
                      <Tooltip content="有未保存改动">
                        <span className="w-1.5 h-1.5 rounded-full bg-st-warn-dot shrink-0" />
                      </Tooltip>
                    ) : activeScriptDot ? (
                      <Tooltip content="扩展脚本已启用">
                        <span className="w-1.5 h-1.5 rounded-full bg-st-ok-dot shrink-0" />
                      </Tooltip>
                    ) : null}
                  </span>
                ),
              };
            })}
          />
        }
      />

      {st.supportsProfileScope && st.activeProfile && tab !== 'active' && tab !== 'lab' ? (
        <div className="surface-card px-4 py-2.5 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2 text-xs">
          <span className="text-ink-2 truncate min-w-0">
            配置「{st.activeProfile.name}」（{st.activeProfile.overrideMode === 'isolated' ? '独立隔离' : '全局叠加'}）
          </span>
          <SegmentedControl
            soft
            value={st.scope}
            onChange={(next) => void st.handleScopeChange(next)}
            className="max-w-full shrink-0"
            options={[
              { value: 'global', label: '全局覆写' },
              { value: 'profile', label: `${st.activeProfile.name} 专属` },
            ]}
          />
        </div>
      ) : null}

      {tab === 'active' ? <ActiveRulesTable cacheRef={activeRulesCacheRef} /> : null}
      {tab === 'lab' ? <DiagnosticsLabPanel /> : null}
      {tab === 'library' ? (
        <RuleSetLibrary
          installed={st.savedOverrides.ruleSets}
          targetOptions={st.targetOptions}
          readOnly={st.readOnly}
          saving={st.saving}
          onSaveRuleSets={st.handleSaveRuleSets}
        />
      ) : null}
      {tab === 'custom' ? (
        <CustomRulesEditor
          rules={st.customDraft}
          targetOptions={st.targetOptions}
          diagnostics={st.diagnostics}
          isDirty={st.isCustomDirty}
          readOnly={st.readOnly}
          saving={st.saving}
          onChange={st.setCustomDraft}
          onDiscard={() => st.setCustomDraft(st.savedOverrides.prependRules)}
          onSave={() =>
            void st.persistOverrides(
              { ...st.savedOverrides, prependRules: st.customDraft },
              '自定义规则已保存并热重载生效',
              'custom',
            )
          }
        />
      ) : null}
      {tab === 'yaml' ? (
        <YamlOverridesEditor
          savedOverrides={st.savedOverrides}
          profileId={st.effectiveProfileId}
          yaml={st.yamlDraft}
          isDirty={st.isYamlDirty}
          readOnly={st.readOnly}
          saving={st.saving}
          onChangeYaml={st.setYamlDraft}
          onDiscard={() => st.setYamlDraft(st.savedOverrides.yamlOverride)}
          onSave={() =>
            void st.persistOverrides(
              { ...st.savedOverrides, yamlOverride: st.yamlDraft },
              'YAML 覆写已保存并热重载生效',
              'yaml',
            )
          }
        />
      ) : null}
      {tab === 'script' ? (
        <ScriptOverridesEditor
          savedOverrides={st.savedOverrides}
          profileId={st.effectiveProfileId}
          scopeLabel={scopeLabel}
          enabled={st.scriptEnabledDraft}
          script={st.scriptDraft}
          isDirty={st.isScriptDirty}
          readOnly={st.readOnly}
          saving={st.saving}
          onChangeEnabled={st.setScriptEnabledDraft}
          onChangeScript={st.setScriptDraft}
          onDiscard={() => {
            st.setScriptEnabledDraft(Boolean(st.savedOverrides.scriptEnabled));
            st.setScriptDraft(st.savedOverrides.script ?? '');
          }}
          onSave={() =>
            void st.persistOverrides(
              {
                ...st.savedOverrides,
                scriptEnabled: st.scriptEnabledDraft,
                script: st.scriptDraft,
              },
              'JS 扩展脚本已保存并热重载生效',
              'script',
            )
          }
        />
      ) : null}
    </div>
  );
}
