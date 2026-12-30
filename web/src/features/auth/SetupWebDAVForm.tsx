import { ArrowLeft, CloudDownload, Loader2, RefreshCw } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { webdavApi } from '@/api/webdav';
import { Button } from '@/components/ui/Button';
import { Checkbox, Field, Input, PasswordInput } from '@/components/ui/Field';
import { SetupWebDAVCatalog } from '@/features/auth/SetupWebDAVCatalog';
import { matchWebDAVPreset, WEBDAV_PRESETS } from '@/lib/webdavPresets';
import type { WebDAVProxyMode, WebDAVRemoteCatalog } from '@/types/webdav';

interface SetupWebDAVFormProps {
  setupToken: string;
  busy: boolean;
  onBusyChange: (busy: boolean) => void;
  onError: (err: unknown, fallback: string) => void;
  onClearError: () => void;
  onBack: () => void;
  onRestored: () => Promise<void>;
}

export function SetupWebDAVForm({
  setupToken,
  busy,
  onBusyChange,
  onError,
  onClearError,
  onBack,
  onRestored,
}: SetupWebDAVFormProps) {
  const [url, setUrl] = useState(WEBDAV_PRESETS[0].url);
  const [proxyMode, setProxyMode] = useState<WebDAVProxyMode>(WEBDAV_PRESETS[0].defaultProxyMode);
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [remoteDir, setRemoteDir] = useState('/glash');
  const [encryptionPass, setEncryptionPass] = useState('');
  const [insecureSkipVerify, setInsecureSkipVerify] = useState(false);
  const [catalog, setCatalog] = useState<WebDAVRemoteCatalog | null>(null);
  const [target, setTarget] = useState('sync');
  const [mode, setMode] = useState<'scoped' | 'full'>('scoped');
  const [saveConfig, setSaveConfig] = useState(true);
  const [listing, setListing] = useState(false);

  const activePreset = matchWebDAVPreset(url);

  const resetCatalog = () => {
    if (catalog) {
      setCatalog(null);
      setTarget('sync');
    }
  };

  const handleList = async () => {
    onClearError();
    if (!url.trim()) {
      onError(new Error('请先输入 WebDAV 服务器地址'), '请输入服务器地址');
      return;
    }
    setListing(true);
    try {
      const cat = await webdavApi.setupList({
        url: url.trim(),
        username: username.trim(),
        password,
        remoteDir: remoteDir.trim() || '/glash',
        proxyMode,
        insecureSkipVerify,
        setupToken: setupToken.trim() || undefined,
      });
      const backups = cat.backups ?? [];
      setCatalog({ ...cat, backups });
      if (cat.syncManifest) setTarget('sync');
      else if (backups.length > 0) setTarget(backups[0].path);
      else {
        setTarget('');
        onError(new Error('已连接服务器，但该目录下未找到同步档或备份文件'), '未找到备份');
      }
    } catch (err) {
      setCatalog(null);
      onError(err, '连接 WebDAV 失败');
    } finally {
      setListing(false);
    }
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    onClearError();
    if (!target) {
      onError(new Error('请先连接 WebDAV 并选择要恢复的云端备份'), '请选择备份');
      return;
    }
    onBusyChange(true);
    try {
      await webdavApi.setupRestore({
        url: url.trim(),
        username: username.trim(),
        password,
        remoteDir: remoteDir.trim() || '/glash',
        proxyMode,
        insecureSkipVerify,
        encryptionPass: encryptionPass || undefined,
        target,
        mode,
        saveConfig,
        setupToken: setupToken.trim() || undefined,
      });
      await onRestored();
    } catch (err) {
      onError(err, '从 WebDAV 恢复失败');
    } finally {
      onBusyChange(false);
    }
  };

  return (
    <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
      <div>
        <h1 className="text-xl font-semibold tracking-[-0.025em] text-ink m-0">从 WebDAV 恢复</h1>
        <p className="text-sm text-ink-2 mt-1 mb-0">选择网盘填入账号密码，一键拉取多端共享配置或历史备份</p>
      </div>

      <div className="space-y-2">
        <div className="flex flex-wrap gap-1.5">
          {WEBDAV_PRESETS.map((p) => (
            <Button
              key={p.id}
              size="xs"
              variant={activePreset?.id === p.id ? 'primary' : 'secondary'}
              disabled={busy || listing}
              onClick={() => {
                setUrl(p.url);
                setProxyMode(p.defaultProxyMode);
                resetCatalog();
              }}
            >
              {p.label}
            </Button>
          ))}
          <Button
            size="xs"
            variant={!activePreset && url.trim() ? 'primary' : 'ghost'}
            disabled={busy || listing}
            onClick={() => {
              setUrl('');
              setProxyMode('auto');
              resetCatalog();
            }}
          >
            自定义
          </Button>
        </div>
        {activePreset ? (
          <div className="rounded-card bg-well px-3 py-2 text-xs text-ink-2 leading-relaxed">
            {activePreset.hint}
          </div>
        ) : null}
      </div>

      <div className="space-y-3">
        <Field label="WebDAV 地址 *">
          <Input
            disabled={busy || listing}
            className="mono"
            value={url}
            onChange={(e) => { setUrl(e.target.value); resetCatalog(); }}
            placeholder="https://dav.jianguoyun.com/dav/"
          />
        </Field>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Field label={activePreset?.userLabel ?? '用户名'}>
            <Input
              disabled={busy || listing}
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              placeholder={activePreset?.userPlaceholder ?? 'WebDAV 账号'}
            />
          </Field>
          <Field label={activePreset?.passLabel ?? '密码 / 应用密码'}>
            <PasswordInput
              disabled={busy || listing}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder={activePreset?.passPlaceholder ?? '密码或应用密码'}
            />
          </Field>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 items-end">
          <Field label="远端目录">
            <Input
              disabled={busy || listing}
              className="mono"
              value={remoteDir}
              onChange={(e) => { setRemoteDir(e.target.value); resetCatalog(); }}
              placeholder="/glash"
            />
          </Field>
          <Button
            type="button"
            variant="secondary"
            disabled={busy || listing || !url.trim()}
            onClick={() => void handleList()}
            className="w-full"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${listing ? 'animate-spin' : ''}`} />
            {listing ? '连接中...' : '连接并列出云端备份'}
          </Button>
        </div>
        <Checkbox
          checked={insecureSkipVerify}
          onCheckedChange={setInsecureSkipVerify}
          disabled={busy || listing}
          label="跳过自签名 HTTPS 证书校验"
        />
      </div>

      {catalog ? (
        <SetupWebDAVCatalog
          catalog={catalog}
          target={target}
          mode={mode}
          encryptionPass={encryptionPass}
          saveConfig={saveConfig}
          busy={busy}
          onSelectTarget={setTarget}
          onModeChange={setMode}
          onEncryptionPassChange={setEncryptionPass}
          onSaveConfigChange={setSaveConfig}
        />
      ) : null}

      <div className="flex items-center justify-between gap-3 pt-1">
        <Button type="button" variant="ghost" size="sm" disabled={busy || listing} onClick={onBack}>
          <ArrowLeft className="w-3.5 h-3.5" />
          返回
        </Button>
        <Button type="submit" variant="primary" disabled={busy || listing || !catalog || !target} className="px-5">
          {busy ? (
            <>
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
              正在拉取并恢复...
            </>
          ) : (
            <>
              <CloudDownload className="w-3.5 h-3.5" />
              拉取并启动
            </>
          )}
        </Button>
      </div>
    </form>
  );
}
