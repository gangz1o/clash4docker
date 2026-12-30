import { Bot, Copy, RefreshCw, ShieldAlert } from 'lucide-react';
import { useCallback, useState } from 'react';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { Field, PasswordInput } from '@/components/ui/Field';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { McpCapabilitiesCard } from '@/features/settings/McpCapabilitiesCard';
import { McpClientConnectCard } from '@/features/settings/McpClientConnectCard';
import { copyToClipboard } from '@/lib/theme';
import type { Settings } from '@/types/glash';
import type { MCPAccessMode, MCPInfoSummary, MCPSettings } from '@/types/ops';

const DEFAULT_MCP: MCPSettings = {
  enabled: false,
  token: '',
  accessMode: 'standard',
  exposePlugins: true,
};

const ACCESS_MODE_OPTIONS: { value: MCPAccessMode; label: string }[] = [
  { value: 'readonly', label: '只读' },
  { value: 'standard', label: '标准运维' },
  { value: 'full', label: '完全控制' },
];

const ACCESS_MODE_DESC: Record<MCPAccessMode, string> = {
  readonly: '仅查询状态、节点、测速与诊断，禁止写入。',
  standard: '支持规则增删、切换节点、设备分流与订阅刷新（含预检与快照）。',
  full: '额外允许切换全局模式、重启内核与更新 GeoData。',
};

interface McpSettingsFormProps {
  settings: Settings;
  savedMcp?: MCPSettings;
  readOnly: boolean;
  onChange: (next: Settings) => void;
  onTokenRotated: (nextMcp: MCPSettings) => void;
}

export function McpSettingsForm({
  settings,
  savedMcp,
  readOnly,
  onChange,
  onTokenRotated,
}: McpSettingsFormProps) {
  const { push } = useToast();
  const [confirmRotate, setConfirmRotate] = useState(false);
  const [rotating, setRotating] = useState(false);
  const [refreshSignal, setRefreshSignal] = useState(0);
  const [suggestedEndpoints, setSuggestedEndpoints] = useState<string[] | undefined>(undefined);

  const handleInfoLoaded = useCallback((info: MCPInfoSummary) => {
    setSuggestedEndpoints(info.suggestedEndpoints);
  }, []);

  const mcp: MCPSettings = { ...DEFAULT_MCP, ...(settings.mcp ?? {}) };
  const persisted: MCPSettings = { ...DEFAULT_MCP, ...(savedMcp ?? {}) };
  const hasUnsavedMcpDiff =
    mcp.enabled !== persisted.enabled ||
    mcp.accessMode !== persisted.accessMode ||
    mcp.exposePlugins !== persisted.exposePlugins ||
    mcp.token.trim() !== persisted.token.trim();

  const patchMcp = (patch: Partial<MCPSettings>) => {
    onChange({ ...settings, mcp: { ...mcp, ...patch } });
  };

  const handleCopyToken = async () => {
    if (!mcp.token.trim()) {
      push('warn', '尚未生成 Token，请开启并保存设置');
      return;
    }
    const ok = await copyToClipboard(mcp.token.trim());
    push(ok ? 'ok' : 'err', ok ? '已复制 MCP Token' : '复制失败');
  };

  const executeRotateToken = async () => {
    setRotating(true);
    try {
      const res = await opsApi.rotateMcpToken();
      onTokenRotated(res.mcp);
      setRefreshSignal((n) => n + 1);
      push('ok', 'MCP Token 已轮换');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '轮换 Token 失败');
    } finally {
      setRotating(false);
      setConfirmRotate(false);
    }
  };

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="AI / MCP 服务"
          actions={
            <Badge tone={persisted.enabled ? 'ok' : 'mute'} dot>
              <Bot className="w-3 h-3" />
              {persisted.enabled ? '已启用 · /mcp' : '未启用'}
            </Badge>
          }
        />

        <div className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
            <Switch
              disabled={readOnly}
              checked={mcp.enabled}
              onChange={(enabled) => patchMcp({ enabled })}
              label="启用内置 MCP 服务"
              className="rounded-card bg-well px-3.5 py-2.5"
            />
            <Switch
              disabled={readOnly}
              checked={mcp.exposePlugins}
              onChange={(exposePlugins) => patchMcp({ exposePlugins })}
              label="桥接已安装插件"
              className="rounded-card bg-well px-3.5 py-2.5"
            />
          </div>

          <div className="space-y-2.5">
            <Field label="权限档位">
              <SegmentedControl
                options={ACCESS_MODE_OPTIONS}
                value={mcp.accessMode}
                disabled={readOnly}
                onChange={(accessMode) => patchMcp({ accessMode })}
              />
            </Field>
            <div className="text-xs text-quiet rounded-card bg-well px-3.5 py-2.5">
              {ACCESS_MODE_DESC[mcp.accessMode]}
            </div>
          </div>

          <div className="space-y-2">
            <Field label="MCP 访问令牌" hint="与控制台密码隔离，强制 Bearer 鉴权">
              <div className="flex flex-col sm:flex-row gap-2">
                <div className="flex-1">
                  <PasswordInput
                    disabled={readOnly}
                    value={mcp.token}
                    onChange={(e) => patchMcp({ token: e.target.value })}
                    placeholder="留空并在保存时自动生成"
                  />
                </div>
                <div className="flex items-center gap-2 shrink-0">
                  <Button size="sm" variant="secondary" onClick={() => void handleCopyToken()}>
                    <Copy className="w-3.5 h-3.5" />
                    复制
                  </Button>
                  {!readOnly ? (
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={rotating}
                      onClick={() => setConfirmRotate(true)}
                    >
                      <RefreshCw className={`w-3.5 h-3.5 ${rotating ? 'animate-spin' : ''}`} />
                      轮换令牌
                    </Button>
                  ) : null}
                </div>
              </div>
            </Field>

            {hasUnsavedMcpDiff && !readOnly ? (
              <div className="flex items-center gap-2 text-xs text-st-warn-tx bg-st-warn-bg rounded-card px-3.5 py-2.5">
                <ShieldAlert className="w-4 h-4 shrink-0" />
                MCP 配置已变更，保存后即时生效（不重载内核）。
              </div>
            ) : null}
          </div>
        </div>
      </Card>

      <McpClientConnectCard
        mcp={mcp}
        savedMcp={persisted}
        suggestedEndpoints={suggestedEndpoints}
      />

      <McpCapabilitiesCard
        savedMcp={persisted}
        refreshSignal={refreshSignal}
        onInfoLoaded={handleInfoLoaded}
      />

      <ConfirmDialog
        open={confirmRotate}
        title="轮换 MCP 访问令牌？"
        description="将立即生成新令牌，已连接的 AI 客户端需同步更新。"
        confirmText="立即轮换"
        tone="danger"
        busy={rotating}
        onCancel={() => setConfirmRotate(false)}
        onConfirm={() => void executeRotateToken()}
      />
    </div>
  );
}
