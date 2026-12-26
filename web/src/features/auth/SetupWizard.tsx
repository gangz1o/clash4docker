import { useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { BrandLogo } from '@/components/ui/BrandLogo';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Field, Input, PasswordInput } from '@/components/ui/Field';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Switch } from '@/components/ui/Switch';
import { useAppSession } from '@/context/AppSessionContext';
import { SetupSourceFields } from '@/features/auth/SetupSourceFields';
import type { ProfileType } from '@/types/glash';

const PROFILE_TYPE_OPTIONS: { value: ProfileType; label: string }[] = [
  { value: 'subscription', label: '远程订阅链接' },
  { value: 'local', label: '粘贴本地 YAML' },
];

function validateSetupPorts(http: number, socks: number, mixed: number): string | null {
  const entries = [
    { name: 'HTTP', port: http },
    { name: 'SOCKS5', port: socks },
    { name: 'Mixed', port: mixed },
  ];
  const seen = new Map<number, string>();
  for (const item of entries) {
    if (!Number.isInteger(item.port) || item.port < 1 || item.port > 65535) {
      return `${item.name} 端口必须在 1 ~ 65535 之间`;
    }
    const prev = seen.get(item.port);
    if (prev) return `${item.name} 端口与 ${prev} 端口冲突（${item.port}）`;
    seen.set(item.port, item.name);
  }
  return null;
}

export function SetupWizard() {
  const { auth, refreshAll } = useAppSession();
  const [profileType, setProfileType] = useState<ProfileType>('subscription');
  const [profileName, setProfileName] = useState('默认订阅');
  const [nameTouched, setNameTouched] = useState(false);
  const [subUrl, setSubUrl] = useState('');
  const [subCron, setSubCron] = useState('0 */6 * * *');
  const [userAgent, setUserAgent] = useState('clash.meta');
  const [externalProxy, setExternalProxy] = useState('');
  const [rawYaml, setRawYaml] = useState('');
  const [secret, setSecret] = useState('');
  const [setupToken, setSetupToken] = useState('');
  const [allowLan, setAllowLan] = useState(true);
  const [httpPort, setHttpPort] = useState('7890');
  const [socksPort, setSocksPort] = useState('7891');
  const [mixedPort, setMixedPort] = useState('7892');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const loadYamlFile = async (file: File) => {
    try {
      const content = await file.text();
      setRawYaml(content);
      if (!nameTouched) {
        const base = file.name.replace(/\.(ya?ml|txt)$/i, '').trim();
        if (base) setProfileName(base);
      }
      setError('');
    } catch {
      setError('读取 YAML 文件失败');
    }
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    const hPort = Number(httpPort);
    const sPort = Number(socksPort);
    const mPort = Number(mixedPort);
    const portErr = validateSetupPorts(hPort, sPort, mPort);
    if (portErr) {
      setError(portErr);
      return;
    }

    setBusy(true);
    try {
      await glashApi.completeSetup({
        secret,
        setupToken: setupToken.trim() || undefined,
        profileName: profileName.trim() || (profileType === 'subscription' ? '默认订阅' : '本地配置'),
        profileType,
        subUrl,
        subCron,
        userAgent,
        externalProxy,
        rawYaml,
        allowLan,
        httpPort: hPort,
        socksPort: sPort,
        mixedPort: mPort,
      });
      await refreshAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : '初始化失败，请检查配置');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="min-h-dvh bg-shell py-5 sm:py-10 px-3 sm:px-4 flex items-center justify-center">
      <Card className="w-full max-w-xl p-4 sm:p-6 space-y-5">
        <div className="flex items-start gap-3.5">
          <BrandLogo size={44} className="shrink-0 mt-0.5" decorative />
          <div>
            <h1 className="text-lg font-semibold tracking-[-0.02em] text-ink m-0">
              欢迎使用 glash v3
            </h1>
            <p className="text-sm text-ink-2 mt-1 mb-0">
              无需配置复杂环境变量。在这里填写订阅或上传配置，系统将自动校验并启动内置 Mihomo。
            </p>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2 sm:gap-3">
            <span className="text-xs font-medium text-ink">配置来源</span>
            <SegmentedControl
              options={PROFILE_TYPE_OPTIONS}
              value={profileType}
              onChange={(v) => {
                setProfileType(v);
                if (!nameTouched) setProfileName(v === 'subscription' ? '默认订阅' : '本地配置');
              }}
              soft
            />
          </div>

          <Field label="配置名称">
            <Input
              value={profileName}
              onChange={(e) => {
                setNameTouched(true);
                setProfileName(e.target.value);
              }}
              required
            />
          </Field>

          <SetupSourceFields
            profileType={profileType}
            subUrl={subUrl}
            subCron={subCron}
            userAgent={userAgent}
            externalProxy={externalProxy}
            rawYaml={rawYaml}
            onSubUrlChange={setSubUrl}
            onSubCronChange={setSubCron}
            onUserAgentChange={setUserAgent}
            onExternalProxyChange={setExternalProxy}
            onRawYamlChange={setRawYaml}
            onLoadFile={(file) => void loadYamlFile(file)}
          />

          <div className="pt-2 border-t border-line space-y-3">
            {auth?.setupTokenRequired ? (
              <Field label="初始化口令（GLASH_SETUP_TOKEN）" hint="当前实例已启用首次初始化保护">
                <PasswordInput
                  value={setupToken}
                  onChange={(e) => setSetupToken(e.target.value)}
                  placeholder="输入环境变量 GLASH_SETUP_TOKEN"
                  required
                />
              </Field>
            ) : null}

            <Field
              label="控制台访问密钥（建议设置）"
              hint="同时用于 Web UI 登录与兼容 Mihomo Bearer API 鉴权；留空则免密访问"
            >
              <PasswordInput
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
                placeholder="输入访问密码（可选）"
              />
            </Field>

            <div className="grid grid-cols-3 gap-2 sm:gap-3">
              <Field label="HTTP 端口">
                <Input type="number" min={1} max={65535} value={httpPort} onChange={(e) => setHttpPort(e.target.value)} />
              </Field>
              <Field label="SOCKS5 端口">
                <Input type="number" min={1} max={65535} value={socksPort} onChange={(e) => setSocksPort(e.target.value)} />
              </Field>
              <Field label="Mixed 端口">
                <Input type="number" min={1} max={65535} value={mixedPort} onChange={(e) => setMixedPort(e.target.value)} />
              </Field>
            </div>

            <Switch
              checked={allowLan}
              onChange={setAllowLan}
              label="允许局域网设备连接代理端口"
              description="NAS / 软路由或跨设备使用时建议保持开启"
            />
          </div>

          {error ? (
            <div className="text-sm px-3 py-2 rounded-sm bg-st-err-bg text-st-err-tx border border-st-err-bd break-words">
              {error}
            </div>
          ) : null}

          <Button type="submit" variant="primary" disabled={busy} className="w-full h-10">
            {busy ? '正在校验并启动 Mihomo...' : '校验配置并启动服务'}
          </Button>
        </form>
      </Card>
    </div>
  );
}
