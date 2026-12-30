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
      push('warn', '请填写实例名称与地址');
      return;
    }
    if (!isValidHttpUrl(cleanUrl)) {
      push('err', '地址需以 http:// 或 https:// 开头');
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
      push('err', '地址需以 http:// 或 https:// 开头');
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
      push('info', '请先保存设置后再测试连接');
      return;
    }
    setTestingId(b.id);
    const t0 = performance.now();
    try {
      const cfg = await mihomoApi.getConfigs(b.id);
      const ms = Math.max(1, Math.round(performance.now() - t0));
      push('ok', `「${b.name}」连通成功（${ms}ms · ${cfg.mode || 'rule'}）`);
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
          title="访问密钥"
          actions={
            auth?.authEnabled ? (
              <Button size="sm" variant="secondary" onClick={() => void logout()}>
                <LogOut className="w-3.5 h-3.5" />
                退出登录
              </Button>
            ) : null
          }
        />
        <Field label="控制台密钥 (Secret)">
          <PasswordInput
            disabled={readOnly}
            value={settings.secret}
            onChange={(e) => onChange({ ...settings, secret: e.target.value })}
            placeholder="留空则免密访问"
          />
        </Field>
      </Card>

      <Card>
        <CardHeader title="远端实例" />

        {!readOnly ? (
          <div className="grid grid-cols-1 sm:grid-cols-12 gap-2 mb-3 p-3 rounded-card bg-well">
            <div className="sm:col-span-3">
              <Input
                placeholder="实例名称"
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
                placeholder="Secret（可选）"
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
              />
            </div>
            <div className="sm:col-span-1">
              <Button variant="secondary" className="w-full" onClick={addRemote} aria-label="添加远端实例">
                <Plus className="w-4 h-4" />
                <span className="sm:hidden">添加远端实例</span>
              </Button>
            </div>
          </div>
        ) : null}

        {settings.remoteBackends.length === 0 ? (
          <div className="rounded-card bg-well px-3.5 py-3 text-xs text-quiet">仅管理本机 Mihomo 实例</div>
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
