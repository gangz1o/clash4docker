import { Check, Copy, Loader2, Search } from 'lucide-react';
import { useEffect, useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { useToast } from '@/context/ToastContext';
import { copyToClipboard } from '@/lib/theme';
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
  const [copiedIp, setCopiedIp] = useState('');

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
    <div className="px-5 py-3 flex flex-wrap items-center justify-between gap-3">
      <form
        className="flex flex-wrap items-center gap-2 min-w-0"
        onSubmit={(e) => {
          e.preventDefault();
          void queryDns();
        }}
      >
        <span className="text-sm font-medium text-ink shrink-0">DNS 诊断</span>
        <input
          value={domain}
          onChange={(e) => setDomain(e.target.value)}
          disabled={!canQuery}
          placeholder="输入域名..."
          className="h-7 w-40 px-2.5 rounded-sm border border-line-strong bg-card text-xs mono text-ink outline-none focus:border-brand"
        />
        <Badge
          variant="tag"
          tone="info"
          disabled={!canQuery}
          onClick={() => setRecordType((t) => (t === 'A' ? 'AAAA' : 'A'))}
          className="h-7 px-2"
        >
          {recordType}
        </Badge>
        <button
          type="submit"
          disabled={!canQuery || loading || !domain.trim()}
          className="inline-flex items-center gap-1.5 h-7 px-3 rounded-sm border-0 btn-primary text-xs font-medium cursor-pointer disabled:opacity-45"
        >
          {loading ? <Loader2 className="w-3 h-3 animate-spin" /> : <Search className="w-3 h-3" />}
          解析
        </button>
        <div className="hidden md:flex items-center gap-2.5 pl-1">
          {DNS_PRESETS.map((preset) => (
            <button
              key={preset}
              type="button"
              disabled={!canQuery || loading}
              onClick={() => {
                setDomain(preset);
                void queryDns(preset, recordType);
              }}
              className="text-xs mono text-quiet hover:text-ink bg-transparent border-0 p-0 cursor-pointer disabled:opacity-40"
            >
              {preset}
            </button>
          ))}
        </div>
      </form>

      <div className="flex flex-wrap items-center gap-2 text-xs min-w-0">
        {errMsg ? (
          <span className="text-st-err-tx">{errMsg}</span>
        ) : res ? (
          <>
            <Badge variant="tag" size="xs" tone={res.Status === 0 ? 'ok' : 'err'}>
              {DNS_RCODE[res.Status] ?? `RCODE ${res.Status}`}
            </Badge>
            {latency !== null ? <span className="mono text-xs text-quiet">{latency}ms</span> : null}
            {hasFake ? (
              <Badge variant="tag" size="xs" tone="ai">Fake-IP</Badge>
            ) : null}
            {answers.slice(0, 3).map((a, idx) => (
              <button
                key={`${a.data}-${idx}`}
                type="button"
                onClick={async () => {
                  if (await copyToClipboard(a.data)) {
                    setCopiedIp(a.data);
                    push('ok', `已复制 ${a.data}`);
                    window.setTimeout(() => setCopiedIp(''), 1200);
                  }
                }}
                className="inline-flex items-center gap-1 text-xs mono font-medium text-ink hover:text-brand-ink bg-transparent border-0 p-0 cursor-pointer"
              >
                <span>{a.data}</span>
                {copiedIp === a.data ? (
                  <Check className="w-3 h-3 text-brand-ink" />
                ) : (
                  <Copy className="w-3 h-3 text-quiet opacity-70" />
                )}
              </button>
            ))}
            {answers.length > 3 ? (
              <Badge variant="tag" size="xs" tone="mute">
                +{answers.length - 3} 条
              </Badge>
            ) : null}
            {answers.length === 0 ? <span className="text-quiet">无解析记录</span> : null}
          </>
        ) : (
          <span className="text-xs text-quiet">
            {canQuery ? '点击域名或解析验证内核 DNS' : '代理已关闭'}
          </span>
        )}
      </div>
    </div>
  );
}
