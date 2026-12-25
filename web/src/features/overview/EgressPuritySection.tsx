import { RefreshCw, ShieldCheck } from 'lucide-react';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import type { DualStackAssessment, PurityReport } from '@/types/network';

const IP_TYPE_TEXT: Record<PurityReport['ipType'], string> = {
  residential: '原生住宅 ISP',
  business: '企业 / 商宽',
  datacenter: '机房数据中心',
  education: '教育网',
  government: '政务机构',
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
    <div className="px-5 py-3.5 space-y-3 text-xs">
      {assessment ? (
        <div className="space-y-1">
          <div className="flex items-center justify-between gap-2">
            <span className="font-medium text-ink-2">双栈健康评估</span>
            <Badge variant="tag" size="xs" tone={assessTone}>
              {assessment.level === 'ok'
                ? '已隔离保护'
                : assessment.level === 'warn'
                  ? '需注意'
                  : '提示'}
            </Badge>
          </div>
          <p className="text-xs text-ink-2 m-0 leading-snug">{assessment.message}</p>
        </div>
      ) : null}

      <div className="pt-2.5 border-t border-line space-y-2">
        <div className="flex items-center justify-between gap-2">
          <span className="inline-flex items-center gap-1.5 font-medium text-ink-2">
            <ShieldCheck className="w-3.5 h-3.5 text-ink-2" />
            IP 纯净度
          </span>
          <button
            type="button"
            disabled={loadingPurity || !canCheck}
            onClick={() => onCheckPurity(Boolean(purity))}
            className="inline-flex items-center gap-1.5 h-7 px-2.5 rounded-sm border border-line-strong bg-card hover:bg-well text-xs font-medium text-ink cursor-pointer disabled:opacity-40"
          >
            <RefreshCw className={`w-3 h-3 ${loadingPurity ? 'animate-spin' : ''}`} />
            {loadingPurity ? '检测中...' : purity ? '重新检测' : '按需检测'}
          </button>
        </div>

        {purity && !purity.error ? (
          <div className="flex flex-wrap items-center gap-1.5">
            <Badge
              variant="tag"
              size="xs"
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
              <Badge variant="tag" size="xs" tone="err">
                {[purity.isProxy && 'Proxy', purity.isVpn && 'VPN', purity.isTor && 'Tor']
                  .filter(Boolean)
                  .join('/')}
              </Badge>
            ) : null}
            <span className="text-2xs text-quiet ml-auto">{purity.source}</span>
          </div>
        ) : purity?.error ? (
          <div className="text-xs text-st-warn-tx">{purity.error}</div>
        ) : null}
      </div>
    </div>
  );
}
