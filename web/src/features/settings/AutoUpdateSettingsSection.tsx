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

interface AutoUpdateSettingsSectionProps {
  settings: Settings;
  readOnly: boolean;
  watchtowerSaved: boolean;
  busy: boolean;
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
  onChange,
  onTriggerWatchtower,
}: AutoUpdateSettingsSectionProps) {
  const au: AutoUpdateSettings = { ...DEFAULT_AUTO_UPDATE, ...settings.autoUpdate };
  const [wtOpen, setWtOpen] = useState(() => Boolean(au.watchtowerUrl));

  const patch = (nextPart: Partial<AutoUpdateSettings>) => {
    onChange({
      ...settings,
      autoUpdate: { ...au, ...nextPart },
    });
  };

  return (
    <div className="mt-4 pt-4 border-t border-line space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div>
          <div className="text-sm font-medium text-ink">定时自动更新策略</div>
          <div className="text-xs text-quiet mt-0.5">
            无需挂载 docker.sock，按计划自动更新控制面与 Mihomo 内核；修改后请点击右上角「保存全部设置」生效
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 rounded-card bg-well p-3">
        <Switch
          disabled={readOnly}
          checked={au.autoUpdateApp}
          onChange={(checked) => patch({ autoUpdateApp: checked })}
          label="自动更新 glash 本体"
          description="含控制面与 Web UI，启动异常自动回滚"
        />
        <Switch
          disabled={readOnly}
          checked={au.autoUpdateCore}
          onChange={(checked) => patch({ autoUpdateCore: checked })}
          label="自动更新 Mihomo 内核"
          description="升级前自动校验 SHA256 与运行配置"
        />
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 items-end">
        <Field
          label="自动更新 Cron（5 段格式，默认 0 4 * * * 每天 04:00）"
          hint="仅在开启上方任一自动更新开关时生效；同时开启时先升级内核再平滑切换控制面"
        >
          <Input
            disabled={readOnly}
            className="mono"
            value={au.cron}
            placeholder="0 4 * * *"
            onChange={(e) => patch({ cron: e.target.value })}
          />
        </Field>
      </div>

      <Collapsible open={wtOpen} onOpenChange={setWtOpen}>
        <CollapsibleTrigger className="flex items-center gap-1.5 text-xs font-medium text-ink-2 hover:text-ink cursor-pointer py-1">
          {wtOpen ? <ChevronDown className="w-3.5 h-3.5" /> : <ChevronRight className="w-3.5 h-3.5" />}
          <Container className="w-3.5 h-3.5 text-quiet" />
          <span>高级：Watchtower 完整 Docker 镜像重建（可选）</span>
        </CollapsibleTrigger>
        <CollapsiblePanel>
          <div className="mt-2 rounded-card bg-well p-3 space-y-3">
            <p className="text-xs text-quiet m-0 leading-relaxed">
              如需在面板内一键或自动拉取完整 Docker 镜像（包含 Alpine 基础层更新），可在宿主机部署开启 HTTP API 的 Watchtower
              并填写以下信息；glash 自身无需挂载 docker.sock。
            </p>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Field label="Watchtower HTTP API 地址">
                <Input
                  disabled={readOnly}
                  className="mono"
                  value={au.watchtowerUrl ?? ''}
                  placeholder="例如 http://watchtower:8080"
                  onChange={(e) => patch({ watchtowerUrl: e.target.value })}
                />
              </Field>
              <Field label="Watchtower API Token（WATCHTOWER_HTTP_API_TOKEN）">
                <PasswordInput
                  disabled={readOnly}
                  className="mono"
                  value={au.watchtowerToken ?? ''}
                  placeholder="留空则无鉴权头"
                  onChange={(e) => patch({ watchtowerToken: e.target.value })}
                />
              </Field>
            </div>
            {watchtowerSaved ? (
              <div className="flex items-center justify-between gap-2 flex-wrap pt-1">
                <span className="text-xs text-quiet">
                  已保存 Watchtower 地址，可随时立即触发宿主机拉取最新镜像并重建容器
                </span>
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={busy}
                  onClick={onTriggerWatchtower}
                >
                  <RefreshCw className={`w-3.5 h-3.5 ${busy ? 'animate-spin' : ''}`} />
                  触发 Watchtower 重建镜像
                </Button>
              </div>
            ) : null}
          </div>
        </CollapsiblePanel>
      </Collapsible>
    </div>
  );
}
