import {
  Field,
  Input,
  LinesTextarea,
  PasswordInput,
  Select,
  Textarea,
} from '@/components/ui/Field';
import { PillChip } from '@/components/ui/PillChip';
import { Switch } from '@/components/ui/Switch';
import type { DynamicFormSources } from '@/features/plugins/usePluginsData';
import type { ConfigField } from '@/types/plugins';

interface PluginSchemaFieldProps {
  field: ConfigField;
  value: unknown;
  disabled?: boolean;
  sources: DynamicFormSources;
  onChange: (next: unknown) => void;
}

const CRON_PRESETS = [
  { label: '每小时', value: '0 * * * *' },
  { label: '每 6 小时', value: '0 */6 * * *' },
  { label: '每天 08:00', value: '0 8 * * *' },
  { label: '每天 04:00', value: '0 4 * * *' },
];

export function PluginSchemaField({
  field,
  value,
  disabled,
  sources,
  onChange,
}: PluginSchemaFieldProps) {
  const label = field.required ? `${field.label} *` : field.label;

  if (field.type === 'boolean') {
    return (
      <Switch
        checked={Boolean(value)}
        disabled={disabled}
        label={label}
        description={field.description}
        onChange={(checked) => onChange(checked)}
      />
    );
  }

  if (field.type === 'password' || field.secret) {
    return (
      <Field label={label} hint={field.description}>
        <PasswordInput
          value={String(value ?? '')}
          placeholder={field.placeholder}
          disabled={disabled}
          onChange={(e) => onChange(e.target.value)}
        />
      </Field>
    );
  }

  if (field.type === 'number') {
    return (
      <Field label={label} hint={field.description}>
        <Input
          type="number"
          value={value === undefined || value === null ? '' : String(value)}
          min={field.min}
          max={field.max}
          placeholder={field.placeholder}
          disabled={disabled}
          onChange={(e) => {
            const raw = e.target.value;
            onChange(raw === '' ? undefined : Number(raw));
          }}
        />
      </Field>
    );
  }

  if (field.type === 'textarea') {
    return (
      <Field label={label} hint={field.description}>
        <Textarea
          rows={4}
          value={String(value ?? '')}
          placeholder={field.placeholder}
          disabled={disabled}
          onChange={(e) => onChange(e.target.value)}
          className="mono text-xs"
        />
      </Field>
    );
  }

  if (field.type === 'tags') {
    const arr = Array.isArray(value) ? value.map(String) : [];
    return (
      <Field label={label} hint={field.description || '每行输入一项'}>
        <LinesTextarea
          rows={3}
          values={arr}
          placeholder={field.placeholder || '每行一项'}
          disabled={disabled}
          onChangeValues={(next) => onChange(next)}
          className="mono text-xs"
        />
      </Field>
    );
  }

  if (field.type === 'multiselect') {
    const selected = Array.isArray(value) ? value.map(String) : [];
    const toggle = (val: string) => {
      if (selected.includes(val)) {
        onChange(selected.filter((x) => x !== val));
      } else {
        onChange([...selected, val]);
      }
    };
    return (
      <Field label={label} hint={field.description}>
        <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar pt-0.5">
          {(field.options ?? []).map((opt) => (
            <PillChip
              key={opt.value}
              active={selected.includes(opt.value)}
              disabled={disabled}
              tone="brand"
              className="shrink-0"
              onClick={() => toggle(opt.value)}
            >
              {opt.label}
            </PillChip>
          ))}
        </div>
      </Field>
    );
  }

  if (field.type === 'select') {
    return (
      <Field label={label} hint={field.description}>
        <Select
          value={String(value ?? '')}
          disabled={disabled}
          placeholder={field.placeholder || '请选择'}
          options={(field.options ?? []).map((o) => ({ value: o.value, label: o.label }))}
          onChange={(e) => onChange(e.target.value)}
        />
      </Field>
    );
  }

  if (
    field.type === 'proxy_group_select' ||
    field.type === 'proxy_select' ||
    field.type === 'profile_select'
  ) {
    const rawOpts =
      field.type === 'proxy_group_select'
        ? sources.proxyGroups.map((g) => ({ value: g, label: g }))
        : field.type === 'proxy_select'
          ? sources.proxies.map((p) => ({ value: p, label: p }))
          : sources.profiles.map((p) => ({ value: p.id, label: p.name }));
    const emptyLabel = field.type === 'profile_select' ? '（全部订阅）' : '（不指定）';
    const placeholder =
      field.type === 'proxy_group_select'
        ? '选择策略组'
        : field.type === 'proxy_select'
          ? '选择代理节点'
          : '选择配置源';
    const opts = [...(field.required ? [] : [{ value: '', label: emptyLabel }]), ...rawOpts];

    return (
      <Field label={label} hint={field.description}>
        {rawOpts.length > 0 || field.type === 'profile_select' ? (
          <Select
            searchable={field.type !== 'profile_select'}
            value={String(value ?? '')}
            disabled={disabled}
            placeholder={placeholder}
            options={opts}
            onChange={(e) => onChange(e.target.value)}
          />
        ) : (
          <Input
            value={String(value ?? '')}
            placeholder={field.placeholder || placeholder}
            disabled={disabled}
            onChange={(e) => onChange(e.target.value)}
          />
        )}
      </Field>
    );
  }

  if (field.type === 'cron') {
    return (
      <Field label={label} hint={field.description || '5 段 Cron（分 时 日 月 周）'}>
        <div className="space-y-1.5">
          <Input
            value={String(value ?? '')}
            placeholder={field.placeholder || '0 */6 * * *'}
            disabled={disabled}
            onChange={(e) => onChange(e.target.value)}
            className="mono"
          />
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
            {CRON_PRESETS.map((p) => (
              <PillChip
                key={p.value}
                active={String(value ?? '').trim() === p.value}
                disabled={disabled}
                className="shrink-0"
                onClick={() => onChange(p.value)}
              >
                {p.label}
              </PillChip>
            ))}
          </div>
        </div>
      </Field>
    );
  }

  return (
    <Field label={label} hint={field.description}>
      <Input
        value={String(value ?? '')}
        placeholder={field.placeholder}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
      />
    </Field>
  );
}
