import { Check, Copy, Loader2, Search } from 'lucide-react';
import { useEffect, useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Input } from '@/components/ui/Field';
import { Tooltip } from '@/components/ui/Tooltip';
import { useToast } from '@/context/ToastContext';
import { useCopyFeedback } from '@/hooks/useCopyFeedback';
import type { DnsQueryResponse } from '@/types/network';

const DNS_PRESETS = ['google.com', 'openai.com', 'github.com', 'baidu.com'];

const DNS_RCODE: Record<number, string> = {
  0: 'NOERROR',
  1: 'FORMERR',
  2: 'SERVFAIL',
  3: 'NXDOMAIN',
  5: 'REFUSED',
};

function isFakeIP(ip: string): boolean {
  return ip.startsWith('198.18.') || ip.startsWith('198.19.');
}

interface DnsDiagnosticRowProps {
  backendId: string;
  canQuery: boolean;
}

export function DnsDiagnosticRow({ backendId, canQuery }: DnsDiagnosticRowProps) {
  const { push } = useToast();
  const [domain, setDomain] = useState('google.com');
  const [recordType, setRecordType] = useState<'A' | 'AAAA'>('A');
  const [loading, setLoading] = useState(false);
  const [latency, setLatency] = useState<number | null>(null);
  const [res, setRes] = useState<DnsQueryResponse | null>(null);
  const [errMsg, setErrMsg] = useState('');
  const { copiedKey: copiedIp, copy } = useCopyFeedback(1200);

  useEffect(() => {
    setRes(null);
    setLatency(null);
    setErrMsg('');
  }, [backendId]);

  const queryDns = async (target = domain, rType = recordType) => {
    const clean = target.trim();
    if (!clean || !canQuery) return;
    setLoading(true);
    setErrMsg('');
    const t0 = performance.now();
    try {
      const data = await mihomoApi.queryDNS(backendId, clean, rType);
      setLatency(Math.max(1, Math.round(performance.now() - t0)));
      setRes(data);
    } catch (err) {
      setRes(null);
      setLatency(null);
      setErrMsg(err instanceof Error ? err.message : '查询失败');
    } finally {
      setLoading(false);
    }
  };

  const answers = res?.Answer ?? [];
  const hasFake = answers.some((a) => isFakeIP(a.data));

  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5">
      <form
        className="flex flex-nowrap items-center gap-1.5 sm:gap-2 min-w-0 w-full sm:w-auto"
        onSubmit={(e) => {
          e.preventDefault();
          void queryDns();
        }}
      >
        <span className="text-xs font-semibold text-ink whitespace-nowrap shrink-0">DNS</span>
        <Input
          value={domain}
          onChange={(e) => setDomain(e.target.value)}
          disabled={!canQuery}
          placeholder="域名..."
          aria-label="DNS 诊断域名"
          className="h-7 flex-1 min-w-0 sm:flex-none sm:w-40 px-2.5 text-xs mono"
        />
        <Badge
          variant="tag"
          tone="info"
          tooltip="切换 A / AAAA"
          disabled={!canQuery}
          onClick={() => setRecordType((t) => (t === 'A' ? 'AAAA' : 'A'))}
          className="h-7 px-2 whitespace-nowrap shrink-0"
        >
          {recordType}
        </Badge>
        <Button
          type="submit"
          size="xs"
          variant="primary"
          className="shrink-0"
          disabled={!canQuery || loading || !domain.trim()}
        >
          {loading ? <Loader2 className="w-3 h-3 animate-spin" /> : <Search className="w-3 h-3" />}
          解析
        </Button>
        <div className="hidden md:flex items-center gap-1 pl-1">
          {DNS_PRESETS.map((preset) => (
            <Button
              key={preset}
              size="xs"
              variant="ghost"
              disabled={!canQuery || loading}
              onClick={() => {
                setDomain(preset);
                void queryDns(preset, recordType);
              }}
              className="h-6 px-1.5 mono text-2xs text-quiet hover:text-ink"
            >
              {preset}
            </Button>
          ))}
        </div>
      </form>

      <div className="flex items-center gap-2 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap text-xs min-w-0 max-w-full">
        {errMsg ? (
          <span className="text-st-err-tx whitespace-nowrap">{errMsg}</span>
        ) : res ? (
          <>
            <Badge variant="tag" size="xs" tone={res.Status === 0 ? 'ok' : 'err'} className="whitespace-nowrap shrink-0">
              {DNS_RCODE[res.Status] ?? `RCODE ${res.Status}`}
            </Badge>
            {latency !== null ? <span className="mono text-xs text-quiet whitespace-nowrap shrink-0">{latency}ms</span> : null}
            {hasFake ? <Badge variant="tag" size="xs" tone="ai" className="whitespace-nowrap shrink-0">Fake-IP</Badge> : null}
            {answers.slice(0, 3).map((a, idx) => (
              <Tooltip key={`${a.data}-${idx}`} content="复制 IP">
                <Button
                  size="xs"
                  variant="ghost"
                  onClick={async () => {
                    if (await copy(a.data, a.data)) {
                      push('ok', `已复制 ${a.data}`);
                    }
                  }}
                  className="h-6 px-1.5 mono text-xs text-ink shrink-0"
                >
                  <span>{a.data}</span>
                  {copiedIp === a.data ? (
                    <Check className="w-3 h-3 text-brand-ink" />
                  ) : (
                    <Copy className="w-3 h-3 text-quiet opacity-70" />
                  )}
                </Button>
              </Tooltip>
            ))}
            {answers.length > 3 ? (
              <Badge variant="tag" size="xs" tone="mute">+{answers.length - 3}</Badge>
            ) : null}
            {answers.length === 0 ? <span className="text-quiet">无记录</span> : null}
          </>
        ) : null}
      </div>
    </div>
  );
}
