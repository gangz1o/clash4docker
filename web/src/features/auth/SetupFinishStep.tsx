import {
  AlertCircle,
  ArrowLeft,
  Check,
  ChevronDown,
  Copy,
  Loader2,
  Sparkles,
} from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { Button } from '@/components/ui/Button';
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@/components/ui/Collapsible';
import { Field, Input, PasswordInput } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { generateSecret, type SetupSourceMode } from '@/features/auth/setupHelpers';
import { copyToClipboard } from '@/lib/theme';

interface SetupFinishStepProps {
  sourceMode: SetupSourceMode;
  profileName: string;
  secret: string;
  allowLan: boolean;
  httpPort: string;
  socksPort: string;
  mixedPort: string;
  busy: boolean;
  onSecretChange: (v: string) => void;
  onAllowLanChange: (v: boolean) => void;
  onHttpPortChange: (v: string) => void;
  onSocksPortChange: (v: string) => void;
  onMixedPortChange: (v: string) => void;
  onBack: () => void;
  onSubmit: () => void;
}

export function SetupFinishStep({
  sourceMode,
  profileName,
  secret,
  allowLan,
  httpPort,
  socksPort,
  mixedPort,
  busy,
  onSecretChange,
  onAllowLanChange,
  onHttpPortChange,
  onSocksPortChange,
  onMixedPortChange,
  onBack,
  onSubmit,
}: SetupFinishStepProps) {
  const [networkOpen, setNetworkOpen] = useState(false);
  const [copied, setCopied] = useState(false);

  const handleFormSubmit = (e: FormEvent) => {
    e.preventDefault();
    onSubmit();
  };

  const handleGenerate = () => {
    onSecretChange(generateSecret());
    setCopied(false);
  };

  const handleCopy = async () => {
    if (!secret.trim()) return;
    if (await copyToClipboard(secret.trim())) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    }
  };

  const portList = [httpPort.trim(), socksPort.trim(), mixedPort.trim()].filter(Boolean);
  const networkSummary = `${portList.length > 0 ? portList.join(' / ') : '保留原配置端口'} · ${allowLan ? '允许局域网' : '仅本机'}`;
  const displayName = profileName.trim() || (sourceMode === 'subscription' ? '默认订阅' : '本地配置');

  return (
    <form onSubmit={handleFormSubmit} className="space-y-5">
      <div>
        <h1 className="text-xl font-semibold tracking-[-0.025em] text-ink m-0">
          保护控制台并启动
        </h1>
        <p className="text-sm text-ink-2 mt-1 mb-0">
          以下选项均可在进入后于「设置」中随时修改。
        </p>
      </div>

      <div className="space-y-3.5">
        <Field
          label="访问密钥（建议设置）"
          hint="用于 Web UI 登录与 Mihomo Bearer API 鉴权"
          actions={
            <div className="flex items-center gap-1">
              <Button
                type="button"
                size="xs"
                variant="ghost"
                disabled={busy}
                onClick={handleGenerate}
              >
                <Sparkles className="w-3 h-3" />
                随机生成
              </Button>
              {secret.trim() ? (
                <Button
                  type="button"
                  size="xs"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => void handleCopy()}
                >
                  {copied ? <Check className="w-3 h-3 text-st-ok-tx" /> : <Copy className="w-3 h-3" />}
                  {copied ? '已复制' : '复制'}
                </Button>
              ) : null}
            </div>
          }
        >
          <PasswordInput
            autoFocus
            disabled={busy}
            autoComplete="new-password"
            value={secret}
            onChange={(e) => onSecretChange(e.target.value)}
            placeholder="留空则免密访问"
          />
        </Field>

        {!secret.trim() ? (
          <div className="flex items-center gap-2 text-xs text-st-warn-tx bg-st-warn-bg rounded-card px-3.5 py-2.5">
            <AlertCircle className="w-3.5 h-3.5 shrink-0" />
            <span>未设置密钥时，同一网络下的设备均可直接访问控制台</span>
          </div>
        ) : null}

        <Collapsible open={networkOpen} onOpenChange={setNetworkOpen}>
          <CollapsibleTrigger className="w-full flex items-center justify-between gap-2 px-3.5 py-2.5 rounded-card border-0 bg-well hover:bg-well-hover text-left transition-colors cursor-pointer">
            <span className="inline-flex items-center gap-1.5 text-xs font-medium text-ink shrink-0">
              <ChevronDown className={`w-3.5 h-3.5 text-quiet transition-transform ${networkOpen ? 'rotate-180' : ''}`} />
              端口与局域网
            </span>
            <span className="text-xs text-quiet mono tabular truncate">{networkSummary}</span>
          </CollapsibleTrigger>
          <CollapsiblePanel>
            <div className="pt-3 space-y-3">
              <div className="flex items-center justify-between gap-3 rounded-card bg-well px-3.5 py-2.5">
                <div className="min-w-0">
                  <div className="text-xs font-medium text-ink">允许局域网连接</div>
                  <div className="text-xs text-quiet mt-0.5">NAS / 软路由跨设备使用时建议开启</div>
                </div>
                <Switch
                  checked={allowLan}
                  disabled={busy}
                  onChange={onAllowLanChange}
                  aria-label="允许局域网设备连接代理"
                />
              </div>

              <div className="space-y-1.5">
                <div className="grid grid-cols-3 gap-2 sm:gap-2.5">
                  <Field label="HTTP 端口">
                    <Input
                      type="text"
                      inputMode="numeric"
                      disabled={busy}
                      className="mono tabular"
                      value={httpPort}
                      placeholder="沿用"
                      onChange={(e) => onHttpPortChange(e.target.value)}
                    />
                  </Field>
                  <Field label="SOCKS5 端口">
                    <Input
                      type="text"
                      inputMode="numeric"
                      disabled={busy}
                      className="mono tabular"
                      value={socksPort}
                      placeholder="沿用"
                      onChange={(e) => onSocksPortChange(e.target.value)}
                    />
                  </Field>
                  <Field label="Mixed 端口">
                    <Input
                      type="text"
                      inputMode="numeric"
                      disabled={busy}
                      className="mono tabular"
                      value={mixedPort}
                      placeholder="沿用"
                      onChange={(e) => onMixedPortChange(e.target.value)}
                    />
                  </Field>
                </div>
                <p className="text-xs text-quiet m-0">
                  留空则沿用原配置端口；Docker bridge 模式下改端口需同步修改 compose 映射。
                </p>
              </div>
            </div>
          </CollapsiblePanel>
        </Collapsible>

        <div className="rounded-card border-0 bg-well px-3.5 py-2.5 text-xs text-ink-2 flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className="font-medium text-ink">
            {sourceMode === 'subscription' ? '远程订阅' : '本地配置'}
          </span>
          <span className="text-quiet">·</span>
          <span className="truncate">{displayName}</span>
          <span className="text-quiet">·</span>
          <span>{secret.trim() ? '已设访问密钥' : '免密访问'}</span>
        </div>
      </div>

      <div className="flex items-center justify-between gap-3 pt-2">
        <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={onBack}>
          <ArrowLeft className="w-3.5 h-3.5" />
          上一步
        </Button>
        <Button type="submit" variant="primary" disabled={busy} className="px-5">
          {busy ? (
            <>
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
              {sourceMode === 'subscription' ? '正在拉取并启动...' : '正在校验并启动...'}
            </>
          ) : (
            '完成并启动'
          )}
        </Button>
      </div>
    </form>
  );
}
