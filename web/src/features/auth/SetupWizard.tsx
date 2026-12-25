import { useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { BrandLogo } from '@/components/ui/BrandLogo';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Field, Input, Select, Textarea } from '@/components/ui/Field';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Switch } from '@/components/ui/Switch';
import { useAppSession } from '@/context/AppSessionContext';
import type { ProfileType } from '@/types/glash';

const PROFILE_TYPE_OPTIONS: { value: ProfileType; label: string }[] = [
  { value: 'subscription', label: '远程订阅链接' },
  { value: 'local', label: '粘贴本地 YAML' },
];

export function SetupWizard() {
  const { refreshAll } = useAppSession();
  const [profileType, setProfileType] = useState<ProfileType>('subscription');
  const [profileName, setProfileName] = useState('默认订阅');
  const [subUrl, setSubUrl] = useState('');
  const [subCron, setSubCron] = useState('0 */6 * * *');
  const [userAgent, setUserAgent] = useState('clash.meta');
  const [externalProxy, setExternalProxy] = useState('');
  const [rawYaml, setRawYaml] = useState('');
  const [secret, setSecret] = useState('');
  const [allowLan, setAllowLan] = useState(true);
  const [httpPort, setHttpPort] = useState('7890');
  const [socksPort, setSocksPort] = useState('7891');
  const [mixedPort, setMixedPort] = useState('7892');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      await glashApi.completeSetup({
        secret,
        profileName,
        profileType,
        subUrl,
        subCron,
        userAgent,
        externalProxy,
        rawYaml,
        allowLan,
        httpPort: Number(httpPort) || 7890,
        socksPort: Number(socksPort) || 7891,
        mixedPort: Number(mixedPort) || 7892,
      });
      await refreshAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : '初始化失败，请检查配置');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="min-h-dvh bg-shell py-10 px-4 flex items-center justify-center">
      <Card className="w-full max-w-xl p-6 space-y-5">
        <div className="flex items-start gap-3.5">
          <BrandLogo size={44} className="shrink-0 mt-0.5" decorative />
          <div>
            <h1 className="text-lg font-semibold tracking-[-0.02em] text-ink m-0">
              欢迎使用 glash v3
            </h1>
            <p className="text-sm text-ink-2 mt-1 mb-0">
              无需配置复杂环境变量。在这里填写订阅或粘贴配置，系统将自动校验并启动内置 Mihomo。
            </p>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="flex items-center justify-between gap-3">
            <span className="text-xs font-medium text-ink">配置来源</span>
            <SegmentedControl
              options={PROFILE_TYPE_OPTIONS}
              value={profileType}
              onChange={(v) => {
                setProfileType(v);
                setProfileName(v === 'subscription' ? '默认订阅' : '本地配置');
              }}
              soft
            />
          </div>

          <Field label="配置名称">
            <Input value={profileName} onChange={(e) => setProfileName(e.target.value)} required />
          </Field>

          {profileType === 'subscription' ? (
            <>
              <Field label="订阅地址（Mihomo / Clash YAML）">
                <Input
                  type="url"
                  value={subUrl}
                  onChange={(e) => setSubUrl(e.target.value)}
                  placeholder="https://example.com/api/v1/client/subscribe?token=..."
                  required
                />
              </Field>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <Field label="自动更新周期">
                  <Select value={subCron} onChange={(e) => setSubCron(e.target.value)}>
                    <option value="">不自动更新</option>
                    <option value="*/30 * * * *">每 30 分钟</option>
                    <option value="0 */6 * * *">每 6 小时（推荐）</option>
                    <option value="0 */12 * * *">每 12 小时</option>
                    <option value="0 4 * * *">每天 04:00</option>
                  </Select>
                </Field>
                <Field label="User-Agent">
                  <Input value={userAgent} onChange={(e) => setUserAgent(e.target.value)} />
                </Field>
              </div>
              <Field label="首次拉取外部代理（可选）" hint="仅在容器无法直连订阅源时填写">
                <Input
                  value={externalProxy}
                  onChange={(e) => setExternalProxy(e.target.value)}
                  placeholder="http://192.168.1.2:7890"
                />
              </Field>
            </>
          ) : (
            <Field label="Mihomo YAML 配置内容">
              <Textarea
                rows={8}
                className="mono text-xs"
                value={rawYaml}
                onChange={(e) => setRawYaml(e.target.value)}
                placeholder={'mixed-port: 7892\nallow-lan: true\nmode: rule\nproxies: []\nrules:\n  - MATCH,DIRECT'}
                required
              />
            </Field>
          )}

          <div className="pt-2 border-t border-line space-y-3">
            <Field
              label="控制台访问密钥（建议设置）"
              hint="同时用于 Web UI 登录与兼容 Mihomo Bearer API 鉴权；留空则免密访问"
            >
              <Input
                type="password"
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
                placeholder="输入访问密码（可选）"
              />
            </Field>

            <div className="grid grid-cols-3 gap-3">
              <Field label="HTTP 端口">
                <Input type="number" value={httpPort} onChange={(e) => setHttpPort(e.target.value)} />
              </Field>
              <Field label="SOCKS5 端口">
                <Input type="number" value={socksPort} onChange={(e) => setSocksPort(e.target.value)} />
              </Field>
              <Field label="Mixed 端口">
                <Input type="number" value={mixedPort} onChange={(e) => setMixedPort(e.target.value)} />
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
