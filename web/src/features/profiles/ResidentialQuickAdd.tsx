import { Plus, X } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Field, Input, PasswordInput, Select } from '@/components/ui/Field';
import { buildResidentialShareLine } from '@/features/profiles/nodeProfileYaml';

interface ResidentialQuickAddProps {
  onAddLine: (line: string) => void;
  onClose: () => void;
}

export function ResidentialQuickAdd({ onAddLine, onClose }: ResidentialQuickAddProps) {
  const [protocol, setProtocol] = useState<'socks5' | 'http'>('socks5');
  const [server, setServer] = useState('');
  const [port, setPort] = useState('1080');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [name, setName] = useState('');

  const handleAppend = () => {
    const line = buildResidentialShareLine({ protocol, server, port, username, password, name });
    if (!line) return;
    onAddLine(line);
    setServer('');
    setUsername('');
    setPassword('');
    setName('');
  };

  return (
    <div className="p-3.5 rounded-card bg-well space-y-2.5">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-ink">快捷录入住宅代理</span>
        <Button size="icon-xs" variant="ghost" aria-label="收起表单" onClick={onClose}>
          <X className="w-3.5 h-3.5" />
        </Button>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
        <Field label="协议">
          <Select value={protocol} onChange={(e) => setProtocol(e.target.value as 'socks5' | 'http')}>
            <option value="socks5">SOCKS5</option>
            <option value="http">HTTP</option>
          </Select>
        </Field>
        <Field label="主机">
          <Input value={server} onChange={(e) => setServer(e.target.value)} placeholder="1.2.3.4" />
        </Field>
        <Field label="端口">
          <Input
            type="number"
            min={1}
            max={65535}
            className="mono"
            value={port}
            onChange={(e) => setPort(e.target.value)}
            placeholder="1080"
          />
        </Field>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
        <Field label="用户名">
          <Input value={username} onChange={(e) => setUsername(e.target.value)} placeholder="可选" />
        </Field>
        <Field label="密码">
          <PasswordInput value={password} onChange={(e) => setPassword(e.target.value)} placeholder="可选" />
        </Field>
        <Field label="备注">
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="美国住宅" />
        </Field>
      </div>
      <div className="flex justify-end">
        <Button size="sm" variant="secondary" disabled={!server.trim() || !port.trim()} onClick={handleAppend}>
          <Plus className="w-3.5 h-3.5" />
          添加到列表
        </Button>
      </div>
    </div>
  );
}
