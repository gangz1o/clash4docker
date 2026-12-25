import { useEffect, useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select, Textarea } from '@/components/ui/Field';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import type { Profile, ProfileType, ProxyStrategy } from '@/types/glash';

const TYPE_OPTIONS: { value: ProfileType; label: string }[] = [
  { value: 'subscription', label: '远程订阅' },
  { value: 'local', label: '本地 YAML' },
];

interface ProfileEditorDrawerProps {
  open: boolean;
  editing: Profile | null;
  onClose: () => void;
  onSaved: () => Promise<void>;
}

export function ProfileEditorDrawer({
  open,
  editing,
  onClose,
  onSaved,
}: ProfileEditorDrawerProps) {
  const { push } = useToast();
  const [type, setType] = useState<ProfileType>('subscription');
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [cron, setCron] = useState('0 */6 * * *');
  const [userAgent, setUserAgent] = useState('clash.meta');
  const [proxyStrategy, setProxyStrategy] = useState<ProxyStrategy>('auto');
  const [externalProxy, setExternalProxy] = useState('');
  const [rawYaml, setRawYaml] = useState('');
  const [activate, setActivate] = useState(true);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    if (editing) {
      setType(editing.type);
      setName(editing.name);
      setUrl(editing.url ?? '');
      setCron(editing.cron ?? '');
      setUserAgent(editing.userAgent ?? 'clash.meta');
      setProxyStrategy(editing.proxyStrategy ?? 'auto');
      setExternalProxy(editing.externalProxy ?? '');
      setActivate(false);
      setRawYaml('');
      if (editing.type === 'local') {
        void glashApi
          .getProfileContent(editing.id)
          .then((res) => setRawYaml(res.content))
          .catch(() => {});
      }
    } else {
      setType('subscription');
      setName('');
      setUrl('');
      setCron('0 */6 * * *');
      setUserAgent('clash.meta');
      setProxyStrategy('auto');
      setExternalProxy('');
      setRawYaml('');
      setActivate(true);
    }
  }, [open, editing]);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const payload: Partial<Profile> = {
        name: name.trim() || (type === 'subscription' ? '新订阅' : '本地配置'),
        type,
        url: type === 'subscription' ? url.trim() : '',
        cron: type === 'subscription' ? cron.trim() : '',
        userAgent: type === 'subscription' ? userAgent.trim() : '',
        proxyStrategy: type === 'subscription' ? proxyStrategy : undefined,
        externalProxy: type === 'subscription' ? externalProxy.trim() : '',
      };
      if (editing) {
        await glashApi.updateProfile(editing.id, payload, rawYaml, activate);
      } else {
        await glashApi.createProfile(payload, rawYaml, activate);
      }
      push('ok', editing ? '配置源已更新' : '配置源已创建');
      await onSaved();
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <InspectorDrawer
      open={open}
      title={editing ? `编辑「${editing.name}」` : '新增配置源'}
      subtitle="保存前自动执行 YAML 与 Mihomo 校验，不影响现有可用配置"
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button
            type="submit"
            form="profile-editor-form"
            variant="primary"
            disabled={busy}
          >
            {busy ? '保存并校验中...' : '保存'}
          </Button>
        </>
      }
    >
      <form id="profile-editor-form" onSubmit={handleSubmit} className="space-y-4">
        {!editing ? (
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-ink">类型</span>
            <SegmentedControl options={TYPE_OPTIONS} value={type} onChange={setType} soft />
          </div>
        ) : null}

        <Field label="名称">
          <Input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="例如：主力机场 / 自建节点"
            required
          />
        </Field>

        {type === 'subscription' ? (
          <>
            <Field label="订阅地址">
              <Input
                type="url"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="https://..."
                required
              />
            </Field>
            <Field label="自动更新 Cron（5 段格式，留空关闭）" hint="例如：0 */6 * * * 表示每 6 小时">
              <Input
                className="mono"
                value={cron}
                onChange={(e) => setCron(e.target.value)}
                placeholder="0 */6 * * *"
              />
            </Field>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field label="下载通道">
                <Select
                  value={proxyStrategy}
                  onChange={(e) => setProxyStrategy(e.target.value as ProxyStrategy)}
                >
                  <option value="auto">自动（优先本地代理 → 直连）</option>
                  <option value="local">仅本地 Mihomo 代理</option>
                  <option value="direct">仅直连</option>
                  <option value="external">外部代理</option>
                </Select>
              </Field>
              <Field label="User-Agent">
                <Input value={userAgent} onChange={(e) => setUserAgent(e.target.value)} />
              </Field>
            </div>
            <Field label="外部下载代理（可选）">
              <Input
                value={externalProxy}
                onChange={(e) => setExternalProxy(e.target.value)}
                placeholder="http://192.168.1.2:7890"
              />
            </Field>
          </>
        ) : (
          <Field label="YAML 配置内容">
            <Textarea
              rows={12}
              className="mono text-xs"
              value={rawYaml}
              onChange={(e) => setRawYaml(e.target.value)}
              placeholder="粘贴完整 Mihomo YAML 配置..."
              required
            />
          </Field>
        )}

        <Switch
          checked={activate}
          onChange={setActivate}
          label="保存后立即切换激活"
          description="启用后将编译并热重载 Mihomo"
        />
      </form>
    </InspectorDrawer>
  );
}
