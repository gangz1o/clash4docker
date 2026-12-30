import { ChevronDown, ChevronRight, Container, RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/Button';
import {
  Collapsible,
  CollapsiblePanel,
  CollapsibleTrigger,
} from '@/components/ui/Collapsible';
import { Field, Input, PasswordInput } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import type { Settings } from '@/types/glash';
import type { AutoUpdateSettings } from '@/types/ops';
import type { AppUpdateClientMode } from '@/features/settings/appUpdateMeta';

interface AutoUpdateSettingsSectionProps {
  settings: Settings;
  readOnly: boolean;
  watchtowerSaved: boolean;
  busy: boolean;
  clientMode?: AppUpdateClientMode;
  onChange: (next: Settings) => void;
  onTriggerWatchtower: () => void;
}

const DEFAULT_AUTO_UPDATE: AutoUpdateSettings = {
  autoUpdateApp: false,
  autoUpdateCore: false,
  cron: '0 4 * * *',
  watchtowerUrl: '',
  watchtowerToken: '',
};

export function AutoUpdateSettingsSection({
  settings,
  readOnly,
  watchtowerSaved,
  busy,
  clientMode = 'server',
  onChange,
  onTriggerWatchtower,
}: AutoUpdateSettingsSectionProps) {
  const au: AutoUpdateSettings = { ...DEFAULT_AUTO_UPDATE, ...settings.autoUpdate };
  const [wtOpen, setWtOpen] = useState(() => Boolean(au.watchtowerUrl));

  if (clientMode === 'android') {
    return null;
  }

  const isDesktop = clientMode === 'desktop';

  const patch = (nextPart: Partial<AutoUpdateSettings>) => {
    onChange({ ...settings, autoUpdate: { ...au, ...nextPart } });
  };

  return (
    <div className="mt-5 space-y-3">
      <div className="text-sm font-medium text-ink">定时自动更新</div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
        {!isDesktop ? (
          <Switch
            disabled={readOnly}
            checked={au.autoUpdateApp}
            onChange={(checked) => patch({ autoUpdateApp: checked })}
            label="自动更新 glash"
            className="rounded-card bg-well px-3.5 py-2.5"
          />
        ) : null}
        <Switch
          disabled={readOnly}
          checked={au.autoUpdateCore}
          onChange={(checked) => patch({ autoUpdateCore: checked })}
          label="自动更新 Mihomo 内核"
          className="rounded-card bg-well px-3.5 py-2.5"
        />
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <Field label="定时 Cron">
          <Input
            disabled={readOnly}
            className="mono"
            value={au.cron}
            placeholder="0 4 * * *"
            onChange={(e) => patch({ cron: e.target.value })}
          />
        </Field>
      </div>

      {!isDesktop ? (
        <Collapsible open={wtOpen} onOpenChange={setWtOpen}>
        <CollapsibleTrigger className="w-full flex items-center justify-between px-3.5 py-2.5 rounded-card bg-well hover:bg-well-hover text-xs font-medium text-ink cursor-pointer transition-colors">
          <span className="inline-flex items-center gap-1.5">
            <Container className="w-3.5 h-3.5 text-quiet" />
            Watchtower 镜像重建（可选）
          </span>
          {wtOpen ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
        </CollapsibleTrigger>
        <CollapsiblePanel>
          <div className="mt-2 rounded-card bg-well p-3.5 space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field label="Watchtower API 地址">
                <Input
                  disabled={readOnly}
                  className="mono"
                  value={au.watchtowerUrl ?? ''}
                  placeholder="http://watchtower:8080"
                  onChange={(e) => patch({ watchtowerUrl: e.target.value })}
                />
              </Field>
              <Field label="API Token">
                <PasswordInput
                  disabled={readOnly}
                  className="mono"
                  value={au.watchtowerToken ?? ''}
                  placeholder="可选"
                  onChange={(e) => patch({ watchtowerToken: e.target.value })}
                />
              </Field>
            </div>
            {watchtowerSaved ? (
              <div className="flex justify-end">
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={busy}
                  onClick={onTriggerWatchtower}
                >
                  <RefreshCw className={`w-3.5 h-3.5 ${busy ? 'animate-spin' : ''}`} />
                  触发重建镜像
                </Button>
              </div>
            ) : null}
          </div>
        </CollapsiblePanel>
      </Collapsible>
      ) : null}
    </div>
  );
}
