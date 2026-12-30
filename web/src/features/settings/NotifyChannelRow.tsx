import { Send, Trash2 } from 'lucide-react';
import { Button } from '@/components/ui/Button';
import { Field, Input, PasswordInput, Select } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import type { NotifyChannel, NotifyChannelType } from '@/types/ops';

const CHANNEL_TYPES: { value: NotifyChannelType; label: string }[] = [
  { value: 'webhook', label: 'Webhook' },
  { value: 'telegram', label: 'Telegram Bot' },
  { value: 'bark', label: 'Bark (iOS)' },
  { value: 'wecom', label: '企业微信' },
  { value: 'feishu', label: '飞书' },
];

interface NotifyChannelRowProps {
  channel: NotifyChannel;
  readOnly: boolean;
  testing: boolean;
  onUpdate: (patch: Partial<NotifyChannel>) => void;
  onTest: () => void;
  onRemove: () => void;
}

export function NotifyChannelRow({
  channel: ch,
  readOnly,
  testing,
  onUpdate,
  onTest,
  onRemove,
}: NotifyChannelRowProps) {
  return (
    <div className="p-3.5 rounded-card bg-well space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex flex-wrap items-center gap-2 flex-1 min-w-0 w-full sm:w-auto">
          <Input
            disabled={readOnly}
            className="w-full sm:max-w-[180px]"
            value={ch.name}
            onChange={(e) => onUpdate({ name: e.target.value })}
            placeholder="通道名称"
          />
          <Select
            disabled={readOnly}
            className="w-full sm:max-w-[170px]"
            value={ch.type}
            onChange={(e) => onUpdate({ type: e.target.value as NotifyChannelType })}
          >
            {CHANNEL_TYPES.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </Select>
        </div>
        <div className="flex items-center justify-between sm:justify-end gap-2 w-full sm:w-auto flex-nowrap">
          <Switch
            disabled={readOnly}
            checked={ch.enabled}
            onChange={(enabled) => onUpdate({ enabled })}
            label="启用"
          />
          <div className="flex items-center gap-1.5 shrink-0 flex-nowrap">
            <Button size="sm" variant="secondary" disabled={testing} onClick={onTest} className="shrink-0">
              <Send className="w-3.5 h-3.5" />
              {testing ? '发送中...' : '测试'}
            </Button>
            {!readOnly ? (
              <Button
                size="icon-sm"
                variant="ghost"
                aria-label={`删除 ${ch.name || '通知通道'}`}
                onClick={onRemove}
              >
                <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
              </Button>
            ) : null}
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <Field
          label={
            ch.type === 'telegram'
              ? 'Telegram API（可选）'
              : ch.type === 'bark'
                ? 'Bark URL'
                : 'Webhook URL'
          }
        >
          <Input
            disabled={readOnly}
            className="mono text-xs"
            value={ch.url ?? ''}
            onChange={(e) => onUpdate({ url: e.target.value })}
            placeholder={
              ch.type === 'telegram'
                ? '默认 https://api.telegram.org'
                : ch.type === 'bark'
                  ? 'https://api.day.app'
                  : 'https://...'
            }
          />
        </Field>
        {ch.type === 'telegram' || ch.type === 'bark' || ch.type === 'webhook' ? (
          <Field
            label={
              ch.type === 'telegram'
                ? 'Bot Token'
                : ch.type === 'bark'
                  ? 'Device Key'
                  : 'Bearer Token（可选）'
            }
          >
            <PasswordInput
              disabled={readOnly}
              className="mono text-xs"
              value={ch.token ?? ''}
              onChange={(e) => onUpdate({ token: e.target.value })}
            />
          </Field>
        ) : null}
        {ch.type === 'telegram' ? (
          <Field label="Chat ID">
            <Input
              disabled={readOnly}
              className="mono text-xs"
              value={ch.chatId ?? ''}
              onChange={(e) => onUpdate({ chatId: e.target.value })}
            />
          </Field>
        ) : null}
        {ch.type === 'feishu' ? (
          <Field label="签名密钥（可选）">
            <PasswordInput
              disabled={readOnly}
              className="mono text-xs"
              value={ch.secret ?? ''}
              onChange={(e) => onUpdate({ secret: e.target.value })}
            />
          </Field>
        ) : null}
      </div>
    </div>
  );
}
