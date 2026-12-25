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
      push('warn', '请输入完整的用户名与密码');
      return;
    }
    if (u.includes(':')) {
      push('err', '代理认证用户名不能包含冒号（:）');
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
        <CardHeader
          title="基础运行参数"
          description="保存后持久化并自动覆写到每次订阅更新中（替代 MODE / ALLOW_LAN / IPV6_ENABLED）"
        />
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <Field label="固定运行模式">
            <Select
              disabled={readOnly}
              value={settings.general.mode}
              onChange={(e) => updateGeneral({ mode: e.target.value })}
            >
              <option value="">保留原配置</option>
              <option value="rule">rule（规则分流）</option>
              <option value="global">global（全局代理）</option>
              <option value="direct">direct（全局直连）</option>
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

          <Field label="允许局域网连接（allow-lan）">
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

          <Field label="IPv6 开关（联动顶层与 dns.ipv6）">
            <Select
              disabled={readOnly}
              value={triStateValue(settings.general.ipv6)}
              onChange={(e) => updateGeneral({ ipv6: parseTriState(e.target.value) })}
            >
              <option value="inherit">保留原配置</option>
              <option value="true">开启 IPv6</option>
              <option value="false">关闭 IPv6</option>
            </Select>
          </Field>
        </div>

        <div className="mt-4 pt-3 border-t border-line">
          <Switch
            disabled={readOnly}
            checked={settings.forceUnifiedDelayAndTcpConcurrent}
            onChange={(v) => onChange({ ...settings, forceUnifiedDelayAndTcpConcurrent: v })}
            label="强制开启 unified-delay 与 tcp-concurrent"
            description="未开启时仅在订阅缺少字段时自动补齐；开启后强制覆写为 true"
          />
        </div>
      </Card>

      <Card>
        <CardHeader
          title="代理监听端口"
          description="留空或 0 表示保留原配置端口。若容器运行在 Docker bridge 模式，修改端口后请同步更新 compose ports 映射。"
        />
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <Field label="HTTP 端口 (port)">
            <Input
              type="number"
              disabled={readOnly}
              value={settings.ports.httpPort || ''}
              placeholder="例如 7890"
              onChange={(e) => updatePorts({ httpPort: Number(e.target.value) || 0 })}
            />
          </Field>
          <Field label="SOCKS5 端口 (socks-port)">
            <Input
              type="number"
              disabled={readOnly}
              value={settings.ports.socksPort || ''}
              placeholder="例如 7891"
              onChange={(e) => updatePorts({ socksPort: Number(e.target.value) || 0 })}
            />
          </Field>
          <Field label="混合端口 (mixed-port)">
            <Input
              type="number"
              disabled={readOnly}
              value={settings.ports.mixedPort || ''}
              placeholder="例如 7892"
              onChange={(e) => updatePorts({ mixedPort: Number(e.target.value) || 0 })}
            />
          </Field>
          <Field label="Redir 透明代理端口（可选）">
            <Input
              type="number"
              disabled={readOnly}
              value={settings.ports.redirPort || ''}
              placeholder="例如 7893"
              onChange={(e) => updatePorts({ redirPort: Number(e.target.value) || 0 })}
            />
          </Field>
          <Field label="TProxy 透明代理端口（可选）">
            <Input
              type="number"
              disabled={readOnly}
              value={settings.ports.tproxyPort || ''}
              placeholder="例如 7894"
              onChange={(e) => updatePorts({ tproxyPort: Number(e.target.value) || 0 })}
            />
          </Field>
        </div>
      </Card>

      <Card>
        <CardHeader
          title="代理端口认证（authentication）"
          description="为 HTTP / SOCKS5 / Mixed 端口设置账号密码（替代 AUTHENTICATION 环境变量）"
        />
        {!readOnly ? (
          <div className="flex flex-wrap gap-2 mb-3">
            <Input
              className="flex-1 min-w-[140px]"
              placeholder="用户名（不含冒号）"
              value={newUser}
              onChange={(e) => setNewUser(e.target.value)}
            />
            <div className="flex-1 min-w-[140px]">
              <PasswordInput
                placeholder="密码"
                value={newPass}
                onChange={(e) => setNewPass(e.target.value)}
              />
            </div>
            <Button variant="secondary" onClick={addAuth}>
              <Plus className="w-3.5 h-3.5" />
              添加账号
            </Button>
          </div>
        ) : null}

        {settings.authentication.length === 0 ? (
          <div className="text-sm text-quiet">未设置代理端口认证</div>
        ) : (
          <div className="space-y-1.5">
            {settings.authentication.map((entry, idx) => {
              const [user] = entry.split(':');
              return (
                <div
                  key={`${entry}-${idx}`}
                  className="flex items-center justify-between px-3 py-2 rounded-sm bg-well text-sm"
                >
                  <span className="mono text-ink">{user}:••••••••</span>
                  {!readOnly ? (
                    <Button size="sm" variant="ghost" onClick={() => removeAuth(idx)}>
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
