import { Bell, Plus } from 'lucide-react';
import { useState } from 'react';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Field, Input } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { NotifyChannelRow } from '@/features/settings/NotifyChannelRow';
import type { Settings } from '@/types/glash';
import type { NotifyChannel, NotifySettings } from '@/types/ops';

const DEFAULT_NOTIFY: NotifySettings = {
  enabled: false,
  channels: [],
  events: {
    coreCrash: true,
    subFail: true,
    autoSwitch: false,
    webdavFail: true,
    subExpireDays: 3,
    trafficPercent: 85,
  },
};

interface NotifySettingsFormProps {
  settings: Settings;
  readOnly: boolean;
  onChange: (next: Settings) => void;
}

export function NotifySettingsForm({ settings, readOnly, onChange }: NotifySettingsFormProps) {
  const { push } = useToast();
  const [testingId, setTestingId] = useState('');
  const notify = settings.notify ?? DEFAULT_NOTIFY;

  const patchNotify = (patch: Partial<NotifySettings>) =>
    onChange({ ...settings, notify: { ...notify, ...patch } });

  const patchEvents = (patch: Partial<NotifySettings['events']>) =>
    patchNotify({ events: { ...notify.events, ...patch } });

  const addChannel = () => {
    const ch: NotifyChannel = {
      id: `ntf-${Date.now().toString(36)}`,
      name: '新通知通道',
      type: 'webhook',
      enabled: true,
      url: '',
      token: '',
      chatId: '',
      secret: '',
    };
    patchNotify({ channels: [...notify.channels, ch] });
  };

  const updateChannel = (id: string, patch: Partial<NotifyChannel>) =>
    patchNotify({
      channels: notify.channels.map((c) => (c.id === id ? { ...c, ...patch } : c)),
    });

  const removeChannel = (id: string) =>
    patchNotify({ channels: notify.channels.filter((c) => c.id !== id) });

  const handleTest = async (ch: NotifyChannel) => {
    setTestingId(ch.id);
    try {
      await opsApi.testNotifyChannel(ch);
      push('ok', `通道「${ch.name}」测试发送成功`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '测试发送失败');
    } finally {
      setTestingId('');
    }
  };

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="告警策略"
          actions={
            <Badge tone={notify.enabled ? 'ok' : 'mute'}>
              <Bell className="w-3 h-3" />
              {notify.enabled
                ? `${notify.channels.filter((c) => c.enabled).length} 通道已启用`
                : '未开启'}
            </Badge>
          }
        />
        <div className="space-y-4">
          <Switch
            disabled={readOnly}
            checked={notify.enabled}
            onChange={(enabled) => patchNotify({ enabled })}
            label="启用事件通知"
            className="rounded-card bg-well px-3.5 py-2.5"
          />

          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2">
            <Switch
              disabled={readOnly}
              checked={notify.events.coreCrash}
              onChange={(coreCrash) => patchEvents({ coreCrash })}
              label="内核崩溃 / 熔断"
              className="rounded-card bg-well px-3.5 py-2.5"
            />
            <Switch
              disabled={readOnly}
              checked={notify.events.subFail}
              onChange={(subFail) => patchEvents({ subFail })}
              label="订阅更新失败"
              className="rounded-card bg-well px-3.5 py-2.5"
            />
            <Switch
              disabled={readOnly}
              checked={notify.events.autoSwitch}
              onChange={(autoSwitch) => patchEvents({ autoSwitch })}
              label="智能选路切换"
              className="rounded-card bg-well px-3.5 py-2.5"
            />
            <Switch
              disabled={readOnly}
              checked={notify.events.webdavFail ?? true}
              onChange={(webdavFail) => patchEvents({ webdavFail })}
              label="WebDAV 同步失败"
              className="rounded-card bg-well px-3.5 py-2.5"
            />
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Field label="到期提前预警（天）">
              <Input
                type="number"
                min={0}
                disabled={readOnly}
                placeholder="0 关闭"
                value={notify.events.subExpireDays}
                onChange={(e) => patchEvents({ subExpireDays: Number(e.target.value) || 0 })}
              />
            </Field>
            <Field label="流量阈值预警（%）">
              <Input
                type="number"
                min={0}
                max={100}
                disabled={readOnly}
                placeholder="0 关闭"
                value={notify.events.trafficPercent}
                onChange={(e) => patchEvents({ trafficPercent: Number(e.target.value) || 0 })}
              />
            </Field>
          </div>
        </div>
      </Card>

      <Card>
        <CardHeader
          title="通知通道"
          actions={
            !readOnly ? (
              <Button size="sm" variant="secondary" onClick={addChannel}>
                <Plus className="w-3.5 h-3.5" />
                新增通道
              </Button>
            ) : null
          }
        />

        {notify.channels.length === 0 ? (
          <div className="rounded-card bg-well px-3.5 py-3 text-xs text-quiet">暂无通知通道</div>
        ) : (
          <div className="space-y-3">
            {notify.channels.map((ch) => (
              <NotifyChannelRow
                key={ch.id}
                channel={ch}
                readOnly={readOnly}
                testing={testingId === ch.id}
                onUpdate={(patch) => updateChannel(ch.id, patch)}
                onTest={() => void handleTest(ch)}
                onRemove={() => removeChannel(ch.id)}
              />
            ))}
          </div>
        )}
      </Card>
    </div>
  );
}
