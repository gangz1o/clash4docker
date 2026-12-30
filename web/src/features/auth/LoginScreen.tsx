import { Moon, Sun } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { glashApi } from '@/api/glash';
import { CommunityLinks } from '@/components/shell/CommunityLinks';
import { BrandLogo } from '@/components/ui/BrandLogo';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Field, PasswordInput } from '@/components/ui/Field';
import { useAppSession } from '@/context/AppSessionContext';
import { useTheme } from '@/context/ThemeContext';
import { AuthPixelMapBackdrop } from '@/features/auth/AuthPixelMapBackdrop';

export function LoginScreen() {
  const { refreshAll } = useAppSession();
  const { theme, toggleTheme } = useTheme();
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
    <div className="relative min-h-dvh flex items-center justify-center p-4 bg-shell overflow-hidden">
      <AuthPixelMapBackdrop />
      <div className="relative z-10 w-full max-w-sm flex flex-col items-center gap-4">
        <Card className="w-full p-6 space-y-5 bg-card/96 shadow-dialog border-0">
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-center gap-3 min-w-0">
            <BrandLogo size={42} className="shrink-0" decorative />
            <div className="min-w-0">
              <h1 className="text-lg font-semibold tracking-[-0.02em] text-ink m-0">
                登录 glash Console
              </h1>
              <p className="text-sm text-ink-2 m-0">输入访问密钥以继续</p>
            </div>
          </div>
          <Button
            size="icon-xs"
            variant="ghost"
            disabled={busy}
            onClick={toggleTheme}
            aria-label={theme === 'dark' ? '切换浅色模式' : '切换深色模式'}
            tooltip={theme === 'dark' ? '浅色模式' : '深色模式'}
          >
            {theme === 'dark' ? <Sun className="w-3.5 h-3.5" /> : <Moon className="w-3.5 h-3.5" />}
          </Button>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <Field label="访问密钥（Secret）">
            <PasswordInput
              autoFocus
              value={secret}
              onChange={(e) => setSecret(e.target.value)}
              placeholder="输入访问密钥"
            />
          </Field>

          {error ? (
            <div className="text-sm px-3 py-2 rounded-card bg-st-err-bg text-st-err-tx">
              {error}
            </div>
          ) : null}

          <Button type="submit" variant="primary" disabled={busy} className="w-full">
            {busy ? '验证中...' : '进入控制台'}
          </Button>
        </form>
        </Card>
        <CommunityLinks variant="auth" />
      </div>
    </div>
  );
}
