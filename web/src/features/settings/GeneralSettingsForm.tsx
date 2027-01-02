import { Plus, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Field, Input, PasswordInput, Select } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import type { Settings } from '@/types/glash';

interface GeneralSettingsFormProps {
  settings: Settings;
  readOnly: boolean;
  onChange: (next: Settings) => void;
}

export function GeneralSettingsForm({
  settings,
  readOnly,
  onChange,
}: GeneralSettingsFormProps) {
  const { push } = useToast();
  const [newUser, setNewUser] = useState('');
  const [newPass, setNewPass] = useState('');

  const updateGeneral = (patch: Partial<Settings['general']>) =>
    onChange({ ...settings, general: { ...settings.general, ...patch } });

  const updatePorts = (patch: Partial<Settings['ports']>) =>
    onChange({ ...settings, ports: { ...settings.ports, ...patch } });

  const addAuth = () => {
    const u = newUser.trim();
    const p = newPass.trim();
    if (!u || !p) {
      push('warn', '请输入用户名与密码');
      return;
    }
    if (u.includes(':')) {
      push('err', '用户名不能包含冒号（:）');
      return;
    }
    onChange({ ...settings, authentication: [...settings.authentication, `${u}:${p}`] });
    setNewUser('');
    setNewPass('');
  };

  const removeAuth = (idx: number) => {
    onChange({
      ...settings,
      authentication: settings.authentication.filter((_, i) => i !== idx),
    });
  };

  const triStateValue = (v: boolean | null) => (v === null ? 'inherit' : v ? 'true' : 'false');
  const parseTriState = (v: string): boolean | null =>
    v === 'inherit' ? null : v === 'true';

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader title="基础运行参数" />
        <div className="grid grid-cols-1 sm:grid-cols-2 2xl:grid-cols-4 gap-4">
          <Field label="运行模式">
            <Select
              disabled={readOnly}
              value={settings.general.mode}
              onChange={(e) => updateGeneral({ mode: e.target.value })}
            >
              <option value="">保留原配置</option>
              <option value="rule">rule（规则）</option>
              <option value="global">global（全局）</option>
              <option value="direct">direct（直连）</option>
            </Select>
          </Field>

          <Field label="日志级别">
            <Select
              disabled={readOnly}
              value={settings.general.logLevel}
              onChange={(e) => updateGeneral({ logLevel: e.target.value })}
            >
              <option value="">保留原配置</option>
              <option value="silent">silent</option>
              <option value="error">error</option>
              <option value="warning">warning</option>
              <option value="info">info</option>
              <option value="debug">debug</option>
            </Select>
          </Field>

          <Field label="局域网访问">
            <Select
              disabled={readOnly}
              value={triStateValue(settings.general.allowLan)}
              onChange={(e) => updateGeneral({ allowLan: parseTriState(e.target.value) })}
            >
              <option value="inherit">保留原配置</option>
              <option value="true">开启</option>
              <option value="false">关闭</option>
            </Select>
          </Field>

          <Field label="IPv6">
            <Select
              disabled={readOnly}
              value={triStateValue(settings.general.ipv6)}
              onChange={(e) => updateGeneral({ ipv6: parseTriState(e.target.value) })}
            >
              <option value="inherit">保留原配置</option>
              <option value="true">开启</option>
              <option value="false">关闭</option>
            </Select>
          </Field>
        </div>

        <div className="mt-4 space-y-2">
          <Switch
            disabled={readOnly}
            checked={settings.general.closeConnectionsOnModeSwitch ?? true}
            onChange={(v) => updateGeneral({ closeConnectionsOnModeSwitch: v })}
            label="切换运行模式时自动断开现有连接"
            description="切换规则 / 全局 / 直连模式时主动关闭已有长连接，使新分流立即生效"
            className="rounded-card bg-well px-3.5 py-2.5"
          />
          <Switch
            disabled={readOnly}
            checked={settings.forceUnifiedDelayAndTcpConcurrent}
            onChange={(v) => onChange({ ...settings, forceUnifiedDelayAndTcpConcurrent: v })}
            label="强制开启统一延迟与 TCP 并发"
            className="rounded-card bg-well px-3.5 py-2.5"
          />
        </div>
      </Card>

      <Card>
        <CardHeader
          title="代理端口"
          description="留空或 0 保留原配置；bridge 模式需同步宿主机端口映射"
        />
        <div className="grid grid-cols-2 sm:grid-cols-3 2xl:grid-cols-5 gap-3 sm:gap-4">
          <Field label="HTTP">
            <Input
              type="number"
              disabled={readOnly}
              value={settings.ports.httpPort || ''}
              placeholder="7890"
              onChange={(e) => updatePorts({ httpPort: Number(e.target.value) || 0 })}
            />
          </Field>
          <Field label="SOCKS5">
            <Input
              type="number"
              disabled={readOnly}
              value={settings.ports.socksPort || ''}
              placeholder="7891"
              onChange={(e) => updatePorts({ socksPort: Number(e.target.value) || 0 })}
            />
          </Field>
          <Field label="混合端口">
            <Input
              type="number"
              disabled={readOnly}
              value={settings.ports.mixedPort || ''}
              placeholder="7892"
              onChange={(e) => updatePorts({ mixedPort: Number(e.target.value) || 0 })}
            />
          </Field>
          <Field label="Redir（可选）">
            <Input
              type="number"
              disabled={readOnly}
              value={settings.ports.redirPort || ''}
              placeholder="7893"
              onChange={(e) => updatePorts({ redirPort: Number(e.target.value) || 0 })}
            />
          </Field>
          <Field label="TProxy（可选）">
            <Input
              type="number"
              disabled={readOnly}
              value={settings.ports.tproxyPort || ''}
              placeholder="7894"
              onChange={(e) => updatePorts({ tproxyPort: Number(e.target.value) || 0 })}
            />
          </Field>
        </div>
      </Card>

      <Card>
        <CardHeader title="端口认证" />
        {!readOnly ? (
          <div className="grid grid-cols-1 sm:grid-cols-[1fr_1fr_auto] gap-2 mb-3">
            <Input
              placeholder="用户名"
              value={newUser}
              onChange={(e) => setNewUser(e.target.value)}
            />
            <PasswordInput
              placeholder="密码"
              value={newPass}
              onChange={(e) => setNewPass(e.target.value)}
            />
            <Button variant="secondary" className="w-full sm:w-auto" onClick={addAuth}>
              <Plus className="w-3.5 h-3.5" />
              添加
            </Button>
          </div>
        ) : null}

        {settings.authentication.length === 0 ? (
          <div className="rounded-card bg-well px-3.5 py-3 text-xs text-quiet">未设置端口认证</div>
        ) : (
          <div className="space-y-2">
            {settings.authentication.map((entry, idx) => {
              const [user] = entry.split(':');
              return (
                <div
                  key={`${entry}-${idx}`}
                  className="flex items-center justify-between gap-2 px-3.5 py-2.5 rounded-card bg-well text-sm"
                >
                  <span className="mono text-ink min-w-0 truncate">{user}:••••••••</span>
                  {!readOnly ? (
                    <Button
                      size="icon-sm"
                      variant="ghost"
                      className="shrink-0"
                      aria-label={`删除 ${user}`}
                      onClick={() => removeAuth(idx)}
                    >
                      <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
                    </Button>
                  ) : null}
                </div>
              );
            })}
          </div>
        )}
      </Card>
    </div>
  );
}
