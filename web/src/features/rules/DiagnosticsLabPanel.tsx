import { Globe, Play, Route } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Field, Input, Select } from '@/components/ui/Field';
import { useToast } from '@/context/ToastContext';
import type { DNSQueryResult, RuleMatchResult } from '@/types/ops';

export function DiagnosticsLabPanel() {
  const { push } = useToast();
  const [dnsDomain, setDnsDomain] = useState('www.google.com');
  const [dnsType, setDnsType] = useState('A');
  const [dnsBusy, setDnsBusy] = useState(false);
  const [dnsRes, setDnsRes] = useState<DNSQueryResult | null>(null);

  const [host, setHost] = useState('api.openai.com');
  const [ip, setIp] = useState('');
  const [port, setPort] = useState('443');
  const [srcIp, setSrcIp] = useState('');
  const [srcPort, setSrcPort] = useState('');
  const [processName, setProcessName] = useState('');
  const [matchBusy, setMatchBusy] = useState(false);
  const [matchRes, setMatchRes] = useState<RuleMatchResult | null>(null);

  const handleQueryDns = async (e: FormEvent) => {
    e.preventDefault();
    if (!dnsDomain.trim()) return;
    setDnsBusy(true);
    try {
      const res = await opsApi.queryDns(dnsDomain.trim(), dnsType);
      setDnsRes(res);
    } catch (err) {
      push('err', err instanceof Error ? err.message : 'DNS 查询失败');
    } finally {
      setDnsBusy(false);
    }
  };

  const handleMatchRule = async (e: FormEvent) => {
    e.preventDefault();
    setMatchBusy(true);
    try {
      const res = await opsApi.matchRule({
        host: host.trim(),
        ip: ip.trim(),
        port: Number(port) || 0,
        srcPort: Number(srcPort) || 0,
        srcIp: srcIp.trim(),
        process: processName.trim(),
      });
      setMatchRes(res);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '规则模拟失败');
    } finally {
      setMatchBusy(false);
    }
  };

  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
      <Card>
        <CardHeader title="规则命中模拟" />
        <form onSubmit={handleMatchRule} className="space-y-3">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <Field label="域名 (Host)">
              <Input
                className="mono text-xs"
                value={host}
                onChange={(e) => setHost(e.target.value)}
                placeholder="api.openai.com"
              />
            </Field>
            <Field label="目标 IP">
              <Input
                className="mono text-xs"
                value={ip}
                onChange={(e) => setIp(e.target.value)}
                placeholder="1.1.1.1"
              />
            </Field>
            <Field label="目标端口">
              <Input
                type="number"
                className="mono text-xs"
                value={port}
                onChange={(e) => setPort(e.target.value)}
                placeholder="443"
              />
            </Field>
            <Field label="源 IP">
              <Input
                className="mono text-xs"
                value={srcIp}
                onChange={(e) => setSrcIp(e.target.value)}
                placeholder="192.168.1.50"
              />
            </Field>
            <Field label="源端口">
              <Input
                type="number"
                className="mono text-xs"
                value={srcPort}
                onChange={(e) => setSrcPort(e.target.value)}
                placeholder="6881"
              />
            </Field>
            <Field label="进程名">
              <Input
                className="mono text-xs"
                value={processName}
                onChange={(e) => setProcessName(e.target.value)}
                placeholder="qbittorrent"
              />
            </Field>
          </div>
          <Button type="submit" size="sm" variant="primary" disabled={matchBusy}>
            <Route className="w-3.5 h-3.5" />
            {matchBusy ? '评估中...' : '模拟匹配'}
          </Button>
        </form>

        {matchRes ? (
          <div className="mt-4 p-3.5 rounded-card bg-well space-y-2 text-xs">
            <div className="flex items-center justify-between gap-2 min-w-0">
              <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar min-w-0">
                <Badge variant="pill" size="xs" dot tone={matchRes.matched ? 'ok' : 'warn'} className="shrink-0">
                  {matchRes.matched ? `命中 #${matchRes.ruleIndex}` : '未命中显式规则'}
                </Badge>
                {matchRes.ruleType ? (
                  <Badge variant="tag" size="xs" tone="mute" className="shrink-0">{matchRes.ruleType}</Badge>
                ) : null}
              </div>
              {matchRes.target ? (
                <Badge variant="pill" size="xs" tone="info" className="shrink-0 max-w-[45%]">
                  <span className="truncate">{matchRes.target}</span>
                </Badge>
              ) : null}
            </div>
            {matchRes.rule ? (
              <div className="mono text-ink break-all">{matchRes.rule}</div>
            ) : null}
            {matchRes.matchedEntry ? (
              <div className="text-ink-2">
                命中条目：<span className="mono text-ink">{matchRes.matchedEntry}</span>
              </div>
            ) : null}
            {matchRes.note ? <div className="text-quiet">{matchRes.note}</div> : null}
          </div>
        ) : null}
      </Card>

      <Card>
        <CardHeader title="DNS 查询" />
        <form onSubmit={handleQueryDns} className="space-y-3">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <Field label="域名" className="sm:col-span-2">
              <Input
                className="mono text-xs"
                value={dnsDomain}
                onChange={(e) => setDnsDomain(e.target.value)}
                placeholder="www.google.com"
                required
              />
            </Field>
            <Field label="记录类型">
              <Select value={dnsType} onChange={(e) => setDnsType(e.target.value)}>
                <option value="A">A (IPv4)</option>
                <option value="AAAA">AAAA (IPv6)</option>
                <option value="CNAME">CNAME</option>
                <option value="TXT">TXT</option>
                <option value="HTTPS">HTTPS</option>
              </Select>
            </Field>
          </div>
          <Button type="submit" size="sm" variant="primary" disabled={dnsBusy}>
            <Play className="w-3.5 h-3.5" />
            {dnsBusy ? '查询中...' : '查询'}
          </Button>
        </form>

        {dnsRes ? (
          <div className="mt-4 p-3.5 rounded-card bg-well space-y-2 text-xs">
            <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar whitespace-nowrap">
              <Globe className="w-3.5 h-3.5 text-brand-ink shrink-0" />
              <Badge variant="tag" size="xs" tone="info" className="shrink-0">{dnsType}</Badge>
              <Badge variant="pill" size="xs" dot tone={dnsRes.Status === 0 ? 'ok' : 'warn'} className="shrink-0">
                Status: {dnsRes.Status}
              </Badge>
              <span className="text-quiet shrink-0">({dnsRes.Answer?.length ?? 0} 条)</span>
            </div>
            {dnsRes.Answer && dnsRes.Answer.length > 0 ? (
              <div className="space-y-1.5">
                {dnsRes.Answer.map((ans, idx) => (
                  <div
                    key={`${ans.data}-${idx}`}
                    className="flex items-center justify-between gap-2 px-3 py-2 rounded-md bg-card mono"
                  >
                    <span className="text-ink truncate min-w-0">{ans.data}</span>
                    <div className="flex items-center gap-1.5 shrink-0">
                      {ans.data.startsWith('198.18.') ? (
                        <Badge variant="tag" size="xs" tone="ai">Fake-IP</Badge>
                      ) : null}
                      <Badge variant="tag" size="xs" tone="mute">TTL {ans.TTL}s</Badge>
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <div className="text-quiet">无记录</div>
            )}
          </div>
        ) : null}
      </Card>
    </div>
  );
}
