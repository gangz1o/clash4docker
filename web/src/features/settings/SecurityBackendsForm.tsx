import { LogOut, Plus } from 'lucide-react';
import { useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Field, Input, PasswordInput } from '@/components/ui/Field';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { RemoteBackendRow } from '@/features/settings/RemoteBackendRow';
import { isValidHttpUrl } from '@/features/settings/settingsValidation';
import type { RemoteBackend, Settings } from '@/types/glash';

interface SecurityBackendsFormProps {
  settings: Settings;
  savedBackendIds?: Set<string>;
  readOnly: boolean;
  onChange: (next: Settings) => void;
}

export function SecurityBackendsForm({
  settings,
  savedBackendIds,
  readOnly,
  onChange,
}: SecurityBackendsFormProps) {
  const { auth, logout } = useAppSession();
  const { push } = useToast();
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [secret, setSecret] = useState('');

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editDraft, setEditDraft] = useState<RemoteBackend | null>(null);
  const [testingId, setTestingId] = useState<string | null>(null);

  const addRemote = () => {
    const cleanName = name.trim();
    const cleanUrl = url.trim();
    if (!cleanName || !cleanUrl) {
      push('warn', '请填写实例名称与访问地址');
      return;
    }
    if (!isValidHttpUrl(cleanUrl)) {
      push('err', '远端地址必须以 http:// 或 https:// 开头');
      return;
    }
    onChange({
      ...settings,
      remoteBackends: [
        ...settings.remoteBackends,
        {
          id: `node-${Date.now().toString(36)}`,
          name: cleanName,
          url: cleanUrl,
          secret: secret.trim(),
        },
      ],
    });
    setName('');
    setUrl('');
    setSecret('');
  };

  const commitEdit = () => {
    if (!editDraft) return;
    if (!editDraft.name.trim()) {
      push('warn', '实例名称不能为空');
      return;
    }
    if (!isValidHttpUrl(editDraft.url)) {
      push('err', '远端地址必须以 http:// 或 https:// 开头');
      return;
    }
    onChange({
      ...settings,
      remoteBackends: settings.remoteBackends.map((b) =>
        b.id === editDraft.id
          ? {
              ...editDraft,
              name: editDraft.name.trim(),
              url: editDraft.url.trim(),
              secret: (editDraft.secret ?? '').trim(),
            }
          : b,
      ),
    });
    setEditingId(null);
    setEditDraft(null);
  };

  const removeRemote = (id: string) => {
    if (editingId === id) {
      setEditingId(null);
      setEditDraft(null);
    }
    onChange({
      ...settings,
      remoteBackends: settings.remoteBackends.filter((b) => b.id !== id),
    });
  };

  const testRemote = async (b: RemoteBackend) => {
    if (savedBackendIds && !savedBackendIds.has(b.id)) {
      push('info', '请先点击右上角「保存全部设置」，再测试该新增远端实例连接');
      return;
    }
    setTestingId(b.id);
    const t0 = performance.now();
    try {
      const cfg = await mihomoApi.getConfigs(b.id);
      const ms = Math.max(1, Math.round(performance.now() - t0));
      push('ok', `「${b.name}」连通成功（${ms}ms · ${cfg.mode || 'rule'} 模式）`);
    } catch (err) {
      push('err', `「${b.name}」连通失败：${err instanceof Error ? err.message : '未知错误'}`);
    } finally {
      setTestingId(null);
    }
  };

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="控制台与 API 访问密钥"
          description="用于登录 glash Web 控制台，同时兼容旧版 Bearer SECRET 访问 /version、/configs 等接口；留空则免密访问"
          actions={
            auth?.authEnabled ? (
              <Button size="sm" variant="secondary" onClick={() => void logout()}>
                <LogOut className="w-3.5 h-3.5" />
                退出登录
              </Button>
            ) : null
          }
        />
        <Field label="访问密钥（Secret）">
          <PasswordInput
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
              <PasswordInput
                placeholder="远端 Secret（可选）"
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
              />
            </div>
            <div className="sm:col-span-1">
              <Button variant="secondary" className="w-full" onClick={addRemote} aria-label="添加远端实例">
                <Plus className="w-4 h-4" />
              </Button>
            </div>
          </div>
        ) : null}

        {settings.remoteBackends.length === 0 ? (
          <div className="text-sm text-quiet">当前仅管理本容器内置的 Mihomo 实例</div>
        ) : (
          <div className="space-y-2">
            {settings.remoteBackends.map((b) => (
              <RemoteBackendRow
                key={b.id}
                backend={b}
                readOnly={readOnly}
                editing={editingId === b.id}
                editDraft={editDraft}
                testing={testingId === b.id}
                onEditDraftChange={setEditDraft}
                onStartEdit={() => {
                  setEditingId(b.id);
                  setEditDraft({ ...b });
                }}
                onCommitEdit={commitEdit}
                onCancelEdit={() => {
                  setEditingId(null);
                  setEditDraft(null);
                }}
                onTest={() => void testRemote(b)}
                onRemove={() => removeRemote(b.id)}
              />
            ))}
          </div>
        )}
      </Card>
    </div>
  );
}
