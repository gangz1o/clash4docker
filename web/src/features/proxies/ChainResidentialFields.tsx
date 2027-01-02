import { Sparkles } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Field, Input, PasswordInput, Select } from '@/components/ui/Field';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { defaultResidentialSpec, parseResidentialPaste } from '@/features/proxies/chainHelpers';
import type { ResidentialProxySpec } from '@/types/chains';

interface ChainResidentialFieldsProps {
  spec?: ResidentialProxySpec;
  onChange: (next: ResidentialProxySpec) => void;
}

export function ChainResidentialFields({ spec, onChange }: ChainResidentialFieldsProps) {
  const { push } = useToast();
  const [quickPaste, setQuickPaste] = useState('');
  const cur = spec ?? defaultResidentialSpec();

  const patch = (next: Partial<ResidentialProxySpec>) => onChange({ ...cur, ...next });

  const handleApplyPaste = () => {
    const parsed = parseResidentialPaste(quickPaste);
    if (!parsed) {
      push('err', '未识别到有效住宅代理（支持 socks5://、http:// 或 ip:port:user:pass）');
      return;
    }
    onChange(parsed);
    setQuickPaste('');
    push('ok', `已自动填入 ${parsed.protocol.toUpperCase()} ${parsed.server}:${parsed.port}`);
  };

  return (
    <div className="space-y-2.5 pt-0.5">
      <div className="flex gap-1.5">
        <Input
          className="mono text-xs h-8 min-w-0 flex-1"
          value={quickPaste}
          onChange={(e) => setQuickPaste(e.target.value)}
          placeholder="粘贴 socks5://user:pass@ip:port 或 ip:port:user:pass..."
        />
        <Button size="sm" variant="secondary" className="shrink-0" disabled={!quickPaste.trim()} onClick={handleApplyPaste}>
          <Sparkles className="w-3.5 h-3.5" />
          识别
        </Button>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
        <Field label="协议">
          <Select
            value={cur.protocol || 'socks5'}
            onChange={(e) => {
              const proto = e.target.value as 'socks5' | 'http';
              patch({ protocol: proto, udp: proto === 'socks5' });
            }}
          >
            <option value="socks5">SOCKS5</option>
            <option value="http">HTTP</option>
          </Select>
        </Field>
        <Field label="主机">
          <Input value={cur.server} onChange={(e) => patch({ server: e.target.value })} placeholder="1.2.3.4" />
        </Field>
        <Field label="端口">
          <Input
            type="number"
            min={1}
            max={65535}
            className="mono"
            value={cur.port ? String(cur.port) : ''}
            onChange={(e) => patch({ port: Number(e.target.value) || 0 })}
            placeholder="1080"
          />
        </Field>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
        <Field label="用户名">
          <Input value={cur.username ?? ''} onChange={(e) => patch({ username: e.target.value })} placeholder="可选" />
        </Field>
        <Field label="密码">
          <PasswordInput value={cur.password ?? ''} onChange={(e) => patch({ password: e.target.value })} placeholder="可选" />
        </Field>
      </div>
      <div className="flex flex-wrap items-center gap-4 pt-0.5">
        {cur.protocol !== 'http' ? (
          <Switch checked={cur.udp !== false} onChange={(v) => patch({ udp: v })} label="UDP" />
        ) : null}
        <Switch checked={Boolean(cur.tls)} onChange={(v) => patch({ tls: v })} label="TLS" />
        {cur.tls ? (
          <Switch
            checked={Boolean(cur.skipCertVerify)}
            onChange={(v) => patch({ skipCertVerify: v })}
            label="跳过证书校验"
          />
        ) : null}
      </div>
    </div>
  );
}
