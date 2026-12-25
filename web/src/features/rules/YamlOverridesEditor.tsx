import { CheckCircle2, Eye, Save } from 'lucide-react';
import { useState } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Textarea } from '@/components/ui/Field';
import { useToast } from '@/context/ToastContext';
import type { Overrides } from '@/types/glash';

interface YamlOverridesEditorProps {
  overrides: Overrides;
  readOnly: boolean;
  saving: boolean;
  onChangeYaml: (yaml: string) => void;
  onSave: () => void;
}

export function YamlOverridesEditor({
  overrides,
  readOnly,
  saving,
  onChangeYaml,
  onSave,
}: YamlOverridesEditorProps) {
  const { push } = useToast();
  const [previewYaml, setPreviewYaml] = useState('');
  const [checking, setChecking] = useState(false);

  const handlePreview = async (validate: boolean) => {
    setChecking(true);
    try {
      const res = await glashApi.previewOverrides(overrides, validate);
      setPreviewYaml(res.yaml);
      push('ok', validate ? 'Mihomo -t 预校验通过' : '已生成编译预览');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '预览或校验失败');
    } finally {
      setChecking(false);
    }
  };

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="高级 YAML Merge 覆写"
          description="深度合并到编译后的 Mihomo 配置中（例如自定义 sniffer、geox-url、hosts、extra proxy-groups）"
          actions={
            !readOnly ? (
              <>
                <Button size="sm" disabled={checking} onClick={() => void handlePreview(false)}>
                  <Eye className="w-3.5 h-3.5" />
                  编译预览
                </Button>
                <Button size="sm" disabled={checking} onClick={() => void handlePreview(true)}>
                  <CheckCircle2 className="w-3.5 h-3.5" />
                  预校验 (mihomo -t)
                </Button>
                <Button size="sm" variant="primary" disabled={saving} onClick={onSave}>
                  <Save className="w-3.5 h-3.5" />
                  {saving ? '保存中...' : '保存并热重载'}
                </Button>
              </>
            ) : null
          }
        />

        <Textarea
          rows={12}
          disabled={readOnly}
          className="mono text-xs"
          value={overrides.yamlOverride}
          onChange={(e) => onChangeYaml(e.target.value)}
          placeholder={'# 可选：深度合并进最终配置\nsniffer:\n  enable: true\n  sniff:\n    TLS:\n      ports: [443, 8443]'}
        />
      </Card>

      {previewYaml ? (
        <Card>
          <CardHeader title="编译后的最终 config.yaml 预览" />
          <pre className="m-0 p-3 rounded-md bg-well text-xs mono overflow-x-auto max-h-96 text-ink">
            {previewYaml}
          </pre>
        </Card>
      ) : null}
    </div>
  );
}
