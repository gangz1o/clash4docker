import { useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { PageHeader } from '@/components/ui/PageHeader';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { ActiveRulesTable } from '@/features/rules/ActiveRulesTable';
import { CustomRulesEditor } from '@/features/rules/CustomRulesEditor';
import { RuleSetLibrary } from '@/features/rules/RuleSetLibrary';
import { YamlOverridesEditor } from '@/features/rules/YamlOverridesEditor';
import type { Overrides } from '@/types/glash';
import type { RuleSetBinding } from '@/types/rulesets';

type RulesTab = 'active' | 'library' | 'custom' | 'yaml';

const TAB_OPTIONS: { value: RulesTab; label: string }[] = [
  { value: 'active', label: '运行规则' },
  { value: 'library', label: '开源规则库' },
  { value: 'custom', label: '自定义置顶规则' },
  { value: 'yaml', label: 'YAML 覆写' },
];

export function RulesPage() {
  const { overview, refreshAll } = useAppSession();
  const { push } = useToast();
  const [tab, setTab] = useState<RulesTab>('active');
  const [overrides, setOverrides] = useState<Overrides>({
    prependRules: [],
    ruleSets: [],
    yamlOverride: '',
  });
  const [saving, setSaving] = useState(false);

  const readOnly = Boolean(overview?.readOnly);

  useEffect(() => {
    void glashApi
      .getOverrides()
      .then((res) =>
        setOverrides({
          prependRules: res.prependRules ?? [],
          ruleSets: res.ruleSets ?? [],
          yamlOverride: res.yamlOverride ?? '',
        }),
      )
      .catch(() => {});
  }, []);

  const persistOverrides = async (next: Overrides, okMsg: string) => {
    setSaving(true);
    try {
      const saved = await glashApi.saveOverrides(next);
      setOverrides({
        prependRules: saved.prependRules ?? [],
        ruleSets: saved.ruleSets ?? [],
        yamlOverride: saved.yamlOverride ?? '',
      });
      await refreshAll();
      push('ok', okMsg);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存失败');
    } finally {
      setSaving(false);
    }
  };

  const handleSaveRuleSets = async (ruleSets: RuleSetBinding[]) => {
    await persistOverrides({ ...overrides, ruleSets }, '开源规则集已更新并热重载生效');
  };

  return (
    <div className="space-y-4">
      <PageHeader
        title="规则与覆写"
        subtitle="查看运行态分流规则、浏览并引入 MetaCubeX / blackmatrix7 / Loyalsoldier 开源规则集"
        actions={
          <div className="overflow-x-auto">
            <SegmentedControl options={TAB_OPTIONS} value={tab} onChange={setTab} />
          </div>
        }
      />

      {tab === 'active' ? <ActiveRulesTable /> : null}
      {tab === 'library' ? (
        <RuleSetLibrary
          installed={overrides.ruleSets}
          readOnly={readOnly}
          saving={saving}
          onSaveRuleSets={handleSaveRuleSets}
        />
      ) : null}
      {tab === 'custom' ? (
        <CustomRulesEditor
          rules={overrides.prependRules}
          readOnly={readOnly}
          saving={saving}
          onChange={(prependRules) => setOverrides((prev) => ({ ...prev, prependRules }))}
          onSave={() => void persistOverrides(overrides, '自定义规则已保存并热重载生效')}
        />
      ) : null}
      {tab === 'yaml' ? (
        <YamlOverridesEditor
          overrides={overrides}
          readOnly={readOnly}
          saving={saving}
          onChangeYaml={(yamlOverride) => setOverrides((prev) => ({ ...prev, yamlOverride }))}
          onSave={() => void persistOverrides(overrides, 'YAML 覆写已保存并热重载生效')}
        />
      ) : null}
    </div>
  );
}
