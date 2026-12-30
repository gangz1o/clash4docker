import { RefreshCw, ShieldCheck } from 'lucide-react';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import type { DualStackAssessment, PurityReport } from '@/types/network';

const IP_TYPE_TEXT: Record<PurityReport['ipType'], string> = {
  residential: '住宅 ISP',
  business: '商宽',
  datacenter: '机房',
  education: '教育网',
  government: '政务',
  unknown: '未知',
};

const RISK_TEXT: Record<PurityReport['riskLevel'], string> = {
  low: '低风险',
  medium: '中风险',
  high: '高风险',
  unknown: '未知',
};

interface EgressPuritySectionProps {
  assessment?: DualStackAssessment;
  purity: PurityReport | null;
  loadingPurity: boolean;
  canCheck: boolean;
  onCheckPurity: (force: boolean) => void;
}

export function EgressPuritySection({
  assessment,
  purity,
  loadingPurity,
  canCheck,
  onCheckPurity,
}: EgressPuritySectionProps) {
  const assessTone: BadgeTone =
    assessment?.level === 'ok' ? 'ok' : assessment?.level === 'warn' ? 'warn' : 'info';

  return (
    <div className="space-y-2 text-xs">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 min-w-0">
          <span className="inline-flex items-center gap-1.5 font-medium text-ink-2 shrink-0">
            <ShieldCheck className="w-3.5 h-3.5 text-quiet" />
            纯净度
          </span>
          {assessment ? (
            <Badge variant="tag" size="xs" tone={assessTone} tooltip={assessment.message}>
              {assessment.level === 'ok' ? '已隔离' : assessment.level === 'warn' ? '注意' : '双栈'}
            </Badge>
          ) : null}
        </div>
        <Button
          size="xs"
          variant="ghost"
          disabled={loadingPurity || !canCheck}
          onClick={() => onCheckPurity(Boolean(purity))}
        >
          <RefreshCw className={`w-3 h-3 ${loadingPurity ? 'animate-spin' : ''}`} />
          {loadingPurity ? '检测中' : purity ? '重测' : '检测'}
        </Button>
      </div>

      {purity && !purity.error ? (
        <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
          <Badge
            variant="tag"
            size="xs"
            className="whitespace-nowrap shrink-0"
            tone={
              purity.ipType === 'residential'
                ? 'ok'
                : purity.ipType === 'datacenter'
                  ? 'warn'
                  : 'info'
            }
          >
            {IP_TYPE_TEXT[purity.ipType]}
          </Badge>
          <Badge
            variant="tag"
            size="xs"
            className="whitespace-nowrap shrink-0"
            tooltip={purity.source ? `数据源：${purity.source}` : undefined}
            tone={
              purity.riskLevel === 'high'
                ? 'err'
                : purity.riskLevel === 'medium'
                  ? 'warn'
                  : purity.riskLevel === 'low'
                    ? 'ok'
                    : 'mute'
            }
          >
            {RISK_TEXT[purity.riskLevel]}
            {purity.riskScore ? ` · ${purity.riskScore}` : ''}
          </Badge>
          {purity.isProxy || purity.isVpn || purity.isTor ? (
            <Badge variant="tag" size="xs" tone="err" className="whitespace-nowrap shrink-0">
              {[purity.isProxy && 'Proxy', purity.isVpn && 'VPN', purity.isTor && 'Tor']
                .filter(Boolean)
                .join('/')}
            </Badge>
          ) : null}
        </div>
      ) : purity?.error ? (
        <div className="text-xs text-st-warn-tx">{purity.error}</div>
      ) : null}
    </div>
  );
}
