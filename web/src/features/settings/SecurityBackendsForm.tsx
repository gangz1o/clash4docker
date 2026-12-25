import { Plus, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Field, Input } from '@/components/ui/Field';
import type { Settings } from '@/types/glash';

interface SecurityBackendsFormProps {
  settings: Settings;
  readOnly: boolean;
  onChange: (next: Settings) => void;
}

export function SecurityBackendsForm({
  settings,
  readOnly,
  onChange,
}: SecurityBackendsFormProps) {
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [secret, setSecret] = useState('');

  const addRemote = () => {
    if (!name.trim() || !url.trim()) return;
    onChange({
      ...settings,
      remoteBackends: [
        ...settings.remoteBackends,
        {
          id: `node-${Date.now().toString(36)}`,
          name: name.trim(),
          url: url.trim(),
          secret: secret.trim(),
        },
      ],
    });
    setName('');
    setUrl('');
    setSecret('');
  };

  const removeRemote = (id: string) => {
    onChange({
      ...settings,
      remoteBackends: settings.remoteBackends.filter((b) => b.id !== id),
    });
  };

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="控制台与 API 访问密钥"
          description="用于登录 glash Web 控制台，同时兼容旧版 Bearer SECRET 访问 /version、/configs 等接口；留空则免密访问"
        />
        <Field label="访问密钥（Secret）">
          <Input
            type="password"
            disabled={readOnly}
            value={settings.secret}
            onChange={(e) => onChange({ ...settings, secret: e.target.value })}
            placeholder="留空则不要求登录密码"
          />
        </Field>
      </Card>

      <Card>
        <CardHeader
          title="远端 Mihomo 实例（可选）"
          description="可在顶栏一键切换管理同局域网其他软路由或 VPS 的 Mihomo，由 glashd 统一反代，无 Mixed Content 限制"
        />

        {!readOnly ? (
          <div className="grid grid-cols-1 sm:grid-cols-12 gap-2 mb-3 p-3 rounded-card bg-well">
            <div className="sm:col-span-3">
              <Input
                placeholder="实例名称（如 客厅软路由）"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
            <div className="sm:col-span-5">
              <Input
                placeholder="http://192.168.1.1:9090"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
              />
            </div>
            <div className="sm:col-span-3">
              <Input
                type="password"
                placeholder="远端 Secret（可选）"
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
              />
            </div>
            <div className="sm:col-span-1">
              <Button variant="secondary" className="w-full" onClick={addRemote}>
                <Plus className="w-4 h-4" />
              </Button>
            </div>
          </div>
        ) : null}

        {settings.remoteBackends.length === 0 ? (
          <div className="text-sm text-quiet">
            当前仅管理本容器内置的 Mihomo 实例
          </div>
        ) : (
          <div className="space-y-2">
            {settings.remoteBackends.map((b) => (
              <div
                key={b.id}
                className="flex items-center justify-between gap-3 px-3 py-2.5 rounded-md bg-well"
              >
                <div className="min-w-0">
                  <div className="text-sm font-medium text-ink">{b.name}</div>
                  <div className="text-xs mono text-quiet truncate">{b.url}</div>
                </div>
                {!readOnly ? (
                  <Button size="sm" variant="ghost" onClick={() => removeRemote(b.id)}>
                    <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
                  </Button>
                ) : null}
              </div>
            ))}
          </div>
        )}
      </Card>
    </div>
  );
}
