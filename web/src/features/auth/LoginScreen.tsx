import { useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { BrandLogo } from '@/components/ui/BrandLogo';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Field, Input } from '@/components/ui/Field';
import { useAppSession } from '@/context/AppSessionContext';

export function LoginScreen() {
  const { refreshAll } = useAppSession();
  const [secret, setSecret] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      await glashApi.login(secret);
      await refreshAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : '登录失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="min-h-dvh flex items-center justify-center p-4 bg-shell">
      <Card className="w-full max-w-sm p-6 space-y-5">
        <div className="flex items-center gap-3">
          <BrandLogo size={42} className="shrink-0" decorative />
          <div>
            <h1 className="text-lg font-semibold tracking-[-0.02em] text-ink m-0">
              登录 glash Console
            </h1>
            <p className="text-sm text-ink-2 m-0">输入容器或设置中配置的访问密钥</p>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <Field label="访问密钥（Secret）">
            <Input
              type="password"
              autoFocus
              value={secret}
              onChange={(e) => setSecret(e.target.value)}
              placeholder="输入访问密钥"
            />
          </Field>

          {error ? (
            <div className="text-sm px-3 py-2 rounded-sm bg-st-err-bg text-st-err-tx border border-st-err-bd">
              {error}
            </div>
          ) : null}

          <Button type="submit" variant="primary" disabled={busy} className="w-full">
            {busy ? '验证中...' : '进入控制台'}
          </Button>
        </form>
      </Card>
    </div>
  );
}
